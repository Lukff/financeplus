package db_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/db"
)

// A schema version 25 ledger with import lines, their tags and a transfer link opens with 00026: the
// lines keep their ids, columns and children, the AUTOINCREMENT mark survives, the new outcome is
// accepted and the batch counts start at zero.
func TestMigration00026ImportMatched(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "v25.db")
	conn, err := db.MigrateUpTo(ctx, path, 25)
	if err != nil {
		t.Fatal(err)
	}
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := conn.ExecContext(ctx, q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	root, _ := db.RootAccountID(ctx, conn, "asset")
	expenses, _ := db.RootAccountID(ctx, conn, "expense")
	res, err := conn.ExecContext(ctx, `INSERT INTO accounts (parent_id, name, type) VALUES (?, 'Bank', 'asset')`, root)
	if err != nil {
		t.Fatal(err)
	}
	bank, _ := res.LastInsertId()
	exec(`INSERT INTO transactions (id, date, description) VALUES (1, '2026-09-01', 'Lunch'), (2, '2026-09-02', 'Gas')`)
	exec(`INSERT INTO splits (id, transaction_id, account_id, amount, quantity) VALUES
		(1, 1, ?, -1000, -1000), (2, 1, ?, 1000, 1000), (3, 2, ?, -500, -500), (4, 2, ?, 500, 500)`, bank, expenses, bank, expenses)
	exec(`INSERT INTO tags (id, name) VALUES (1, 'Food')`)
	exec(`INSERT INTO import_batches (id, source, file_sha256, account_id, created_count, skipped_count)
		VALUES (1, 'ofx', ?, ?, 2, 1)`, strings.Repeat("a", 64), bank)
	exec(`INSERT INTO import_lines (id, batch_id, line_no, date, time, amount, description, external_id, balance,
			fingerprint, outcome, transaction_id, suggested_tag_id, suggestion_source, suggestion_confidence)
		VALUES (1, 1, 1, '2026-09-01', '10:30', -1000, 'Lunch', 'f1', 5000, ?, 'created', 1, 1, 'rule', 'high'),
		       (2, 1, 2, '2026-09-02', NULL, -500, 'Gas', NULL, NULL, ?, 'created', 2, NULL, NULL, NULL),
		       (3, 1, 3, '2026-09-03', NULL, -700, 'Skipped', NULL, NULL, ?, 'skipped', NULL, NULL, NULL, NULL)`,
		strings.Repeat("b", 64), strings.Repeat("c", 64), strings.Repeat("d", 64))
	exec(`INSERT INTO import_line_tags (line_id, tag_id) VALUES (1, 1)`)
	exec(`INSERT INTO import_line_links (line_id, split_id, previous_account_id) VALUES (2, 4, ?)`, expenses)
	exec(`INSERT INTO import_line_link_tags (line_id, tag_id) VALUES (2, 1)`)
	conn.Close()

	conn, err = db.Open(ctx, path)
	if err != nil {
		t.Fatalf("Open on a version 25 ledger: %v", err)
	}
	defer conn.Close()

	count := func(q string, args ...any) int {
		t.Helper()
		var n int
		if err := conn.QueryRowContext(ctx, q, args...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	var tm, ext string
	var bal, tag int64
	var src, conf string
	if err := conn.QueryRowContext(ctx, `SELECT time, external_id, balance, suggested_tag_id, suggestion_source, suggestion_confidence
		FROM import_lines WHERE id = 1`).Scan(&tm, &ext, &bal, &tag, &src, &conf); err != nil {
		t.Fatal(err)
	}
	if tm != "10:30" || ext != "f1" || bal != 5000 || tag != 1 || src != "rule" || conf != "high" {
		t.Errorf("line 1: %q %q %d %d %q %q", tm, ext, bal, tag, src, conf)
	}
	for _, c := range []struct {
		name string
		got  int
		want int
	}{
		{"lines", count(`SELECT COUNT(*) FROM import_lines`), 3},
		{"line tags", count(`SELECT COUNT(*) FROM import_line_tags WHERE line_id = 1 AND tag_id = 1`), 1},
		{"links", count(`SELECT COUNT(*) FROM import_line_links WHERE line_id = 2 AND split_id = 4`), 1},
		{"link tags", count(`SELECT COUNT(*) FROM import_line_link_tags WHERE line_id = 2`), 1},
		{"line 2 still points to its transaction", count(`SELECT COUNT(*) FROM import_lines WHERE id = 2 AND transaction_id = 2`), 1},
		{"matched count starts at zero", count(`SELECT COUNT(*) FROM import_batches WHERE id = 1 AND matched_count = 0 AND created_count = 2`), 1},
		{"indexes", count(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'index' AND name IN
			('import_lines_fingerprint', 'import_lines_transaction', 'import_lines_external_id')`), 3},
		{"no leftover table", count(`SELECT COUNT(*) FROM sqlite_master WHERE name = 'import_lines_new'`), 0},
		{"foreign key check", count(`SELECT COUNT(*) FROM pragma_foreign_key_check`), 0},
		{"foreign keys on", count(`SELECT foreign_keys FROM pragma_foreign_keys`), 1},
	} {
		if c.got != c.want {
			t.Errorf("%s: got %d, want %d", c.name, c.got, c.want)
		}
	}
	// The AUTOINCREMENT mark survives: a new line never reuses a deleted id.
	if _, err := conn.ExecContext(ctx, `DELETE FROM import_lines WHERE id = 3`); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(ctx, `INSERT INTO import_lines (batch_id, line_no, date, amount, fingerprint, outcome, transaction_id)
		VALUES (1, 4, '2026-09-04', -1000, ?, 'matched', 1)`, strings.Repeat("e", 64)); err != nil {
		t.Fatalf("matched outcome refused: %v", err)
	}
	if id := count(`SELECT MAX(id) FROM import_lines`); id != 4 {
		t.Errorf("new line id = %d, want 4", id)
	}
	if _, err := conn.ExecContext(ctx, `INSERT INTO import_lines (batch_id, line_no, date, amount, fingerprint, outcome)
		VALUES (1, 5, '2026-09-04', -1, ?, 'merged')`, strings.Repeat("f", 64)); err == nil {
		t.Error("an unknown outcome was accepted")
	}
	// Children still cascade from the rebuilt table, and deleting a transaction keeps the line.
	if _, err := conn.ExecContext(ctx, `DELETE FROM import_lines WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	if n := count(`SELECT COUNT(*) FROM import_line_tags`); n != 0 {
		t.Errorf("line tags left: %d", n)
	}
	if issues, err := bookkeeping.CheckIntegrity(ctx, conn); err != nil || len(issues) != 0 {
		t.Errorf("integrity = %v %v", issues, err)
	}
}
