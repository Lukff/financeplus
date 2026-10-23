package db_test

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/db"
)

// A ledger left by the M2 schema (version 9) with tag groups, a category rule and splits carrying
// two tags of one tree opens with 00010: groups and categories are gone, each owner keeps one tag
// per tree (the deepest, then the lowest id), ids and the AUTOINCREMENT high-water mark survive.
func TestMigration00010TagsOnly(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "m2.db")
	conn, err := db.MigrateUpTo(ctx, path, 9)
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
	assets, _ := res.LastInsertId()
	// Groups: 1 is the seeded Category (exclusive); 2 Project (not exclusive); 3 Who (exclusive).
	exec(`INSERT INTO tag_groups (id, name, kind, exclusive) VALUES (2, 'Project', 'custom', 0), (3, 'Who', 'custom', 1)`)
	exec(`INSERT INTO tags (id, group_id, parent_id, name, color_slot) VALUES
		(1, 1, NULL, 'Food', 1), (2, 1, 1, 'Market', NULL), (3, 1, 2, 'Organic', NULL), (4, 1, NULL, 'Home', 2),
		(5, 2, NULL, 'Trip', NULL), (6, 2, 5, 'Rio', NULL), (7, 2, 5, 'Beach', NULL), (8, 2, NULL, 'food', NULL),
		(9, 3, NULL, 'Me', NULL), (10, 1, NULL, 'Temp', 3)`)
	// A deleted tag: its id must never come back.
	exec(`DELETE FROM tags WHERE id = 10`)
	exec(`INSERT INTO transactions (id, date, description) VALUES (1, '2026-09-01', 'Trip lunch'), (2, '2026-09-02', 'Beach')`)
	exec(`INSERT INTO splits (id, transaction_id, account_id, amount) VALUES
		(1, 1, ?, -1000), (2, 1, ?, 1000), (3, 2, ?, -500), (4, 2, ?, 500)`, assets, expenses, assets, expenses)
	// Split 2: one category tag, Trip and Rio of one non-exclusive tree, food of another, Me.
	// Split 4: Rio and Beach (siblings, same depth).
	exec(`INSERT INTO split_tags (split_id, tag_id, group_id, exclusive_group) VALUES
		(2, 3, 1, 1), (2, 5, 2, 0), (2, 6, 2, 0), (2, 8, 2, 0), (2, 9, 3, 1), (4, 6, 2, 0), (4, 7, 2, 0)`)
	// Rules: one with a category and two other tags of one tree; one whose category was deleted.
	exec(`INSERT INTO categorization_rules (id, name, priority, description_op, description_value, category_tag_id)
		VALUES (1, 'Trip', 1, 'contains', 'trip', 1), (2, 'Broken', 2, 'contains', 'x', 99)`)
	exec(`INSERT INTO categorization_rule_tags (rule_id, tag_id) VALUES (1, 5), (1, 6)`)
	// Import records with two tags of one tree.
	exec(`INSERT INTO import_batches (id, source, file_sha256, account_id) VALUES (1, 'ofx', ?, ?)`, strings.Repeat("a", 64), assets)
	exec(`INSERT INTO import_lines (id, batch_id, line_no, date, amount, fingerprint, outcome, transaction_id, suggested_tag_id)
		VALUES (1, 1, 1, '2026-09-01', -1000, ?, 'created', 1, 4), (2, 1, 2, '2026-09-02', -500, ?, 'created', 2, NULL)`,
		strings.Repeat("b", 64), strings.Repeat("c", 64))
	exec(`INSERT INTO import_line_tags (line_id, tag_id) VALUES (1, 5), (1, 6), (1, 3)`)
	exec(`INSERT INTO import_line_links (line_id, split_id, previous_account_id) VALUES (2, 4, ?)`, expenses)
	exec(`INSERT INTO import_line_link_tags (line_id, tag_id) VALUES (2, 1), (2, 2)`)
	conn.Close()

	conn, err = db.Open(ctx, path)
	if err != nil {
		t.Fatalf("Open on a version 9 ledger: %v", err)
	}
	defer conn.Close()

	ids := func(q string, args ...any) string {
		t.Helper()
		rows, err := conn.QueryContext(ctx, q, args...)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var out []int64
		for rows.Next() {
			var id int64
			rows.Scan(&id)
			out = append(out, id)
		}
		return fmt.Sprint(out)
	}
	for _, c := range []struct{ name, got, want string }{
		{"split 2: deepest of each tree kept", ids(`SELECT tag_id FROM split_tags WHERE split_id = 2 ORDER BY tag_id`), "[3 6 8 9]"},
		{"split 4: same depth keeps the lower id", ids(`SELECT tag_id FROM split_tags WHERE split_id = 4 ORDER BY tag_id`), "[6]"},
		{"rule 1: category joined the tags, one per tree", ids(`SELECT tag_id FROM categorization_rule_tags WHERE rule_id = 1 ORDER BY tag_id`), "[1 6]"},
		{"rule 2: the deleted category stays, so the rule stays broken", ids(`SELECT tag_id FROM categorization_rule_tags WHERE rule_id = 2`), "[99]"},
		{"import line tags", ids(`SELECT tag_id FROM import_line_tags WHERE line_id = 1 ORDER BY tag_id`), "[3 6]"},
		{"import link tags", ids(`SELECT tag_id FROM import_line_link_tags WHERE line_id = 2`), "[2]"},
		{"suggestion kept", ids(`SELECT suggested_tag_id FROM import_lines WHERE id = 1`), "[4]"},
		{"tags and parents kept", ids(`SELECT COALESCE(parent_id, 0) FROM tags ORDER BY id`), "[0 1 2 0 0 5 5 0 0]"},
	} {
		if c.got != c.want {
			t.Errorf("%s: got %s, want %s", c.name, c.got, c.want)
		}
	}
	var name string
	conn.QueryRowContext(ctx, `SELECT name FROM tags WHERE id = 8`).Scan(&name)
	if name != "food (Project)" {
		t.Errorf("duplicate top-level name = %q", name)
	}
	var n int
	conn.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE name = 'tag_groups'`).Scan(&n)
	if n != 0 {
		t.Error("tag_groups still exists")
	}
	for table, col := range map[string]string{"tags": "group_id", "split_tags": "group_id", "categorization_rules": "category_tag_id"} {
		var c int
		conn.QueryRowContext(ctx, `SELECT COUNT(*) FROM pragma_table_info(?) WHERE name = ?`, table, col).Scan(&c)
		if c != 0 {
			t.Errorf("%s.%s still exists", table, col)
		}
	}
	// Foreign keys are back on and hold; the ledger passes the integrity check.
	var fk int
	conn.QueryRowContext(ctx, `PRAGMA foreign_keys`).Scan(&fk)
	if fk != 1 {
		t.Error("foreign keys left off")
	}
	if got := ids(`SELECT 1 FROM pragma_foreign_key_check`); got != "[]" {
		t.Errorf("foreign key check = %s", got)
	}
	if issues, err := bookkeeping.CheckIntegrity(ctx, conn); err != nil || len(issues) != 0 {
		t.Errorf("integrity = %v %v", issues, err)
	}
	// The tables work for the domain: a new tag never reuses the deleted id 10, the foreign keys of
	// split_tags and tags still refuse, and the tree rule is enforced.
	id, err := bookkeeping.CreateTag(ctx, conn, bookkeeping.NewTag{Name: "New"})
	if err != nil || id <= 10 {
		t.Errorf("new tag id = %d, %v", id, err)
	}
	if _, err := conn.ExecContext(ctx, `DELETE FROM tags WHERE id = 3`); err == nil {
		t.Error("deleted a tag in use")
	}
	if _, err := conn.ExecContext(ctx, `INSERT INTO split_tags (split_id, tag_id) VALUES (2, 999)`); err == nil {
		t.Error("split tag of a missing tag accepted")
	}
	if err := bookkeeping.ReplaceSplitTags(ctx, conn, 4, []int64{6, 7}); err == nil {
		t.Error("two tags of one tree accepted after the migration")
	}
	rules, err := bookkeeping.ListRules(ctx, conn)
	if err != nil || len(rules) != 2 {
		t.Fatalf("rules = %+v %v", rules, err)
	}
	problems := rules[1].Problems
	if len(rules[0].Problems) != 0 || len(problems) != 1 || problems[0] != "tag_missing" {
		t.Errorf("rule problems = %v / %v", rules[0].Problems, problems)
	}
	var seq sql.NullInt64
	conn.QueryRowContext(ctx, `SELECT seq FROM sqlite_sequence WHERE name = 'tags'`).Scan(&seq)
	if !seq.Valid || seq.Int64 < 11 {
		t.Errorf("tags sequence = %v", seq)
	}
}
