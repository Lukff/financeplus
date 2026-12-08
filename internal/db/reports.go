package db

import (
	"context"
	"fmt"
	"strings"
)

// ReportScope selects the splits a report adds up. See package reports for the meaning of each
// field; this layer only turns them into SQL.
type ReportScope struct {
	From, To string // inclusive, YYYY-MM-DD
	// AccountType is the type of the counted splits: "expense" or "income".
	AccountType string
	// Sign multiplies the raw split amount (debit positive): 1 for expenses, -1 for income, so
	// the figure is in natural terms and refunds come out negative.
	Sign            int64
	TagIDs          []int64 // any of; each with its descendants
	AccountIDs      []int64 // a transaction must have a split on one of them or on a descendant
	IncludeUntagged bool
}

// build returns the WITH clause (tag and account selections as standard recursive CTEs over
// parent_id, plus an optional extra CTE), the WHERE conditions over splits x, transactions t and
// accounts a, and the arguments in statement order.
func (s ReportScope) build(extraCTE string, extraArgs []any) (with string, where string, args []any) {
	var ctes []string
	if len(s.TagIDs) > 0 {
		marks, a := idArgs(s.TagIDs)
		ctes = append(ctes, `seltag(id) AS (SELECT id FROM tags WHERE id IN (`+marks+`)
			UNION SELECT c.id FROM tags c JOIN seltag ON c.parent_id = seltag.id)`)
		args = append(args, a...)
	}
	if len(s.AccountIDs) > 0 {
		marks, a := idArgs(s.AccountIDs)
		ctes = append(ctes, `selacc(id) AS (SELECT id FROM accounts WHERE id IN (`+marks+`)
			UNION SELECT c.id FROM accounts c JOIN selacc ON c.parent_id = selacc.id)`)
		args = append(args, a...)
	}
	if extraCTE != "" {
		ctes = append(ctes, extraCTE)
		args = append(args, extraArgs...)
	}
	if len(ctes) > 0 {
		with = "WITH RECURSIVE " + strings.Join(ctes, ", ")
	}
	conds := []string{"t.date >= ?", "t.date <= ?", "a.type = ?", "x.amount IS NOT NULL"}
	args = append(args, s.From, s.To, s.AccountType)
	if len(s.TagIDs) > 0 || s.IncludeUntagged {
		var alts []string
		if len(s.TagIDs) > 0 {
			alts = append(alts, `EXISTS (SELECT 1 FROM split_tags f WHERE f.split_id = x.id AND f.tag_id IN (SELECT id FROM seltag))`)
		}
		if s.IncludeUntagged {
			alts = append(alts, `(`+untaggedSplit+`)`)
		}
		conds = append(conds, "("+strings.Join(alts, " OR ")+")")
	}
	if len(s.AccountIDs) > 0 {
		conds = append(conds, `EXISTS (SELECT 1 FROM splits y WHERE y.transaction_id = x.transaction_id AND y.account_id IN (SELECT id FROM selacc))`)
	}
	return with, strings.Join(conds, " AND "), args
}

const reportFrom = `
	FROM splits x
	JOIN transactions t ON t.id = x.transaction_id AND t.status = 'posted'
	JOIN accounts a ON a.id = x.account_id`

func (s ReportScope) sign() string {
	if s.Sign < 0 {
		return "-1"
	}
	return "1"
}

type ReportMonthRow struct {
	Month  string // YYYY-MM
	Amount int64
	Count  int
}

// ReportMonthly sums the scope per calendar month (the first seven characters of the date), in
// one grouped query. Months without splits are absent.
func ReportMonthly(ctx context.Context, q Querier, s ReportScope) ([]ReportMonthRow, error) {
	with, where, args := s.build("", nil)
	rows, err := q.QueryContext(ctx, with+` SELECT substr(t.date, 1, 7), SUM(`+s.sign()+` * x.amount), COUNT(*)`+
		reportFrom+` WHERE `+where+` GROUP BY substr(t.date, 1, 7) ORDER BY 1`, args...)
	if err != nil {
		return nil, fmt.Errorf("report by month: %w", err)
	}
	defer rows.Close()
	var out []ReportMonthRow
	for rows.Next() {
		var r ReportMonthRow
		if err := rows.Scan(&r.Month, &r.Amount, &r.Count); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ReportTotal sums the scope. untaggedOnly restricts it to splits with no tag at all.
func ReportTotal(ctx context.Context, q Querier, s ReportScope, untaggedOnly bool) (amount int64, count int, err error) {
	with, where, args := s.build("", nil)
	if untaggedOnly {
		where += ` AND NOT EXISTS (SELECT 1 FROM split_tags u WHERE u.split_id = x.id)`
	}
	err = q.QueryRowContext(ctx, with+` SELECT COALESCE(SUM(`+s.sign()+` * x.amount), 0), COUNT(*)`+
		reportFrom+` WHERE `+where, args...).Scan(&amount, &count)
	if err != nil {
		return 0, 0, fmt.Errorf("report total: %w", err)
	}
	return amount, count, nil
}

// ReportTagRow is the figure of the splits that carry exactly this tag (descendants excluded).
type ReportTagRow struct {
	TagID  int64
	Amount int64
	Count  int
}

// ReportByTag sums the scope per tag in one grouped query. A split with tags in two trees shows
// up under both; within a tree it carries one tag, so rolling rows up a tree never double counts.
func ReportByTag(ctx context.Context, q Querier, s ReportScope) ([]ReportTagRow, error) {
	with, where, args := s.build("", nil)
	rows, err := q.QueryContext(ctx, with+` SELECT st.tag_id, SUM(`+s.sign()+` * x.amount), COUNT(*)`+
		reportFrom+` JOIN split_tags st ON st.split_id = x.id WHERE `+where+` GROUP BY st.tag_id ORDER BY st.tag_id`, args...)
	if err != nil {
		return nil, fmt.Errorf("report by tag: %w", err)
	}
	defer rows.Close()
	var out []ReportTagRow
	for rows.Next() {
		var r ReportTagRow
		if err := rows.Scan(&r.TagID, &r.Amount, &r.Count); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ReportOverlapRow holds the figures of the splits in the scope that sit under tag A (with its
// descendants), under tag B, and under both.
type ReportOverlapRow struct {
	A, B, Both                int64
	ACount, BCount, BothCount int
}

func ReportOverlap(ctx context.Context, q Querier, s ReportScope, tagA, tagB int64) (ReportOverlapRow, error) {
	cte := `suba(id) AS (SELECT id FROM tags WHERE id = ? UNION SELECT c.id FROM tags c JOIN suba ON c.parent_id = suba.id),
		subb(id) AS (SELECT id FROM tags WHERE id = ? UNION SELECT c.id FROM tags c JOIN subb ON c.parent_id = subb.id)`
	with, where, args := s.build(cte, []any{tagA, tagB})
	const inA = `EXISTS (SELECT 1 FROM split_tags f WHERE f.split_id = x.id AND f.tag_id IN (SELECT id FROM suba))`
	const inB = `EXISTS (SELECT 1 FROM split_tags f WHERE f.split_id = x.id AND f.tag_id IN (SELECT id FROM subb))`
	sg := s.sign() + ` * x.amount`
	var r ReportOverlapRow
	err := q.QueryRowContext(ctx, with+` SELECT
		COALESCE(SUM(CASE WHEN `+inA+` THEN `+sg+` END), 0), COALESCE(SUM(CASE WHEN `+inA+` THEN 1 END), 0),
		COALESCE(SUM(CASE WHEN `+inB+` THEN `+sg+` END), 0), COALESCE(SUM(CASE WHEN `+inB+` THEN 1 END), 0),
		COALESCE(SUM(CASE WHEN `+inA+` AND `+inB+` THEN `+sg+` END), 0), COALESCE(SUM(CASE WHEN `+inA+` AND `+inB+` THEN 1 END), 0)`+
		reportFrom+` WHERE `+where, args...).Scan(&r.A, &r.ACount, &r.B, &r.BCount, &r.Both, &r.BothCount)
	if err != nil {
		return ReportOverlapRow{}, fmt.Errorf("report overlap: %w", err)
	}
	return r, nil
}

// ReportSharedRow is what the splits tagged in two trees add up to; RootA < RootB.
type ReportSharedRow struct {
	RootA, RootB int64
	Amount       int64
}

// ReportSharedByRoots sums, for each pair of trees, the splits of the scope tagged in both. A split
// has at most one tag per tree, so it counts once in each pair.
func ReportSharedByRoots(ctx context.Context, q Querier, s ReportScope) ([]ReportSharedRow, error) {
	cte := `rooted(id, root) AS (SELECT id, id FROM tags WHERE parent_id IS NULL
		UNION ALL SELECT c.id, rooted.root FROM tags c JOIN rooted ON c.parent_id = rooted.id)`
	with, where, args := s.build(cte, nil)
	rows, err := q.QueryContext(ctx, with+` SELECT ra.root, rb.root, SUM(`+s.sign()+` * x.amount)`+reportFrom+`
		JOIN split_tags sa ON sa.split_id = x.id JOIN rooted ra ON ra.id = sa.tag_id
		JOIN split_tags sb ON sb.split_id = x.id JOIN rooted rb ON rb.id = sb.tag_id AND rb.root > ra.root
		WHERE `+where+` GROUP BY ra.root, rb.root ORDER BY ra.root, rb.root`, args...)
	if err != nil {
		return nil, fmt.Errorf("report shared by trees: %w", err)
	}
	defer rows.Close()
	var out []ReportSharedRow
	for rows.Next() {
		var r ReportSharedRow
		if err := rows.Scan(&r.RootA, &r.RootB, &r.Amount); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ReportExistingTagIDs returns which of ids are tags.
func ReportExistingTagIDs(ctx context.Context, q Querier, ids []int64) (map[int64]bool, error) {
	out := map[int64]bool{}
	if len(ids) == 0 {
		return out, nil
	}
	marks, args := idArgs(ids)
	rows, err := q.QueryContext(ctx, `SELECT id FROM tags WHERE id IN (`+marks+`)`, args...)
	if err != nil {
		return nil, fmt.Errorf("existing tags: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

// AccountTypes returns the type of each of ids that exists.
func AccountTypes(ctx context.Context, q Querier, ids []int64) (map[int64]string, error) {
	out := map[int64]string{}
	if len(ids) == 0 {
		return out, nil
	}
	marks, args := idArgs(ids)
	rows, err := q.QueryContext(ctx, `SELECT id, type FROM accounts WHERE id IN (`+marks+`)`, args...)
	if err != nil {
		return nil, fmt.Errorf("account types: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			id  int64
			typ string
		)
		if err := rows.Scan(&id, &typ); err != nil {
			return nil, err
		}
		out[id] = typ
	}
	return out, rows.Err()
}
