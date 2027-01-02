// Package planner holds the financial model (contracts, plans, accounts) and
// the pure calculations on it: due dates, forecast and cancellation deadlines.
// It knows nothing about storage or HTTP.
package planner

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math/big"
	"net/mail"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// Date is a calendar day without time zone. The zero value is "not set" (JSON null).
type Date struct{ t time.Time }

const dateLayout = "2006-01-02"

func NewDate(y int, m time.Month, d int) Date { return Date{time.Date(y, m, d, 0, 0, 0, 0, time.UTC)} }
func Today(now time.Time) Date                { return NewDate(now.Date()) }
func (d Date) IsZero() bool                   { return d.t.IsZero() }
func (d Date) Before(o Date) bool             { return d.t.Before(o.t) }
func (d Date) After(o Date) bool              { return d.t.After(o.t) }
func (d Date) AddDays(n int) Date             { return Date{d.t.AddDate(0, 0, n)} }
func (d Date) String() string                 { return d.t.Format(dateLayout) }
func (d Date) Month() string                  { return d.t.Format("2006-01") }
func (d Date) FirstOfMonth() Date             { return NewDate(d.t.Year(), d.t.Month(), 1) }

// AddMonths moves by n months and clamps to the last day of the target month:
// 31 January + 1 month is 28/29 February, not 3 March.
func (d Date) AddMonths(n int) Date {
	first := NewDate(d.t.Year(), d.t.Month()+time.Month(n), 1)
	last := first.t.AddDate(0, 1, -1).Day()
	return NewDate(first.t.Year(), first.t.Month(), min(d.t.Day(), last))
}

func (d Date) MarshalJSON() ([]byte, error) {
	if d.IsZero() {
		return []byte("null"), nil
	}
	return json.Marshal(d.String())
}

func (d *Date) UnmarshalJSON(b []byte) error {
	var s *string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	if s == nil || *s == "" {
		*d = Date{}
		return nil
	}
	t, err := time.Parse(dateLayout, *s)
	if err != nil || t.Year() < 1900 || t.Year() > 2200 {
		return fmt.Errorf("invalid date %q", *s)
	}
	*d = Date{t}
	return nil
}

// Kinds of a contract. Income flows in, everything else flows out.
const (
	Insurance = "insurance"
	Expense   = "expense"
	Income    = "income"
	Saving    = "saving"
	PlanKind  = "plan" // bookings that come from a Plan
)

// Combi is the category of a contract that bundles several insurances, and
// pension plans that come with one.
const Combi = "combi"

// Retirement is the category of a savings contract with a pension plan.
const Retirement = "retirement"

var Categories = map[string][]string{
	Insurance: {Combi, "liability", "household", "building", "car", "disability", "life", "health", "care", "dental", "legal", "accident", "travel", "pet", "other"},
	Expense:   {"housing", "energy", "telecom", "mobility", "living", "streaming", "membership", "loan", "childcare", "tax", "other"},
	Income:    {"salary", "bonus", "benefits", "pension", "rental", "other"},
	Saving:    {"etf", "savings", Retirement, "building_society", "other"},
}

// Intervals in months; 0 is a single payment.
var Intervals = []int{0, 1, 2, 3, 4, 6, 12, 24}

const maxCents = 100_000_000_00 // 100 million: catches typos, avoids overflow

type Contact struct {
	Name  string `json:"name"`
	Role  string `json:"role"`
	Phone string `json:"phone"`
	Email string `json:"email"`
}

// Link points to a document elsewhere, for example in Paperless-ngx. Coverstack
// never opens it, only the browser does.
type Link struct {
	Title string `json:"title"`
	URL   string `json:"url"`
}

// Coverage is one benefit of an insurance policy.
type Coverage struct {
	Title    string `json:"title"`
	Limit    string `json:"limit"` // free text: "10 Mio. €", "unbegrenzt"
	Included bool   `json:"included"`
}

// Part is one insurance or pension plan inside a combined contract. Everything it does not have
// (insurer, contact, payment, term) is that of the contract.
type Part struct {
	Category        string         `json:"category"`
	Name            string         `json:"name"`
	AmountCents     int64          `json:"amount_cents"` // share of the premium, 0: not known
	DeductibleCents int64          `json:"deductible_cents"`
	Insured         string         `json:"insured"`
	Coverages       []Coverage     `json:"coverages"`
	Details         map[string]any `json:"details"`
}

// Exception is another amount for the payment of one month: 0 if it is not
// paid at all. The months around it stay as they are.
type Exception struct {
	Month       string `json:"month"` // 2027-03
	AmountCents int64  `json:"amount_cents"`
	Note        string `json:"note"`
}

type Contract struct {
	ID       string `json:"id"`
	Kind     string `json:"kind"`
	Category string `json:"category"`
	Name     string `json:"name"`
	Provider string `json:"provider"`
	Number   string `json:"number"` // policy or customer number

	AmountCents int64 `json:"amount_cents"`
	Interval    int   `json:"interval"`
	FirstDue    Date  `json:"first_due"` // any due date; the rhythm follows from it
	EndDate     Date  `json:"end_date"`  // no bookings after this day

	Exceptions []Exception `json:"exceptions"` // one per month, by month

	TermEnd       Date `json:"term_end"` // end of the current term, for the cancellation deadline
	NoticeMonths  int  `json:"notice_months"`
	RenewalMonths int  `json:"renewal_months"` // 0: ends without renewal

	DeductibleCents int64          `json:"deductible_cents"`
	Insured         string         `json:"insured"`
	Coverages       []Coverage     `json:"coverages"`
	Details         map[string]any `json:"details"` // values of the category, see Details
	Parts           []Part         `json:"parts"`   // combined contracts only
	Contact         Contact        `json:"contact"`
	ClaimsPhone     string         `json:"claims_phone"`
	Portal          string         `json:"portal"`
	Links           []Link         `json:"links"`
	Notes           string         `json:"notes"`
	PaidBy          string         `json:"paid_by"` // shared spaces only: member whose account pays
}

type PlanItem struct {
	Title       string `json:"title"`
	AmountCents int64  `json:"amount_cents"`
	Due         Date   `json:"due"`
}

// Plan is a one-off project such as a holiday, with its own cost items.
type Plan struct {
	ID       string     `json:"id"`
	Category string     `json:"category"` // holiday, purchase, event, other
	Name     string     `json:"name"`
	Start    Date       `json:"start"`
	End      Date       `json:"end"`
	Items    []PlanItem `json:"items"`
	Notes    string     `json:"notes"`
	PaidBy   string     `json:"paid_by"` // shared spaces only
}

// Statement is what an account was worth on one day.
type Statement struct {
	Date         Date  `json:"date"`
	BalanceCents int64 `json:"balance_cents"`
}

type Account struct {
	ID           string `json:"id"`
	Type         string `json:"type"` // checking, savings, depot, pension, property, loan, other
	Name         string `json:"name"`
	Bank         string `json:"bank"`
	IBAN         string `json:"iban"`
	BalanceCents int64  `json:"balance_cents"` // negative for loans
	BalanceDate  Date   `json:"balance_date"`
	Liquid       bool   `json:"liquid"` // starting point of the balance forecast
	// One statement per day, oldest first; the last one is also the balance above.
	History []Statement `json:"history"`
	Notes   string      `json:"notes"`
}

// Invalid is a validation error; Field names the JSON field for the UI.
type Invalid struct{ Field, Msg string }

func (e *Invalid) Error() string { return e.Field + ": " + e.Msg }

func bad(field, msg string) error { return &Invalid{field, msg} }

func text(field string, s *string, maxLen int, required bool) error {
	*s = strings.TrimSpace(*s)
	switch {
	case required && *s == "":
		return bad(field, "required")
	case !utf8.ValidString(*s) || strings.ContainsRune(*s, 0):
		return bad(field, "invalid text")
	case utf8.RuneCountInString(*s) > maxLen:
		return bad(field, "too long")
	}
	return nil
}

func oneOf(field, v string, allowed ...string) error {
	if !slices.Contains(allowed, v) {
		return bad(field, "unknown value")
	}
	return nil
}

func (c *Contact) Validate() error {
	if err := first([]error{
		text("contact.name", &c.Name, 120, false),
		text("contact.role", &c.Role, 120, false),
		text("contact.phone", &c.Phone, 40, false),
		text("contact.email", &c.Email, 200, false),
	}); err != nil {
		return err
	}
	if c.Email != "" {
		if a, err := mail.ParseAddress(c.Email); err != nil || a.Address != c.Email {
			return bad("contact.email", "invalid address")
		}
	}
	return nil
}

// validateBenefits checks what a contract and a part of one have in common.
func validateBenefits(kind, category string, deductible *int64, insured *string, coverages *[]Coverage, details *map[string]any) error {
	if *coverages == nil {
		*coverages = []Coverage{}
	}
	if len(*coverages) > 100 {
		return bad("coverages", "too many")
	}
	if *deductible < 0 || *deductible > maxCents {
		return bad("deductible_cents", "out of range")
	}
	errs := []error{text("insured", insured, 300, false)}
	for i := range *coverages {
		x := &(*coverages)[i]
		errs = append(errs, text("coverages", &x.Title, 200, true), text("coverages", &x.Limit, 120, false))
	}
	if err := first(errs); err != nil {
		return err
	}
	return validateDetails(kind, category, details)
}

// saving is how much of a payment goes into the pension plans of a combined
// contract. In a month with another amount it changes in proportion.
func (c *Contract) saving(cents int64) int64 {
	var sum int64
	for _, p := range c.Parts {
		if p.Category == Retirement {
			sum += p.AmountCents
		}
	}
	if sum == 0 || c.AmountCents == 0 || cents == c.AmountCents {
		return sum
	}
	part := new(big.Int).Mul(big.NewInt(sum), big.NewInt(cents)) // may exceed 64 bits
	return part.Quo(part, big.NewInt(c.AmountCents)).Int64()
}

// validateParts also adds up the premium if it is known per part.
func (c *Contract) validateParts() error {
	if c.Parts == nil {
		c.Parts = []Part{}
	}
	if combi := c.Category == Combi; combi != (len(c.Parts) > 0) || len(c.Parts) > 20 {
		return bad("parts", "wrong number")
	}
	var sum int64
	for i := range c.Parts {
		p := &c.Parts[i]
		if p.Category == Combi {
			return bad("parts", "cannot be nested")
		}
		if err := first([]error{oneOf("category", p.Category, append([]string{Retirement}, Categories[Insurance]...)...), text("parts", &p.Name, 120, false)}); err != nil {
			return err
		}
		if p.AmountCents < 0 || p.AmountCents > maxCents {
			return bad("amount_cents", "out of range")
		}
		sum += p.AmountCents
		if err := validateBenefits(Insurance, p.Category, &p.DeductibleCents, &p.Insured, &p.Coverages, &p.Details); err != nil {
			return err
		}
	}
	if sum > 0 {
		c.AmountCents = sum
	}
	return nil
}

func (c *Contract) Validate() error {
	if _, ok := Categories[c.Kind]; !ok {
		return bad("kind", "unknown value")
	}
	if !slices.Contains(Intervals, c.Interval) {
		return bad("interval", "unknown value")
	}
	errs := []error{
		oneOf("category", c.Category, Categories[c.Kind]...),
		text("name", &c.Name, 120, true),
		text("provider", &c.Provider, 120, false),
		text("number", &c.Number, 80, false),
		c.Contact.Validate(),
		text("claims_phone", &c.ClaimsPhone, 40, false),
		text("portal", &c.Portal, 500, false),
		text("notes", &c.Notes, 5000, false),
		text("paid_by", &c.PaidBy, 36, false),
	}
	if err := first(errs); err != nil {
		return err
	}
	if err := validateBenefits(c.Kind, c.Category, &c.DeductibleCents, &c.Insured, &c.Coverages, &c.Details); err != nil {
		return err
	}
	if err := c.validateParts(); err != nil {
		return err
	}
	switch {
	case c.AmountCents < 0 || c.AmountCents > maxCents:
		return bad("amount_cents", "out of range")
	case c.FirstDue.IsZero():
		return bad("first_due", "required")
	case !c.EndDate.IsZero() && c.EndDate.Before(c.FirstDue):
		return bad("end_date", "before the first due date")
	case c.NoticeMonths < 0 || c.NoticeMonths > 24:
		return bad("notice_months", "out of range")
	case c.RenewalMonths < 0 || c.RenewalMonths > 60:
		return bad("renewal_months", "out of range")
	}
	if err := c.validateExceptions(); err != nil {
		return err
	}
	if c.Portal != "" && !webAddress(c.Portal) {
		return bad("portal", "must be an http(s) address")
	}
	if c.Links == nil {
		c.Links = []Link{}
	}
	if len(c.Links) > 50 {
		return bad("links", "too many")
	}
	for i := range c.Links {
		l := &c.Links[i]
		if err := first([]error{text("links", &l.Title, 120, false), text("links", &l.URL, 1000, true)}); err != nil {
			return err
		}
		if !webAddress(l.URL) {
			return bad("links", "must be an http(s) address")
		}
	}
	return nil
}

func (c *Contract) validateExceptions() error {
	if c.Exceptions == nil {
		c.Exceptions = []Exception{}
	}
	if len(c.Exceptions) > 240 {
		return bad("exceptions", "too many")
	}
	for i := range c.Exceptions {
		e := &c.Exceptions[i]
		if _, err := time.Parse("2006-01", e.Month); err != nil {
			return bad("exceptions", "month must be YYYY-MM")
		}
		if e.AmountCents < 0 || e.AmountCents > maxCents {
			return bad("exceptions", "amount out of range")
		}
		if err := text("exceptions", &e.Note, 200, false); err != nil {
			return err
		}
	}
	slices.SortFunc(c.Exceptions, func(a, b Exception) int { return strings.Compare(a.Month, b.Month) })
	for i := 1; i < len(c.Exceptions); i++ {
		if c.Exceptions[i].Month == c.Exceptions[i-1].Month {
			return bad("exceptions", "month twice")
		}
	}
	return nil
}

// webAddress guards what is rendered as a link: never javascript: and the like.
func webAddress(s string) bool {
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Host != ""
}

func (p *Plan) Validate() error {
	if p.Items == nil {
		p.Items = []PlanItem{}
	}
	if len(p.Items) > 200 {
		return bad("items", "too many")
	}
	errs := []error{
		oneOf("category", p.Category, "holiday", "purchase", "event", "other"),
		text("name", &p.Name, 120, true),
		text("notes", &p.Notes, 5000, false),
		text("paid_by", &p.PaidBy, 36, false),
	}
	for i := range p.Items {
		it := &p.Items[i]
		errs = append(errs, text("items", &it.Title, 200, true))
		if it.AmountCents < 0 || it.AmountCents > maxCents {
			errs = append(errs, bad("items", "amount out of range"))
		}
		if it.Due.IsZero() {
			errs = append(errs, bad("items", "due date required"))
		}
	}
	if err := first(errs); err != nil {
		return err
	}
	if p.Start.IsZero() {
		return bad("start", "required")
	}
	if !p.End.IsZero() && p.End.Before(p.Start) {
		return bad("end", "before the start")
	}
	return nil
}

func (a *Account) Validate() error {
	a.IBAN = strings.ToUpper(strings.ReplaceAll(a.IBAN, " ", ""))
	if err := first([]error{
		oneOf("type", a.Type, "checking", "savings", "depot", "pension", "property", "loan", "other"),
		text("name", &a.Name, 120, true),
		text("bank", &a.Bank, 120, false),
		text("notes", &a.Notes, 5000, false),
	}); err != nil {
		return err
	}
	if a.IBAN != "" && !validIBAN(a.IBAN) {
		return bad("iban", "invalid IBAN")
	}
	if a.BalanceCents < -maxCents || a.BalanceCents > maxCents {
		return bad("balance_cents", "out of range")
	}
	if a.BalanceDate.IsZero() {
		return bad("balance_date", "required")
	}
	return a.sortHistory()
}

// sortHistory enters the balance as a statement and makes the latest statement
// the balance. Accounts from before there was a history start one this way.
func (a *Account) sortHistory() error {
	byDay := map[string]Statement{}
	for _, s := range append(a.History, Statement{a.BalanceDate, a.BalanceCents}) {
		if s.Date.IsZero() {
			return bad("balance_date", "required")
		}
		if s.BalanceCents < -maxCents || s.BalanceCents > maxCents {
			return bad("balance_cents", "out of range")
		}
		byDay[s.Date.String()] = s
	}
	if len(byDay) > 600 {
		return bad("history", "too many")
	}
	a.History = make([]Statement, 0, len(byDay))
	for _, k := range slices.Sorted(maps.Keys(byDay)) {
		a.History = append(a.History, byDay[k])
	}
	last := a.History[len(a.History)-1]
	a.BalanceDate, a.BalanceCents = last.Date, last.BalanceCents
	return nil
}

// validIBAN checks the ISO 13616 check digits (mod 97).
func validIBAN(s string) bool {
	if len(s) < 15 || len(s) > 34 {
		return false
	}
	rem := 0
	for _, c := range s[4:] + s[:4] {
		switch {
		case c >= '0' && c <= '9':
			rem = (rem*10 + int(c-'0')) % 97
		case c >= 'A' && c <= 'Z':
			rem = (rem*100 + int(c-'A') + 10) % 97
		default:
			return false
		}
	}
	return rem == 1
}

func first(errs []error) error {
	for _, e := range errs {
		var inv *Invalid
		if errors.As(e, &inv) {
			return e
		}
	}
	return nil
}
