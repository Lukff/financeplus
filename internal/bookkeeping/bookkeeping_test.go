package bookkeeping

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"financeplus/internal/db"
)

type fixture struct {
	conn      *sql.DB
	path      string
	bank      int64 // real asset account
	card      int64 // real liability account
	expenses  int64 // root, accepts splits
	income    int64 // root, accepts splits
	assetRoot int64 // placeholder
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "ledger.db")
	conn, err := db.Create(ctx, path, "Test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })

	f := &fixture{conn: conn, path: path}
	f.assetRoot = mustRoot(t, conn, "asset")
	liabilityRoot := mustRoot(t, conn, "liability")
	f.expenses = mustRoot(t, conn, "expense")
	f.income = mustRoot(t, conn, "income")
	f.bank = mustAccount(t, conn, f.assetRoot, "Bank", "asset")
	f.card = mustAccount(t, conn, liabilityRoot, "Card", "liability")
	return f
}

func mustRoot(t *testing.T, conn *sql.DB, typ string) int64 {
	t.Helper()
	id, err := db.RootAccountID(context.Background(), conn, typ)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func mustAccount(t *testing.T, conn *sql.DB, parent int64, name, typ string) int64 {
	t.Helper()
	res, err := conn.Exec(`INSERT INTO accounts (parent_id, name, type) VALUES (?, ?, ?)`, parent, name, typ)
	if err != nil {
		t.Fatal(err)
	}
	id, _ := res.LastInsertId()
	return id
}

func (f *fixture) counter(t *testing.T) int64 {
	t.Helper()
	n, err := db.ChangeCounter(context.Background(), f.conn)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func (f *fixture) count(t *testing.T, table string) int {
	t.Helper()
	var n int
	if err := f.conn.QueryRow(`SELECT COUNT(*) FROM ` + table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func expense(f *fixture, centavos int64) TransactionInput {
	return TransactionInput{
		Date:        "2026-10-20",
		Description: "Lunch",
		Splits: []SplitInput{
			{AccountID: f.expenses, Amount: Amt(centavos)},
			{AccountID: f.bank, Amount: Amt(-centavos)},
		},
	}
}

func TestPostTransactionWritesBalancedTransaction(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)

	time := "08:12"
	in := expense(f, 2850)
	in.Time = &time
	in.Notes = "with colleagues"
	id, err := PostTransaction(ctx, f.conn, in)
	if err != nil {
		t.Fatal(err)
	}

	var date, status, notes string
	var gotTime sql.NullString
	if err := f.conn.QueryRow(`SELECT date, time, status, notes FROM transactions WHERE id = ?`, id).
		Scan(&date, &gotTime, &status, &notes); err != nil {
		t.Fatal(err)
	}
	if date != "2026-10-20" || gotTime.String != "08:12" || status != StatusPosted || notes != "with colleagues" {
		t.Errorf("row = %q %q %q %q", date, gotTime.String, status, notes)
	}

	var sum, n int64
	f.conn.QueryRow(`SELECT SUM(amount), COUNT(*) FROM splits WHERE transaction_id = ?`, id).Scan(&sum, &n)
	if sum != 0 || n != 2 {
		t.Errorf("splits sum=%d count=%d", sum, n)
	}
	var qty int64
	f.conn.QueryRow(`SELECT quantity FROM splits WHERE transaction_id = ? LIMIT 1`, id).Scan(&qty)
	if qty == 0 {
		t.Errorf("quantity = %d, want non-zero", qty)
	}
	if got := f.counter(t); got != 1 {
		t.Errorf("change_counter = %d, want 1", got)
	}
}

func TestPostTransactionSupportsManySplits(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	// R$ 300 from the bank: R$ 250 groceries and R$ 50 pharmacy.
	_, err := PostTransaction(ctx, f.conn, TransactionInput{
		Date: "2026-10-20",
		Splits: []SplitInput{
			{AccountID: f.bank, Amount: Amt(-30000)},
			{AccountID: f.expenses, Amount: Amt(25000)},
			{AccountID: f.expenses, Amount: Amt(5000)},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestPostTransactionRejectsAndWritesNothing(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	time := "8:12"

	tests := []struct {
		name string
		in   TransactionInput
		want error
	}{
		{"unbalanced", TransactionInput{Date: "2026-10-20", Splits: []SplitInput{
			{AccountID: f.expenses, Amount: Amt(100)}, {AccountID: f.bank, Amount: Amt(-99)}}}, ErrUnbalanced},
		{"single split", TransactionInput{Date: "2026-10-20", Splits: []SplitInput{
			{AccountID: f.expenses, Amount: Amt(0)}}}, ErrTooFewSplits},
		{"no splits", TransactionInput{Date: "2026-10-20"}, ErrTooFewSplits},
		{"placeholder account", TransactionInput{Date: "2026-10-20", Splits: []SplitInput{
			{AccountID: f.assetRoot, Amount: Amt(100)}, {AccountID: f.bank, Amount: Amt(-100)}}}, ErrPlaceholderAccount},
		{"missing account", TransactionInput{Date: "2026-10-20", Splits: []SplitInput{
			{AccountID: 9999, Amount: Amt(100)}, {AccountID: f.bank, Amount: Amt(-100)}}}, ErrAccountNotFound},
		{"posted split without amount", TransactionInput{Date: "2026-10-20", Splits: []SplitInput{
			{AccountID: f.expenses}, {AccountID: f.bank, Amount: Amt(-100)}}}, ErrMissingAmount},
		{"estimated without amount", TransactionInput{Date: "2026-10-20", Status: StatusForecast, Splits: []SplitInput{
			{AccountID: f.expenses, Estimated: true}, {AccountID: f.bank, Amount: Amt(-100)}}}, ErrMissingAmount},
		{"amount out of range", TransactionInput{Date: "2026-10-20", Splits: []SplitInput{
			{AccountID: f.expenses, Amount: Amt(MaxAmount + 1)}, {AccountID: f.bank, Amount: Amt(-MaxAmount - 1)}}}, ErrAmountOutOfRange},
		{"impossible date", expenseWithDate(f, "2026-02-30"), ErrInvalidDate},
		{"date with time", expenseWithDate(f, "2026-02-10T10:00"), ErrInvalidDate},
		{"empty date", expenseWithDate(f, ""), ErrInvalidDate},
		{"bad time", func() TransactionInput { in := expense(f, 100); in.Time = &time; return in }(), ErrInvalidTime},
		{"bad status", func() TransactionInput { in := expense(f, 100); in.Status = "draft"; return in }(), ErrInvalidStatus},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before := f.counter(t)
			_, err := PostTransaction(ctx, f.conn, tt.in)
			if !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
			if f.count(t, "transactions") != 0 || f.count(t, "splits") != 0 {
				t.Error("a rejected transaction left rows behind")
			}
			if f.counter(t) != before {
				t.Error("a rejected transaction bumped change_counter")
			}
		})
	}
}

func expenseWithDate(f *fixture, date string) TransactionInput {
	in := expense(f, 100)
	in.Date = date
	return in
}

func TestUnbalancedErrorCarriesTheSum(t *testing.T) {
	f := newFixture(t)
	_, err := PostTransaction(context.Background(), f.conn, TransactionInput{
		Date: "2026-10-20",
		Splits: []SplitInput{
			{AccountID: f.expenses, Amount: Amt(150)}, {AccountID: f.bank, Amount: Amt(-100)}},
	})
	if !errors.Is(err, ErrUnbalanced) {
		t.Fatal(err)
	}
	if got := err.Error(); got != "unbalanced_transaction remaining=-50 sum=50" {
		t.Errorf("Error() = %q", got)
	}
}

func TestForecastWithUnknownAmountIsAccepted(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	_, err := PostTransaction(ctx, f.conn, TransactionInput{
		Date: "2026-11-05", Status: StatusForecast, Description: "Electricity",
		Splits: []SplitInput{{AccountID: f.expenses}, {AccountID: f.bank}},
	})
	if err != nil {
		t.Fatal(err)
	}
	issues, err := CheckIntegrity(ctx, f.conn)
	if err != nil || len(issues) != 0 {
		t.Fatalf("issues = %v, %v", issues, err)
	}
}

func TestForecastWithKnownAmountsMustBalance(t *testing.T) {
	f := newFixture(t)
	_, err := PostTransaction(context.Background(), f.conn, TransactionInput{
		Date: "2026-11-05", Status: StatusForecast,
		Splits: []SplitInput{{AccountID: f.expenses, Amount: Amt(500), Estimated: true}, {AccountID: f.bank, Amount: Amt(-400)}},
	})
	if !errors.Is(err, ErrUnbalanced) {
		t.Fatalf("err = %v", err)
	}
}

func TestPostTransactionRollsBackWhenALaterStepFails(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	// Break the final step (the counter) so the transaction and its splits are already written
	// when the failure happens.
	if _, err := f.conn.Exec(`DELETE FROM meta WHERE key = 'change_counter'`); err != nil {
		t.Fatal(err)
	}
	if _, err := PostTransaction(ctx, f.conn, expense(f, 100)); err == nil {
		t.Fatal("expected failure")
	}
	if f.count(t, "transactions") != 0 || f.count(t, "splits") != 0 {
		t.Error("partial write survived a failed transaction")
	}
}

func TestCounterIncrementsPerTransaction(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	for i := range 3 {
		if _, err := PostTransaction(ctx, f.conn, expense(f, int64(100+i))); err != nil {
			t.Fatal(err)
		}
	}
	if got := f.counter(t); got != 3 {
		t.Errorf("change_counter = %d, want 3", got)
	}
}

func TestIntegrityOnHealthyLedger(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	for i := range 5 {
		if _, err := PostTransaction(ctx, f.conn, expense(f, int64(1000+i))); err != nil {
			t.Fatal(err)
		}
	}
	issues, err := CheckIntegrity(ctx, f.conn)
	if err != nil {
		t.Fatal(err)
	}
	if len(issues) != 0 {
		t.Errorf("healthy ledger reported %v", issues)
	}
}

func TestIntegrityDetectsCorruption(t *testing.T) {
	ctx := context.Background()

	// raw opens the same file with foreign keys off, to plant what the domain layer and the
	// schema would normally keep out.
	raw := func(t *testing.T, f *fixture) *sql.DB {
		t.Helper()
		c, err := sql.Open("sqlite", f.path+"?_pragma=foreign_keys(0)&_pragma=busy_timeout(5000)")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { c.Close() })
		return c
	}

	tests := []struct {
		name    string
		corrupt func(t *testing.T, f *fixture, c *sql.DB)
		want    string
	}{
		{"unbalanced posted transaction", func(t *testing.T, f *fixture, c *sql.DB) {
			c.Exec(`INSERT INTO transactions (date) VALUES ('2026-10-20')`)
			c.Exec(`INSERT INTO splits (transaction_id, account_id, amount, quantity) VALUES (1, ?, 100, 100), (1, ?, -90, -90)`, f.expenses, f.bank)
		}, IssueUnbalanced},
		{"transaction with one split", func(t *testing.T, f *fixture, c *sql.DB) {
			c.Exec(`INSERT INTO transactions (date) VALUES ('2026-10-20')`)
			c.Exec(`INSERT INTO splits (transaction_id, account_id, amount, quantity) VALUES (1, ?, 0, 0)`, f.bank)
		}, IssueTooFewSplits},
		{"transaction without splits", func(t *testing.T, f *fixture, c *sql.DB) {
			c.Exec(`INSERT INTO transactions (date) VALUES ('2026-10-20')`)
		}, IssueTooFewSplits},
		{"split on a placeholder", func(t *testing.T, f *fixture, c *sql.DB) {
			c.Exec(`INSERT INTO transactions (date) VALUES ('2026-10-20')`)
			c.Exec(`INSERT INTO splits (transaction_id, account_id, amount, quantity) VALUES (1, ?, 100, 100), (1, ?, -100, -100)`, f.assetRoot, f.expenses)
		}, IssueSplitOnPlaceholder},
		{"account turned placeholder after it got splits", func(t *testing.T, f *fixture, c *sql.DB) {
			c.Exec(`INSERT INTO transactions (date) VALUES ('2026-10-20')`)
			c.Exec(`INSERT INTO splits (transaction_id, account_id, amount, quantity) VALUES (1, ?, 100, 100), (1, ?, -100, -100)`, f.bank, f.expenses)
			c.Exec(`UPDATE accounts SET placeholder = 1 WHERE id = ?`, f.bank)
		}, IssueSplitOnPlaceholder},
		{"posted split without amount (trigger dropped)", func(t *testing.T, f *fixture, c *sql.DB) {
			c.Exec(`DROP TRIGGER splits_posted_amount_insert`)
			c.Exec(`INSERT INTO transactions (date) VALUES ('2026-10-20')`)
			c.Exec(`INSERT INTO splits (transaction_id, account_id, amount, quantity) VALUES (1, ?, NULL, 100), (1, ?, -100, -100)`, f.expenses, f.bank)
		}, IssuePostedWithoutAmount},
		{"split without transaction", func(t *testing.T, f *fixture, c *sql.DB) {
			c.Exec(`INSERT INTO splits (transaction_id, account_id, amount, quantity) VALUES (77, ?, 0, 0)`, f.bank)
		}, IssueOrphanSplit},
		{"split without account", func(t *testing.T, f *fixture, c *sql.DB) {
			c.Exec(`INSERT INTO transactions (date) VALUES ('2026-10-20')`)
			c.Exec(`INSERT INTO splits (transaction_id, account_id, amount, quantity) VALUES (1, 888, 0, 0), (1, ?, 0, 0)`, f.bank)
		}, IssueOrphanSplit},
		{"split tag without split", func(t *testing.T, f *fixture, c *sql.DB) {
			c.Exec(`INSERT INTO tags (name) VALUES ('food')`)
			c.Exec(`INSERT INTO split_tags (split_id, tag_id) VALUES (55, 1)`)
		}, IssueOrphanSplitTag},
		{"account with missing parent", func(t *testing.T, f *fixture, c *sql.DB) {
			c.Exec(`INSERT INTO accounts (parent_id, name, type) VALUES (999, 'Lost', 'asset')`)
		}, IssueOrphanAccount},
		{"tag with missing parent", func(t *testing.T, f *fixture, c *sql.DB) {
			c.Exec(`INSERT INTO tags (parent_id, name) VALUES (42, 'lost')`)
		}, IssueOrphanTag},
		{"split with two tags of one tree", func(t *testing.T, f *fixture, c *sql.DB) {
			c.Exec(`INSERT INTO tags (name) VALUES ('food')`)
			c.Exec(`INSERT INTO tags (parent_id, name) VALUES (1, 'market')`)
			c.Exec(`INSERT INTO transactions (date) VALUES ('2026-10-20')`)
			c.Exec(`INSERT INTO splits (transaction_id, account_id, amount, quantity) VALUES (1, ?, 5, 5), (1, ?, -5, -5)`, f.expenses, f.bank)
			c.Exec(`INSERT INTO split_tags (split_id, tag_id) VALUES (1, 1), (1, 2)`)
		}, IssueSplitTagsSameTree},
		{"transaction with missing payee", func(t *testing.T, f *fixture, c *sql.DB) {
			c.Exec(`INSERT INTO transactions (date, payee_id) VALUES ('2026-10-20', 31)`)
			c.Exec(`INSERT INTO splits (transaction_id, account_id, amount, quantity) VALUES (1, ?, 0, 0), (1, ?, 0, 0)`, f.bank, f.expenses)
		}, IssueOrphanPayee},
		{"transaction with missing import batch", func(t *testing.T, f *fixture, c *sql.DB) {
			c.Exec(`INSERT INTO transactions (date, import_batch_id) VALUES ('2026-10-20', 12)`)
			c.Exec(`INSERT INTO splits (transaction_id, account_id, amount, quantity) VALUES (1, ?, 0, 0), (1, ?, 0, 0)`, f.bank, f.expenses)
		}, IssueOrphanImportBatch},
		{"import line with missing transaction", func(t *testing.T, f *fixture, c *sql.DB) {
			c.Exec(`INSERT INTO import_batches (source, file_sha256, account_id) VALUES ('ofx', ?, ?)`, strings.Repeat("a", 64), f.bank)
			c.Exec(`INSERT INTO import_lines (batch_id, line_no, date, amount, fingerprint, outcome, transaction_id)
				VALUES (1, 1, '2026-10-20', -500, ?, 'created', 99)`, strings.Repeat("b", 64))
		}, IssueOrphanImportLine},
		{"import line with missing batch", func(t *testing.T, f *fixture, c *sql.DB) {
			c.Exec(`INSERT INTO import_lines (batch_id, line_no, date, amount, fingerprint, outcome)
				VALUES (7, 1, '2026-10-20', -500, ?, 'duplicate')`, strings.Repeat("b", 64))
		}, IssueOrphanImportLine},
		{"transaction of an undone import batch", func(t *testing.T, f *fixture, c *sql.DB) {
			c.Exec(`INSERT INTO import_batches (source, file_sha256, account_id, undone_at)
				VALUES ('ofx', ?, ?, '2026-10-22T10:00:00Z')`, strings.Repeat("a", 64), f.bank)
			c.Exec(`INSERT INTO transactions (date, import_batch_id) VALUES ('2026-10-20', 1)`)
			c.Exec(`INSERT INTO splits (transaction_id, account_id, amount, quantity) VALUES (1, ?, 0, 0), (1, ?, 0, 0)`, f.bank, f.expenses)
		}, IssueUndoneImportTransaction},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			tt.corrupt(t, f, raw(t, f))
			issues, err := CheckIntegrity(ctx, f.conn)
			if err != nil {
				t.Fatal(err)
			}
			found := false
			for _, i := range issues {
				if i.Code == tt.want {
					found = true
				}
			}
			if !found {
				t.Errorf("want an issue %s, got %v", tt.want, issues)
			}
		})
	}
}
