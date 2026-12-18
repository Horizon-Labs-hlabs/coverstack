package planner

import "slices"

// Booking is one expected payment. Amount is signed: negative leaves the account.
type Booking struct {
	Date        Date   `json:"date"`
	Name        string `json:"name"`
	Kind        string `json:"kind"`
	Category    string `json:"category"`
	RefID       string `json:"ref_id"`
	AmountCents int64  `json:"amount_cents"`
	SpaceID     string `json:"space_id"` // set for the own part of a shared space
	Space       string `json:"space"`    // and its name
}

// Ledger is everything one person plans with: their own contracts and plans
// and their part of every shared space.
type Ledger struct {
	User      string
	Contracts []Contract
	Plans     []Plan
	Shared    []Shared
}

func (l *Ledger) Bookings(from, to Date) []Booking {
	out := Bookings(l.Contracts, l.Plans, from, to)
	for i := range l.Shared {
		out = append(out, l.Shared[i].Part(l.User, from, to)...)
	}
	slices.SortStableFunc(out, func(a, b Booking) int { return a.Date.t.Compare(b.Date.t) })
	return out
}

// Month sums up one calendar month. All sums are positive; Net is signed.
type Month struct {
	Month     string    `json:"month"` // 2027-01
	Income    int64     `json:"income"`
	Insurance int64     `json:"insurance"`
	Expense   int64     `json:"expense"`
	Saving    int64     `json:"saving"`
	Plan      int64     `json:"plan"`
	Net       int64     `json:"net"`
	Balance   *int64    `json:"balance"` // expected at the end of the month; null without liquid accounts
	Bookings  []Booking `json:"bookings"`
}

// Due lists the due dates of c within [from, to]. Every date is computed from
// the first one, so a payment on the 31st does not drift to the 28th.
func (c *Contract) Due(from, to Date) []Date {
	if !c.EndDate.IsZero() && c.EndDate.Before(to) {
		to = c.EndDate
	}
	var out []Date
	if c.Interval == 0 {
		if !c.FirstDue.Before(from) && !c.FirstDue.After(to) {
			out = append(out, c.FirstDue)
		}
		return out
	}
	for k := max(0, monthsBetween(c.FirstDue, from)/c.Interval-1); ; k++ {
		d := c.FirstDue.AddMonths(k * c.Interval)
		if d.After(to) {
			return out
		}
		if !d.Before(from) {
			out = append(out, d)
		}
	}
}

func monthsBetween(a, b Date) int {
	return (b.t.Year()-a.t.Year())*12 + int(b.t.Month()) - int(a.t.Month())
}

// Bookings returns every expected payment within [from, to], by date.
func Bookings(contracts []Contract, plans []Plan, from, to Date) []Booking {
	out := []Booking{}
	for i := range contracts {
		c := &contracts[i]
		amount := -c.AmountCents
		if c.Kind == Income {
			amount = c.AmountCents
		}
		for _, d := range c.Due(from, to) {
			out = append(out, Booking{Date: d, Name: c.Name, Kind: c.Kind, Category: c.Category, RefID: c.ID, AmountCents: amount})
		}
	}
	for _, p := range plans {
		for _, it := range p.Items {
			if !it.Due.Before(from) && !it.Due.After(to) {
				out = append(out, Booking{Date: it.Due, Name: p.Name + " – " + it.Title, Kind: PlanKind, Category: p.Category, RefID: p.ID, AmountCents: -it.AmountCents})
			}
		}
	}
	slices.SortStableFunc(out, func(a, b Booking) int { return a.Date.t.Compare(b.Date.t) })
	return out
}

// Forecast computes n months starting with the month of from.
//
// The balance starts from the liquid accounts: their balances count as known
// on the most recent balance date, and every booking after that day is added.
func Forecast(l *Ledger, accounts []Account, from Date, n int) []Month {
	from = from.FirstOfMonth()
	var balance int64
	var anchor Date
	for _, a := range accounts {
		if a.Liquid {
			balance += a.BalanceCents
			if a.BalanceDate.After(anchor) {
				anchor = a.BalanceDate
			}
		}
	}
	if !anchor.IsZero() && anchor.Before(from) {
		for _, b := range l.Bookings(anchor.AddDays(1), from.AddDays(-1)) {
			balance += b.AmountCents
		}
	}
	out := make([]Month, 0, n)
	for i := range n {
		start := from.AddMonths(i)
		end := from.AddMonths(i + 1).AddDays(-1)
		m := Month{Month: start.Month(), Bookings: l.Bookings(start, end)}
		for _, b := range m.Bookings {
			m.Net += b.AmountCents
			switch b.Kind {
			case Income:
				m.Income += b.AmountCents
			case Insurance:
				m.Insurance -= b.AmountCents
			case Expense:
				m.Expense -= b.AmountCents
			case Saving:
				m.Saving -= b.AmountCents
			case PlanKind:
				m.Plan -= b.AmountCents
			}
			if b.Date.After(anchor) {
				balance += b.AmountCents
			}
		}
		if !anchor.IsZero() && !anchor.After(end) {
			v := balance
			m.Balance = &v
		}
		out = append(out, m)
	}
	return out
}

// Deadline is the last day to cancel a contract before it renews.
type Deadline struct {
	RefID    string `json:"ref_id"`
	Name     string `json:"name"`
	Provider string `json:"provider"`
	Kind     string `json:"kind"`
	CancelBy Date   `json:"cancel_by"`
	TermEnd  Date   `json:"term_end"`
	SpaceID  string `json:"space_id"` // set for contracts of a shared space
}

// NextDeadline returns the next cancellation deadline on or after today. A
// contract with an end date counts as cancelled already.
func (c *Contract) NextDeadline(today Date) (Deadline, bool) {
	if c.TermEnd.IsZero() || !c.EndDate.IsZero() {
		return Deadline{}, false
	}
	for k := 0; k < 1000; k++ {
		term := c.TermEnd.AddMonths(k * c.RenewalMonths)
		by := term.AddMonths(-c.NoticeMonths)
		if !by.Before(today) {
			return Deadline{RefID: c.ID, Name: c.Name, Provider: c.Provider, Kind: c.Kind, CancelBy: by, TermEnd: term}, true
		}
		if c.RenewalMonths == 0 {
			break
		}
	}
	return Deadline{}, false
}

// Deadlines lists deadlines within the next days, soonest first.
func (l *Ledger) Deadlines(today Date, days int) []Deadline {
	out := []Deadline{}
	until := today.AddDays(days)
	add := func(contracts []Contract, space string) {
		for i := range contracts {
			if d, ok := contracts[i].NextDeadline(today); ok && !d.CancelBy.After(until) {
				d.SpaceID = space
				out = append(out, d)
			}
		}
	}
	add(l.Contracts, "")
	for i := range l.Shared {
		add(l.Shared[i].Contracts, l.Shared[i].ID)
	}
	slices.SortStableFunc(out, func(a, b Deadline) int { return a.CancelBy.t.Compare(b.CancelBy.t) })
	return out
}
