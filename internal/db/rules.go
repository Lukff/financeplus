package db

import (
	"context"
	"database/sql"
	"fmt"
)

// Rule is a row of categorization_rules with its tags. Zero ids and empty strings mean "not
// set"; AmountMin and AmountMax are nil when open.
type Rule struct {
	ID            int64
	Name          string
	Priority      int
	Enabled       bool
	Continue      bool
	DescriptionOp string
	Description   string
	PayeeID       int64
	AmountMin     *int64
	AmountMax     *int64
	Direction     string
	AccountID     int64
	TagIDs        []int64
	SetPayeeID    int64
	// SetCounterpartID is the other account a transfer rule sets.
	SetCounterpartID int64
}

const ruleColumns = `id, name, priority, enabled, continue_matching, description_op, description_value,
	payee_id, amount_min, amount_max, direction, account_id, set_payee_id, set_counterpart_id`

func scanRule(s scanner) (Rule, error) {
	var (
		r                        Rule
		op, desc, dir            sql.NullString
		payee, account, setPayee sql.NullInt64
		counterpart              sql.NullInt64
		minAmount, maxAmount     sql.NullInt64
	)
	if err := s.Scan(&r.ID, &r.Name, &r.Priority, &r.Enabled, &r.Continue, &op, &desc,
		&payee, &minAmount, &maxAmount, &dir, &account, &setPayee, &counterpart); err != nil {
		return Rule{}, err
	}
	r.DescriptionOp, r.Description, r.Direction = op.String, desc.String, dir.String
	r.PayeeID, r.AccountID, r.SetPayeeID = payee.Int64, account.Int64, setPayee.Int64
	r.SetCounterpartID = counterpart.Int64
	if minAmount.Valid {
		v := minAmount.Int64
		r.AmountMin = &v
	}
	if maxAmount.Valid {
		v := maxAmount.Int64
		r.AmountMax = &v
	}
	return r, nil
}

func nullID(id int64) any {
	if id == 0 {
		return nil
	}
	return id
}

func nullAmount(v *int64) any {
	if v == nil {
		return nil
	}
	return *v
}

// ListRules returns every rule in evaluation order (priority, then id), with its tags.
func ListRules(ctx context.Context, q Querier) ([]Rule, error) {
	rows, err := q.QueryContext(ctx, `SELECT `+ruleColumns+` FROM categorization_rules ORDER BY priority, id`)
	if err != nil {
		return nil, fmt.Errorf("list rules: %w", err)
	}
	var out []Rule
	for rows.Next() {
		r, err := scanRule(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, r)
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	tags, err := q.QueryContext(ctx, `SELECT rule_id, tag_id FROM categorization_rule_tags ORDER BY rule_id, tag_id`)
	if err != nil {
		return nil, fmt.Errorf("list rule tags: %w", err)
	}
	defer tags.Close()
	byRule := map[int64][]int64{}
	for tags.Next() {
		var ruleID, tagID int64
		if err := tags.Scan(&ruleID, &tagID); err != nil {
			return nil, err
		}
		byRule[ruleID] = append(byRule[ruleID], tagID)
	}
	for i := range out {
		out[i].TagIDs = byRule[out[i].ID]
	}
	return out, tags.Err()
}

// GetRule wraps sql.ErrNoRows when missing.
func GetRule(ctx context.Context, q Querier, id int64) (Rule, error) {
	r, err := scanRule(q.QueryRowContext(ctx, `SELECT `+ruleColumns+` FROM categorization_rules WHERE id = ?`, id))
	if err != nil {
		return Rule{}, fmt.Errorf("get rule %d: %w", id, err)
	}
	rows, err := q.QueryContext(ctx, `SELECT tag_id FROM categorization_rule_tags WHERE rule_id = ? ORDER BY tag_id`, id)
	if err != nil {
		return Rule{}, fmt.Errorf("rule tags: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var t int64
		if err := rows.Scan(&t); err != nil {
			return Rule{}, err
		}
		r.TagIDs = append(r.TagIDs, t)
	}
	return r, rows.Err()
}

func ruleArgs(r Rule) []any {
	var op, desc, dir any
	if r.DescriptionOp != "" {
		op, desc = r.DescriptionOp, r.Description
	}
	if r.Direction != "" {
		dir = r.Direction
	}
	return []any{r.Name, r.Priority, r.Enabled, r.Continue, op, desc, nullID(r.PayeeID),
		nullAmount(r.AmountMin), nullAmount(r.AmountMax), dir, nullID(r.AccountID),
		nullID(r.SetPayeeID), nullID(r.SetCounterpartID)}
}

// InsertRule inserts a rule with its tags and returns its id. ID is ignored.
func InsertRule(ctx context.Context, e Execer, r Rule) (int64, error) {
	res, err := e.ExecContext(ctx,
		`INSERT INTO categorization_rules (name, priority, enabled, continue_matching, description_op,
		 description_value, payee_id, amount_min, amount_max, direction, account_id, set_payee_id, set_counterpart_id)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, ruleArgs(r)...)
	if err != nil {
		return 0, fmt.Errorf("insert rule: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	return id, ReplaceRuleTags(ctx, e, id, r.TagIDs)
}

// UpdateRule rewrites a rule (every field but the id) and its tags.
func UpdateRule(ctx context.Context, e Execer, r Rule) error {
	args := append(ruleArgs(r), r.ID)
	if _, err := e.ExecContext(ctx,
		`UPDATE categorization_rules SET name = ?, priority = ?, enabled = ?, continue_matching = ?,
		 description_op = ?, description_value = ?, payee_id = ?, amount_min = ?, amount_max = ?,
		 direction = ?, account_id = ?, set_payee_id = ?, set_counterpart_id = ?,
		 updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
		 WHERE id = ?`, args...); err != nil {
		return fmt.Errorf("update rule: %w", err)
	}
	return ReplaceRuleTags(ctx, e, r.ID, r.TagIDs)
}

func ReplaceRuleTags(ctx context.Context, e Execer, ruleID int64, tagIDs []int64) error {
	if _, err := e.ExecContext(ctx, `DELETE FROM categorization_rule_tags WHERE rule_id = ?`, ruleID); err != nil {
		return fmt.Errorf("clear rule tags: %w", err)
	}
	for _, t := range tagIDs {
		if _, err := e.ExecContext(ctx,
			`INSERT OR IGNORE INTO categorization_rule_tags (rule_id, tag_id) VALUES (?, ?)`, ruleID, t); err != nil {
			return fmt.Errorf("insert rule tag: %w", err)
		}
	}
	return nil
}

// DeleteRule leaves existing transactions untouched.
func DeleteRule(ctx context.Context, e Execer, id int64) error {
	if _, err := e.ExecContext(ctx, `DELETE FROM categorization_rules WHERE id = ?`, id); err != nil {
		return fmt.Errorf("delete rule: %w", err)
	}
	return nil
}

func SetRuleEnabled(ctx context.Context, e Execer, id int64, enabled bool) error {
	if _, err := e.ExecContext(ctx,
		`UPDATE categorization_rules SET enabled = ?, updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now') WHERE id = ?`,
		enabled, id); err != nil {
		return fmt.Errorf("set rule enabled: %w", err)
	}
	return nil
}

// SetRulePriorities numbers the rules 1, 2, 3... in the order given.
func SetRulePriorities(ctx context.Context, e Execer, ids []int64) error {
	for i, id := range ids {
		if _, err := e.ExecContext(ctx, `UPDATE categorization_rules SET priority = ? WHERE id = ?`, i+1, id); err != nil {
			return fmt.Errorf("set rule priority: %w", err)
		}
	}
	return nil
}

// TransferAccountIDs returns the accounts that can be the other side of a transfer: assets and
// liabilities that are open and not placeholders.
func TransferAccountIDs(ctx context.Context, q Querier) (map[int64]bool, error) {
	return idSet(ctx, q, "transfer accounts",
		`SELECT id FROM accounts WHERE type IN ('asset', 'liability') AND placeholder = 0 AND closed = 0`)
}

// AllIDs returns every id of a table of the ledger (payees or accounts), for the rules to tell
// which references still exist.
func AllIDs(ctx context.Context, q Querier, table string) (map[int64]bool, error) {
	if table != "payees" && table != "accounts" && table != "tags" {
		return nil, fmt.Errorf("all ids: unknown table %q", table)
	}
	return idSet(ctx, q, "all ids of "+table, `SELECT id FROM `+table)
}

func idSet(ctx context.Context, q Querier, what, query string) (map[int64]bool, error) {
	rows, err := q.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", what, err)
	}
	defer rows.Close()
	out := map[int64]bool{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

// RuleCandidate is a posted transaction the rules can be run against: it has exactly one split on
// an Income/Expenses account (the split that takes the tags).
type RuleCandidate struct {
	TransactionID int64
	Date          string
	Time          string
	Description   string
	PayeeID       int64 // 0 for none
	SplitID       int64 // the Income/Expenses split
	// Amount is from the real account's perspective: the opposite of the Income/Expenses split.
	Amount int64
	// Quantity is the real account split's quantity when the transaction has exactly one real
	// account split, else 0.
	Quantity int64
	// AccountID is the real account when the transaction has exactly one split on one, else 0.
	AccountID int64
	Tagged    bool // the split has at least one tag
}

// ListRuleCandidates returns the posted transactions with exactly one Income/Expenses split,
// newest first (date, time, id). With onlyUntagged, only those whose split has no tags.
// With ids, only those transactions.
func ListRuleCandidates(ctx context.Context, q Querier, onlyUntagged bool, ids []int64) ([]RuleCandidate, error) {
	base := `SELECT t.id, t.date, COALESCE(t.time, ''), t.description, COALESCE(t.payee_id, 0), s.id, s.amount,
		(SELECT CASE WHEN COUNT(*) = 1 THEN MIN(r.account_id) ELSE 0 END
		   FROM splits r JOIN accounts ra ON ra.id = r.account_id
		  WHERE r.transaction_id = t.id AND ra.type IN ('asset', 'liability')),
		(SELECT CASE WHEN COUNT(*) = 1 THEN COALESCE(MIN(r.quantity), 0) ELSE 0 END
		   FROM splits r JOIN accounts ra ON ra.id = r.account_id
		  WHERE r.transaction_id = t.id AND ra.type IN ('asset', 'liability')),
		EXISTS (SELECT 1 FROM split_tags st WHERE st.split_id = s.id)
	 FROM transactions t
	 JOIN splits s ON s.transaction_id = t.id
	 JOIN accounts a ON a.id = s.account_id
	 WHERE t.status = 'posted' AND a.type IN ('income', 'expense') AND s.amount IS NOT NULL
	   AND (SELECT COUNT(*) FROM splits s2 JOIN accounts a2 ON a2.id = s2.account_id
	         WHERE s2.transaction_id = t.id AND a2.type IN ('income', 'expense')) = 1`
	if onlyUntagged {
		base += ` AND NOT EXISTS (SELECT 1 FROM split_tags st WHERE st.split_id = s.id)`
	}
	order := ` ORDER BY t.date DESC, t.time DESC, t.id DESC`
	var out []RuleCandidate
	scan := func(query string, args ...any) error {
		rows, err := q.QueryContext(ctx, query, args...)
		if err != nil {
			return fmt.Errorf("list rule candidates: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var c RuleCandidate
			var split int64
			if err := rows.Scan(&c.TransactionID, &c.Date, &c.Time, &c.Description, &c.PayeeID, &c.SplitID,
				&split, &c.AccountID, &c.Quantity, &c.Tagged); err != nil {
				return err
			}
			c.Amount = -split
			out = append(out, c)
		}
		return rows.Err()
	}
	if ids == nil {
		return out, scan(base + order)
	}
	err := forChunks(ids, func(marks string, args []any) error {
		return scan(base+` AND t.id IN (`+marks+`)`+order, args...)
	})
	return out, err
}

func InsertImportLineTags(ctx context.Context, tx Tx, lineID int64, tagIDs []int64) error {
	for _, t := range tagIDs {
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO import_line_tags (line_id, tag_id) VALUES (?, ?)`, lineID, t); err != nil {
			return fmt.Errorf("insert import line tag: %w", err)
		}
	}
	return nil
}

// ImportLineTagIDs returns the recorded tag IDs in tag_id order.
func ImportLineTagIDs(ctx context.Context, q Querier, lineID int64) ([]int64, error) {
	rows, err := q.QueryContext(ctx, `SELECT tag_id FROM import_line_tags WHERE line_id = ? ORDER BY tag_id`, lineID)
	if err != nil {
		return nil, fmt.Errorf("import line tags: %w", err)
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

// TagHistoryRow is one tag on a tagged Income/Expenses split of a posted transaction: what the
// history suggestions learn from.
type TagHistoryRow struct {
	TransactionID int64
	SplitID       int64
	Description   string
	PayeeID       int64 // 0 for none
	TagID         int64
}

// ListTagHistory returns every tag on the Income/Expenses splits of posted transactions, oldest
// first (date, time, transaction id, split id, tag id), so later rows are newer and the rows of one
// split are adjacent. Forecasts never count.
func ListTagHistory(ctx context.Context, q Querier) ([]TagHistoryRow, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT t.id, s.id, t.description, COALESCE(t.payee_id, 0), st.tag_id
		  FROM split_tags st
		  JOIN splits s ON s.id = st.split_id
		  JOIN accounts a ON a.id = s.account_id
		  JOIN transactions t ON t.id = s.transaction_id
		 WHERE a.type IN ('income', 'expense') AND t.status = 'posted'
		 ORDER BY t.date, COALESCE(t.time, ''), t.id, s.id, st.tag_id`)
	if err != nil {
		return nil, fmt.Errorf("list tag history: %w", err)
	}
	defer rows.Close()
	var out []TagHistoryRow
	for rows.Next() {
		var r TagHistoryRow
		if err := rows.Scan(&r.TransactionID, &r.SplitID, &r.Description, &r.PayeeID, &r.TagID); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
