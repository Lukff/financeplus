package db

import (
	"context"
	"testing"
)

// The schema is the second line of defense: each case here is something the domain layer should
// never send, and the database must still refuse.
func TestSchemaConstraints(t *testing.T) {
	ctx := context.Background()

	// Shared fixtures, created through the same SQL a repository would use.
	setup := func(t *testing.T) (conn DBTX, ids map[string]int64) {
		t.Helper()
		c, _ := newLedger(t)
		ids = map[string]int64{}
		exec := func(name, q string, args ...any) {
			res, err := c.ExecContext(ctx, q, args...)
			if err != nil {
				t.Fatalf("setup %s: %v", name, err)
			}
			ids[name], _ = res.LastInsertId()
		}
		expenses, _ := RootAccountID(ctx, c, "expense")
		assets, _ := RootAccountID(ctx, c, "asset")
		ids["expenses"], ids["assets"] = expenses, assets
		exec("bank", `INSERT INTO accounts (parent_id, name, type) VALUES (?, 'Bank', 'asset')`, assets)
		exec("posted", `INSERT INTO transactions (date, status) VALUES ('2026-10-20', 'posted')`)
		exec("forecast", `INSERT INTO transactions (date, status) VALUES ('2026-10-21', 'forecast')`)
		exec("split", `INSERT INTO splits (transaction_id, account_id, amount) VALUES (?, ?, 1000)`, ids["posted"], ids["bank"])
		var cat int64
		c.QueryRowContext(ctx, `SELECT id FROM tag_groups WHERE kind = 'category'`).Scan(&cat)
		ids["category"] = cat
		exec("custom", `INSERT INTO tag_groups (name, kind, exclusive) VALUES ('Project', 'custom', 0)`)
		exec("food", `INSERT INTO tags (group_id, name, color_slot) VALUES (?, 'food', 2)`, cat)
		exec("rent", `INSERT INTO tags (group_id, name, color_slot) VALUES (?, 'rent', 1)`, cat)
		exec("trip", `INSERT INTO tags (group_id, name) VALUES (?, 'trip')`, ids["custom"])
		exec("st", `INSERT INTO split_tags (split_id, tag_id, group_id, exclusive_group) VALUES (?, ?, ?, 1)`,
			ids["split"], ids["food"], cat)
		return c, ids
	}

	rejected := []struct {
		name string
		sql  string
		args func(ids map[string]int64) []any
	}{
		{"invalid calendar date", `INSERT INTO transactions (date) VALUES ('2026-02-30')`, nil},
		{"garbage date", `INSERT INTO transactions (date) VALUES ('abc')`, nil},
		{"date with time part", `INSERT INTO transactions (date) VALUES ('2026-02-10 10:00')`, nil},
		{"invalid time", `INSERT INTO transactions (date, time) VALUES ('2026-02-10', '25:00')`, nil},
		{"time with seconds", `INSERT INTO transactions (date, time) VALUES ('2026-02-10', '08:12:30')`, nil},
		{"invalid status", `INSERT INTO transactions (date, status) VALUES ('2026-02-10', 'draft')`, nil},
		{"blank account name", `INSERT INTO accounts (name, type) VALUES ('   ', 'asset')`, nil},
		{"invalid account type", `INSERT INTO accounts (name, type) VALUES ('X', 'cash')`, nil},
		{"closing day out of range", `INSERT INTO accounts (name, type, closing_day) VALUES ('X', 'asset', 32)`, nil},
		{"duplicate sibling name, any case", `INSERT INTO accounts (parent_id, name, type) VALUES (?, 'BANK', 'asset')`,
			func(ids map[string]int64) []any { return []any{ids["assets"]} }},
		{"duplicate root", `INSERT INTO accounts (name, type) VALUES ('assets', 'asset')`, nil},
		{"blank payee", `INSERT INTO payees (name) VALUES (' ')`, nil},
		{"blank currency", `INSERT INTO splits (transaction_id, account_id, amount, currency) VALUES (?, ?, 1, '')`,
			func(ids map[string]int64) []any { return []any{ids["posted"], ids["bank"]} }},
		{"split on missing account", `INSERT INTO splits (transaction_id, account_id, amount) VALUES (?, 9999, 1)`,
			func(ids map[string]int64) []any { return []any{ids["posted"]} }},
		{"split on missing transaction", `INSERT INTO splits (transaction_id, account_id, amount) VALUES (9999, ?, 1)`,
			func(ids map[string]int64) []any { return []any{ids["bank"]} }},
		{"posted split without amount", `INSERT INTO splits (transaction_id, account_id, amount) VALUES (?, ?, NULL)`,
			func(ids map[string]int64) []any { return []any{ids["posted"], ids["bank"]} }},
		{"estimated flag without amount", `INSERT INTO splits (transaction_id, account_id, amount, amount_estimated) VALUES (?, ?, NULL, 1)`,
			func(ids map[string]int64) []any { return []any{ids["forecast"], ids["bank"]} }},
		{"reconciled without date", `UPDATE splits SET reconcile_state = 'reconciled' WHERE id = ?`,
			func(ids map[string]int64) []any { return []any{ids["split"]} }},
		{"null out amount of posted split", `UPDATE splits SET amount = NULL WHERE id = ?`,
			func(ids map[string]int64) []any { return []any{ids["split"]} }},
		{"delete account with splits (RESTRICT)", `DELETE FROM accounts WHERE id = ?`,
			func(ids map[string]int64) []any { return []any{ids["bank"]} }},
		{"delete account with children (RESTRICT)", `DELETE FROM accounts WHERE id = ?`,
			func(ids map[string]int64) []any { return []any{ids["assets"]} }},
		{"color slot out of range", `INSERT INTO tags (group_id, name, color_slot) VALUES (?, 'x', 9)`,
			func(ids map[string]int64) []any { return []any{ids["category"]} }},
		{"child tag with color slot", `INSERT INTO tags (group_id, parent_id, name, color_slot) VALUES (?, ?, 'x', 3)`,
			func(ids map[string]int64) []any { return []any{ids["category"], ids["food"]} }},
		{"child tag in another group", `INSERT INTO tags (group_id, parent_id, name) VALUES (?, ?, 'x')`,
			func(ids map[string]int64) []any { return []any{ids["custom"], ids["food"]} }},
		{"duplicate sibling tag", `INSERT INTO tags (group_id, name) VALUES (?, 'FOOD')`,
			func(ids map[string]int64) []any { return []any{ids["category"]} }},
		{"second category group", `INSERT INTO tag_groups (name, kind, exclusive) VALUES ('Other', 'category', 1)`, nil},
		{"non-exclusive category group", `UPDATE tag_groups SET exclusive = 0 WHERE kind = 'category'`, nil},
		{"two tags of an exclusive group on one split",
			`INSERT INTO split_tags (split_id, tag_id, group_id, exclusive_group) VALUES (?, ?, ?, 1)`,
			func(ids map[string]int64) []any { return []any{ids["split"], ids["rent"], ids["category"]} }},
		{"split tag with wrong group", `INSERT INTO split_tags (split_id, tag_id, group_id, exclusive_group) VALUES (?, ?, ?, 0)`,
			func(ids map[string]int64) []any { return []any{ids["split"], ids["trip"], ids["category"]} }},
		{"delete tag in use (RESTRICT)", `DELETE FROM tags WHERE id = ?`,
			func(ids map[string]int64) []any { return []any{ids["food"]} }},
		{"promote forecast with null amount to posted", `UPDATE transactions SET status = 'posted' WHERE id = ?`,
			func(ids map[string]int64) []any { return []any{ids["forecast"]} }},
	}

	for _, tt := range rejected {
		t.Run("rejects "+tt.name, func(t *testing.T) {
			conn, ids := setup(t)
			if tt.name == "promote forecast with null amount to posted" {
				if _, err := conn.ExecContext(ctx,
					`INSERT INTO splits (transaction_id, account_id, amount) VALUES (?, ?, NULL)`,
					ids["forecast"], ids["bank"]); err != nil {
					t.Fatalf("forecast split with NULL amount should be accepted: %v", err)
				}
			}
			var args []any
			if tt.args != nil {
				args = tt.args(ids)
			}
			if _, err := conn.ExecContext(ctx, tt.sql, args...); err == nil {
				t.Fatal("statement was accepted, want a constraint failure")
			}
		})
	}

	accepted := []struct {
		name string
		sql  string
		args func(ids map[string]int64) []any
	}{
		{"valid HH:MM time", `INSERT INTO transactions (date, time) VALUES ('2026-02-10', '08:12')`, nil},
		{"leap day", `INSERT INTO transactions (date) VALUES ('2028-02-29')`, nil},
		{"forecast split without amount", `INSERT INTO splits (transaction_id, account_id, amount) VALUES (?, ?, NULL)`,
			func(ids map[string]int64) []any { return []any{ids["forecast"], ids["bank"]} }},
		{"same name under different parents", `INSERT INTO accounts (parent_id, name, type) VALUES (?, 'Bank', 'expense')`,
			func(ids map[string]int64) []any { return []any{ids["expenses"]} }},
		{"child tag of its parent's group", `INSERT INTO tags (group_id, parent_id, name) VALUES (?, ?, 'market')`,
			func(ids map[string]int64) []any { return []any{ids["category"], ids["food"]} }},
		{"several tags of a non-exclusive group on one split",
			`INSERT INTO split_tags (split_id, tag_id, group_id, exclusive_group) VALUES (?, ?, ?, 0)`,
			func(ids map[string]int64) []any { return []any{ids["split"], ids["trip"], ids["custom"]} }},
		{"reconciled with date", `UPDATE splits SET reconcile_state = 'reconciled', reconcile_date = '2026-10-31' WHERE id = ?`,
			func(ids map[string]int64) []any { return []any{ids["split"]} }},
		{"deleting a transaction removes its splits", `DELETE FROM transactions WHERE id = ?`,
			func(ids map[string]int64) []any { return []any{ids["posted"]} }},
	}

	for _, tt := range accepted {
		t.Run("accepts "+tt.name, func(t *testing.T) {
			conn, ids := setup(t)
			var args []any
			if tt.args != nil {
				args = tt.args(ids)
			}
			if _, err := conn.ExecContext(ctx, tt.sql, args...); err != nil {
				t.Fatalf("statement rejected: %v", err)
			}
		})
	}
}
