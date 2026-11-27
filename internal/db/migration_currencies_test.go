package db_test

import (
	"context"
	"path/filepath"
	"testing"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/db"
)

func TestMigration00023Currencies(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "v22.db")
	conn, err := db.MigrateUpTo(ctx, path, 22)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(ctx, `INSERT OR REPLACE INTO meta (key, value) VALUES ('ledger_id', 'test-id'), ('display_name', 'Old'), ('change_counter', '1')`); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(ctx, `INSERT INTO accounts (parent_id, name, type, subtype) VALUES (1, 'Nubank', 'asset', 'bank')`); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(ctx, `
		INSERT INTO transactions (date, description, status) VALUES
			('2026-01-10', 'Almoço', 'posted'),
			('2026-02-10', 'Conta variável', 'forecast')`); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(ctx, `
		INSERT INTO splits (transaction_id, account_id, amount, currency) VALUES
			(1, 4, 2500, 'BRL'),
			(1, 6, -2500, 'BRL'),
			(2, 4, NULL, 'BRL'),
			(2, 6, NULL, 'BRL')`); err != nil {
		t.Fatal(err)
	}
	conn.Close()

	conn, err = db.Open(ctx, path)
	if err != nil {
		t.Fatalf("Open after migration 23: %v", err)
	}
	defer conn.Close()

	cur, err := db.LedgerCurrency(ctx, conn)
	if err != nil || cur != "BRL" {
		t.Fatalf("LedgerCurrency = %q, %v", cur, err)
	}
	acc, err := db.GetAccount(ctx, conn, 6)
	if err != nil || acc.Currency != "BRL" {
		t.Fatalf("GetAccount = %+v, %v", acc, err)
	}
	postedSplits, err := db.ListTransactionSplits(ctx, conn, 1)
	if err != nil || len(postedSplits) != 2 {
		t.Fatalf("posted splits = %+v, %v", postedSplits, err)
	}
	if *postedSplits[0].Quantity != 2500 || *postedSplits[1].Quantity != -2500 {
		t.Fatalf("posted quantities = %v, %v", *postedSplits[0].Quantity, *postedSplits[1].Quantity)
	}
	forecastSplits, err := db.ListTransactionSplits(ctx, conn, 2)
	if err != nil || len(forecastSplits) != 2 {
		t.Fatalf("forecast splits = %+v, %v", forecastSplits, err)
	}
	if forecastSplits[0].Quantity != nil || forecastSplits[1].Quantity != nil {
		t.Fatalf("forecast quantities should stay nil: %+v", forecastSplits)
	}

	// Posted split without quantity must be rejected by trigger.
	if _, err := conn.ExecContext(ctx, `INSERT INTO splits (transaction_id, account_id, amount, quantity) VALUES (1, 4, 100, NULL)`); err == nil {
		t.Fatal("expected trigger to reject posted split without quantity")
	}

	issues, err := bookkeeping.CheckIntegrity(ctx, conn)
	if err != nil || len(issues) != 0 {
		t.Fatalf("CheckIntegrity = %+v, %v", issues, err)
	}
}
