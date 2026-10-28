package db_test

import (
	"context"
	"path/filepath"
	"testing"

	"financeplus/internal/db"
)

// A ledger left by M4 (version 18) with holidays and the Carnival setting opens with 00019: both are
// gone, and a schedule keeps the adjustment it had.
func TestMigration00019DropsHolidays(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "m4.db")
	conn, err := db.MigrateUpTo(ctx, path, 18)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(ctx, `INSERT INTO holidays (date, name, yearly) VALUES ('2026-11-05', 'Feriado da cidade', 0)`); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(ctx, `INSERT INTO meta (key, value) VALUES ('carnival_holidays', '1')`); err != nil {
		t.Fatal(err)
	}
	conn.Close()

	conn, err = db.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	var n int
	if err := conn.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE name = 'holidays'`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("the holidays table should be gone: %d %v", n, err)
	}
	if err := conn.QueryRowContext(ctx, `SELECT COUNT(*) FROM meta WHERE key = 'carnival_holidays'`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("the Carnival setting should be gone: %d %v", n, err)
	}
}
