// Package planner holds the financial model (contracts, plans, accounts) and
// the pure calculations on it: due dates, forecast and cancellation deadlines.
// It knows nothing about storage or HTTP.
package planner

import (
	"encoding/json"
	"errors"
	"fmt"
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

var Categories = map[string][]string{
	Insurance: {"liability", "household", "building", "car", "disability", "life", "health", "dental", "legal", "accident", "travel", "pet", "other"},
	Expense:   {"housing", "energy", "telecom", "mobility", "living", "streaming", "membership", "loan", "childcare", "tax", "other"},
	Income:    {"salary", "bonus", "benefits", "pension", "rental", "other"},
	Saving:    {"etf", "savings", "retirement", "building_society", "other"},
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

// Coverage is one benefit of an insurance policy.
type Coverage struct {
	Title    string `json:"title"`
	Limit    string `json:"limit"` // free text: "10 Mio. €", "unbegrenzt"
	Included bool   `json:"included"`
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

	TermEnd       Date `json:"term_end"` // end of the current term, for the cancellation deadline
	NoticeMonths  int  `json:"notice_months"`
	RenewalMonths int  `json:"renewal_months"` // 0: ends without renewal

	DeductibleCents int64      `json:"deductible_cents"`
	Insured         string     `json:"insured"`
	Coverages       []Coverage `json:"coverages"`
	Contact         Contact    `json:"contact"`
	ClaimsPhone     string     `json:"claims_phone"`
	Portal          string     `json:"portal"`
	Notes           string     `json:"notes"`
	PaidBy          string     `json:"paid_by"` // shared spaces only: member whose account pays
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

type Account struct {
	ID           string `json:"id"`
	Type         string `json:"type"` // checking, savings, depot, pension, property, loan, other
	Name         string `json:"name"`
	Bank         string `json:"bank"`
	IBAN         string `json:"iban"`
	BalanceCents int64  `json:"balance_cents"` // negative for loans
	BalanceDate  Date   `json:"balance_date"`
	Liquid       bool   `json:"liquid"` // starting point of the balance forecast
	Notes        string `json:"notes"`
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

func (c *Contract) Validate() error {
	if _, ok := Categories[c.Kind]; !ok {
		return bad("kind", "unknown value")
	}
	if !slices.Contains(Intervals, c.Interval) {
		return bad("interval", "unknown value")
	}
	if c.Coverages == nil {
		c.Coverages = []Coverage{}
	}
	if len(c.Coverages) > 100 {
		return bad("coverages", "too many")
	}
	errs := []error{
		oneOf("category", c.Category, Categories[c.Kind]...),
		text("name", &c.Name, 120, true),
		text("provider", &c.Provider, 120, false),
		text("number", &c.Number, 80, false),
		text("insured", &c.Insured, 300, false),
		text("contact.name", &c.Contact.Name, 120, false),
		text("contact.role", &c.Contact.Role, 120, false),
		text("contact.phone", &c.Contact.Phone, 40, false),
		text("contact.email", &c.Contact.Email, 200, false),
		text("claims_phone", &c.ClaimsPhone, 40, false),
		text("portal", &c.Portal, 500, false),
		text("notes", &c.Notes, 5000, false),
		text("paid_by", &c.PaidBy, 36, false),
	}
	for i := range c.Coverages {
		errs = append(errs, text("coverages", &c.Coverages[i].Title, 200, true), text("coverages", &c.Coverages[i].Limit, 120, false))
	}
	if err := first(errs); err != nil {
		return err
	}
	switch {
	case c.AmountCents < 0 || c.AmountCents > maxCents:
		return bad("amount_cents", "out of range")
	case c.DeductibleCents < 0 || c.DeductibleCents > maxCents:
		return bad("deductible_cents", "out of range")
	case c.FirstDue.IsZero():
		return bad("first_due", "required")
	case !c.EndDate.IsZero() && c.EndDate.Before(c.FirstDue):
		return bad("end_date", "before the first due date")
	case c.NoticeMonths < 0 || c.NoticeMonths > 24:
		return bad("notice_months", "out of range")
	case c.RenewalMonths < 0 || c.RenewalMonths > 60:
		return bad("renewal_months", "out of range")
	}
	if c.Contact.Email != "" {
		if a, err := mail.ParseAddress(c.Contact.Email); err != nil || a.Address != c.Contact.Email {
			return bad("contact.email", "invalid address")
		}
	}
	if c.Portal != "" { // rendered as a link: only web addresses, never javascript:
		if u, err := url.Parse(c.Portal); err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
			return bad("portal", "must be an http(s) address")
		}
	}
	return nil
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
