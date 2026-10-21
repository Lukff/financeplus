package db

import (
	"context"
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
