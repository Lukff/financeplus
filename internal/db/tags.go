package db

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// Tag is a row of tags. Tags form trees through ParentID; ColorSlot is set only on top-level tags.
type Tag struct {
	ID        int64
	ParentID  *int64
	Name      string
	ColorSlot *int
	Hidden    bool
}

// ListTags returns every tag of the ledger, ordered by name.
func ListTags(ctx context.Context, q Querier) ([]Tag, error) {
	rows, err := q.QueryContext(ctx,
		`SELECT id, parent_id, name, color_slot, hidden FROM tags ORDER BY name COLLATE NOCASE, id`)
	if err != nil {
		return nil, fmt.Errorf("list tags: %w", err)
	}
	defer rows.Close()
	var out []Tag
	for rows.Next() {
		var (
			t      Tag
			parent sql.NullInt64
			color  sql.NullInt64
		)
		if err := rows.Scan(&t.ID, &parent, &t.Name, &color, &t.Hidden); err != nil {
			return nil, err
		}
		if parent.Valid {
			p := parent.Int64
			t.ParentID = &p
		}
		if color.Valid {
			c := int(color.Int64)
			t.ColorSlot = &c
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// InsertTag adds a tag and returns its id.
func InsertTag(ctx context.Context, e Execer, t Tag) (int64, error) {
	res, err := e.ExecContext(ctx,
		`INSERT INTO tags (parent_id, name, color_slot, hidden) VALUES (?, ?, ?, ?)`,
		t.ParentID, t.Name, t.ColorSlot, t.Hidden)
	if err != nil {
		return 0, fmt.Errorf("insert tag: %w", err)
	}
	return res.LastInsertId()
}

// UpdateTag rewrites name, parent, color slot and hidden flag.
func UpdateTag(ctx context.Context, e Execer, t Tag) error {
	_, err := e.ExecContext(ctx,
		`UPDATE tags SET name = ?, parent_id = ?, color_slot = ?, hidden = ? WHERE id = ?`,
		t.Name, t.ParentID, t.ColorSlot, t.Hidden, t.ID)
	if err != nil {
		return fmt.Errorf("update tag: %w", err)
	}
	return nil
}

// DeleteTag removes a tag row; applied splits or children make the foreign keys refuse.
func DeleteTag(ctx context.Context, e Execer, id int64) error {
	if _, err := e.ExecContext(ctx, `DELETE FROM tags WHERE id = ?`, id); err != nil {
		return fmt.Errorf("delete tag: %w", err)
	}
	return nil
}

// DeleteSplitTagsOfTag detaches a tag from every split.
func DeleteSplitTagsOfTag(ctx context.Context, e Execer, tagID int64) error {
	if _, err := e.ExecContext(ctx, `DELETE FROM split_tags WHERE tag_id = ?`, tagID); err != nil {
		return fmt.Errorf("detach tag: %w", err)
	}
	return nil
}

// TagUsage returns, per tag id, the number of splits carrying it directly.
func TagUsage(ctx context.Context, q Querier) (map[int64]int, error) {
	rows, err := q.QueryContext(ctx, `SELECT tag_id, COUNT(*) FROM split_tags GROUP BY tag_id`)
	if err != nil {
		return nil, fmt.Errorf("tag usage: %w", err)
	}
	defer rows.Close()
	out := map[int64]int{}
	for rows.Next() {
		var id int64
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			return nil, err
		}
		out[id] = n
	}
	return out, rows.Err()
}

func idArgs(ids []int64) (string, []any) {
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	return strings.TrimSuffix(strings.Repeat("?,", len(ids)), ","), args
}

// CountSplitsWithBoth counts the splits that carry a tag of a and also a tag of b. Moving a
// subtree (a) into another tree (b) would leave those splits with two tags of one tree.
func CountSplitsWithBoth(ctx context.Context, q Querier, a, b []int64) (int, error) {
	if len(a) == 0 || len(b) == 0 {
		return 0, nil
	}
	ma, argsA := idArgs(a)
	mb, argsB := idArgs(b)
	var n int
	err := q.QueryRowContext(ctx,
		`SELECT COUNT(DISTINCT x.split_id) FROM split_tags x
		 JOIN split_tags y ON y.split_id = x.split_id
		 WHERE x.tag_id IN (`+ma+`) AND y.tag_id IN (`+mb+`)`, append(argsA, argsB...)...).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("count tree conflicts: %w", err)
	}
	return n, nil
}

// SplitExists reports whether a split id exists.
func SplitExists(ctx context.Context, q Querier, splitID int64) (bool, error) {
	var n int
	if err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM splits WHERE id = ?`, splitID).Scan(&n); err != nil {
		return false, fmt.Errorf("split exists: %w", err)
	}
	return n == 1, nil
}

// ReplaceSplitTags makes the given tags the only ones on the split. The caller validates them
// (internal/bookkeeping: they exist, at most one per tree).
func ReplaceSplitTags(ctx context.Context, e Execer, splitID int64, tagIDs []int64) error {
	if _, err := e.ExecContext(ctx, `DELETE FROM split_tags WHERE split_id = ?`, splitID); err != nil {
		return fmt.Errorf("clear split tags: %w", err)
	}
	for _, t := range tagIDs {
		if _, err := e.ExecContext(ctx,
			`INSERT INTO split_tags (split_id, tag_id) VALUES (?, ?)`, splitID, t); err != nil {
			return fmt.Errorf("insert split tag: %w", err)
		}
	}
	return nil
}

// SplitTagIDs returns the tag ids on a split, ordered.
func SplitTagIDs(ctx context.Context, q Querier, splitID int64) ([]int64, error) {
	rows, err := q.QueryContext(ctx, `SELECT tag_id FROM split_tags WHERE split_id = ? ORDER BY tag_id`, splitID)
	if err != nil {
		return nil, fmt.Errorf("split tags: %w", err)
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// TransactionTag is a tag applied to some split of a transaction.
type TransactionTag struct {
	TransactionID int64
	TagID         int64
}

// ListTransactionTags returns the distinct tags on the splits of the given transactions.
func ListTransactionTags(ctx context.Context, q Querier, txIDs []int64) ([]TransactionTag, error) {
	if len(txIDs) == 0 {
		return nil, nil
	}
	marks, args := idArgs(txIDs)
	rows, err := q.QueryContext(ctx,
		`SELECT DISTINCT s.transaction_id, st.tag_id
		 FROM splits s
		 JOIN split_tags st ON st.split_id = s.id
		 WHERE s.transaction_id IN (`+marks+`)`, args...)
	if err != nil {
		return nil, fmt.Errorf("list transaction tags: %w", err)
	}
	defer rows.Close()
	var out []TransactionTag
	for rows.Next() {
		var t TransactionTag
		if err := rows.Scan(&t.TransactionID, &t.TagID); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// untaggedSplit is a WHERE fragment over splits x: an Income/Expenses split of a posted
// transaction with no tag at all.
const untaggedSplit = `
	EXISTS (SELECT 1 FROM transactions tt WHERE tt.id = x.transaction_id AND tt.status = 'posted')
	AND EXISTS (SELECT 1 FROM accounts a WHERE a.id = x.account_id AND a.type IN ('income', 'expense'))
	AND x.amount IS NOT NULL
	AND NOT EXISTS (SELECT 1 FROM split_tags st WHERE st.split_id = x.id)`

// UntaggedItem is an Income/Expenses split without tags.
type UntaggedItem struct {
	TransactionID int64
	SplitID       int64
	Date          string
	Time          *string
	Description   string
	AccountID     int64
	AccountType   string // income | expense
	Amount        int64  // raw split amount, debit positive
}

// ListUntagged returns one page of untagged Income/Expenses splits of posted transactions, newest
// first, and the total count.
func ListUntagged(ctx context.Context, q Querier, limit, offset int) ([]UntaggedItem, int, error) {
	var total int
	if err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM splits x WHERE `+untaggedSplit).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count untagged: %w", err)
	}
	rows, err := q.QueryContext(ctx,
		`SELECT x.transaction_id, x.id, t.date, t.time, t.description, x.account_id, a.type, x.amount
		 FROM splits x
		 JOIN transactions t ON t.id = x.transaction_id
		 JOIN accounts a ON a.id = x.account_id
		 WHERE `+untaggedSplit+`
		 ORDER BY t.date DESC, t.time DESC, x.id DESC
		 LIMIT ? OFFSET ?`, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("list untagged: %w", err)
	}
	defer rows.Close()
	var out []UntaggedItem
	for rows.Next() {
		var (
			it UntaggedItem
			tm sql.NullString
		)
		if err := rows.Scan(&it.TransactionID, &it.SplitID, &it.Date, &tm, &it.Description,
			&it.AccountID, &it.AccountType, &it.Amount); err != nil {
			return nil, 0, err
		}
		if tm.Valid {
			s := tm.String
			it.Time = &s
		}
		out = append(out, it)
	}
	return out, total, rows.Err()
}
