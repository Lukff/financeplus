package db_test

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/db"
	"financeplus/internal/db/dbtest"
)

const baseline = 100

// tableRows counts the rows of every table of the ledger, goose's and SQLite's own aside.
func tableRows(t *testing.T, conn *sql.DB) map[string]int {
	t.Helper()
	rows, err := conn.Query(`SELECT name FROM sqlite_master
		WHERE type = 'table' AND name NOT LIKE 'sqlite_%' AND name <> 'goose_db_version'`)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		names = append(names, name)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	rows.Close()
	counts := map[string]int{}
	for _, name := range names {
		var n int
		if err := conn.QueryRow(fmt.Sprintf(`SELECT COUNT(*) FROM %q`, name)).Scan(&n); err != nil {
			t.Fatal(err)
		}
		counts[name] = n
	}
	return counts
}

func checkSound(t *testing.T, conn *sql.DB) {
	t.Helper()
	issues, err := bookkeeping.CheckIntegrity(context.Background(), conn)
	if err != nil || len(issues) > 0 {
		t.Errorf("integrity: %v %v", issues, err)
	}
	var n int
	if err := conn.QueryRow(`SELECT COUNT(*) FROM pragma_foreign_key_check`).Scan(&n); err != nil || n != 0 {
		t.Errorf("foreign key violations: %d %v", n, err)
	}
}

// checkReadable reads the fixture back through the repositories, as the app would.
func checkReadable(t *testing.T, conn *sql.DB) {
	t.Helper()
	ctx := context.Background()
	account, err := db.GetAccount(ctx, conn, 11)
	if err != nil || account.Currency != "USD" {
		t.Errorf("foreign account = %+v %v", account, err)
	}
	if payees, err := db.ListPayees(ctx, conn); err != nil || len(payees) != 1 {
		t.Errorf("payees = %v %v", payees, err)
	}
	if tags, err := db.ListTags(ctx, conn); err != nil || len(tags) != 2 {
		t.Errorf("tags = %v %v", tags, err)
	}
	if rules, err := db.ListRules(ctx, conn); err != nil || len(rules) != 1 || !slices.Equal(rules[0].TagIDs, []int64{2}) {
		t.Errorf("rules = %+v %v", rules, err)
	}
	if splits, err := db.ListTransactionSplits(ctx, conn, 1); err != nil || len(splits) != 2 {
		t.Errorf("splits = %v %v", splits, err)
	}
	if ok, err := db.SplitExists(ctx, conn, 1); err != nil || !ok {
		t.Errorf("split 1 exists = %v %v", ok, err)
	}
	if ids, err := db.TransferAccountIDs(ctx, conn); err != nil || !ids[10] {
		t.Errorf("transfer accounts = %v %v", ids, err)
	}
	if ids, err := db.AllIDs(ctx, conn, "tags"); err != nil || len(ids) != 2 {
		t.Errorf("tag ids = %v %v", ids, err)
	}
	if _, err := db.InsertTag(ctx, conn, db.Tag{Name: "Nova"}); err != nil {
		t.Errorf("writing after migration: %v", err)
	}
}

// A ledger of the first release, full of data, opens in every later version with nothing lost.
func TestBaselineDataSurvivesLaterMigrations(t *testing.T) {
	ctx := context.Background()
	data, err := os.ReadFile(filepath.Join("testdata", "baseline_data.sql"))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "ledger.db")
	old, err := db.MigrateUpTo(ctx, path, baseline)
	if err != nil {
		t.Fatal(err)
	}
	defer old.Close()
	if _, err := old.ExecContext(ctx, "BEGIN;\n"+string(data)+"\nCOMMIT;"); err != nil {
		t.Fatalf("fixture: %v", err)
	}
	before := tableRows(t, old)
	for name, n := range before {
		if n == 0 {
			t.Errorf("table %s has no rows in the fixture", name)
		}
	}
	checkSound(t, old)
	old.Close()

	// The migrations the app ships today, then one more that a later version would add.
	dbtest.NewerApp(t)
	conn, err := db.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	after := tableRows(t, conn)
	for name, n := range before {
		if after[name] < n {
			t.Errorf("table %s: %d rows before, %d after", name, n, after[name])
		}
	}
	checkSound(t, conn)
	checkReadable(t, conn)
}

// Ledgers of development builds are refused with their own error and left as they were.
func TestPreReleaseLedgerIsRefused(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "dev.db")
	conn, err := db.Create(ctx, path, "Teste")
	if err != nil {
		t.Fatal(err)
	}
	conn.Close()
	dbtest.MakePreRelease(t, path)
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := db.Inspect(ctx, path); !errors.Is(err, db.ErrPreReleaseLedger) {
		t.Errorf("Inspect = %v, want ErrPreReleaseLedger", err)
	}
	if opened, err := db.Open(ctx, path); !errors.Is(err, db.ErrPreReleaseLedger) {
		t.Errorf("Open = %v, want ErrPreReleaseLedger", err)
		if err == nil {
			opened.Close()
		}
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Error("the refused ledger was changed")
	}
}
