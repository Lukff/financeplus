package db

import (
	"context"
	"fmt"
)

// NetWorthRow is the running balance of one side of the books at the end of a month in which that
// side had movements: Raw is the sum of every posted split on accounts of Type dated up to the last
// day of Month (debit positive, as stored), so a liability that is owed is negative.
type NetWorthRow struct {
	Type     string // "asset" or "liability"
	Currency string
	Month    string // YYYY-MM
	Raw      int64
}

// NetWorthRunning returns the running sum of posted splits on asset and liability accounts per
// type and calendar month, for every month with movements up to the date to (inclusive,
// YYYY-MM-DD), in one query: the monthly sums are grouped in SQL and accumulated with a window
// function, so the whole history before the range is folded in without replaying entries. Months
// without movements are absent (the balance carries over). accountIDs, when not empty, narrows it
// to those accounts and their descendants. Forecast entries never count; closed, hidden and
// placeholder accounts are not special-cased (they count for the months they had a balance).
func NetWorthRunning(ctx context.Context, q Querier, to string, accountIDs []int64) ([]NetWorthRow, error) {
	var with, cond string
	var args []any
	if len(accountIDs) > 0 {
		marks, a := idArgs(accountIDs)
		with = `WITH RECURSIVE selacc(id) AS (SELECT id FROM accounts WHERE id IN (` + marks + `)
			UNION SELECT c.id FROM accounts c JOIN selacc ON c.parent_id = selacc.id) `
		cond = ` AND x.account_id IN (SELECT id FROM selacc)`
		args = append(args, a...)
	}
	args = append(args, to)
	rows, err := q.QueryContext(ctx, with+`
		SELECT kind, currency, month, SUM(moved) OVER (PARTITION BY kind, currency ORDER BY month)
		FROM (
			SELECT a.type AS kind, a.currency AS currency, substr(t.date, 1, 7) AS month, SUM(x.quantity) AS moved
			FROM splits x
			JOIN transactions t ON t.id = x.transaction_id AND t.status = 'posted'
			JOIN accounts a ON a.id = x.account_id
			WHERE a.type IN ('asset', 'liability')`+cond+` AND t.date <= ? AND x.quantity IS NOT NULL
			GROUP BY a.type, a.currency, substr(t.date, 1, 7)
		)
		ORDER BY month, kind, currency`, args...)
	if err != nil {
		return nil, fmt.Errorf("net worth running sum: %w", err)
	}
	defer rows.Close()
	var out []NetWorthRow
	for rows.Next() {
		var r NetWorthRow
		if err := rows.Scan(&r.Type, &r.Currency, &r.Month, &r.Raw); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
