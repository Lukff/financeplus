package db

import (
	"context"
	"database/sql"
	"fmt"
)

type TransactionRow struct {
	Date        string // YYYY-MM-DD
	Time        *string
	Description string
	PayeeID     *int64
	Notes       string
	Status      string // posted | forecast
}

type SplitRow struct {
	TransactionID   int64
	AccountID       int64
	Amount          *int64 // main currency minor units; debits positive, credits negative
	Quantity        *int64 // account currency minor units; debits positive, credits negative
	AmountEstimated bool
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

func InsertSplit(ctx context.Context, e Execer, s SplitRow) (int64, error) {
	qty := s.Quantity
	if qty == nil && s.Amount != nil {
		qty = s.Amount
	}
	res, err := e.ExecContext(ctx,
		`INSERT INTO splits (transaction_id, account_id, amount, quantity, amount_estimated, memo)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		s.TransactionID, s.AccountID, s.Amount, qty, s.AmountEstimated, s.Memo)
	if err != nil {
		return 0, fmt.Errorf("insert split: %w", err)
	}
	return res.LastInsertId()
}

type SplitRecord struct {
	ID        int64
	AccountID int64
	Amount    *int64
	Quantity  *int64
}

// GetTransaction wraps sql.ErrNoRows when missing.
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
		`SELECT id, account_id, amount, quantity FROM splits WHERE transaction_id = ? ORDER BY id`, transactionID)
	if err != nil {
		return nil, fmt.Errorf("list splits: %w", err)
	}
	defer rows.Close()
	var out []SplitRecord
	for rows.Next() {
		var (
			s   SplitRecord
			amt sql.NullInt64
			qty sql.NullInt64
		)
		if err := rows.Scan(&s.ID, &s.AccountID, &amt, &qty); err != nil {
			return nil, err
		}
		if amt.Valid {
			s.Amount = &amt.Int64
		}
		if qty.Valid {
			s.Quantity = &qty.Int64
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

// UpdateForecastSplit changes a forecast split's account, amount, quantity (nil while unknown)
// and estimated flag, keeping its memo and tags.
func UpdateForecastSplit(ctx context.Context, e Execer, splitID, accountID int64, amount, quantity *int64, estimated bool) error {
	_, err := e.ExecContext(ctx, `UPDATE splits SET account_id = ?, amount = ?, quantity = ?, amount_estimated = ? WHERE id = ?`,
		accountID, amount, quantity, estimated, splitID)
	if err != nil {
		return fmt.Errorf("update forecast split: %w", err)
	}
	return nil
}

// UpdateSplitAccountAmount changes a split's account, amount, and quantity, keeping its memo and
// tags. With resetReconcile the reconcile state goes back to 'none'.
func UpdateSplitAccountAmount(ctx context.Context, e Execer, splitID, accountID, amount, quantity int64, resetReconcile bool) error {
	q := `UPDATE splits SET account_id = ?, amount = ?, quantity = ? WHERE id = ?`
	if resetReconcile {
		q = `UPDATE splits SET account_id = ?, amount = ?, quantity = ?,
		            reconcile_state = 'none', reconcile_date = NULL WHERE id = ?`
	}
	_, err := e.ExecContext(ctx, q, accountID, amount, quantity, splitID)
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

type SplitDetailRow struct {
	ID              int64
	AccountID       int64
	AccountPath     string
	AccountType     string
	AccountCurrency string
	Amount          *int64 // main currency minor units; debits positive, credits negative
	Quantity        *int64 // account currency minor units; debits positive, credits negative
	Estimated       bool
	Memo            string
	ReconcileState  string // none | cleared | reconciled
	ReconcileDate   *string
}

// ListSplitDetails returns the splits of a transaction with their account path and type and
// their reconcile state, ordered by id (the order they were written).
func ListSplitDetails(ctx context.Context, q Querier, transactionID int64) ([]SplitDetailRow, error) {
	rows, err := q.QueryContext(ctx,
		`SELECT s.id, s.account_id, a.type, a.currency, s.amount, s.quantity, s.amount_estimated, s.memo,
		        s.reconcile_state, s.reconcile_date
		 FROM splits s JOIN accounts a ON a.id = s.account_id
		 WHERE s.transaction_id = ? ORDER BY s.id`, transactionID)
	if err != nil {
		return nil, fmt.Errorf("list split details: %w", err)
	}
	var out []SplitDetailRow
	for rows.Next() {
		var (
			s    SplitDetailRow
			amt  sql.NullInt64
			qty  sql.NullInt64
			date sql.NullString
		)
		if err := rows.Scan(&s.ID, &s.AccountID, &s.AccountType, &s.AccountCurrency, &amt, &qty, &s.Estimated, &s.Memo,
			&s.ReconcileState, &date); err != nil {
			rows.Close()
			return nil, err
		}
		if amt.Valid {
			s.Amount = &amt.Int64
		}
		if qty.Valid {
			s.Quantity = &qty.Int64
		}
		if date.Valid {
			s.ReconcileDate = &date.String
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close() // release the connection before the path queries below
	for i := range out {
		p, err := AccountPath(ctx, q, out[i].AccountID)
		if err != nil {
			return nil, err
		}
		out[i].AccountPath = p
	}
	return out, nil
}

type SplitTagRef struct {
	SplitID int64
	TagID   int64
}

func ListSplitTagsOfTransaction(ctx context.Context, q Querier, transactionID int64) ([]SplitTagRef, error) {
	rows, err := q.QueryContext(ctx,
		`SELECT st.split_id, st.tag_id
		 FROM split_tags st
		 JOIN splits s ON s.id = st.split_id
		 WHERE s.transaction_id = ? ORDER BY st.split_id, st.tag_id`, transactionID)
	if err != nil {
		return nil, fmt.Errorf("list transaction split tags: %w", err)
	}
	defer rows.Close()
	var out []SplitTagRef
	for rows.Next() {
		var r SplitTagRef
		if err := rows.Scan(&r.SplitID, &r.TagID); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// UpdateSplitFull rewrites a split's account, amount, quantity and memo. With resetReconcile the
// reconcile state goes back to 'none' (the figures no longer match what was reconciled).
func UpdateSplitFull(ctx context.Context, e Execer, splitID, accountID, amount, quantity int64, memo string, resetReconcile bool) error {
	q := `UPDATE splits SET account_id = ?, amount = ?, quantity = ?, memo = ? WHERE id = ?`
	if resetReconcile {
		q = `UPDATE splits SET account_id = ?, amount = ?, quantity = ?, memo = ?,
		            reconcile_state = 'none', reconcile_date = NULL WHERE id = ?`
	}
	if _, err := e.ExecContext(ctx, q, accountID, amount, quantity, memo, splitID); err != nil {
		return fmt.Errorf("update split: %w", err)
	}
	return nil
}

// DeleteSplit removes one split; its split tags cascade-delete.
func DeleteSplit(ctx context.Context, e Execer, splitID int64) error {
	if _, err := e.ExecContext(ctx, `DELETE FROM splits WHERE id = ?`, splitID); err != nil {
		return fmt.Errorf("delete split: %w", err)
	}
	return nil
}

// TransactionScheduleName returns the schedule a transaction belongs to and its name (0 and empty for none).
func TransactionScheduleName(ctx context.Context, q Querier, id int64) (int64, string, error) {
	var (
		sid  int64
		name string
	)
	err := q.QueryRowContext(ctx, `
		SELECT COALESCE(s.id, 0), COALESCE(s.name, '')
		FROM transactions t LEFT JOIN scheduled_transactions s ON s.id = t.schedule_id
		WHERE t.id = ?`, id).Scan(&sid, &name)
	if err != nil {
		return 0, "", fmt.Errorf("transaction schedule %d: %w", id, err)
	}
	return sid, name, nil
}

// SetTransactionDescription rewrites only the description of a transaction.
func SetTransactionDescription(ctx context.Context, e Execer, id int64, description string) error {
	if _, err := e.ExecContext(ctx, `UPDATE transactions SET description = ? WHERE id = ?`, description, id); err != nil {
		return fmt.Errorf("set description %d: %w", id, err)
	}
	return nil
}
