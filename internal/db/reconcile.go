package db

import (
	"context"
	"database/sql"
	"fmt"
)

// AccountSplitRow is a posted split of one account with what reconciliation needs.
type AccountSplitRow struct {
	SplitID        int64
	TransactionID  int64
	Date           string
	Time           *string
	Description    string
	PayeeName      string
	Amount         int64 // raw, debit positive
	ReconcileState string
	ReconcileDate  *string
}

const accountSplitCols = `s.id, s.transaction_id, t.date, t.time, t.description, COALESCE(p.name, ''),
	s.amount, s.reconcile_state, s.reconcile_date`

const accountSplitFrom = `FROM splits s
	JOIN transactions t ON t.id = s.transaction_id
	LEFT JOIN payees p ON p.id = t.payee_id`

func scanAccountSplits(rows *sql.Rows) ([]AccountSplitRow, error) {
	defer rows.Close()
	var out []AccountSplitRow
	for rows.Next() {
		var (
			r    AccountSplitRow
			tm   sql.NullString
			date sql.NullString
		)
		if err := rows.Scan(&r.SplitID, &r.TransactionID, &r.Date, &tm, &r.Description, &r.PayeeName,
			&r.Amount, &r.ReconcileState, &date); err != nil {
			return nil, err
		}
		if tm.Valid {
			r.Time = &tm.String
		}
		if date.Valid {
			r.ReconcileDate = &date.String
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ListReconcileCandidates returns the account's posted splits dated on or before upTo that are
// not reconciled yet (none or cleared), oldest first.
func ListReconcileCandidates(ctx context.Context, q Querier, accountID int64, upTo string) ([]AccountSplitRow, error) {
	rows, err := q.QueryContext(ctx, `SELECT `+accountSplitCols+` `+accountSplitFrom+`
		WHERE s.account_id = ? AND t.status = 'posted' AND s.amount IS NOT NULL
		  AND s.reconcile_state <> 'reconciled' AND t.date <= ?
		ORDER BY t.date, t.time, s.id`, accountID, upTo)
	if err != nil {
		return nil, fmt.Errorf("list reconcile candidates: %w", err)
	}
	return scanAccountSplits(rows)
}

// ListAccountSplitsIn returns the account's posted splits that belong to the given transactions.
func ListAccountSplitsIn(ctx context.Context, q Querier, accountID int64, txIDs []int64) ([]AccountSplitRow, error) {
	var out []AccountSplitRow
	err := forChunks(txIDs, func(marks string, args []any) error {
		rows, err := q.QueryContext(ctx, `SELECT `+accountSplitCols+` `+accountSplitFrom+`
			WHERE s.account_id = ? AND t.status = 'posted' AND s.amount IS NOT NULL
			  AND s.transaction_id IN (`+marks+`) ORDER BY s.transaction_id, s.id`,
			append([]any{accountID}, args...)...)
		if err != nil {
			return fmt.Errorf("list account splits: %w", err)
		}
		part, err := scanAccountSplits(rows)
		out = append(out, part...)
		return err
	})
	return out, err
}

// ListAccountSplitsByID returns the given splits of the account (posted only), whatever their
// state or date. Ids that do not match are simply absent from the result.
func ListAccountSplitsByID(ctx context.Context, q Querier, accountID int64, splitIDs []int64) ([]AccountSplitRow, error) {
	var out []AccountSplitRow
	err := forChunks(splitIDs, func(marks string, args []any) error {
		rows, err := q.QueryContext(ctx, `SELECT `+accountSplitCols+` `+accountSplitFrom+`
			WHERE s.account_id = ? AND t.status = 'posted' AND s.amount IS NOT NULL
			  AND s.id IN (`+marks+`) ORDER BY s.id`, append([]any{accountID}, args...)...)
		if err != nil {
			return fmt.Errorf("list account splits by id: %w", err)
		}
		part, err := scanAccountSplits(rows)
		out = append(out, part...)
		return err
	})
	return out, err
}

// ReconciledSummary is the raw sum of the account's reconciled splits and the latest date.
type ReconciledSummary struct {
	Sum        int64
	LastDate   string // empty when nothing is reconciled
	SplitCount int
}

// SumReconciled adds up the account's reconciled posted splits (raw, debit positive).
func SumReconciled(ctx context.Context, q Querier, accountID int64) (ReconciledSummary, error) {
	var (
		r    ReconciledSummary
		last sql.NullString
	)
	err := q.QueryRowContext(ctx, `SELECT COALESCE(SUM(s.amount), 0), MAX(s.reconcile_date), COUNT(*)
		FROM splits s JOIN transactions t ON t.id = s.transaction_id
		WHERE s.account_id = ? AND t.status = 'posted' AND s.reconcile_state = 'reconciled'`,
		accountID).Scan(&r.Sum, &last, &r.SplitCount)
	if err != nil {
		return r, fmt.Errorf("sum reconciled: %w", err)
	}
	r.LastDate = last.String
	return r, nil
}

// SetSplitsReconcile sets the reconcile state of the given splits. date is stored only for
// 'reconciled' and must then be non-nil; for the other states it is cleared.
func SetSplitsReconcile(ctx context.Context, e Execer, splitIDs []int64, state string, date *string) error {
	if state != "reconciled" {
		date = nil
	}
	for _, id := range splitIDs {
		if _, err := e.ExecContext(ctx,
			`UPDATE splits SET reconcile_state = ?, reconcile_date = ? WHERE id = ?`, state, date, id); err != nil {
			return fmt.Errorf("set reconcile state: %w", err)
		}
	}
	return nil
}

// ListTransactionReconcile returns the ids of the transaction's reconciled splits.
func ListTransactionReconcile(ctx context.Context, q Querier, txID int64) ([]int64, error) {
	rows, err := q.QueryContext(ctx,
		`SELECT id FROM splits WHERE transaction_id = ? AND reconcile_state = 'reconciled' ORDER BY id`, txID)
	if err != nil {
		return nil, fmt.Errorf("list reconciled splits: %w", err)
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
