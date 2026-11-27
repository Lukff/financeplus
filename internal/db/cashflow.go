package db

import (
	"context"
	"database/sql"
	"fmt"
)

// CashAccountRow is an asset account with its raw posted balance, the base of the cash flow
// projection. Group is the name of the parent when it is not a root account.
type CashAccountRow struct {
	ID          int64
	ParentID    int64 // 0 for a root account
	Name        string
	Currency    string
	Group       string
	Subtype     string
	Placeholder bool
	Hidden      bool
	Closed      bool
	// Raw is the sum of the account's own posted splits (debit positive), in the account's currency.
	Raw int64
}

// ListCashAccounts returns every asset account (placeholders included, so the caller can walk the
// tree) with its own posted balance. Forecast entries never count.
func ListCashAccounts(ctx context.Context, q Querier) ([]CashAccountRow, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT a.id, COALESCE(a.parent_id, 0), a.name, a.currency, COALESCE(p.name, ''), COALESCE(a.subtype, ''),
		       a.placeholder, a.hidden, a.closed,
		       COALESCE(SUM(CASE WHEN t.status = 'posted' THEN s.quantity END), 0)
		FROM accounts a
		LEFT JOIN accounts p ON p.id = a.parent_id AND p.parent_id IS NOT NULL
		LEFT JOIN splits s ON s.account_id = a.id
		LEFT JOIN transactions t ON t.id = s.transaction_id
		WHERE a.type = 'asset'
		GROUP BY a.id
		ORDER BY COALESCE(p.name, '') COLLATE NOCASE, a.name COLLATE NOCASE, a.id`)
	if err != nil {
		return nil, fmt.Errorf("cash accounts: %w", err)
	}
	defer rows.Close()
	var out []CashAccountRow
	for rows.Next() {
		var r CashAccountRow
		if err := rows.Scan(&r.ID, &r.ParentID, &r.Name, &r.Currency, &r.Group, &r.Subtype, &r.Placeholder, &r.Hidden, &r.Closed, &r.Raw); err != nil {
			return nil, fmt.Errorf("cash accounts: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

type CardAccountRow struct {
	ID   int64
	Name string
}

// ListCreditCards excludes placeholder accounts, oldest first.
func ListCreditCards(ctx context.Context, q Querier) ([]CardAccountRow, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT id, name FROM accounts
		WHERE type = 'liability' AND subtype = 'credit_card' AND placeholder = 0
		ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("credit cards: %w", err)
	}
	defer rows.Close()
	var out []CardAccountRow
	for rows.Next() {
		var r CardAccountRow
		if err := rows.Scan(&r.ID, &r.Name); err != nil {
			return nil, fmt.Errorf("credit cards: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// CardLastPayers returns, per credit card, the asset account the card was last paid from: the
// counterpart asset split of the most recent posted payment (a positive card split in a transaction
// with no Income/Expenses split). Cards that were never paid are absent.
func CardLastPayers(ctx context.Context, q Querier) (map[int64]int64, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT s.account_id, x.account_id
		FROM splits s
		JOIN accounts ca ON ca.id = s.account_id AND ca.type = 'liability' AND ca.subtype = 'credit_card'
		JOIN transactions t ON t.id = s.transaction_id AND t.status = 'posted'
		JOIN splits x ON x.transaction_id = t.id AND x.id <> s.id
		JOIN accounts xa ON xa.id = x.account_id AND xa.type = 'asset'
		WHERE s.amount > 0 AND x.amount < 0 AND NOT `+cardSpendingFilter+`
		ORDER BY t.date, t.id, s.id, x.id`)
	if err != nil {
		return nil, fmt.Errorf("card last payers: %w", err)
	}
	defer rows.Close()
	out := map[int64]int64{}
	for rows.Next() {
		var card, payer int64
		if err := rows.Scan(&card, &payer); err != nil {
			return nil, fmt.Errorf("card last payers: %w", err)
		}
		out[card] = payer // later rows are more recent
	}
	return out, rows.Err()
}

type ForecastSplitRow struct {
	TransactionID     int64
	Date              string
	Description       string
	ScheduleID        int64
	InstallmentPlanID int64
	AccountID         int64
	Currency          string
	// Amount is the raw amount (debit positive); nil when the entry has no amount yet.
	Amount    *int64
	Quantity  *int64
	Estimated bool
}

// ListForecastSplits returns the splits of forecast entries dated up to `to` (inclusive) that sit
// on one of the accounts, oldest entry first. Overdue entries (dated before today) are included;
// the caller tells them apart.
func ListForecastSplits(ctx context.Context, q Querier, accountIDs []int64, to string) ([]ForecastSplitRow, error) {
	if len(accountIDs) == 0 {
		return nil, nil
	}
	marks, args := idArgs(accountIDs)
	args = append(args, to)
	rows, err := q.QueryContext(ctx, `
		SELECT t.id, t.date, t.description, COALESCE(t.schedule_id, 0), COALESCE(t.installment_plan_id, 0),
		       s.account_id, a.currency, s.amount, s.quantity, s.amount_estimated
		FROM splits s
		JOIN transactions t ON t.id = s.transaction_id
		JOIN accounts a ON a.id = s.account_id
		WHERE t.status = 'forecast' AND s.account_id IN (`+marks+`) AND t.date <= ?
		ORDER BY t.date, t.id, s.id`, args...)
	if err != nil {
		return nil, fmt.Errorf("forecast splits: %w", err)
	}
	defer rows.Close()
	var out []ForecastSplitRow
	for rows.Next() {
		var (
			r           ForecastSplitRow
			amount, qty sql.NullInt64
		)
		if err := rows.Scan(&r.TransactionID, &r.Date, &r.Description, &r.ScheduleID, &r.InstallmentPlanID,
			&r.AccountID, &r.Currency, &amount, &qty, &r.Estimated); err != nil {
			return nil, fmt.Errorf("forecast splits: %w", err)
		}
		if amount.Valid {
			r.Amount = &amount.Int64
		}
		if qty.Valid {
			r.Quantity = &qty.Int64
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

type ForecastCardPaymentRow struct {
	TransactionID int64
	Date          string
	CardID        int64
	// Amount is the card split's raw amount (positive: it lowers the debt); nil when unknown.
	Amount *int64
}

// ListForecastCardPayments returns the forecast entries dated between from and to (inclusive) that
// pay a credit card: a positive (or still unknown) split on the card in an entry with no
// Income/Expenses split.
func ListForecastCardPayments(ctx context.Context, q Querier, from, to string) ([]ForecastCardPaymentRow, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT t.id, t.date, s.account_id, s.amount
		FROM splits s
		JOIN accounts ca ON ca.id = s.account_id AND ca.type = 'liability' AND ca.subtype = 'credit_card'
		JOIN transactions t ON t.id = s.transaction_id AND t.status = 'forecast'
		WHERE (s.amount IS NULL OR s.amount > 0) AND t.date BETWEEN ? AND ?
		  AND NOT `+cardSpendingFilter+`
		ORDER BY t.date, t.id, s.id`, from, to)
	if err != nil {
		return nil, fmt.Errorf("forecast card payments: %w", err)
	}
	defer rows.Close()
	var out []ForecastCardPaymentRow
	for rows.Next() {
		var (
			r      ForecastCardPaymentRow
			amount sql.NullInt64
		)
		if err := rows.Scan(&r.TransactionID, &r.Date, &r.CardID, &amount); err != nil {
			return nil, fmt.Errorf("forecast card payments: %w", err)
		}
		if amount.Valid {
			r.Amount = &amount.Int64
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
