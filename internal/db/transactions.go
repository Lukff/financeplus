package db

import (
	"context"
	"database/sql"
	"fmt"
)

// TransactionRow is a row of the transactions table, as written.
type TransactionRow struct {
	Date        string // YYYY-MM-DD
	Time        *string
	Description string
	PayeeID     *int64
	Notes       string
	Status      string // posted | forecast
}

// SplitRow is a row of the splits table, as written.
type SplitRow struct {
	TransactionID   int64
	AccountID       int64
	Amount          *int64 // centavos; debits positive, credits negative
	AmountEstimated bool
	Currency        string
	Memo            string
}

// InsertTransaction inserts a transaction header and returns its id. It does not validate
// balance: callers go through internal/bookkeeping.
func InsertTransaction(ctx context.Context, e Execer, t TransactionRow) (int64, error) {
	res, err := e.ExecContext(ctx,
		`INSERT INTO transactions (date, time, description, payee_id, notes, status)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		t.Date, t.Time, t.Description, t.PayeeID, t.Notes, t.Status)
	if err != nil {
		return 0, fmt.Errorf("insert transaction: %w", err)
	}
	return res.LastInsertId()
}

// InsertSplit inserts one split and returns its id.
func InsertSplit(ctx context.Context, e Execer, s SplitRow) (int64, error) {
	res, err := e.ExecContext(ctx,
		`INSERT INTO splits (transaction_id, account_id, amount, amount_estimated, currency, memo)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		s.TransactionID, s.AccountID, s.Amount, s.AmountEstimated, s.Currency, s.Memo)
	if err != nil {
		return 0, fmt.Errorf("insert split: %w", err)
	}
	return res.LastInsertId()
}

// SplitRecord is a stored split with its id.
type SplitRecord struct {
	ID        int64
	AccountID int64
	Amount    *int64
}

// GetTransaction returns a transaction header. A missing id returns an error wrapping
// sql.ErrNoRows.
func GetTransaction(ctx context.Context, q Querier, id int64) (TransactionRow, error) {
	var (
		t       TransactionRow
		tm      sql.NullString
		payeeID sql.NullInt64
	)
	err := q.QueryRowContext(ctx,
		`SELECT date, time, description, payee_id, notes, status FROM transactions WHERE id = ?`, id).
		Scan(&t.Date, &tm, &t.Description, &payeeID, &t.Notes, &t.Status)
	if err != nil {
		return TransactionRow{}, fmt.Errorf("get transaction %d: %w", id, err)
	}
	if tm.Valid {
		t.Time = &tm.String
	}
	if payeeID.Valid {
		t.PayeeID = &payeeID.Int64
	}
	return t, nil
}

// ListTransactionSplits returns the splits of a transaction ordered by id.
func ListTransactionSplits(ctx context.Context, q Querier, transactionID int64) ([]SplitRecord, error) {
	rows, err := q.QueryContext(ctx,
		`SELECT id, account_id, amount FROM splits WHERE transaction_id = ? ORDER BY id`, transactionID)
	if err != nil {
		return nil, fmt.Errorf("list splits: %w", err)
	}
	defer rows.Close()
	var out []SplitRecord
	for rows.Next() {
		var (
			s   SplitRecord
			amt sql.NullInt64
		)
		if err := rows.Scan(&s.ID, &s.AccountID, &amt); err != nil {
			return nil, err
		}
		if amt.Valid {
			s.Amount = &amt.Int64
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// UpdateTransactionHeader rewrites the editable header fields (payee is left alone).
func UpdateTransactionHeader(ctx context.Context, e Execer, id int64, t TransactionRow) error {
	_, err := e.ExecContext(ctx,
		`UPDATE transactions SET date = ?, time = ?, description = ?, notes = ?,
		        updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
		 WHERE id = ?`, t.Date, t.Time, t.Description, t.Notes, id)
	if err != nil {
		return fmt.Errorf("update transaction: %w", err)
	}
	return nil
}

// UpdateSplitAccountAmount changes a split's account and amount, keeping its memo, tags and
// reconcile state.
func UpdateSplitAccountAmount(ctx context.Context, e Execer, splitID, accountID, amount int64) error {
	_, err := e.ExecContext(ctx,
		`UPDATE splits SET account_id = ?, amount = ? WHERE id = ?`, accountID, amount, splitID)
	if err != nil {
		return fmt.Errorf("update split: %w", err)
	}
	return nil
}

// DeleteTransaction removes a transaction; its splits and split tags go with it (cascade).
// It reports whether a row was deleted.
func DeleteTransaction(ctx context.Context, e Execer, id int64) (bool, error) {
	res, err := e.ExecContext(ctx, `DELETE FROM transactions WHERE id = ?`, id)
	if err != nil {
		return false, fmt.Errorf("delete transaction: %w", err)
	}
	n, _ := res.RowsAffected()
	return n == 1, nil
}
