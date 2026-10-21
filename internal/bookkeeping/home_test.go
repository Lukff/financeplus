package bookkeeping

import (
	"context"
	"errors"
	"testing"
)

func (e *entryFixture) post(t *testing.T, in EntryInput) int64 {
	t.Helper()
	id, err := PostEntry(context.Background(), e.conn, in)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func (e *entryFixture) home(t *testing.T, today string) HomeSummary {
	t.Helper()
	h, err := Home(context.Background(), e.conn, today)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestHomeEmptyLedger(t *testing.T) {
	f := newFixture(t)
	h, err := Home(context.Background(), f.conn, "2026-10-21")
	if err != nil {
		t.Fatal(err)
	}
	if h.NetWorth != 0 || h.AssetsTotal != 0 || h.LiabilitiesTotal != 0 || h.Income != 0 || h.Expenses != 0 ||
		h.Result != 0 || h.UncategorizedCount != 0 || h.UncategorizedAccountID != 0 {
		t.Errorf("empty ledger = %+v", h)
	}
	if h.Assets == nil || h.Liabilities == nil {
		t.Error("lists must be empty, not nil")
	}
	if len(h.Assets) != 1 || h.Assets[0].ID != f.bank || len(h.Liabilities) != 1 || h.Liabilities[0].ID != f.card {
		t.Errorf("accounts = %+v / %+v", h.Assets, h.Liabilities)
	}
	if issues, _ := CheckIntegrity(context.Background(), f.conn); len(issues) != 0 {
		t.Errorf("integrity: %v", issues)
	}
}

func TestHomeBalancesNetWorthAndMonthToDate(t *testing.T) {
	ctx := context.Background()
	e := newEntryFixture(t)
	cat := e.tag(t, e.categoryGroup(t), 0, "Food")

	e.post(t, EntryInput{Kind: EntryIncome, Amount: 500000, ToID: e.nubank, Date: "2026-10-05", Description: "Salary"})
	e.post(t, EntryInput{Kind: EntryIncome, Amount: 7000, ToID: e.nubank, Date: "2026-09-30", Description: "Last month"})
	e.post(t, EntryInput{Kind: EntryIncome, Amount: 9000, ToID: e.nubank, Date: "2026-10-22", Description: "Tomorrow"})
	e.post(t, EntryInput{Kind: EntryExpense, Amount: 2850, FromID: e.nubank, Date: "2026-10-01", Description: "First day",
		Tags: &EntryTags{CategoryTagID: cat}})
	e.post(t, EntryInput{Kind: EntryExpense, Amount: 4000, FromID: e.visa, Date: "2026-10-21", Description: "Today on card",
		Tags: &EntryTags{CategoryTagID: cat}})
	e.post(t, EntryInput{Kind: EntryExpense, Amount: 1111, FromID: e.nubank, Date: "2026-09-30", Description: "Last month spend"})
	e.post(t, EntryInput{Kind: EntryExpense, Amount: 3333, FromID: e.wallet, Date: "2026-10-23", Description: "Future spend"})
	e.post(t, EntryInput{Kind: EntryTransfer, Amount: 20000, FromID: e.nubank, ToID: e.wallet, Date: "2026-10-06"})
	// A forecast never counts anywhere.
	if _, err := PostTransaction(ctx, e.conn, TransactionInput{Date: "2026-10-15", Status: StatusForecast,
		Splits: []SplitInput{{AccountID: e.expenses, Amount: Amt(99900)}, {AccountID: e.nubank, Amount: Amt(-99900)}}}); err != nil {
		t.Fatal(err)
	}

	h := e.home(t, "2026-10-21")
	if h.MonthStart != "2026-10-01" || h.Today != "2026-10-21" {
		t.Errorf("period = %s..%s", h.MonthStart, h.Today)
	}
	// Nubank: 150000 + 500000 + 7000 + 9000 - 2850 - 1111 - 20000 = 642039
	// Wallet: 10000 + 20000 - 3333 = 26667
	want := map[int64]int64{e.nubank: 642039, e.wallet: 26667}
	if len(h.Assets) != 3 { // Bank (empty fixture account), Nubank, Wallet
		t.Fatalf("assets = %+v", h.Assets)
	}
	for _, a := range h.Assets {
		if w, ok := want[a.ID]; ok && a.Balance != w {
			t.Errorf("%s = %d, want %d", a.Name, a.Balance, w)
		}
	}
	if h.AssetsTotal != 642039+26667 {
		t.Errorf("assets total = %d", h.AssetsTotal)
	}
	// Visa: owes 30000 + 4000, natural sign positive.
	var visa *HomeAccount
	for i := range h.Liabilities {
		if h.Liabilities[i].ID == e.visa {
			visa = &h.Liabilities[i]
		}
	}
	if visa == nil || visa.Balance != 34000 || h.LiabilitiesTotal != 34000 {
		t.Errorf("visa = %+v, total %d", visa, h.LiabilitiesTotal)
	}
	if h.NetWorth != 642039+26667-34000 {
		t.Errorf("net worth = %d", h.NetWorth)
	}
	// Month to date: income 500000 only (09-30 and 10-22 are outside); expenses 2850 + 4000.
	if h.Income != 500000 || h.Expenses != 6850 || h.Result != 500000-6850 {
		t.Errorf("month = %d / %d / %d", h.Income, h.Expenses, h.Result)
	}
	// Uncategorized (overall, posted): income x3, expenses 1111 and 3333 = 5; forecast excluded.
	// The salary, last month, tomorrow incomes are on Nubank (3) + 1111 on Nubank = 4; wallet 1.
	if h.UncategorizedCount != 5 || h.UncategorizedAccountID != e.nubank || h.UncategorizedInAccount != 4 {
		t.Errorf("uncategorized = %d in %d (%d)", h.UncategorizedCount, h.UncategorizedAccountID, h.UncategorizedInAccount)
	}
	if issues, _ := CheckIntegrity(ctx, e.conn); len(issues) != 0 {
		t.Errorf("integrity: %v", issues)
	}
}

func TestHomeMonthBoundaries(t *testing.T) {
	e := newEntryFixture(t)
	for _, d := range []string{"2028-01-31", "2028-02-01", "2028-02-29", "2028-03-01"} {
		e.post(t, EntryInput{Kind: EntryExpense, Amount: 100, FromID: e.nubank, Date: d})
	}
	tests := []struct {
		today, start string
		expenses     int64
	}{
		{"2028-01-31", "2028-01-01", 100},
		{"2028-02-01", "2028-02-01", 100},
		{"2028-02-29", "2028-02-01", 200},
		{"2028-03-01", "2028-03-01", 100},
		{"2028-04-30", "2028-04-01", 0},
	}
	for _, tc := range tests {
		t.Run(tc.today, func(t *testing.T) {
			h := e.home(t, tc.today)
			if h.MonthStart != tc.start || h.Expenses != tc.expenses {
				t.Errorf("start %s expenses %d, want %s / %d", h.MonthStart, h.Expenses, tc.start, tc.expenses)
			}
		})
	}
}

func TestHomeAccountVisibility(t *testing.T) {
	ctx := context.Background()
	e := newEntryFixture(t)
	hiddenZero := mustAccount(t, e.conn, e.assetRoot, "Hidden zero", "asset")
	hiddenFull := e.create(t, NewAccount{Name: "Hidden full", Kind: KindSavings, GroupName: "Banks",
		OpeningBalance: Amt(5000), OpeningDate: "2026-10-01"})
	closedZero := mustAccount(t, e.conn, e.assetRoot, "Closed zero", "asset")
	for _, id := range []int64{hiddenZero, hiddenFull} {
		if err := SetAccountHidden(ctx, e.conn, id, true); err != nil {
			t.Fatal(err)
		}
	}
	if err := SetAccountClosed(ctx, e.conn, closedZero, true); err != nil {
		t.Fatal(err)
	}
	h := e.home(t, "2026-10-21")
	ids := map[int64]bool{}
	for _, a := range h.Assets {
		ids[a.ID] = true
	}
	if ids[hiddenZero] || ids[closedZero] || !ids[hiddenFull] || !ids[e.nubank] {
		t.Errorf("assets = %+v", h.Assets)
	}
	for _, a := range h.Assets {
		if a.ID == e.assetRoot || a.Name == "Banks" {
			t.Errorf("placeholder listed: %+v", a)
		}
	}
	// A group name is carried for accounts inside a group, not for those under the root.
	for _, a := range h.Assets {
		if a.ID == e.nubank && a.Group != "Banks" {
			t.Errorf("group = %q", a.Group)
		}
		if a.ID == e.bank && a.Group != "" {
			t.Errorf("root child group = %q", a.Group)
		}
	}
}

func TestHomeRejectsABadDate(t *testing.T) {
	f := newFixture(t)
	_, err := Home(context.Background(), f.conn, "2026-02-30")
	if !errors.Is(err, ErrInvalidDate) {
		t.Errorf("err = %v", err)
	}
}
