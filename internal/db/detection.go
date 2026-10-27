package db

import (
	"context"
	"fmt"
)

// DetectionRow is a posted transaction the recurrence detection looks at: one real account against
// one Income or Expenses account, not yet part of a schedule or an installment plan.
type DetectionRow struct {
	TransactionID int64
	Date          string
	Description   string
	PayeeID       int64 // 0 for none
	// Kind is "expense" or "income"; Amount is absolute.
	Kind   string
	Amount int64
	// RealID is the asset or liability account; CounterpartID the Income or Expenses one.
	RealID        int64
	CounterpartID int64
}

// ListDetectionRows returns the posted two-split transactions between a real account and an Income
// or Expenses account that no schedule or installment plan owns, oldest first.
func ListDetectionRows(ctx context.Context, q Querier) ([]DetectionRow, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT t.id, t.date, t.description, COALESCE(t.payee_id, 0), xa.type, ABS(x.amount), r.account_id, x.account_id
		FROM transactions t
		JOIN splits x ON x.transaction_id = t.id
		JOIN accounts xa ON xa.id = x.account_id AND xa.type IN ('expense', 'income')
		JOIN splits r ON r.transaction_id = t.id AND r.id <> x.id
		JOIN accounts ra ON ra.id = r.account_id AND ra.type IN ('asset', 'liability')
		WHERE t.status = 'posted' AND t.schedule_id IS NULL AND t.installment_plan_id IS NULL
		  AND x.amount IS NOT NULL AND x.amount <> 0
		  AND (SELECT COUNT(*) FROM splits z WHERE z.transaction_id = t.id) = 2
		ORDER BY t.date, t.id`)
	if err != nil {
		return nil, fmt.Errorf("list detection rows: %w", err)
	}
	defer rows.Close()
	var out []DetectionRow
	for rows.Next() {
		var r DetectionRow
		if err := rows.Scan(&r.TransactionID, &r.Date, &r.Description, &r.PayeeID, &r.Kind, &r.Amount, &r.RealID, &r.CounterpartID); err != nil {
			return nil, fmt.Errorf("list detection rows: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// Dismissal is a suggestion the user turned down.
type Dismissal struct {
	Key   string
	Label string
}

// InsertDismissal remembers a dismissed suggestion (again is fine).
func InsertDismissal(ctx context.Context, e Execer, key, label string) error {
	_, err := e.ExecContext(ctx,
		`INSERT INTO schedule_suggestion_dismissals (key, label) VALUES (?, ?)
		 ON CONFLICT (key) DO UPDATE SET label = excluded.label`, key, label)
	return wrapErr("insert dismissal", err)
}

// DeleteDismissal brings a dismissed suggestion back; it reports whether there was one.
func DeleteDismissal(ctx context.Context, e Execer, key string) (bool, error) {
	res, err := e.ExecContext(ctx, `DELETE FROM schedule_suggestion_dismissals WHERE key = ?`, key)
	if err != nil {
		return false, fmt.Errorf("delete dismissal: %w", err)
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// ListDismissals returns the dismissed suggestions, newest first.
func ListDismissals(ctx context.Context, q Querier) ([]Dismissal, error) {
	rows, err := q.QueryContext(ctx, `SELECT key, label FROM schedule_suggestion_dismissals ORDER BY created_at DESC, key`)
	if err != nil {
		return nil, fmt.Errorf("list dismissals: %w", err)
	}
	defer rows.Close()
	var out []Dismissal
	for rows.Next() {
		var d Dismissal
		if err := rows.Scan(&d.Key, &d.Label); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}
