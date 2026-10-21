package bookkeeping

import (
	"context"
	"errors"
	"testing"
)

// entryFixture: a ledger with Nubank (R$ 1.500,00), Wallet (R$ 100,00) and a Visa owing R$ 300,00.
type entryFixture struct {
	*fixture
	nubank, wallet, visa int64
}

func newEntryFixture(t *testing.T) *entryFixture {
	t.Helper()
	f := newFixture(t)
	e := &entryFixture{fixture: f}
	e.nubank = f.create(t, NewAccount{Name: "Nubank", Kind: KindChecking, GroupName: "Banks",
		OpeningBalance: Amt(150000), OpeningDate: "2026-10-01", OpeningAccountName: "Opening"})
	e.wallet = f.create(t, NewAccount{Name: "Wallet", Kind: KindCash, GroupName: "Cash",
		OpeningBalance: Amt(10000), OpeningDate: "2026-10-01"})
	e.visa = f.create(t, NewAccount{Name: "Visa", Kind: KindCreditCard, GroupName: "Cards",
		OpeningBalance: Amt(30000), OpeningDate: "2026-10-01"})
	return e
}

func (e *entryFixture) bal(t *testing.T, id int64) int64 { return e.node(t, id).Balance }

func TestExpenseFromABankAccountToTheDefaultExpensesRoot(t *testing.T) {
	ctx := context.Background()
	e := newEntryFixture(t)
	before := e.counter(t)

	time := "12:30"
	id, err := PostEntry(ctx, e.conn, EntryInput{
		Kind: EntryExpense, Amount: 2850, FromID: e.nubank, Date: "2026-10-20", Time: &time,
		Description: "  Lunch ", Notes: " with the team ",
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := e.bal(t, e.nubank); got != 150000-2850 {
		t.Errorf("Nubank = %d", got)
	}
	if got := e.bal(t, e.expenses); got != 2850 {
		t.Errorf("Expenses = %d, want 2850 spent", got)
	}
	var desc, notes, tm string
	e.conn.QueryRow(`SELECT description, notes, time FROM transactions WHERE id = ?`, id).Scan(&desc, &notes, &tm)
	if desc != "Lunch" || notes != "with the team" || tm != "12:30" {
		t.Errorf("row = %q %q %q", desc, notes, tm)
	}
	if e.counter(t) != before+1 {
		t.Error("change_counter not bumped once")
	}
	if issues, _ := CheckIntegrity(ctx, e.conn); len(issues) != 0 {
		t.Errorf("integrity: %v", issues)
	}
}

func TestExpenseToAnExpensesSubaccount(t *testing.T) {
	e := newEntryFixture(t)
	sub, err := e.conn.Exec(`INSERT INTO accounts (parent_id, name, type) VALUES (?, 'Rent', 'expense')`, e.expenses)
	if err != nil {
		t.Fatal(err)
	}
	rent, _ := sub.LastInsertId()
	if _, err := PostEntry(context.Background(), e.conn, EntryInput{
		Kind: EntryExpense, Amount: 120000, FromID: e.nubank, ToID: rent, Date: "2026-10-05"}); err != nil {
		t.Fatal(err)
	}
	if e.bal(t, rent) != 120000 || e.bal(t, e.expenses) != 0 {
		t.Errorf("rent = %d, root = %d", e.bal(t, rent), e.bal(t, e.expenses))
	}
}

func TestExpensePaidWithTheCardRaisesWhatIsOwed(t *testing.T) {
	e := newEntryFixture(t)
	if _, err := PostEntry(context.Background(), e.conn, EntryInput{
		Kind: EntryExpense, Amount: 4000, FromID: e.visa, Date: "2026-10-10"}); err != nil {
		t.Fatal(err)
	}
	if got := e.bal(t, e.visa); got != 34000 {
		t.Errorf("Visa owed = %d, want 34000", got)
	}
}

func TestIncomeFromTheDefaultIncomeRoot(t *testing.T) {
	ctx := context.Background()
	e := newEntryFixture(t)
	if _, err := PostEntry(ctx, e.conn, EntryInput{
		Kind: EntryIncome, Amount: 500000, ToID: e.nubank, Date: "2026-10-05", Description: "Salary"}); err != nil {
		t.Fatal(err)
	}
	if e.bal(t, e.nubank) != 650000 || e.bal(t, e.income) != 500000 {
		t.Errorf("Nubank = %d, Income = %d", e.bal(t, e.nubank), e.bal(t, e.income))
	}
	// From a named income source works too.
	job := e.create(t, NewAccount{Name: "Acme", Kind: KindIncomeSource})
	if _, err := PostEntry(ctx, e.conn, EntryInput{
		Kind: EntryIncome, Amount: 1000, FromID: job, ToID: e.wallet, Date: "2026-10-06"}); err != nil {
		t.Fatal(err)
	}
	if e.bal(t, job) != 1000 || e.bal(t, e.wallet) != 11000 {
		t.Errorf("job = %d, wallet = %d", e.bal(t, job), e.bal(t, e.wallet))
	}
}

func TestTransfersMoveMoneyBetweenRealAccounts(t *testing.T) {
	ctx := context.Background()
	e := newEntryFixture(t)
	// Bank to wallet.
	if _, err := PostEntry(ctx, e.conn, EntryInput{
		Kind: EntryTransfer, Amount: 20000, FromID: e.nubank, ToID: e.wallet, Date: "2026-10-07"}); err != nil {
		t.Fatal(err)
	}
	if e.bal(t, e.nubank) != 130000 || e.bal(t, e.wallet) != 30000 {
		t.Errorf("Nubank = %d, wallet = %d", e.bal(t, e.nubank), e.bal(t, e.wallet))
	}
	// Paying the card bill lowers both the bank balance and what is owed.
	if _, err := PostEntry(ctx, e.conn, EntryInput{
		Kind: EntryTransfer, Amount: 30000, FromID: e.nubank, ToID: e.visa, Date: "2026-10-08"}); err != nil {
		t.Fatal(err)
	}
	if e.bal(t, e.nubank) != 100000 || e.bal(t, e.visa) != 0 {
		t.Errorf("Nubank = %d, Visa owed = %d", e.bal(t, e.nubank), e.bal(t, e.visa))
	}
	// Income and expenses are untouched by transfers.
	if e.bal(t, e.income) != 0 || e.bal(t, e.expenses) != 0 {
		t.Errorf("a transfer touched income or expenses")
	}
}

func TestEntryRules(t *testing.T) {
	ctx := context.Background()
	e := newEntryFixture(t)
	closed := e.create(t, NewAccount{Name: "Old", Kind: KindCash})
	if err := SetAccountClosed(ctx, e.conn, closed, true); err != nil {
		t.Fatal(err)
	}
	placeholder := *e.account(t, e.nubank).ParentID // the "Banks" group
	time := "9:5"

	tests := []struct {
		name string
		in   EntryInput
		want error
	}{
		{"zero amount", EntryInput{Kind: EntryExpense, Amount: 0, FromID: e.nubank, Date: "2026-10-20"}, ErrAmountNotPositive},
		{"negative amount", EntryInput{Kind: EntryExpense, Amount: -5, FromID: e.nubank, Date: "2026-10-20"}, ErrAmountNotPositive},
		{"amount too large", EntryInput{Kind: EntryExpense, Amount: MaxAmount + 1, FromID: e.nubank, Date: "2026-10-20"}, ErrAmountOutOfRange},
		{"unknown kind", EntryInput{Kind: "gift", Amount: 1, FromID: e.nubank, ToID: e.wallet, Date: "2026-10-20"}, ErrUnknownEntryKind},
		{"expense needs a from", EntryInput{Kind: EntryExpense, Amount: 1, Date: "2026-10-20"}, ErrAccountNotFound},
		{"expense from an expense account", EntryInput{Kind: EntryExpense, Amount: 1, FromID: e.expenses, Date: "2026-10-20"}, ErrEntryAccountType},
		{"expense to a real account", EntryInput{Kind: EntryExpense, Amount: 1, FromID: e.nubank, ToID: e.wallet, Date: "2026-10-20"}, ErrEntryAccountType},
		{"income from a real account", EntryInput{Kind: EntryIncome, Amount: 1, FromID: e.nubank, ToID: e.wallet, Date: "2026-10-20"}, ErrEntryAccountType},
		{"income to an expense account", EntryInput{Kind: EntryIncome, Amount: 1, ToID: e.expenses, Date: "2026-10-20"}, ErrEntryAccountType},
		{"transfer to income", EntryInput{Kind: EntryTransfer, Amount: 1, FromID: e.nubank, ToID: e.income, Date: "2026-10-20"}, ErrEntryAccountType},
		{"transfer needs both", EntryInput{Kind: EntryTransfer, Amount: 1, FromID: e.nubank, Date: "2026-10-20"}, ErrAccountNotFound},
		{"transfer to itself", EntryInput{Kind: EntryTransfer, Amount: 1, FromID: e.nubank, ToID: e.nubank, Date: "2026-10-20"}, ErrSameAccount},
		{"closed account", EntryInput{Kind: EntryExpense, Amount: 1, FromID: closed, Date: "2026-10-20"}, ErrAccountClosed},
		{"placeholder account", EntryInput{Kind: EntryTransfer, Amount: 1, FromID: e.nubank, ToID: placeholder, Date: "2026-10-20"}, ErrPlaceholderAccount},
		{"missing account", EntryInput{Kind: EntryExpense, Amount: 1, FromID: 9999, Date: "2026-10-20"}, ErrAccountNotFound},
		{"bad date", EntryInput{Kind: EntryExpense, Amount: 1, FromID: e.nubank, Date: "2026-02-30"}, ErrInvalidDate},
		{"bad time", EntryInput{Kind: EntryExpense, Amount: 1, FromID: e.nubank, Date: "2026-10-20", Time: &time}, ErrInvalidTime},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			txs := e.count(t, "transactions")
			before := e.counter(t)
			if _, err := PostEntry(ctx, e.conn, tt.in); !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
			if e.count(t, "transactions") != txs || e.counter(t) != before {
				t.Error("a refused entry left rows behind or bumped the counter")
			}
		})
	}
}
