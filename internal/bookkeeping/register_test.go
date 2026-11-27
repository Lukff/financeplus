package bookkeeping

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"financeplus/internal/db"
	"financeplus/internal/errs"
)

func sp(s string) *string { return &s }
func ip(n int64) *int64   { return &n }

func (e *entryFixture) spend(t *testing.T, amount int64, date string, tm *string, desc string) int64 {
	t.Helper()
	id, err := PostEntry(context.Background(), e.conn, EntryInput{
		Kind: EntryExpense, Amount: amount, FromID: e.nubank, Date: date, Time: tm, Description: desc,
	})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func (e *entryFixture) reg(t *testing.T, acc int64, rq RegisterQuery) RegisterPage {
	t.Helper()
	if rq.Limit == 0 {
		rq.Limit = 100
	}
	p, err := Register(context.Background(), e.conn, acc, rq)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestRegisterOrderAndRunningBalance(t *testing.T) {
	e := newEntryFixture(t)
	// Opening 150000 on 2026-10-01 (no time).
	a := e.spend(t, 1000, "2026-10-05", nil, "no time")
	b := e.spend(t, 2000, "2026-10-05", sp("09:00"), "morning")
	c := e.spend(t, 3000, "2026-10-05", sp("18:00"), "evening")
	d := e.spend(t, 400, "2026-10-05", nil, "no time later id")
	f := e.spend(t, 500, "2026-10-06", nil, "next day")

	p := e.reg(t, e.nubank, RegisterQuery{})
	var gotIDs []int64
	for _, x := range p.Entries {
		gotIDs = append(gotIDs, x.TransactionID)
	}
	// Newest first: day 6; day 5 with times DESC (18:00, 09:00), NULL times last by id DESC; opening.
	want := []int64{f, c, b, d, a}
	if len(gotIDs) != 6 || fmt.Sprint(gotIDs[:5]) != fmt.Sprint(want) {
		t.Fatalf("order = %v, want prefix %v", gotIDs, want)
	}
	if p.Total != 6 {
		t.Errorf("total = %d", p.Total)
	}
	// Ascending replay: opening, then (NULL first) a, d, then b, c, f.
	wantBal := map[int64]int64{
		a: 150000 - 1000, d: 150000 - 1400, b: 150000 - 3400, c: 150000 - 6400, f: 150000 - 6900,
	}
	for _, x := range p.Entries[:5] {
		if x.Balance != wantBal[x.TransactionID] {
			t.Errorf("tx %d balance = %d, want %d", x.TransactionID, x.Balance, wantBal[x.TransactionID])
		}
	}
	if x := p.Entries[0]; x.Amount != -500 || x.CounterpartName != "Expenses" || x.Multiple || x.SplitCount != 2 {
		t.Errorf("first = %+v", x)
	}
	if last := p.Entries[5]; last.Balance != 150000 || last.Amount != 150000 {
		t.Errorf("opening = %+v", last)
	}
	if got := p.Entries[0].Balance; got != e.bal(t, e.nubank) {
		t.Errorf("latest balance %d != account balance %d", got, e.bal(t, e.nubank))
	}
}

func TestRegisterLiabilityIsNaturalSign(t *testing.T) {
	e := newEntryFixture(t)
	if _, err := PostEntry(context.Background(), e.conn, EntryInput{
		Kind: EntryExpense, Amount: 5000, FromID: e.visa, Date: "2026-10-10", Description: "Shop",
	}); err != nil {
		t.Fatal(err)
	}
	p := e.reg(t, e.visa, RegisterQuery{})
	x := p.Entries[0]
	if x.Amount != 5000 || x.Balance != 35000 || x.RawAmount != -5000 || x.RawBalance != -35000 {
		t.Errorf("%+v", x)
	}
}

func TestRegisterFiltersKeepFullHistoryBalance(t *testing.T) {
	e := newEntryFixture(t)
	e.spend(t, 1000, "2026-10-02", nil, "Coffee Shop")
	e.spend(t, 2500, "2026-10-03", nil, "Groceries")
	e.spend(t, 700, "2026-10-04", nil, "coffee again")
	e.spend(t, 9900, "2026-10-05", nil, "Rent")

	tests := []struct {
		name string
		f    db.RegisterFilter
		want []string
		bals []int64
	}{
		{"date range", db.RegisterFilter{DateFrom: sp("2026-10-03"), DateTo: sp("2026-10-04")},
			[]string{"coffee again", "Groceries"}, []int64{150000 - 4200, 150000 - 3500}},
		{"text case-insensitive", db.RegisterFilter{Text: "COFFEE"},
			[]string{"coffee again", "Coffee Shop"}, []int64{150000 - 4200, 150000 - 1000}},
		{"amount range on abs", db.RegisterFilter{AmountMin: ip(1000), AmountMax: ip(2500)},
			[]string{"Groceries", "Coffee Shop"}, []int64{150000 - 3500, 150000 - 1000}},
		{"percent is literal", db.RegisterFilter{Text: "%"}, nil, nil},
		{"no match", db.RegisterFilter{Text: "zzz"}, nil, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p := e.reg(t, e.nubank, RegisterQuery{Filter: tc.f})
			if p.Total != len(tc.want) || len(p.Entries) != len(tc.want) {
				t.Fatalf("total=%d entries=%d, want %d", p.Total, len(p.Entries), len(tc.want))
			}
			for i, x := range p.Entries {
				if x.Description != tc.want[i] || x.Balance != tc.bals[i] {
					t.Errorf("[%d] = %q %d, want %q %d", i, x.Description, x.Balance, tc.want[i], tc.bals[i])
				}
			}
		})
	}
}

func TestRegisterPaginationAndForecast(t *testing.T) {
	e := newEntryFixture(t)
	for i := 1; i <= 7; i++ {
		e.spend(t, 100, fmt.Sprintf("2026-10-%02d", i+1), nil, fmt.Sprintf("n%d", i))
	}
	// A forecast must not appear or affect balances.
	if _, err := PostTransaction(context.Background(), e.conn, TransactionInput{
		Date: "2026-11-01", Description: "bill", Status: StatusForecast,
		Splits: []SplitInput{{AccountID: e.expenses, Amount: Amt(777)}, {AccountID: e.nubank, Amount: Amt(-777)}},
	}); err != nil {
		t.Fatal(err)
	}
	var seen []string
	for off := 0; off < 8; off += 3 {
		p := e.reg(t, e.nubank, RegisterQuery{Limit: 3, Offset: off})
		if p.Total != 8 { // 7 + opening
			t.Fatalf("total = %d", p.Total)
		}
		for _, x := range p.Entries {
			seen = append(seen, x.Description)
			if x.Date == "2026-11-01" {
				t.Error("forecast listed")
			}
		}
	}
	if len(seen) != 8 || seen[0] != "n7" || seen[6] != "n1" {
		t.Errorf("seen = %v", seen)
	}
	// A deep page's balance equals the full-history one.
	p := e.reg(t, e.nubank, RegisterQuery{Limit: 1, Offset: 6})
	if p.Entries[0].Description != "n1" || p.Entries[0].Balance != 150000-100 {
		t.Errorf("%+v", p.Entries[0])
	}
	if _, err := Register(context.Background(), e.conn, e.nubank, RegisterQuery{Limit: 0}); !errors.Is(err, ErrInvalidRegisterPage) {
		t.Errorf("limit 0: %v", err)
	}
	if _, err := Register(context.Background(), e.conn, 99999, RegisterQuery{Limit: 1}); !errors.Is(err, ErrAccountNotFound) {
		t.Errorf("unknown account: %v", err)
	}
}

func TestRegisterCounterpartAndSplitTransactions(t *testing.T) {
	e := newEntryFixture(t)
	food := mustAccount(t, e.conn, e.expenses, "Food", "expense")
	home := mustAccount(t, e.conn, e.expenses, "Home", "expense")
	if _, err := PostTransaction(context.Background(), e.conn, TransactionInput{
		Date: "2026-10-10", Description: "Market",
		Splits: []SplitInput{
			{AccountID: food, Amount: Amt(25000)}, {AccountID: home, Amount: Amt(5000)},
			{AccountID: e.nubank, Amount: Amt(-30000)},
		},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := PostEntry(context.Background(), e.conn, EntryInput{
		Kind: EntryExpense, Amount: 100, FromID: e.nubank, ToID: food, Date: "2026-10-11", Description: "snack",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := PostEntry(context.Background(), e.conn, EntryInput{
		Kind: EntryTransfer, Amount: 100, FromID: e.nubank, ToID: e.wallet, Date: "2026-10-12", Description: "cash",
	}); err != nil {
		t.Fatal(err)
	}
	p := e.reg(t, e.nubank, RegisterQuery{})
	if x := p.Entries[0]; x.CounterpartName != "Cash > Wallet" || x.CounterpartID != e.wallet {
		t.Errorf("transfer: %+v", x)
	}
	if x := p.Entries[1]; x.CounterpartName != "Expenses > Food" {
		t.Errorf("snack: %+v", x)
	}
	if x := p.Entries[2]; !x.Multiple || x.CounterpartID != 0 || x.SplitCount != 3 || x.Amount != -30000 {
		t.Errorf("split: %+v", x)
	}
	// The expense side sees the split transaction once, with its own part.
	pf := e.reg(t, food, RegisterQuery{})
	if pf.Total != 2 || pf.Entries[1].Amount != 25000 || !pf.Entries[1].Multiple {
		t.Errorf("food: %+v", pf)
	}
}

func TestRegisterPerformance10k(t *testing.T) {
	e := newEntryFixture(t)
	tx, err := e.conn.Begin()
	if err != nil {
		t.Fatal(err)
	}
	base := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < 12000; i++ {
		d := base.AddDate(0, 0, i%2000).Format("2006-01-02")
		res, err := tx.Exec(`INSERT INTO transactions (date, time, description) VALUES (?, ?, ?)`,
			d, fmt.Sprintf("%02d:%02d", i%24, i%60), fmt.Sprintf("tx %d", i))
		if err != nil {
			t.Fatal(err)
		}
		id, _ := res.LastInsertId()
		if _, err := tx.Exec(`INSERT INTO splits (transaction_id, account_id, amount, quantity) VALUES (?, ?, ?, ?), (?, ?, ?, ?)`,
			id, e.expenses, 100, 100, id, e.nubank, -100, -100); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	p := e.reg(t, e.nubank, RegisterQuery{Limit: 50, Offset: 5000, Filter: db.RegisterFilter{Text: "tx 1"}})
	p2 := e.reg(t, e.nubank, RegisterQuery{Limit: 50})
	elapsed := time.Since(start)
	if p.Total == 0 || p2.Total != 12001 {
		t.Fatalf("totals %d %d", p.Total, p2.Total)
	}
	if p2.Entries[0].Balance != e.bal(t, e.nubank) {
		t.Error("latest balance mismatch")
	}
	t.Logf("two register pages over 12k transactions: %v", elapsed)
	if elapsed > 2*time.Second {
		t.Errorf("too slow: %v", elapsed)
	}
}

func TestUpdateTransaction(t *testing.T) {
	ctx := context.Background()
	e := newEntryFixture(t)
	food := mustAccount(t, e.conn, e.expenses, "Food", "expense")
	id := e.spend(t, 2850, "2026-10-20", nil, "Lunch")

	// Split data survives: set a memo on the credit split.
	if _, err := e.conn.Exec(`UPDATE splits SET memo = 'keep' WHERE transaction_id = ? AND amount < 0`, id); err != nil {
		t.Fatal(err)
	}
	before := e.counter(t)
	err := UpdateTransaction(ctx, e.conn, id, EntryInput{
		Kind: EntryExpense, Amount: 4000, FromID: e.wallet, ToID: food, Date: "2026-10-21",
		Time: sp("13:15"), Description: " Dinner ", Notes: "n",
	})
	if err != nil {
		t.Fatal(err)
	}
	if e.counter(t) != before+1 {
		t.Error("counter not bumped once")
	}
	if e.bal(t, e.nubank) != 150000 || e.bal(t, e.wallet) != 10000-4000 || e.bal(t, food) != 4000 {
		t.Errorf("balances nubank=%d wallet=%d food=%d", e.bal(t, e.nubank), e.bal(t, e.wallet), e.bal(t, food))
	}
	var desc, date, tm, memo string
	e.conn.QueryRow(`SELECT description, date, time FROM transactions WHERE id = ?`, id).Scan(&desc, &date, &tm)
	e.conn.QueryRow(`SELECT memo FROM splits WHERE transaction_id = ? AND amount < 0`, id).Scan(&memo)
	if desc != "Dinner" || date != "2026-10-21" || tm != "13:15" || memo != "keep" {
		t.Errorf("row = %q %q %q %q", desc, date, tm, memo)
	}
	if issues, _ := CheckIntegrity(ctx, e.conn); len(issues) != 0 {
		t.Errorf("integrity: %v", issues)
	}

	// Failures roll back and do not bump the counter.
	before = e.counter(t)
	bad := []struct {
		name string
		id   int64
		in   EntryInput
		code string
	}{
		{"zero amount", id, EntryInput{Kind: EntryExpense, Amount: 0, FromID: e.wallet, ToID: food, Date: "2026-10-21"}, "amount_not_positive"},
		{"bad date", id, EntryInput{Kind: EntryExpense, Amount: 1, FromID: e.wallet, ToID: food, Date: "2026-13-01"}, "invalid_date"},
		{"same account", id, EntryInput{Kind: EntryTransfer, Amount: 1, FromID: e.wallet, ToID: e.wallet, Date: "2026-10-21"}, "entry_same_account"},
		{"wrong type", id, EntryInput{Kind: EntryExpense, Amount: 1, FromID: food, ToID: e.wallet, Date: "2026-10-21"}, "entry_account_type"},
		{"unknown tx", 99999, EntryInput{Kind: EntryExpense, Amount: 1, FromID: e.wallet, Date: "2026-10-21"}, "transaction_not_found"},
	}
	for _, tc := range bad {
		t.Run(tc.name, func(t *testing.T) {
			err := UpdateTransaction(ctx, e.conn, tc.id, tc.in)
			if ce, ok := errs.As(err); !ok || ce.Code != tc.code {
				t.Errorf("err = %v, want %s", err, tc.code)
			}
		})
	}
	if e.counter(t) != before || e.bal(t, e.wallet) != 6000 {
		t.Error("failed updates changed the ledger")
	}

	// Three-split transactions are not simple.
	three, err := PostTransaction(ctx, e.conn, TransactionInput{Date: "2026-10-22", Splits: []SplitInput{
		{AccountID: food, Amount: Amt(10)}, {AccountID: e.expenses, Amount: Amt(10)}, {AccountID: e.nubank, Amount: Amt(-20)},
	}})
	if err != nil {
		t.Fatal(err)
	}
	err = UpdateTransaction(ctx, e.conn, three, EntryInput{Kind: EntryExpense, Amount: 1, FromID: e.nubank, Date: "2026-10-22"})
	if !errors.Is(err, ErrNotSimpleEntry) {
		t.Errorf("three splits: %v", err)
	}
}

func TestDeleteTransaction(t *testing.T) {
	ctx := context.Background()
	e := newEntryFixture(t)
	id := e.spend(t, 2850, "2026-10-20", nil, "Lunch")
	splitsBefore := e.count(t, "splits")
	before := e.counter(t)
	if err := DeleteTransaction(ctx, e.conn, id, false); err != nil {
		t.Fatal(err)
	}
	if e.bal(t, e.nubank) != 150000 || e.count(t, "splits") != splitsBefore-2 || e.counter(t) != before+1 {
		t.Error("delete did not restore state")
	}
	if issues, _ := CheckIntegrity(ctx, e.conn); len(issues) != 0 {
		t.Errorf("integrity: %v", issues)
	}
	if err := DeleteTransaction(ctx, e.conn, id, false); !errors.Is(err, ErrTransactionNotFound) {
		t.Errorf("again: %v", err)
	}
	if e.counter(t) != before+1 {
		t.Error("failed delete bumped counter")
	}
}

// The min/max filters compare the absolute amount, so on a liability (card, loan) they match what
// the reader sees regardless of purchase or payment sign.
func TestRegisterAmountFilterOnLiabilityUsesAbsoluteAmount(t *testing.T) {
	e := newEntryFixture(t)
	ctx := context.Background()
	for _, in := range []EntryInput{
		{Kind: EntryExpense, Amount: 1000, FromID: e.visa, Date: "2026-10-02", Description: "Small purchase"},
		{Kind: EntryExpense, Amount: 5000, FromID: e.visa, Date: "2026-10-03", Description: "Big purchase"},
		{Kind: EntryTransfer, Amount: 2000, FromID: e.nubank, ToID: e.visa, Date: "2026-10-04", Description: "Payment"},
	} {
		if _, err := PostEntry(ctx, e.conn, in); err != nil {
			t.Fatal(err)
		}
	}
	tests := []struct {
		name string
		f    db.RegisterFilter
		want []string
	}{
		{"min 1500 keeps the payment and the big purchase", db.RegisterFilter{AmountMin: ip(1500)}, []string{"Payment", "Big purchase", ""}}, // "" is the fixture's opening balance
		{"max 2000 keeps the small purchase and the payment", db.RegisterFilter{AmountMax: ip(2000)}, []string{"Payment", "Small purchase"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p := e.reg(t, e.visa, RegisterQuery{Filter: tc.f})
			var got []string
			for _, x := range p.Entries {
				got = append(got, x.Description)
			}
			if len(got) != len(tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Fatalf("got %v, want %v", got, tc.want)
				}
			}
		})
	}
}
