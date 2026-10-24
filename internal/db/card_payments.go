package db

import (
	"context"
	"database/sql"
	"fmt"
)

// InsertStatementPayment links a transaction to the statement (card and closing month) it pays.
func InsertStatementPayment(ctx context.Context, e Execer, accountID int64, closingMonth string, transactionID int64) error {
	_, err := e.ExecContext(ctx,
		`INSERT INTO card_statement_payments (account_id, closing_month, transaction_id) VALUES (?, ?, ?)`,
		accountID, closingMonth, transactionID)
	return wrapErr("insert statement payment", err)
}

// DeleteStatementPayment removes the link of a transaction; it reports whether there was one.
func DeleteStatementPayment(ctx context.Context, e Execer, transactionID int64) (bool, error) {
	res, err := e.ExecContext(ctx, `DELETE FROM card_statement_payments WHERE transaction_id = ?`, transactionID)
	if err != nil {
		return false, fmt.Errorf("delete statement payment: %w", err)
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// StatementPaymentOf returns the statement a transaction is linked to ("" when it is not).
func StatementPaymentOf(ctx context.Context, q Querier, transactionID int64) (accountID int64, closingMonth string, err error) {
	err = q.QueryRowContext(ctx,
		`SELECT account_id, closing_month FROM card_statement_payments WHERE transaction_id = ?`, transactionID).
		Scan(&accountID, &closingMonth)
	if err == sql.ErrNoRows {
		return 0, "", nil
	}
	return accountID, closingMonth, err
}

// StatementPaid is what the linked payments of one statement add up to: the card's debit amounts
// (positive, a payment lowers the debt) of the posted transactions.
type StatementPaid struct {
	Amount int64
	Count  int
}

// ListStatementPaid returns the paid amounts of a card's statements by closing month.
func ListStatementPaid(ctx context.Context, q Querier, accountID int64) (map[string]StatementPaid, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT p.closing_month, COALESCE(SUM(s.amount), 0), COUNT(*)
		FROM card_statement_payments p
		JOIN transactions t ON t.id = p.transaction_id AND t.status = 'posted'
		JOIN splits s ON s.transaction_id = t.id AND s.account_id = p.account_id
		WHERE p.account_id = ?
		GROUP BY p.closing_month`, accountID)
	if err != nil {
		return nil, fmt.Errorf("list statement paid: %w", err)
	}
	defer rows.Close()
	out := map[string]StatementPaid{}
	for rows.Next() {
		var (
			month string
			p     StatementPaid
		)
		if err := rows.Scan(&month, &p.Amount, &p.Count); err != nil {
			return nil, fmt.Errorf("list statement paid: %w", err)
		}
		out[month] = p
	}
	return out, rows.Err()
}

// PaymentCandidate is a transfer into a card that could pay a statement.
type PaymentCandidate struct {
	TransactionID int64
	Date          string
	Description   string
	// Amount is the card split's raw amount (a payment lowers the debt, so it is positive).
	Amount int64
	// LinkedMonth is the statement it is already linked to, empty when free.
	LinkedMonth string
}

// ListPaymentCandidates returns the posted transfers into a card (a positive card split in a
// transaction that has no Income/Expenses split) dated between two dates, inclusive, oldest first.
func ListPaymentCandidates(ctx context.Context, q Querier, accountID int64, from, to string) ([]PaymentCandidate, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT t.id, t.date, t.description, s.amount, COALESCE(p.closing_month, '')
		FROM splits s
		JOIN transactions t ON t.id = s.transaction_id
		LEFT JOIN card_statement_payments p ON p.transaction_id = t.id
		WHERE s.account_id = ? AND t.status = 'posted' AND s.amount > 0 AND t.date BETWEEN ? AND ?
		  AND NOT `+cardSpendingFilter+`
		  AND EXISTS (SELECT 1 FROM splits o JOIN accounts oa ON oa.id = o.account_id
		              WHERE o.transaction_id = t.id AND o.id <> s.id AND oa.type = 'asset')
		ORDER BY t.date, t.id`, accountID, from, to)
	if err != nil {
		return nil, fmt.Errorf("list payment candidates: %w", err)
	}
	defer rows.Close()
	var out []PaymentCandidate
	for rows.Next() {
		var c PaymentCandidate
		if err := rows.Scan(&c.TransactionID, &c.Date, &c.Description, &c.Amount, &c.LinkedMonth); err != nil {
			return nil, fmt.Errorf("list payment candidates: %w", err)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// IsCardPayment reports whether a transaction is a payment into the card: posted, a positive split
// on the card, and no Income/Expenses split. Amount is that split's raw amount.
func IsCardPayment(ctx context.Context, q Querier, accountID, transactionID int64) (ok bool, amount int64, err error) {
	var n int
	err = q.QueryRowContext(ctx, `
		SELECT s.amount, 1
		FROM splits s JOIN transactions t ON t.id = s.transaction_id
		WHERE s.account_id = ? AND t.id = ? AND t.status = 'posted' AND s.amount > 0
		  AND NOT `+cardSpendingFilter+`
		LIMIT 1`, accountID, transactionID).Scan(&amount, &n)
	if err == sql.ErrNoRows {
		return false, 0, nil
	}
	return err == nil, amount, err
}

// LinkedPayment is a transaction linked to a statement.
type LinkedPayment struct {
	TransactionID int64
	Date          string
	Description   string
	// Amount is the card split's raw amount (positive, it lowers the debt).
	Amount int64
}

// ListLinkedPayments returns the posted payments linked to one statement, oldest first.
func ListLinkedPayments(ctx context.Context, q Querier, accountID int64, closingMonth string) ([]LinkedPayment, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT t.id, t.date, t.description, s.amount
		FROM card_statement_payments p
		JOIN transactions t ON t.id = p.transaction_id AND t.status = 'posted'
		JOIN splits s ON s.transaction_id = t.id AND s.account_id = p.account_id
		WHERE p.account_id = ? AND p.closing_month = ?
		ORDER BY t.date, t.id`, accountID, closingMonth)
	if err != nil {
		return nil, fmt.Errorf("list linked payments: %w", err)
	}
	defer rows.Close()
	var out []LinkedPayment
	for rows.Next() {
		var p LinkedPayment
		if err := rows.Scan(&p.TransactionID, &p.Date, &p.Description, &p.Amount); err != nil {
			return nil, fmt.Errorf("list linked payments: %w", err)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
