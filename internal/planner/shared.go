package planner

import (
	"cmp"
	"maps"
	"slices"
)

// Budget is a monthly limit in a shared space, e.g. 600 € for groceries.
type Budget struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Category    string `json:"category"`
	AmountCents int64  `json:"amount_cents"`
	Start       Date   `json:"start"` // counts from this month on
	End         Date   `json:"end"`   // and until this month
	Notes       string `json:"notes"`
}

// Spending is a payment that has been made, optionally counted against a budget.
type Spending struct {
	ID          string `json:"id"`
	BudgetID    string `json:"budget_id"`
	Title       string `json:"title"`
	AmountCents int64  `json:"amount_cents"`
	Date        Date   `json:"date"`
	PaidBy      string `json:"paid_by"`
}

func (b *Budget) Validate() error {
	if err := first([]error{
		oneOf("category", b.Category, "groceries", "household", "leisure", "children", "mobility", "health", "gifts", "other"),
		text("name", &b.Name, 120, true),
		text("notes", &b.Notes, 5000, false),
	}); err != nil {
		return err
	}
	switch {
	case b.AmountCents <= 0 || b.AmountCents > maxCents:
		return bad("amount_cents", "out of range")
	case b.Start.IsZero():
		return bad("start", "required")
	case !b.End.IsZero() && b.End.Before(b.Start):
		return bad("end", "before the start")
	}
	return nil
}

func (s *Spending) Validate() error {
	if err := first([]error{
		text("title", &s.Title, 200, true), text("budget_id", &s.BudgetID, 36, false), text("paid_by", &s.PaidBy, 36, false),
	}); err != nil {
		return err
	}
	if s.AmountCents <= 0 || s.AmountCents > maxCents {
		return bad("amount_cents", "out of range")
	}
	if s.Date.IsZero() {
		return bad("date", "required")
	}
	return nil
}

// Shared is a space several people plan together. Weights holds every member
// with their part of the costs: 1 and 1 is half each, 60 and 40 is 60 to 40 %.
type Shared struct {
	ID        string         `json:"id"`
	Name      string         `json:"name"`
	Weights   map[string]int `json:"weights"`
	Contracts []Contract     `json:"contracts"`
	Plans     []Plan         `json:"plans"`
	Budgets   []Budget       `json:"budgets"`
	Spendings []Spending     `json:"spendings"`
}

// Split divides cents by weight so that the parts always add up exactly. Left
// over cents go to the largest remainders, ties by user ID.
func Split(cents int64, weights map[string]int) map[string]int64 {
	out := make(map[string]int64, len(weights))
	var total int64
	for _, w := range weights {
		total += int64(w)
	}
	if total == 0 {
		return out
	}
	sign := int64(1)
	if cents < 0 {
		sign, cents = -1, -cents
	}
	users := slices.Sorted(maps.Keys(weights))
	rest := cents
	for _, u := range users {
		out[u] = cents * int64(weights[u]) / total
		rest -= out[u]
	}
	slices.SortStableFunc(users, func(a, b string) int {
		return cmp.Compare(cents*int64(weights[b])%total, cents*int64(weights[a])%total)
	})
	for i := range rest {
		out[users[i]]++
	}
	for u := range out {
		out[u] *= sign
	}
	return out
}

func (b *Budget) active(month Date) bool {
	return !month.Before(b.Start.FirstOfMonth()) && (b.End.IsZero() || !month.After(b.End))
}

// bookings returns the full amounts of everything the space costs in [from, to].
// A budget counts as planned, or as spent once that is more.
func (s *Shared) bookings(from, to Date) []Booking {
	out := Bookings(s.Contracts, s.Plans, from, to)
	if to.Before(from) {
		return out
	}
	budgets := map[string]bool{}
	for _, b := range s.Budgets {
		budgets[b.ID] = true
	}
	spent := map[string]int64{} // budget + month
	for _, x := range s.Spendings {
		if budgets[x.BudgetID] {
			spent[x.BudgetID+x.Date.Month()] += x.AmountCents
		} else if !x.Date.Before(from) && !x.Date.After(to) {
			out = append(out, Booking{Date: x.Date, Name: x.Title, Kind: Expense, Category: "living", RefID: x.ID, AmountCents: -x.AmountCents})
		}
	}
	for month := from.FirstOfMonth(); !month.After(to); month = month.AddMonths(1) {
		last := month.AddMonths(1).AddDays(-1)
		if last.Before(from) || last.After(to) {
			continue // booked on the last day, so that every month counts once
		}
		for _, b := range s.Budgets {
			amount := spent[b.ID+month.Month()]
			if b.active(month) {
				amount = max(amount, b.AmountCents)
			}
			if amount > 0 {
				out = append(out, Booking{Date: last, Name: b.Name, Kind: Expense, Category: "living", RefID: b.ID, AmountCents: -amount})
			}
		}
	}
	return out
}

// Part returns what user carries of the space in [from, to].
func (s *Shared) Part(user string, from, to Date) []Booking {
	out := []Booking{}
	for _, b := range s.bookings(from, to) {
		if b.UsualCents != nil {
			usual := Split(*b.UsualCents, s.Weights)[user]
			b.UsualCents = &usual
		}
		b.SavingCents = Split(b.SavingCents, s.Weights)[user]
		if b.AmountCents = Split(b.AmountCents, s.Weights)[user]; b.AmountCents != 0 || b.UsualCents != nil && *b.UsualCents != 0 {
			b.Space, b.SpaceID = s.Name, s.ID
			out = append(out, b)
		}
	}
	return out
}

type BudgetStatus struct {
	ID          string `json:"id"`
	AmountCents int64  `json:"amount_cents"`
	SpentCents  int64  `json:"spent_cents"`
}

type MemberStatus struct {
	UserID string `json:"user_id"`
	Part   int64  `json:"part"` // planned costs of the month, carried by this member
	Paid   int64  `json:"paid"` // advanced for everybody
	Owes   int64  `json:"owes"` // own part of what anybody advanced
}

type Transfer struct {
	From        string `json:"from"`
	To          string `json:"to"`
	AmountCents int64  `json:"amount_cents"`
}

type SharedMonth struct {
	Month     string         `json:"month"`
	Cost      int64          `json:"cost"` // planned, net of shared income
	Bookings  []Booking      `json:"bookings"`
	Budgets   []BudgetStatus `json:"budgets"`
	Members   []MemberStatus `json:"members"`
	Transfers []Transfer     `json:"transfers"`
}

// Month sums up one calendar month and works out who owes whom. Only payments
// with a payer take part; the others everybody covers directly.
func (s *Shared) Month(month Date) SharedMonth {
	from := month.FirstOfMonth()
	to := from.AddMonths(1).AddDays(-1)
	m := SharedMonth{Month: from.Month(), Bookings: s.bookings(from, to), Budgets: []BudgetStatus{}, Members: []MemberStatus{}, Transfers: []Transfer{}}
	slices.SortStableFunc(m.Bookings, func(a, b Booking) int { return a.Date.t.Compare(b.Date.t) })
	part, paid, owes := map[string]int64{}, map[string]int64{}, map[string]int64{}
	for _, b := range m.Bookings {
		m.Cost -= b.AmountCents
		for u, c := range Split(-b.AmountCents, s.Weights) {
			part[u] += c
		}
	}
	advance := func(payer string, cents int64) {
		if payer == "" {
			return
		}
		paid[payer] += cents
		for u, c := range Split(cents, s.Weights) {
			owes[u] += c
		}
	}
	payer := map[string]string{}
	for _, c := range s.Contracts {
		payer[c.ID] = c.PaidBy
	}
	for _, p := range s.Plans {
		payer[p.ID] = p.PaidBy
	}
	for _, b := range Bookings(s.Contracts, s.Plans, from, to) {
		advance(payer[b.RefID], -b.AmountCents)
	}
	spent := map[string]int64{}
	for _, x := range s.Spendings {
		if x.Date.Month() == m.Month {
			spent[x.BudgetID] += x.AmountCents
			advance(x.PaidBy, x.AmountCents)
		}
	}
	for _, b := range s.Budgets {
		if b.active(from) || spent[b.ID] > 0 {
			m.Budgets = append(m.Budgets, BudgetStatus{b.ID, b.AmountCents, spent[b.ID]})
		}
	}
	balance := map[string]int64{}
	everyone := maps.Clone(s.Weights)
	if everyone == nil {
		everyone = map[string]int{}
	}
	for u := range paid {
		everyone[u] = 0 // somebody who has left may still have paid
	}
	for _, u := range slices.Sorted(maps.Keys(everyone)) {
		m.Members = append(m.Members, MemberStatus{u, part[u], paid[u], owes[u]})
		balance[u] = paid[u] - owes[u]
	}
	m.Transfers = settle(balance)
	return m
}

// settle pairs the largest debt with the largest claim until nothing is left.
func settle(balance map[string]int64) []Transfer {
	out := []Transfer{}
	users := slices.Sorted(maps.Keys(balance))
	for len(users) > 1 {
		slices.SortStableFunc(users, func(a, b string) int { return cmp.Compare(balance[a], balance[b]) })
		from, to := users[0], users[len(users)-1]
		amount := min(-balance[from], balance[to])
		if amount <= 0 {
			break
		}
		out = append(out, Transfer{from, to, amount})
		balance[from] += amount
		balance[to] -= amount
	}
	return out
}
