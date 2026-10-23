package bookkeeping

import (
	"context"
	"errors"
	"testing"

	"financeplus/internal/db"
)

func (f *fixture) setOpening(t *testing.T, acc, amount int64, date string) OpeningBalanceResult {
	t.Helper()
	r, err := SetOpeningBalance(context.Background(), f.conn, OpeningBalanceInput{
		AccountID: acc, Amount: amount, Date: date, Description: "Saldo inicial", OpeningAccountName: "Saldos iniciais",
	})
	if err != nil {
		t.Fatalf("SetOpeningBalance(%d, %d, %s): %v", acc, amount, date, err)
	}
	return r
}

func (f *fixture) opening(t *testing.T, acc int64) OpeningBalance {
	t.Helper()
	o, err := GetOpeningBalance(context.Background(), f.conn, acc)
	if err != nil {
		t.Fatal(err)
	}
	return o
}

// openingEntries counts the account's transactions against the opening balances account.
func (f *fixture) openingEntries(t *testing.T, acc int64) int {
	t.Helper()
	var n int
	if err := f.conn.QueryRow(`SELECT COUNT(DISTINCT s.transaction_id) FROM splits s
		JOIN splits o ON o.transaction_id = s.transaction_id
		JOIN accounts a ON a.id = o.account_id AND a.subtype = ?
		WHERE s.account_id = ?`, db.OpeningBalancesSubtype, acc).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (f *fixture) balanceOn(t *testing.T, acc int64, date string) int64 {
	t.Helper()
	b, err := db.AccountBalanceOn(context.Background(), f.conn, acc, date)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func (f *fixture) sound(t *testing.T) {
	t.Helper()
	if issues, err := CheckIntegrity(context.Background(), f.conn); err != nil || len(issues) != 0 {
		t.Fatalf("integrity: %v %v", issues, err)
	}
}

func (f *fixture) spendFrom(t *testing.T, acc, amount int64, date string) int64 {
	t.Helper()
	id, err := PostTransaction(context.Background(), f.conn, TransactionInput{
		Date: date, Description: "Mercado", Splits: []SplitInput{
			{AccountID: f.expenses, Amount: Amt(amount)}, {AccountID: acc, Amount: Amt(-amount)},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// An account created without an opening balance gets one later, changes it, moves its date past
// other entries and removes it, always as one entry and one change_counter bump per write.
func TestSetOpeningBalanceLifecycle(t *testing.T) {
	f := newFixture(t)
	acc := f.create(t, NewAccount{Name: "Conta", Kind: KindChecking})
	f.spendFrom(t, acc, 3000, "2026-03-10")
	f.spendFrom(t, acc, 2000, "2026-03-05")
	// A forecast never counts, not even as the earliest entry.
	if _, err := PostTransaction(context.Background(), f.conn, TransactionInput{
		Date: "2026-01-01", Description: "Previsto", Status: StatusForecast, Splits: []SplitInput{
			{AccountID: f.expenses, Amount: Amt(999)}, {AccountID: acc, Amount: Amt(-999)},
		},
	}); err != nil {
		t.Fatal(err)
	}

	o := f.opening(t, acc)
	if o.Exists || o.EarliestDate != "2026-03-05" || o.Balance != -5000 {
		t.Fatalf("before: %+v", o)
	}

	steps := []struct {
		name    string
		amount  int64
		date    string
		outcome string
		bump    int64
		entries int
		balance int64 // natural, every posted entry
	}{
		{"create", 100000, "2026-03-04", OpeningCreated, 1, 1, 95000},
		{"change amount", 120000, "2026-03-04", OpeningUpdated, 1, 1, 115000},
		{"same again", 120000, "2026-03-04", OpeningUnchanged, 0, 1, 115000},
		{"change date past an entry", 120000, "2026-03-07", OpeningUpdated, 1, 1, 115000},
		{"change both", 50000, "2026-03-01", OpeningUpdated, 1, 1, 45000},
		{"zero removes", 0, "", OpeningRemoved, 1, 0, -5000},
		{"zero again", 0, "", OpeningUnchanged, 0, 0, -5000},
	}
	var txID int64
	for _, s := range steps {
		t.Run(s.name, func(t *testing.T) {
			before, txs := f.counter(t), f.count(t, "transactions")
			r := f.setOpening(t, acc, s.amount, s.date)
			if r.Outcome != s.outcome {
				t.Fatalf("outcome %q, want %q", r.Outcome, s.outcome)
			}
			if got := f.counter(t) - before; got != s.bump {
				t.Errorf("change_counter moved by %d, want %d", got, s.bump)
			}
			if n := f.openingEntries(t, acc); n != s.entries {
				t.Errorf("%d opening entries, want %d", n, s.entries)
			}
			if s.outcome == OpeningUpdated {
				if r.TransactionID != txID || f.count(t, "transactions") != txs {
					t.Errorf("not updated in place: tx %d (was %d)", r.TransactionID, txID)
				}
			}
			if s.outcome == OpeningCreated {
				txID = r.TransactionID
			}
			o := f.opening(t, acc)
			if o.Balance != s.balance || f.node(t, acc).Balance != s.balance {
				t.Errorf("balance %d / tree %d, want %d", o.Balance, f.node(t, acc).Balance, s.balance)
			}
			if s.amount != 0 && (!o.Exists || o.Amount != s.amount || o.Date != s.date || o.TransactionID != txID) {
				t.Errorf("read back %+v", o)
			}
			if s.amount == 0 && o.Exists {
				t.Errorf("still there: %+v", o)
			}
			f.sound(t)
		})
	}
}

// Balance as of a date counts the opening balance only from its date on, also when it is dated
// after other entries.
func TestOpeningBalanceDatedAfterEntries(t *testing.T) {
	f := newFixture(t)
	acc := f.create(t, NewAccount{Name: "Conta", Kind: KindChecking})
	f.spendFrom(t, acc, 2000, "2026-03-05")
	f.setOpening(t, acc, 100000, "2026-03-07")
	for date, want := range map[string]int64{"2026-03-04": 0, "2026-03-05": -2000, "2026-03-06": -2000, "2026-03-07": 98000} {
		if got := f.balanceOn(t, acc, date); got != want {
			t.Errorf("balance on %s = %d, want %d", date, got, want)
		}
	}
	// The earliest other entry ignores the opening balance itself.
	if o := f.opening(t, acc); o.EarliestDate != "2026-03-05" {
		t.Errorf("earliest = %q", o.EarliestDate)
	}
}

func TestOpeningBalanceSignsOfRealAccounts(t *testing.T) {
	tests := []struct {
		kind Kind
		raw  int64 // the account's split for a natural 80000
	}{
		{KindChecking, 80000},
		{KindInvestment, 80000},
		{KindCreditCard, -80000},
		{KindLoan, -80000},
	}
	for _, tt := range tests {
		t.Run(string(tt.kind), func(t *testing.T) {
			f := newFixture(t)
			acc := f.create(t, NewAccount{Name: "Conta", Kind: tt.kind})
			r := f.setOpening(t, acc, 80000, "2026-01-01")
			var raw int64
			f.conn.QueryRow(`SELECT amount FROM splits WHERE transaction_id = ? AND account_id = ?`, r.TransactionID, acc).Scan(&raw)
			if raw != tt.raw {
				t.Errorf("split = %d, want %d", raw, tt.raw)
			}
			if o := f.opening(t, acc); o.Amount != 80000 || o.Balance != 80000 {
				t.Errorf("natural %+v", o)
			}
			f.setOpening(t, acc, 30000, "2026-01-01")
			f.conn.QueryRow(`SELECT amount FROM splits WHERE transaction_id = ? AND account_id = ?`, r.TransactionID, acc).Scan(&raw)
			if raw != tt.raw/80000*30000 {
				t.Errorf("after update split = %d", raw)
			}
			f.sound(t)
		})
	}
}

// The entry written by CreateAccount is the one the adjustment finds and changes.
func TestSetOpeningBalanceAdjustsTheOneFromCreation(t *testing.T) {
	f := newFixture(t)
	acc := f.create(t, NewAccount{
		Name: "Conta", Kind: KindChecking, OpeningBalance: Amt(1000), OpeningDate: "2026-02-01",
		OpeningDescription: "Saldo inicial", OpeningAccountName: "Saldos iniciais",
	})
	o := f.opening(t, acc)
	if !o.Exists || o.Amount != 1000 || o.Date != "2026-02-01" {
		t.Fatalf("from creation: %+v", o)
	}
	r := f.setOpening(t, acc, 2500, "2026-02-01")
	if r.Outcome != OpeningUpdated || r.TransactionID != o.TransactionID || f.openingEntries(t, acc) != 1 {
		t.Errorf("result %+v", r)
	}
	var desc string
	f.conn.QueryRow(`SELECT description FROM transactions WHERE id = ?`, r.TransactionID).Scan(&desc)
	if desc != "Saldo inicial" {
		t.Errorf("description %q", desc)
	}
	// Another account's opening entry is left alone.
	other := f.create(t, NewAccount{Name: "Outra", Kind: KindCash, GroupName: "Dinheiro", OpeningBalance: Amt(700), OpeningDate: "2026-02-01"})
	f.setOpening(t, acc, 0, "")
	if o := f.opening(t, other); !o.Exists || o.Amount != 700 {
		t.Errorf("other account: %+v", o)
	}
	f.sound(t)
}

func TestSetOpeningBalanceRefusals(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	acc := f.create(t, NewAccount{Name: "Conta", Kind: KindChecking})
	group := *f.account(t, acc).ParentID
	job := f.create(t, NewAccount{Name: "Salário", Kind: KindIncomeSource})
	closed := f.create(t, NewAccount{Name: "Antiga", Kind: KindCash, GroupName: "Dinheiro"})
	if err := SetAccountClosed(ctx, f.conn, closed, true); err != nil {
		t.Fatal(err)
	}
	reconciled := f.create(t, NewAccount{Name: "Conciliada", Kind: KindSavings})
	r := f.setOpening(t, reconciled, 5000, "2026-01-01")
	var split int64
	f.conn.QueryRow(`SELECT id FROM splits WHERE transaction_id = ? AND account_id = ?`, r.TransactionID, reconciled).Scan(&split)
	if _, err := ReconcileFinish(ctx, f.conn, reconciled, "2026-01-31", 5000, []int64{split}); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name   string
		acc    int64
		amount int64
		date   string
		want   error
	}{
		{"income account", job, 100, "2026-01-01", ErrOpeningNotAllowed},
		{"root", f.assetRoot, 100, "2026-01-01", ErrRootAccount},
		{"group", group, 100, "2026-01-01", ErrPlaceholderAccount},
		{"closed", closed, 100, "2026-01-01", ErrAccountClosed},
		{"missing", 9999, 100, "2026-01-01", ErrAccountNotFound},
		{"bad date", acc, 100, "2026-02-30", ErrInvalidDate},
		{"no date", acc, 100, "", ErrInvalidDate},
		{"too large", acc, MaxAmount + 1, "2026-01-01", ErrAmountOutOfRange},
		{"reconciled change", reconciled, 6000, "2026-01-01", ErrOpeningReconciled},
		{"reconciled date", reconciled, 5000, "2026-01-02", ErrOpeningReconciled},
		{"reconciled removal", reconciled, 0, "", ErrOpeningReconciled},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before, txs := f.counter(t), f.count(t, "transactions")
			_, err := SetOpeningBalance(ctx, f.conn, OpeningBalanceInput{
				AccountID: tt.acc, Amount: tt.amount, Date: tt.date, Description: "x", OpeningAccountName: "y",
			})
			if !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
			if f.counter(t) != before || f.count(t, "transactions") != txs {
				t.Error("a refusal wrote something")
			}
		})
	}
	// Reading is refused only for what has no opening balance at all.
	if _, err := GetOpeningBalance(ctx, f.conn, job); !errors.Is(err, ErrOpeningNotAllowed) {
		t.Errorf("read income: %v", err)
	}
	if o := f.opening(t, reconciled); !o.Reconciled || o.Amount != 5000 {
		t.Errorf("reconciled read: %+v", o)
	}
	f.sound(t)
}

// A cleared opening entry goes back to not cleared when its amount changes, not on a date change.
func TestSetOpeningBalanceClearedMark(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	acc := f.create(t, NewAccount{Name: "Conta", Kind: KindChecking})
	r := f.setOpening(t, acc, 5000, "2026-01-01")
	if _, err := SetCleared(ctx, f.conn, acc, []int64{r.TransactionID}, ReconcileCleared, false); err != nil {
		t.Fatal(err)
	}
	state := func() string {
		var s string
		f.conn.QueryRow(`SELECT reconcile_state FROM splits WHERE transaction_id = ? AND account_id = ?`, r.TransactionID, acc).Scan(&s)
		return s
	}
	f.setOpening(t, acc, 5000, "2026-01-02")
	if s := state(); s != ReconcileCleared {
		t.Errorf("after a date change: %s", s)
	}
	f.setOpening(t, acc, 6000, "2026-01-02")
	if s := state(); s != ReconcileNone {
		t.Errorf("after an amount change: %s", s)
	}
}

// The opening balance is not income or spending: not in the to-review list, not in the month's
// figures, not untagged.
func TestOpeningBalanceIsNotIncomeOrExpense(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	acc := f.create(t, NewAccount{Name: "Conta", Kind: KindChecking})
	f.setOpening(t, acc, 100000, "2026-10-01")
	f.setOpening(t, acc, 150000, "2026-10-02")
	if _, total, err := db.ListToReview(ctx, f.conn, db.ReviewFilter{}, 10, 0); err != nil || total != 0 {
		t.Errorf("to review: %d %v", total, err)
	}
	h, err := Home(ctx, f.conn, "2026-10-23")
	if err != nil {
		t.Fatal(err)
	}
	if h.Income != 0 || h.Expenses != 0 || h.UntaggedCount != 0 {
		t.Errorf("home: income %d expenses %d untagged %d", h.Income, h.Expenses, h.UntaggedCount)
	}
	if n, _ := UntaggedCount(ctx, f.conn); n != 0 {
		t.Errorf("untagged %d", n)
	}
}
