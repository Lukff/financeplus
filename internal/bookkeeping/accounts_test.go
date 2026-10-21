package bookkeeping

import (
	"context"
	"errors"
	"strings"
	"testing"

	"financeplus/internal/db"
)

func (f *fixture) create(t *testing.T, in NewAccount) int64 {
	t.Helper()
	if in.GroupName == "" {
		in.GroupName = "Group"
	}
	id, err := CreateAccount(context.Background(), f.conn, in)
	if err != nil {
		t.Fatalf("CreateAccount(%+v): %v", in, err)
	}
	return id
}

func (f *fixture) account(t *testing.T, id int64) db.Account {
	t.Helper()
	a, err := db.GetAccount(context.Background(), f.conn, id)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func (f *fixture) node(t *testing.T, id int64) AccountNode {
	t.Helper()
	nodes, err := ListAccounts(context.Background(), f.conn)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range nodes {
		if n.ID == id {
			return n
		}
	}
	t.Fatalf("account %d not listed", id)
	return AccountNode{}
}

func (f *fixture) root(t *testing.T, typ string) int64 { return mustRoot(t, f.conn, typ) }

func TestSuggestAccount(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	tests := []struct {
		kind    Kind
		typ     string
		subtype string
		group   string
	}{
		{KindChecking, TypeAsset, "bank", "bank"},
		{KindSavings, TypeAsset, "savings", "bank"},
		{KindCash, TypeAsset, "cash", "cash"},
		{KindCreditCard, TypeLiability, "credit_card", "credit_card"},
		{KindInvestment, TypeAsset, "investment", "investment"},
		{KindLoan, TypeLiability, "loan", "loan"},
		{KindReceivable, TypeAsset, "receivable", "receivable"},
		{KindIncomeSource, TypeIncome, "income_source", ""},
	}
	for _, tt := range tests {
		t.Run(string(tt.kind), func(t *testing.T) {
			s, err := SuggestAccount(ctx, f.conn, tt.kind)
			if err != nil {
				t.Fatal(err)
			}
			if s.Type != tt.typ || s.Subtype != tt.subtype || s.GroupKey != tt.group || s.GroupID != 0 {
				t.Errorf("suggestion = %+v", s)
			}
			if s.RootID != f.root(t, tt.typ) {
				t.Errorf("root = %d", s.RootID)
			}
		})
	}
	if _, err := SuggestAccount(ctx, f.conn, "spaceship"); !errors.Is(err, ErrUnknownKind) {
		t.Errorf("unknown kind: %v", err)
	}
}

func TestCreateAccountUsesAndReusesTheSuggestedGroup(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)

	nubank := f.create(t, NewAccount{Name: "Nubank", Kind: KindChecking, GroupName: "Banks"})
	acc := f.account(t, nubank)
	if acc.Type != TypeAsset || acc.Subtype != "bank" || acc.Placeholder {
		t.Fatalf("account = %+v", acc)
	}
	group := f.account(t, *acc.ParentID)
	if group.Name != "Banks" || !group.Placeholder || group.Subtype != "bank" || *group.ParentID != f.assetRoot {
		t.Fatalf("group = %+v", group)
	}

	// A second account reuses the group, even when the user renamed it, and needs no group name.
	if err := RenameAccount(ctx, f.conn, group.ID, "My banks"); err != nil {
		t.Fatal(err)
	}
	inter, err := CreateAccount(ctx, f.conn, NewAccount{Name: "Inter", Kind: KindSavings})
	if err != nil {
		t.Fatal(err)
	}
	if got := f.account(t, inter); *got.ParentID != group.ID || got.Subtype != "savings" {
		t.Errorf("second account = %+v", got)
	}
	s, _ := SuggestAccount(ctx, f.conn, KindChecking)
	if s.GroupID != group.ID {
		t.Errorf("suggestion should now point to the group: %+v", s)
	}
}

func TestCreateAccountNeedsAGroupNameOnlyWhenTheGroupIsMissing(t *testing.T) {
	f := newFixture(t)
	_, err := CreateAccount(context.Background(), f.conn, NewAccount{Name: "Nubank", Kind: KindChecking})
	if !errors.Is(err, ErrAccountNameEmpty) {
		t.Fatalf("err = %v", err)
	}
	if f.count(t, "accounts") != 5+2 { // five roots plus the two accounts the fixture made
		t.Error("a failed create left accounts behind")
	}
}

func TestCreateAccountWithExplicitParent(t *testing.T) {
	f := newFixture(t)
	// Under the existing bank account of the fixture: allowed, same type.
	id := f.create(t, NewAccount{Name: "Sub", Kind: KindCash, ParentID: &f.bank})
	if got := f.account(t, id); *got.ParentID != f.bank || got.Type != TypeAsset {
		t.Fatalf("account = %+v", got)
	}

	for name, in := range map[string]NewAccount{
		"type mismatch": {Name: "X", Kind: KindChecking, ParentID: &f.card},
		"unknown kind":  {Name: "X", Kind: "spaceship"},
	} {
		if _, err := CreateAccount(context.Background(), f.conn, in); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := CreateAccount(context.Background(), f.conn, NewAccount{Name: "X", Kind: KindChecking, ParentID: &f.card}); !errors.Is(err, ErrAccountTypeMismatch) {
		t.Errorf("checking under liabilities: %v", err)
	}
	missing := int64(9999)
	if _, err := CreateAccount(context.Background(), f.conn, NewAccount{Name: "X", Kind: KindChecking, ParentID: &missing}); !errors.Is(err, ErrAccountNotFound) {
		t.Errorf("missing parent: %v", err)
	}
}

func TestIncomeSourceGoesDirectlyUnderIncome(t *testing.T) {
	f := newFixture(t)
	id := f.create(t, NewAccount{Name: "Salary Acme", Kind: KindIncomeSource})
	got := f.account(t, id)
	if got.Type != TypeIncome || *got.ParentID != f.income || got.Subtype != "income_source" {
		t.Fatalf("account = %+v", got)
	}
	// It receives splits straight away (Income is not a placeholder).
	if _, err := PostTransaction(context.Background(), f.conn, TransactionInput{
		Date: "2026-10-05",
		Splits: []SplitInput{
			{AccountID: f.bank, Amount: Amt(500000)}, {AccountID: id, Amount: Amt(-500000)}},
	}); err != nil {
		t.Fatal(err)
	}
	if n := f.node(t, id); n.Balance != 500000 {
		t.Errorf("income natural balance = %d, want 500000", n.Balance)
	}
}

func TestAccountNameRules(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	f.create(t, NewAccount{Name: "Nubank", Kind: KindChecking})

	tests := []struct {
		name string
		in   string
		want error
	}{
		{"empty", "", ErrAccountNameEmpty},
		{"blank", "   ", ErrAccountNameEmpty},
		{"too long", strings.Repeat("a", MaxAccountNameLength+1), ErrAccountNameTooLong},
		{"taken, other case", "nubank", ErrAccountNameTaken},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := CreateAccount(ctx, f.conn, NewAccount{Name: tt.in, Kind: KindChecking, GroupName: "Group"})
			if !errors.Is(err, tt.want) {
				t.Errorf("err = %v, want %v", err, tt.want)
			}
		})
	}
	// The same name under another parent is fine, and names are trimmed.
	id := f.create(t, NewAccount{Name: "  Nubank ", Kind: KindCreditCard})
	if got := f.account(t, id); got.Name != "Nubank" {
		t.Errorf("name = %q", got.Name)
	}
}

func TestOpeningBalanceOfAnAsset(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	before := f.counter(t)

	id := f.create(t, NewAccount{
		Name: "Nubank", Kind: KindChecking, GroupName: "Banks",
		OpeningBalance: Amt(150000), OpeningDate: "2026-10-01",
		OpeningDescription: "Opening balance", OpeningAccountName: "Opening balances",
	})
	if got := f.counter(t) - before; got != 1 {
		t.Errorf("change_counter moved by %d, want 1 for the whole creation", got)
	}
	if n := f.node(t, id); n.Balance != 150000 {
		t.Errorf("natural balance = %d", n.Balance)
	}

	equity, found, _ := db.FindOpeningAccount(ctx, f.conn)
	if !found {
		t.Fatal("opening balances account not created")
	}
	if a := f.account(t, equity); a.Name != "Opening balances" || a.Type != TypeEquity || a.Placeholder || *a.ParentID != f.root(t, TypeEquity) {
		t.Fatalf("opening account = %+v", a)
	}
	var date, desc string
	f.conn.QueryRow(`SELECT date, description FROM transactions`).Scan(&date, &desc)
	if date != "2026-10-01" || desc != "Opening balance" {
		t.Errorf("transaction = %q %q", date, desc)
	}
	var raw int64
	f.conn.QueryRow(`SELECT amount FROM splits WHERE account_id = ?`, id).Scan(&raw)
	if raw != 150000 {
		t.Errorf("asset split = %d, want a debit of 150000", raw)
	}
	if issues, _ := CheckIntegrity(ctx, f.conn); len(issues) != 0 {
		t.Errorf("integrity: %v", issues)
	}
}

func TestOpeningBalanceOfALiabilityAndReuseOfTheEquityAccount(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	f.create(t, NewAccount{
		Name: "Nubank", Kind: KindChecking, GroupName: "Banks",
		OpeningBalance: Amt(1000), OpeningDate: "2026-10-01", OpeningAccountName: "Opening balances",
	})
	// The second opening finds the existing equity account: no name needed.
	card := f.create(t, NewAccount{
		Name: "Visa", Kind: KindCreditCard, GroupName: "Cards",
		OpeningBalance: Amt(80000), OpeningDate: "2026-10-01",
	})
	if n := f.node(t, card); n.Balance != 80000 {
		t.Errorf("amount owed = %d, want 80000", n.Balance)
	}
	var raw int64
	f.conn.QueryRow(`SELECT amount FROM splits WHERE account_id = ?`, card).Scan(&raw)
	if raw != -80000 {
		t.Errorf("liability split = %d, want a credit of 80000", raw)
	}
	var equities int
	f.conn.QueryRow(`SELECT COUNT(*) FROM accounts WHERE subtype = ?`, db.OpeningBalancesSubtype).Scan(&equities)
	if equities != 1 {
		t.Errorf("equity accounts = %d, want 1", equities)
	}
	if issues, _ := CheckIntegrity(ctx, f.conn); len(issues) != 0 {
		t.Errorf("integrity: %v", issues)
	}
}

func TestOpeningBalanceRules(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)

	tests := []struct {
		name string
		in   NewAccount
		want error
	}{
		{"income source", NewAccount{Name: "Job", Kind: KindIncomeSource, OpeningBalance: Amt(100), OpeningDate: "2026-10-01"}, ErrOpeningNotAllowed},
		{"bad date", NewAccount{Name: "A", Kind: KindCash, GroupName: "G", OpeningBalance: Amt(100), OpeningDate: "2026-02-30", OpeningAccountName: "Eq"}, ErrInvalidDate},
		{"missing date", NewAccount{Name: "A", Kind: KindCash, GroupName: "G", OpeningBalance: Amt(100), OpeningAccountName: "Eq"}, ErrInvalidDate},
		{"too large", NewAccount{Name: "A", Kind: KindCash, GroupName: "G", OpeningBalance: Amt(MaxAmount + 1), OpeningDate: "2026-10-01", OpeningAccountName: "Eq"}, ErrAmountOutOfRange},
		{"equity account name missing", NewAccount{Name: "A", Kind: KindCash, GroupName: "G", OpeningBalance: Amt(100), OpeningDate: "2026-10-01"}, ErrAccountNameEmpty},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before := f.counter(t)
			accounts := f.count(t, "accounts")
			if _, err := CreateAccount(ctx, f.conn, tt.in); !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
			if f.count(t, "accounts") != accounts || f.count(t, "transactions") != 0 || f.counter(t) != before {
				t.Error("a failed creation left rows behind or bumped the counter")
			}
		})
	}

	// Zero and nil record nothing and need no date.
	f.create(t, NewAccount{Name: "Nil", Kind: KindCash, GroupName: "G"})
	f.create(t, NewAccount{Name: "Zero", Kind: KindCash, GroupName: "G", OpeningBalance: Amt(0)})
	if f.count(t, "transactions") != 0 {
		t.Error("a zero opening balance created a transaction")
	}
}

func TestRenameAccount(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	other := f.create(t, NewAccount{Name: "Other", Kind: KindChecking, GroupName: "Banks"})

	if err := RenameAccount(ctx, f.conn, f.assetRoot, "Mine"); !errors.Is(err, ErrRootAccount) {
		t.Errorf("root: %v", err)
	}
	if err := RenameAccount(ctx, f.conn, 9999, "X"); !errors.Is(err, ErrAccountNotFound) {
		t.Errorf("missing: %v", err)
	}
	if err := RenameAccount(ctx, f.conn, f.bank, " "); !errors.Is(err, ErrAccountNameEmpty) {
		t.Errorf("blank: %v", err)
	}
	if err := RenameAccount(ctx, f.conn, f.bank, "Other"); err != nil {
		t.Errorf("same name under a different parent should be fine: %v", err)
	}
	if err := RenameAccount(ctx, f.conn, other, "OTHER"); err != nil {
		t.Errorf("renaming to its own name in another case: %v", err)
	}
	sibling := f.create(t, NewAccount{Name: "Sibling", Kind: KindChecking})
	if err := RenameAccount(ctx, f.conn, sibling, "other"); !errors.Is(err, ErrAccountNameTaken) {
		t.Errorf("taken: %v", err)
	}
	before := f.counter(t)
	if err := RenameAccount(ctx, f.conn, sibling, "Renamed"); err != nil {
		t.Fatal(err)
	}
	if f.account(t, sibling).Name != "Renamed" || f.counter(t) != before+1 {
		t.Error("rename not applied or counter not bumped")
	}
}

func TestMoveAccount(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	a := f.create(t, NewAccount{Name: "A", Kind: KindChecking, GroupName: "Banks"})
	child := f.create(t, NewAccount{Name: "Child", Kind: KindCash, ParentID: &a})
	group := *f.account(t, a).ParentID

	if err := MoveAccount(ctx, f.conn, f.assetRoot, f.expenses); !errors.Is(err, ErrRootAccount) {
		t.Errorf("root: %v", err)
	}
	if err := MoveAccount(ctx, f.conn, a, f.card); !errors.Is(err, ErrAccountTypeMismatch) {
		t.Errorf("to another type: %v", err)
	}
	if err := MoveAccount(ctx, f.conn, a, a); !errors.Is(err, ErrAccountCycle) {
		t.Errorf("into itself: %v", err)
	}
	if err := MoveAccount(ctx, f.conn, a, child); !errors.Is(err, ErrAccountCycle) {
		t.Errorf("into its own child: %v", err)
	}
	if err := MoveAccount(ctx, f.conn, a, 9999); !errors.Is(err, ErrAccountNotFound) {
		t.Errorf("missing parent: %v", err)
	}
	f.create(t, NewAccount{Name: "Child", Kind: KindCash, ParentID: &group}) // name clash at the target
	if err := MoveAccount(ctx, f.conn, child, group); !errors.Is(err, ErrAccountNameTaken) {
		t.Errorf("clash: %v", err)
	}

	if err := MoveAccount(ctx, f.conn, child, f.assetRoot); err != nil {
		t.Fatal(err)
	}
	if got := f.account(t, child); *got.ParentID != f.assetRoot {
		t.Errorf("parent = %d", *got.ParentID)
	}
	// Balances follow the account: the group total reflects what is below it.
	if issues, _ := CheckIntegrity(ctx, f.conn); len(issues) != 0 {
		t.Errorf("integrity: %v", issues)
	}
}

func TestHideAccount(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	if err := SetAccountHidden(ctx, f.conn, f.assetRoot, true); !errors.Is(err, ErrRootAccount) {
		t.Errorf("root: %v", err)
	}
	if err := SetAccountHidden(ctx, f.conn, f.bank, true); err != nil || !f.account(t, f.bank).Hidden {
		t.Fatalf("hide: %v", err)
	}
	if err := SetAccountHidden(ctx, f.conn, f.bank, false); err != nil || f.account(t, f.bank).Hidden {
		t.Fatalf("show: %v", err)
	}
}

func TestPlaceholderRefusedWhenTheAccountHasSplits(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	if err := SetAccountPlaceholder(ctx, f.conn, f.assetRoot, true); !errors.Is(err, ErrRootAccount) {
		t.Errorf("root: %v", err)
	}
	empty := f.create(t, NewAccount{Name: "Empty", Kind: KindCash, GroupName: "Cash"})
	if err := SetAccountPlaceholder(ctx, f.conn, empty, true); err != nil || !f.account(t, empty).Placeholder {
		t.Fatalf("mark: %v", err)
	}
	// A placeholder takes no splits.
	if _, err := PostTransaction(ctx, f.conn, expenseTo(f, empty)); !errors.Is(err, ErrPlaceholderAccount) {
		t.Errorf("post to placeholder: %v", err)
	}
	if err := SetAccountPlaceholder(ctx, f.conn, empty, false); err != nil || f.account(t, empty).Placeholder {
		t.Fatalf("unmark: %v", err)
	}

	if _, err := PostTransaction(ctx, f.conn, expense(f, 1000)); err != nil {
		t.Fatal(err)
	}
	err := SetAccountPlaceholder(ctx, f.conn, f.bank, true)
	if !errors.Is(err, ErrAccountHasSplits) {
		t.Fatalf("with splits: %v", err)
	}
	if f.account(t, f.bank).Placeholder {
		t.Error("refused change was applied")
	}
}

func expenseTo(f *fixture, account int64) TransactionInput {
	return TransactionInput{
		Date: "2026-10-20",
		Splits: []SplitInput{
			{AccountID: account, Amount: Amt(100)}, {AccountID: f.bank, Amount: Amt(-100)}},
	}
}

func TestCloseAccount(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	if err := SetAccountClosed(ctx, f.conn, f.assetRoot, true); !errors.Is(err, ErrRootAccount) {
		t.Errorf("root: %v", err)
	}

	// A balance blocks closing; bringing it to zero allows it.
	if _, err := PostTransaction(ctx, f.conn, expense(f, 1000)); err != nil {
		t.Fatal(err)
	}
	if err := SetAccountClosed(ctx, f.conn, f.bank, true); !errors.Is(err, ErrBalanceNotZero) {
		t.Fatalf("non-zero balance: %v", err)
	}
	if _, err := PostTransaction(ctx, f.conn, TransactionInput{
		Date: "2026-10-21",
		Splits: []SplitInput{
			{AccountID: f.bank, Amount: Amt(1000)}, {AccountID: f.income, Amount: Amt(-1000)}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := SetAccountClosed(ctx, f.conn, f.bank, true); err != nil || !f.account(t, f.bank).Closed {
		t.Fatalf("close: %v", err)
	}
	if err := SetAccountClosed(ctx, f.conn, f.bank, false); err != nil || f.account(t, f.bank).Closed {
		t.Fatalf("reopen: %v", err)
	}
}

func TestCloseAccountAlsoLooksBelow(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	group := f.create(t, NewAccount{Name: "Nubank", Kind: KindChecking, GroupName: "Banks"})
	parent := *f.account(t, group).ParentID
	if err := SetAccountClosed(ctx, f.conn, parent, true); !errors.Is(err, ErrOpenChildren) {
		t.Fatalf("open child: %v", err)
	}
	if err := SetAccountClosed(ctx, f.conn, group, true); err != nil {
		t.Fatal(err)
	}
	if err := SetAccountClosed(ctx, f.conn, parent, true); err != nil {
		t.Fatalf("all children closed: %v", err)
	}
}

func TestDeleteAccount(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	if err := DeleteAccount(ctx, f.conn, f.expenses); !errors.Is(err, ErrRootAccount) {
		t.Errorf("root: %v", err)
	}
	if err := DeleteAccount(ctx, f.conn, 9999); !errors.Is(err, ErrAccountNotFound) {
		t.Errorf("missing: %v", err)
	}
	if err := DeleteAccount(ctx, f.conn, f.assetRoot); !errors.Is(err, ErrRootAccount) {
		t.Errorf("root with children: %v", err)
	}

	group := f.create(t, NewAccount{Name: "Wallet", Kind: KindCash, GroupName: "Cash"})
	groupParent := *f.account(t, group).ParentID
	if err := DeleteAccount(ctx, f.conn, groupParent); !errors.Is(err, ErrAccountHasChildren) {
		t.Errorf("group with a child: %v", err)
	}

	if _, err := PostTransaction(ctx, f.conn, expense(f, 1000)); err != nil {
		t.Fatal(err)
	}
	if err := DeleteAccount(ctx, f.conn, f.bank); !errors.Is(err, ErrAccountHasSplits) {
		t.Errorf("with splits: %v", err)
	}
	if f.account(t, f.bank).ID == 0 {
		t.Error("account vanished")
	}

	before := f.counter(t)
	if err := DeleteAccount(ctx, f.conn, group); err != nil {
		t.Fatal(err)
	}
	if _, err := db.GetAccount(ctx, f.conn, group); err == nil {
		t.Error("account still there")
	}
	if f.counter(t) != before+1 {
		t.Error("counter not bumped")
	}
	// With its child gone, the empty group can be deleted too.
	if err := DeleteAccount(ctx, f.conn, groupParent); err != nil {
		t.Errorf("empty group: %v", err)
	}
}

func TestListAccountsTreeOrderAndNaturalBalances(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	nubank := f.create(t, NewAccount{
		Name: "Nubank", Kind: KindChecking, GroupName: "Banks",
		OpeningBalance: Amt(100000), OpeningDate: "2026-10-01", OpeningAccountName: "Opening balances",
	})
	wallet := f.create(t, NewAccount{Name: "Wallet", Kind: KindCash, GroupName: "Cash",
		OpeningBalance: Amt(5000), OpeningDate: "2026-10-01"})
	visa := f.create(t, NewAccount{Name: "Visa", Kind: KindCreditCard, GroupName: "Cards",
		OpeningBalance: Amt(30000), OpeningDate: "2026-10-01"})

	// A purchase on the card: expense up, liability up (owed more).
	if _, err := PostTransaction(ctx, f.conn, TransactionInput{
		Date: "2026-10-10",
		Splits: []SplitInput{
			{AccountID: f.expenses, Amount: Amt(12000)}, {AccountID: visa, Amount: Amt(-12000)}},
	}); err != nil {
		t.Fatal(err)
	}
	// A forecast must not count anywhere.
	if _, err := PostTransaction(ctx, f.conn, TransactionInput{
		Date: "2026-11-10", Status: StatusForecast,
		Splits: []SplitInput{
			{AccountID: f.expenses, Amount: Amt(99900)}, {AccountID: nubank, Amount: Amt(-99900)}},
	}); err != nil {
		t.Fatal(err)
	}

	nodes, err := ListAccounts(ctx, f.conn)
	if err != nil {
		t.Fatal(err)
	}
	byID := map[int64]AccountNode{}
	var order []string
	for _, n := range nodes {
		byID[n.ID] = n
		order = append(order, strings.Repeat("-", n.Depth)+n.Name)
	}
	want := []string{
		"Assets", "-Bank", "-Banks", "--Nubank", "-Cash", "--Wallet",
		"Liabilities", "-Card", "-Cards", "--Visa",
		"Income", "Expenses", "Equity", "-Opening balances",
	}
	if strings.Join(order, "|") != strings.Join(want, "|") {
		t.Fatalf("order = %v", order)
	}

	if n := byID[nubank]; n.Balance != 100000 || n.Total != 100000 {
		t.Errorf("Nubank = %+v (a forecast must not count)", n)
	}
	if n := byID[wallet]; n.Balance != 5000 {
		t.Errorf("Wallet = %+v", n)
	}
	if n := byID[visa]; n.Balance != 42000 {
		t.Errorf("Visa owed = %d, want 42000 (30000 opening + 12000 purchase)", n.Balance)
	}
	assets := byID[f.assetRoot]
	if assets.Balance != 0 || assets.Total != 105000 || !assets.Root {
		t.Errorf("Assets root = %+v", assets)
	}
	if got := byID[f.expenses]; got.Balance != 12000 {
		t.Errorf("Expenses natural balance = %d", got.Balance)
	}
	if got := byID[f.root(t, TypeLiability)]; got.Total != 42000 {
		t.Errorf("Liabilities total = %d", got.Total)
	}
	// Equity mirrors the opening balances: 100000 + 5000 + 30000 opened, shown naturally.
	if got := byID[f.root(t, TypeEquity)]; got.Total != 100000+5000-30000 {
		t.Errorf("Equity total = %d", got.Total)
	}
}
