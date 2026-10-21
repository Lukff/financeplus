package db

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// Tag group kinds.
const (
	TagGroupCategory = "category"
	TagGroupCustom   = "custom"
)

// TagGroup is a row of tag_groups.
type TagGroup struct {
	ID        int64
	Name      string
	Kind      string // category | custom
	Exclusive bool
	SortOrder int
}

// Tag is a row of tags. ColorSlot is set only on top-level tags.
type Tag struct {
	ID        int64
	GroupID   int64
	ParentID  *int64
	Name      string
	ColorSlot *int
	Hidden    bool
}

// SplitTagRow is a tag attached to a split; GroupID and Exclusive are copied from the tag and
// its group so the partial unique index can enforce exclusivity.
type SplitTagRow struct {
	TagID     int64
	GroupID   int64
	Exclusive bool
}

// ListTagGroups returns all tag groups ordered for display.
func ListTagGroups(ctx context.Context, q Querier) ([]TagGroup, error) {
	rows, err := q.QueryContext(ctx,
		`SELECT id, name, kind, exclusive, sort_order FROM tag_groups ORDER BY sort_order, id`)
	if err != nil {
		return nil, fmt.Errorf("list tag groups: %w", err)
	}
	defer rows.Close()
	var out []TagGroup
	for rows.Next() {
		var g TagGroup
		if err := rows.Scan(&g.ID, &g.Name, &g.Kind, &g.Exclusive, &g.SortOrder); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// GetTagGroup returns one group; a missing id returns an error wrapping sql.ErrNoRows.
func GetTagGroup(ctx context.Context, q Querier, id int64) (TagGroup, error) {
	var g TagGroup
	err := q.QueryRowContext(ctx,
		`SELECT id, name, kind, exclusive, sort_order FROM tag_groups WHERE id = ?`, id).
		Scan(&g.ID, &g.Name, &g.Kind, &g.Exclusive, &g.SortOrder)
	if err != nil {
		return TagGroup{}, fmt.Errorf("get tag group %d: %w", id, err)
	}
	return g, nil
}

// InsertTagGroup adds a custom group after the existing ones and returns its id.
func InsertTagGroup(ctx context.Context, e Execer, name string, exclusive bool) (int64, error) {
	res, err := e.ExecContext(ctx,
		`INSERT INTO tag_groups (name, kind, exclusive, sort_order)
		 VALUES (?, 'custom', ?, (SELECT COALESCE(MAX(sort_order), 0) + 1 FROM tag_groups))`,
		name, exclusive)
	if err != nil {
		return 0, fmt.Errorf("insert tag group: %w", err)
	}
	return res.LastInsertId()
}

// RenameTagGroup changes a group's name.
func RenameTagGroup(ctx context.Context, e Execer, id int64, name string) error {
	if _, err := e.ExecContext(ctx, `UPDATE tag_groups SET name = ? WHERE id = ?`, name, id); err != nil {
		return fmt.Errorf("rename tag group: %w", err)
	}
	return nil
}

// SetTagGroupExclusive changes the flag and keeps split_tags.exclusive_group in sync. The caller
// must have checked for conflicts first when turning it on (the partial unique index would
// refuse them anyway).
func SetTagGroupExclusive(ctx context.Context, e Execer, id int64, exclusive bool) error {
	if _, err := e.ExecContext(ctx,
		`UPDATE split_tags SET exclusive_group = ? WHERE group_id = ?`, exclusive, id); err != nil {
		return fmt.Errorf("sync split tags: %w", err)
	}
	if _, err := e.ExecContext(ctx, `UPDATE tag_groups SET exclusive = ? WHERE id = ?`, exclusive, id); err != nil {
		return fmt.Errorf("set tag group exclusive: %w", err)
	}
	return nil
}

// CountExclusivityConflicts counts splits carrying more than one tag of the group.
func CountExclusivityConflicts(ctx context.Context, q Querier, groupID int64) (int, error) {
	var n int
	err := q.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM (SELECT split_id FROM split_tags WHERE group_id = ?
		                       GROUP BY split_id HAVING COUNT(*) > 1)`, groupID).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("count conflicts: %w", err)
	}
	return n, nil
}

// DeleteTagGroup removes a group; tags still in it make the foreign key refuse (RESTRICT).
func DeleteTagGroup(ctx context.Context, e Execer, id int64) error {
	if _, err := e.ExecContext(ctx, `DELETE FROM tag_groups WHERE id = ?`, id); err != nil {
		return fmt.Errorf("delete tag group: %w", err)
	}
	return nil
}

// ListTags returns every tag of the ledger, ordered by group, then name.
func ListTags(ctx context.Context, q Querier) ([]Tag, error) {
	rows, err := q.QueryContext(ctx,
		`SELECT id, group_id, parent_id, name, color_slot, hidden FROM tags
		 ORDER BY group_id, name COLLATE NOCASE, id`)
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
		if err := rows.Scan(&t.ID, &t.GroupID, &parent, &t.Name, &color, &t.Hidden); err != nil {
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
		`INSERT INTO tags (group_id, parent_id, name, color_slot, hidden) VALUES (?, ?, ?, ?, ?)`,
		t.GroupID, t.ParentID, t.Name, t.ColorSlot, t.Hidden)
	if err != nil {
		return 0, fmt.Errorf("insert tag: %w", err)
	}
	return res.LastInsertId()
}

// UpdateTag rewrites name, parent, color slot and hidden flag (the group never changes).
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

// SplitExists reports whether a split id exists.
func SplitExists(ctx context.Context, q Querier, splitID int64) (bool, error) {
	var n int
	if err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM splits WHERE id = ?`, splitID).Scan(&n); err != nil {
		return false, fmt.Errorf("split exists: %w", err)
	}
	return n == 1, nil
}

// ReplaceSplitTags makes the given tags the only ones on the split.
func ReplaceSplitTags(ctx context.Context, e Execer, splitID int64, tags []SplitTagRow) error {
	if _, err := e.ExecContext(ctx, `DELETE FROM split_tags WHERE split_id = ?`, splitID); err != nil {
		return fmt.Errorf("clear split tags: %w", err)
	}
	for _, t := range tags {
		if _, err := e.ExecContext(ctx,
			`INSERT INTO split_tags (split_id, tag_id, group_id, exclusive_group) VALUES (?, ?, ?, ?)`,
			splitID, t.TagID, t.GroupID, t.Exclusive); err != nil {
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
	GroupID       int64
	GroupKind     string
}

// ListTransactionTags returns the distinct tags on the splits of the given transactions.
func ListTransactionTags(ctx context.Context, q Querier, txIDs []int64) ([]TransactionTag, error) {
	if len(txIDs) == 0 {
		return nil, nil
	}
	marks := strings.TrimSuffix(strings.Repeat("?,", len(txIDs)), ",")
	args := make([]any, len(txIDs))
	for i, id := range txIDs {
		args[i] = id
	}
	rows, err := q.QueryContext(ctx,
		`SELECT DISTINCT s.transaction_id, st.tag_id, st.group_id, g.kind
		 FROM splits s
		 JOIN split_tags st ON st.split_id = s.id
		 JOIN tag_groups g ON g.id = st.group_id
		 WHERE s.transaction_id IN (`+marks+`)`, args...)
	if err != nil {
		return nil, fmt.Errorf("list transaction tags: %w", err)
	}
	defer rows.Close()
	var out []TransactionTag
	for rows.Next() {
		var t TransactionTag
		if err := rows.Scan(&t.TransactionID, &t.TagID, &t.GroupID, &t.GroupKind); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// uncategorizedSplit is a WHERE fragment over splits x: an Income/Expenses split of a posted
// transaction with no tag from the Category group.
const uncategorizedSplit = `
	EXISTS (SELECT 1 FROM transactions tt WHERE tt.id = x.transaction_id AND tt.status = 'posted')
	AND EXISTS (SELECT 1 FROM accounts a WHERE a.id = x.account_id AND a.type IN ('income', 'expense'))
	AND x.amount IS NOT NULL
	AND NOT EXISTS (SELECT 1 FROM split_tags st JOIN tag_groups g ON g.id = st.group_id
	                WHERE st.split_id = x.id AND g.kind = 'category')`

// UncategorizedItem is an Income/Expenses split without a category.
type UncategorizedItem struct {
	TransactionID int64
	SplitID       int64
	Date          string
	Time          *string
	Description   string
	AccountID     int64
	AccountType   string // income | expense
	Amount        int64  // raw split amount, debit positive
}

// ListUncategorized returns one page of uncategorized Income/Expenses splits of posted
// transactions, newest first, and the total count.
func ListUncategorized(ctx context.Context, q Querier, limit, offset int) ([]UncategorizedItem, int, error) {
	var total int
	if err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM splits x WHERE `+uncategorizedSplit).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count uncategorized: %w", err)
	}
	rows, err := q.QueryContext(ctx,
		`SELECT x.transaction_id, x.id, t.date, t.time, t.description, x.account_id, a.type, x.amount
		 FROM splits x
		 JOIN transactions t ON t.id = x.transaction_id
		 JOIN accounts a ON a.id = x.account_id
		 WHERE `+uncategorizedSplit+`
		 ORDER BY t.date DESC, t.time DESC, x.id DESC
		 LIMIT ? OFFSET ?`, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("list uncategorized: %w", err)
	}
	defer rows.Close()
	var out []UncategorizedItem
	for rows.Next() {
		var (
			it UncategorizedItem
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
