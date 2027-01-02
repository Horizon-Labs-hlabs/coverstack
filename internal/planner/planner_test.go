package planner

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func d(s string) Date {
	var v Date
	if err := json.Unmarshal([]byte(`"`+s+`"`), &v); err != nil {
		panic(err)
	}
	return v
}

func dates(ds []Date) (out []string) {
	for _, x := range ds {
		out = append(out, x.String())
	}
	return out
}

func eq(t *testing.T, got, want []string) {
	t.Helper()
	g, _ := json.Marshal(got)
	w, _ := json.Marshal(want)
	if string(g) != string(w) {
		t.Fatalf("got %s, want %s", g, w)
	}
}

func TestDueDates(t *testing.T) {
	for name, tc := range map[string]struct {
		c        Contract
		from, to string
		want     []string
	}{
		"month end does not drift": {Contract{Interval: 1, FirstDue: d("2027-01-31")}, "2027-01-01", "2027-04-30",
			[]string{"2027-01-31", "2027-02-28", "2027-03-31", "2027-04-30"}},
		"leap year": {Contract{Interval: 12, FirstDue: d("2024-02-29")}, "2027-01-01", "2028-12-31", []string{"2027-02-28", "2028-02-29"}},
		"quarterly, started long ago": {Contract{Interval: 3, FirstDue: d("2001-02-15")}, "2027-01-01", "2027-12-31",
			[]string{"2027-02-15", "2027-05-15", "2027-08-15", "2027-11-15"}},
		"not before the first due date": {Contract{Interval: 1, FirstDue: d("2027-03-10")}, "2027-01-01", "2027-04-30", []string{"2027-03-10", "2027-04-10"}},
		"end date is inclusive":         {Contract{Interval: 1, FirstDue: d("2027-01-01"), EndDate: d("2027-03-01")}, "2027-01-01", "2027-12-31", []string{"2027-01-01", "2027-02-01", "2027-03-01"}},
		"once":                          {Contract{Interval: 0, FirstDue: d("2027-06-01")}, "2027-01-01", "2027-12-31", []string{"2027-06-01"}},
		"once, outside":                 {Contract{Interval: 0, FirstDue: d("2026-06-01")}, "2027-01-01", "2027-12-31", nil},
		"every two years":               {Contract{Interval: 24, FirstDue: d("2025-07-01")}, "2026-01-01", "2029-12-31", []string{"2027-07-01", "2029-07-01"}},
	} {
		t.Run(name, func(t *testing.T) { eq(t, dates(tc.c.Due(d(tc.from), d(tc.to))), tc.want) })
	}
}

func TestForecast(t *testing.T) {
	contracts := []Contract{
		{ID: "1", Kind: Income, Name: "Gehalt", AmountCents: 320000, Interval: 1, FirstDue: d("2026-01-28")},
		{ID: "2", Kind: Expense, Name: "Miete", AmountCents: 110000, Interval: 1, FirstDue: d("2026-01-01")},
		{ID: "3", Kind: Insurance, Name: "Kfz", AmountCents: 60000, Interval: 12, FirstDue: d("2026-01-01")},
		{ID: "4", Kind: Saving, Name: "ETF", AmountCents: 20000, Interval: 1, FirstDue: d("2026-01-15")},
	}
	plans := []Plan{{ID: "5", Name: "Italien", Items: []PlanItem{{"Flug", 45000, d("2027-01-20")}}}}
	accounts := []Account{
		{Liquid: true, BalanceCents: 100000, BalanceDate: d("2026-12-18")},
		{Liquid: false, BalanceCents: 9999999, BalanceDate: d("2026-12-31")},
	}
	m := Forecast(&Ledger{Contracts: contracts, Plans: plans}, accounts, d("2026-12-18"), 2)
	if len(m) != 2 || m[0].Month != "2026-12" || m[1].Month != "2027-01" {
		t.Fatalf("months: %+v", m)
	}
	// December: rent (1st) and ETF (15th) are already part of the balance of the 18th.
	if m[0].Net != 190000 || m[0].Balance == nil || *m[0].Balance != 420000 {
		t.Fatalf("december: net %d balance %v", m[0].Net, m[0].Balance)
	}
	j := m[1]
	if j.Income != 320000 || j.Expense != 110000 || j.Insurance != 60000 || j.Saving != 20000 || j.Plan != 45000 || j.Net != 85000 {
		t.Fatalf("january: %+v", j)
	}
	if *j.Balance != 505000 {
		t.Fatalf("january balance %d", *j.Balance)
	}
	if j.Bookings[0].Date.String() != "2027-01-01" || j.Bookings[len(j.Bookings)-1].Name != "Gehalt" {
		t.Fatal("bookings must be sorted by date")
	}
	// An old balance is carried forward over the months in between.
	old := []Account{{Liquid: true, BalanceCents: 0, BalanceDate: d("2026-10-31")}}
	if m := Forecast(&Ledger{Contracts: contracts, Plans: plans}, old, d("2026-12-01"), 1); *m[0].Balance != 2*190000 {
		t.Fatalf("carried balance %d", *m[0].Balance)
	}
	if m := Forecast(&Ledger{Contracts: contracts}, nil, d("2026-12-01"), 1); m[0].Balance != nil {
		t.Fatal("no liquid account: no balance")
	}
}

func TestExceptions(t *testing.T) {
	salary := Contract{Kind: Income, Category: "salary", Name: "Gehalt", AmountCents: 300000, Interval: 1, FirstDue: d("2026-01-28"),
		Exceptions: []Exception{{"2027-03", 120000, "unbezahlter Urlaub"}, {"2027-02", 0, ""}}}
	bonus := Contract{Kind: Income, Category: "bonus", Name: "Bonus", AmountCents: 500000, Interval: 12, FirstDue: d("2026-03-31"),
		Exceptions: []Exception{{"2027-03", 0, ""}}}
	for _, c := range []*Contract{&salary, &bonus} {
		if err := c.Validate(); err != nil {
			t.Fatal(err)
		}
	}
	if salary.Exceptions[0].Month != "2027-02" {
		t.Error("exceptions must be sorted")
	}
	l := &Ledger{Contracts: []Contract{salary, bonus}}
	m := Forecast(l, nil, d("2027-01-01"), 4)
	for i, want := range []int64{300000, 0, 120000, 300000} {
		if m[i].Income != want {
			t.Errorf("%s: %d, want %d", m[i].Month, m[i].Income, want)
		}
	}
	if b := m[2].Bookings[0]; b.Note != "unbezahlter Urlaub" || b.UsualCents == nil || *b.UsualCents != 300000 {
		t.Errorf("booking %+v", b)
	}
	if b := m[2].Bookings[1]; b.AmountCents != 0 || *b.UsualCents != 500000 {
		t.Errorf("the skipped bonus must stay visible: %+v", b)
	}
	if m[0].Bookings[0].UsualCents != nil {
		t.Error("an ordinary month is no exception")
	}
	if next := Forecast(l, nil, d("2028-03-01"), 1); next[0].Income != 800000 {
		t.Errorf("a year later everything is paid again: %d", next[0].Income)
	}
	for name, e := range map[string][]Exception{
		"month": {{"2027-13", 0, ""}}, "negative": {{"2027-01", -1, ""}}, "twice": {{"2027-01", 1, ""}, {"2027-01", 2, ""}},
	} {
		c := salary
		c.Exceptions = e
		if c.Validate() == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestStatements(t *testing.T) {
	a := Account{Type: "depot", Name: "Depot", BalanceCents: 500, BalanceDate: d("2026-12-01")}
	check := func(want string, cents int64) {
		t.Helper()
		if err := a.Validate(); err != nil {
			t.Fatal(err)
		}
		got := ""
		for _, s := range a.History {
			got += fmt.Sprintf("%s=%d ", s.Date, s.BalanceCents)
		}
		if got != want || a.BalanceCents != cents {
			t.Fatalf("got %q and %d", got, a.BalanceCents)
		}
	}
	check("2026-12-01=500 ", 500) // an account without a history starts one
	a.BalanceDate, a.BalanceCents = d("2026-12-19"), 700
	check("2026-12-01=500 2026-12-19=700 ", 700)
	a.BalanceCents = 710 // the same day again: corrected
	check("2026-12-01=500 2026-12-19=710 ", 710)
	a.History = append(a.History, Statement{d("2026-11-01"), 300}) // entered later
	check("2026-11-01=300 2026-12-01=500 2026-12-19=710 ", 710)
	for field, s := range map[string]Statement{"balance_date": {}, "balance_cents": {d("2026-01-01"), maxCents + 1}} {
		b := a
		b.History = []Statement{s}
		var inv *Invalid
		if err := b.Validate(); !errors.As(err, &inv) || inv.Field != field {
			t.Errorf("%s: %v", field, err)
		}
	}
}

func TestEstimateToday(t *testing.T) {
	l := &Ledger{Contracts: []Contract{
		{Kind: Income, AmountCents: 300000, Interval: 1, FirstDue: d("2026-01-28")},
		{Kind: Expense, AmountCents: 100000, Interval: 1, FirstDue: d("2026-01-01")},
	}}
	giro := Account{ID: "g", Type: "checking", Liquid: true, BalanceCents: 50000, BalanceDate: d("2026-11-15")}
	cash := Account{ID: "s", Type: "savings", Liquid: true, BalanceCents: 1000, BalanceDate: d("2026-12-18")}
	if e := EstimateToday(l, []Account{cash, giro}, d("2026-12-19")); e == nil || e.AccountID != "g" || e.BalanceCents != 250000 {
		t.Fatalf("estimate %+v", e)
	}
	// The newer statement of the savings must not swallow the payments of the checking account.
	if m := Forecast(l, []Account{cash, giro}, d("2026-12-19"), 1); *m[0].Balance != 551000 {
		t.Fatalf("forecast %d", *m[0].Balance)
	}
	second := giro
	fresh, old := giro, giro
	fresh.BalanceDate, old.BalanceDate = d("2026-12-19"), d("2026-10-18")
	for name, list := range map[string][]Account{"two checking accounts": {giro, second}, "known today": {fresh}, "too old": {old}, "none": nil} {
		if e := EstimateToday(l, list, d("2026-12-19")); e != nil {
			t.Errorf("%s: %+v", name, e)
		}
	}
}

func TestNextDeadline(t *testing.T) {
	c := Contract{TermEnd: d("2025-12-31"), NoticeMonths: 3, RenewalMonths: 12}
	for today, want := range map[string]string{
		"2025-09-30": "2025-09-30", // the last day still counts
		"2025-10-01": "2026-09-30",
		"2026-12-18": "2027-09-30",
	} {
		if got, ok := c.NextDeadline(d(today)); !ok || got.CancelBy.String() != want {
			t.Errorf("today %s: got %v %v, want %s", today, got.CancelBy, ok, want)
		}
	}
	c.RenewalMonths = 0
	if _, ok := c.NextDeadline(d("2026-01-01")); ok {
		t.Error("ended without renewal")
	}
	c.RenewalMonths, c.EndDate = 12, d("2026-12-31")
	if _, ok := c.NextDeadline(d("2026-01-01")); ok {
		t.Error("already cancelled")
	}
}

func TestValidate(t *testing.T) {
	ok := func() Contract {
		return Contract{Kind: Insurance, Category: "liability", Name: " Haftpflicht ", Interval: 12, AmountCents: 5900, FirstDue: d("2027-01-01")}
	}
	c := ok()
	if err := c.Validate(); err != nil || c.Name != "Haftpflicht" || c.Coverages == nil {
		t.Fatalf("valid contract: %v %+v", err, c)
	}
	for field, mod := range map[string]func(*Contract){
		"kind":         func(c *Contract) { c.Kind = "x" },
		"category":     func(c *Contract) { c.Category = "salary" },
		"name":         func(c *Contract) { c.Name = "  " },
		"interval":     func(c *Contract) { c.Interval = 5 },
		"amount_cents": func(c *Contract) { c.AmountCents = -1 },
		"first_due":    func(c *Contract) { c.FirstDue = Date{} },
		"end_date":     func(c *Contract) { c.EndDate = d("2026-01-01") },
		"portal":       func(c *Contract) { c.Portal = "javascript:alert(1)" },
		"links": func(c *Contract) {
			c.Links = []Link{{URL: "https://dms.example.com/documents/7/"}, {URL: "javascript:alert(1)"}}
		},
		"contact.email": func(c *Contract) { c.Contact.Email = "a@b\r\nBcc: x@y" },
	} {
		c := ok()
		mod(&c)
		if e, isInv := c.Validate().(*Invalid); !isInv || e.Field != field { //nolint:errorlint // returned directly
			t.Errorf("%s: got %v", field, e)
		}
	}
	for _, tc := range []struct {
		category string
		details  map[string]any
		ok       bool
	}{
		{"disability", map[string]any{"pension": 180000.0, "until_year": 2055.0, "premium_growth": 300.0}, true},
		{"car", map[string]any{"car_cover": "full", "sf_full": " SF 12 "}, true},
		{"care", map[string]any{"care_type": "daily", "care_5": 200000.0, "subsidized": 1.0}, true},
		{"building", map[string]any{"value_basis": "value1914", "value_1914": 28000.0, "elemental": 1.0}, true},
		{"life", map[string]any{"beneficiary": strings.Repeat("x", 120)}, true},
		{"life", map[string]any{"beneficiary": strings.Repeat("x", 121)}, false},
		{"liability", map[string]any{"pension": 180000.0}, false}, // belongs to another category
		{"car", map[string]any{"car_cover": "gold"}, false},
		{"car", map[string]any{"car_cover": 1.0}, false},
		{"car", map[string]any{"sf_full": strings.Repeat("x", 21)}, false},
		{"liability", map[string]any{"sum": "viel"}, false},
		{"liability", map[string]any{"sum": -1.0}, false},
		{"liability", map[string]any{"sum": 1.5}, false},
		{"liability", map[string]any{"sum": 1e15}, false},
		{"liability", map[string]any{"sum": nil}, false},
	} {
		c := ok()
		c.Category, c.Details = tc.category, tc.details
		if err := c.Validate(); (err == nil) != tc.ok {
			t.Errorf("details %s %v: %v", tc.category, tc.details, err)
		}
	}
	pension := func(category string, details map[string]any) error {
		c := Contract{Kind: Saving, Category: category, Name: "Rente", Interval: 1, FirstDue: d("2027-01-01"), Details: details}
		return c.Validate()
	}
	if err := pension(Retirement, map[string]any{"pension_type": "depot", "start_year": 2055.0, "children": 2.0, "via_partner": 1.0, "partner_payment": 180000.0}); err != nil {
		t.Error(err)
	}
	for category, details := range map[string]map[string]any{"etf": {"isin": "IE0000000000", "cost": 20.0, "goal_year": 2040.0}, "savings": {"interest": 200.0}, "building_society": {"target_sum": 5000000.0, "min_share": 4000.0}, "other": {"goal": 1.0}} {
		if err := pension(category, details); err != nil {
			t.Error(err)
		}
	}
	for category, details := range map[string]map[string]any{Retirement: {"pension_type": "lottery"}, "etf": {"pension_type": "depot"}, "savings": {"isin": "x"}, "other": {"sum": 1.0}} {
		if pension(category, details) == nil {
			t.Errorf("accepted %v for %s", details, category)
		}
	}
	bundle := func(parts ...Part) Contract {
		c := ok()
		c.Category, c.Parts = Combi, parts
		return c
	}
	c = bundle(Part{Category: "household", AmountCents: 7000}, Part{Category: "liability", AmountCents: 5000, Details: map[string]any{"sum": 1.0}})
	if err := c.Validate(); err != nil || c.AmountCents != 12000 || c.Parts[0].Coverages == nil {
		t.Errorf("combined contract: %v %+v", err, c)
	}
	c = bundle(Part{Category: "household"}, Part{Category: "liability"}) // premium known as a whole only
	if err := c.Validate(); err != nil || c.AmountCents != 5900 {
		t.Errorf("combined contract: %v %+v", err, c)
	}
	c = bundle(Part{Category: Retirement, AmountCents: 20000, Details: map[string]any{"pension_type": "ruerup", "tax_rate": 4200.0}}, Part{Category: "disability", AmountCents: 8000, Details: map[string]any{"pension": 200000.0}})
	if err := c.Validate(); err != nil || c.AmountCents != 28000 {
		t.Errorf("pension with disability cover: %v %+v", err, c)
	}
	plain := ok()
	plain.Parts = []Part{{Category: "household"}}
	for name, c := range map[string]Contract{
		"no parts": bundle(), "nested": bundle(Part{Category: Combi}), "unknown": bundle(Part{Category: "salary"}), "parts without combi": plain,
		"negative": bundle(Part{Category: "car", AmountCents: -1}), "foreign detail": bundle(Part{Category: "car", Details: map[string]any{"pension": 1.0}}),
	} {
		if c.Validate() == nil {
			t.Errorf("%s accepted", name)
		}
	}
	rent := Contract{Kind: Expense, Category: "other", Name: "Miete", Interval: 1, FirstDue: d("2027-01-01"), Details: map[string]any{"sum": 1.0}}
	if rent.Validate() == nil {
		t.Error("details on something that is no insurance")
	}
	a := Account{Type: "checking", Name: "Giro", IBAN: "de89 3704 0044 0532 0130 00", BalanceDate: d("2026-12-01")}
	if err := a.Validate(); err != nil || a.IBAN != "DE89370400440532013000" {
		t.Fatalf("iban: %v %s", err, a.IBAN)
	}
	a.IBAN = "DE89370400440532013001"
	if a.Validate() == nil {
		t.Fatal("wrong check digit accepted")
	}
}

func TestPensionInCombinedContract(t *testing.T) {
	c := Contract{ID: "c", Kind: Insurance, Category: Combi, Name: "Rürup mit BU", Interval: 1, FirstDue: d("2027-01-01"),
		Parts:      []Part{{Category: Retirement, AmountCents: 20000}, {Category: "disability", AmountCents: 8000}},
		Exceptions: []Exception{{Month: "2027-02", AmountCents: 14000}, {Month: "2027-03", AmountCents: 0}}}
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	for i, m := range Forecast(&Ledger{Contracts: []Contract{c}}, nil, d("2027-01-01"), 4) {
		want := [][3]int64{{8000, 20000, -28000}, {4000, 10000, -14000}, {0, 0, 0}, {8000, 20000, -28000}}[i]
		if got := [3]int64{m.Insurance, m.Saving, m.Net}; got != want || len(m.Bookings) != 1 {
			t.Errorf("%s: got %v, want %v", m.Month, got, want)
		}
	}
	shared := Shared{ID: "s", Name: "Zuhause", Weights: map[string]int{"a": 1, "b": 3}, Contracts: []Contract{c}}
	m := Forecast(&Ledger{User: "a", Shared: []Shared{shared}}, nil, d("2027-01-01"), 1)[0]
	if m.Insurance != 2000 || m.Saving != 5000 {
		t.Errorf("shared: %+v", m)
	}
}

func TestForecastOfPastMonths(t *testing.T) {
	giro := Account{Type: "checking", Name: "Giro", Liquid: true, BalanceCents: 50000, BalanceDate: d("2026-12-10"),
		History: []Statement{{d("2026-09-20"), 30000}, {d("2026-11-05"), 42000}}}
	depot := Account{Type: "depot", Name: "Depot", BalanceCents: 1, BalanceDate: d("2026-10-01")}
	for _, a := range []*Account{&giro, &depot} {
		if err := a.Validate(); err != nil {
			t.Fatal(err)
		}
	}
	rent := Contract{Kind: Expense, AmountCents: 10000, Interval: 1, FirstDue: d("2026-10-15")}
	got := Forecast(&Ledger{Contracts: []Contract{rent}}, []Account{giro, depot}, d("2026-09-01"), 5)
	want := []struct {
		out, balance int64
		known        bool
		actual       bool
	}{{0, 30000, true, true}, {10000, 0, false, false}, {10000, 42000, true, true}, {10000, 40000, true, false}, {10000, 30000, true, false}}
	for i, w := range want {
		m := got[i]
		if m.Expense != w.out || m.Actual != w.actual || (m.Balance != nil) != w.known || w.known && *m.Balance != w.balance {
			t.Errorf("%s: %+v, want %+v", m.Month, m, w)
		}
	}
}
