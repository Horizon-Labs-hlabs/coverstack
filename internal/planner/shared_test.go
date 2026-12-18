package planner

import (
	"reflect"
	"testing"
)

func TestSplitAddsUp(t *testing.T) {
	for _, c := range []struct {
		cents   int64
		weights map[string]int
		want    map[string]int64
	}{
		{100, map[string]int{"a": 1, "b": 1}, map[string]int64{"a": 50, "b": 50}},
		{100, map[string]int{"a": 1, "b": 1, "c": 1}, map[string]int64{"a": 34, "b": 33, "c": 33}},
		{-101, map[string]int{"a": 1, "b": 1}, map[string]int64{"a": -51, "b": -50}},
		{1000, map[string]int{"a": 60, "b": 40, "c": 0}, map[string]int64{"a": 600, "b": 400, "c": 0}},
		{999, map[string]int{"a": 2, "b": 1}, map[string]int64{"a": 666, "b": 333}},
		{5, map[string]int{}, map[string]int64{}},
	} {
		if got := Split(c.cents, c.weights); !reflect.DeepEqual(got, c.want) {
			t.Errorf("Split(%d, %v) = %v, want %v", c.cents, c.weights, got, c.want)
		}
	}
	for cents := int64(-50); cents < 2000; cents += 7 {
		var sum int64
		for _, v := range Split(cents, map[string]int{"a": 37, "b": 13, "c": 91}) {
			sum += v
		}
		if sum != cents {
			t.Fatalf("%d cents became %d", cents, sum)
		}
	}
}

func household() Shared {
	return Shared{
		ID: "s", Name: "Zuhause", Weights: map[string]int{"anna": 1, "ben": 1},
		Contracts: []Contract{{ID: "rent", Kind: Expense, Name: "Miete", AmountCents: 120000, Interval: 1, FirstDue: d("2026-12-03"), PaidBy: "anna"},
			{ID: "net", Kind: Expense, Name: "Internet", AmountCents: 4000, Interval: 1, FirstDue: d("2026-12-10")}}, // nobody advances it
		Budgets: []Budget{{ID: "food", Name: "Einkauf", AmountCents: 60000, Start: d("2026-12-01"), End: d("2027-01-31")}},
		Spendings: []Spending{{ID: "1", BudgetID: "food", AmountCents: 70000, Date: d("2026-12-05"), PaidBy: "ben"},
			{ID: "2", Title: "Lampe", AmountCents: 5000, Date: d("2026-12-06"), PaidBy: "ben"},
			{ID: "3", BudgetID: "deleted", Title: "Alt", AmountCents: 1000, Date: d("2026-12-07")}},
	}
}

func TestSharedMonth(t *testing.T) {
	s := household()
	m := s.Month(d("2026-12-18"))
	// rent 1200 + internet 40 + food 700 (over budget) + lamp 50 + 10
	if m.Cost != 200000 || len(m.Budgets) != 1 || m.Budgets[0].SpentCents != 70000 {
		t.Fatalf("%+v", m)
	}
	// advanced: anna 1200, ben 750 → each owes 975 → ben pays 225
	if want := []Transfer{{"ben", "anna", 22500}}; !reflect.DeepEqual(m.Transfers, want) {
		t.Fatalf("transfers %v", m.Transfers)
	}
	if jan := s.Month(d("2027-01-01")); jan.Cost != 184000 || jan.Budgets[0].SpentCents != 0 {
		t.Fatalf("january %+v", jan)
	}
	if feb := s.Month(d("2027-02-01")); feb.Cost != 124000 || len(feb.Budgets) != 0 {
		t.Fatalf("the budget has ended: %+v", feb)
	}
}

func TestSharedPayerWhoLeft(t *testing.T) {
	s := household()
	s.Weights = map[string]int{"ben": 1}
	m := s.Month(d("2026-12-01"))
	if want := []Transfer{{"ben", "anna", 120000}}; !reflect.DeepEqual(m.Transfers, want) || len(m.Members) != 2 {
		t.Fatalf("%+v", m)
	}
}

func TestLedgerCountsOwnPart(t *testing.T) {
	l := Ledger{User: "anna", Contracts: []Contract{{ID: "pay", Kind: Income, AmountCents: 300000, Interval: 1, FirstDue: d("2026-12-01")}}, Shared: []Shared{household()}}
	f := Forecast(&l, nil, d("2026-12-18"), 2)
	if f[0].Expense != 100000 || f[0].Net != 200000 || f[1].Expense != 92000 {
		t.Fatalf("%+v", f)
	}
	// a range within a month leaves out the budget until its last day
	if b := l.Bookings(d("2026-12-08"), d("2026-12-30")); len(b) != 1 || b[0].Space != "Zuhause" || b[0].AmountCents != -2000 {
		t.Fatalf("%+v", b)
	}
	l.User = "eve"
	if f := Forecast(&l, nil, d("2026-12-18"), 1); f[0].Expense != 0 {
		t.Fatal("somebody else's costs")
	}
}
