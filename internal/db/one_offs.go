package db

import (
	"context"
	"fmt"
)

// OneOffForecast is a forecast with neither a schedule nor an installment plan.
type OneOffForecast struct {
	TransactionID int64
	Date          string
	Description   string
	PayeeName     string
	Kind          string // expense | income | transfer, from its accounts
	// AccountName is the real account: the one paid from (an expense or transfer) or into (an income).
	AccountName string
	// Amount is the absolute amount (0 while unknown); Estimated says it is a guess.
	Amount    int64
	Unknown   bool
	Estimated bool
}

// tagSubtree is a SELECT of the tag ? and its descendants.
const tagSubtree = `WITH RECURSIVE sub(id) AS (
		SELECT id FROM tags WHERE id = ?
		UNION ALL
		SELECT t.id FROM tags t JOIN sub ON t.parent_id = sub.id
	) SELECT id FROM sub`

// ListOneOffForecasts returns every one-off forecast, oldest first; with tagID > 0 only those
// tagged with it or one of its descendants.
func ListOneOffForecasts(ctx context.Context, q Querier, tagID int64) ([]OneOffForecast, error) {
	query := `
		SELECT t.id, t.date, t.description, COALESCE(p.name, ''),
		       CASE
		           WHEN EXISTS (SELECT 1 FROM splits s JOIN accounts a ON a.id = s.account_id
		                        WHERE s.transaction_id = t.id AND a.type = 'expense') THEN 'expense'
		           WHEN EXISTS (SELECT 1 FROM splits s JOIN accounts a ON a.id = s.account_id
		                        WHERE s.transaction_id = t.id AND a.type = 'income') THEN 'income'
		           ELSE 'transfer' END,
		       COALESCE((SELECT a.name FROM splits s JOIN accounts a ON a.id = s.account_id
		                 WHERE s.transaction_id = t.id AND a.type IN ('asset', 'liability')
		                 ORDER BY s.id DESC LIMIT 1), ''),
		       COALESCE((SELECT MAX(ABS(s.amount)) FROM splits s WHERE s.transaction_id = t.id), 0),
		       EXISTS (SELECT 1 FROM splits s WHERE s.transaction_id = t.id AND s.amount IS NULL),
		       EXISTS (SELECT 1 FROM splits s WHERE s.transaction_id = t.id AND s.amount_estimated = 1)
		FROM transactions t
		LEFT JOIN payees p ON p.id = t.payee_id
		WHERE t.status = 'forecast' AND t.schedule_id IS NULL AND t.installment_plan_id IS NULL`
	var args []any
	if tagID > 0 {
		query += ` AND EXISTS (SELECT 1 FROM splits x JOIN split_tags st ON st.split_id = x.id
		                       WHERE x.transaction_id = t.id AND st.tag_id IN (` + tagSubtree + `))`
		args = append(args, tagID)
	}
	rows, err := q.QueryContext(ctx, query+` ORDER BY t.date, t.id`, args...)
	if err != nil {
		return nil, fmt.Errorf("list one-off forecasts: %w", err)
	}
	defer rows.Close()
	var out []OneOffForecast
	for rows.Next() {
		var f OneOffForecast
		if err := rows.Scan(&f.TransactionID, &f.Date, &f.Description, &f.PayeeName, &f.Kind, &f.AccountName,
			&f.Amount, &f.Unknown, &f.Estimated); err != nil {
			return nil, fmt.Errorf("list one-off forecasts: %w", err)
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// PostedTagTotal sums the Income/Expenses splits of posted transactions tagged with tagID or one of
// its descendants (expenses positive, incomes negative) and counts those transactions.
func PostedTagTotal(ctx context.Context, q Querier, tagID int64) (total int64, count int, err error) {
	err = q.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(x.amount), 0), COUNT(DISTINCT x.transaction_id)
		FROM splits x
		JOIN transactions t ON t.id = x.transaction_id AND t.status = 'posted'
		JOIN accounts a ON a.id = x.account_id AND a.type IN ('income', 'expense')
		WHERE x.amount IS NOT NULL
		  AND EXISTS (SELECT 1 FROM split_tags st WHERE st.split_id = x.id AND st.tag_id IN (`+tagSubtree+`))`,
		tagID).Scan(&total, &count)
	if err != nil {
		return 0, 0, fmt.Errorf("posted tag total: %w", err)
	}
	return total, count, nil
}
