package db

import (
	"context"
	"database/sql"
	"fmt"
)

// CardStatementRow is what a card statement stores: the dates an imported invoice stated.
type CardStatementRow struct {
	AccountID    int64
	ClosingMonth string // YYYY-MM
	ClosingDate  string // YYYY-MM-DD
	DueDate      string // YYYY-MM-DD, empty when the invoice gave none
}

// UpsertCardStatement records the closing (and due) date an invoice stated for a card's statement.
// A due date that is empty keeps the one already stored.
func UpsertCardStatement(ctx context.Context, e Execer, r CardStatementRow) error {
	var due any
	if r.DueDate != "" {
		due = r.DueDate
	}
	_, err := e.ExecContext(ctx, `
		INSERT INTO card_statements (account_id, closing_month, closing_date, due_date) VALUES (?, ?, ?, ?)
		ON CONFLICT (account_id, closing_month) DO UPDATE SET
			closing_date = excluded.closing_date,
			due_date = COALESCE(excluded.due_date, card_statements.due_date),
			updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')`,
		r.AccountID, r.ClosingMonth, r.ClosingDate, due)
	return wrapErr("upsert card statement", err)
}

// ListCardStatements returns the stored statement rows of a card, by closing month.
func ListCardStatements(ctx context.Context, q Querier, accountID int64) (map[string]CardStatementRow, error) {
	rows, err := q.QueryContext(ctx,
		`SELECT closing_month, closing_date, COALESCE(due_date, '') FROM card_statements WHERE account_id = ?`, accountID)
	if err != nil {
		return nil, fmt.Errorf("list card statements: %w", err)
	}
	defer rows.Close()
	out := map[string]CardStatementRow{}
	for rows.Next() {
		r := CardStatementRow{AccountID: accountID}
		if err := rows.Scan(&r.ClosingMonth, &r.ClosingDate, &r.DueDate); err != nil {
			return nil, fmt.Errorf("list card statements: %w", err)
		}
		out[r.ClosingMonth] = r
	}
	return out, rows.Err()
}

// A card split belongs to a statement's spending when its transaction has an Income or Expenses
// split too (a purchase, a refund, a fee). A transfer into the card (a payment) or an opening
// balance has none, so it is never part of a statement's total.
const cardSpendingFilter = `
	EXISTS (SELECT 1 FROM splits o JOIN accounts oa ON oa.id = o.account_id
	        WHERE o.transaction_id = t.id AND o.id <> s.id AND oa.type IN ('income', 'expense'))`

// CardTotals sums a card's spending between two dates, inclusive. Posted is the raw sum of posted
// card splits (credits negative, so a purchase is negative); Forecast is the raw sum of the
// forecast ones that have an amount, with ForecastCount counting every forecast row, and
// ForecastUnknown those without an amount.
type CardTotals struct {
	Posted          int64
	PostedCount     int
	Forecast        int64
	ForecastCount   int
	ForecastUnknown int
}

// CardPeriodTotals returns the spending totals of a card between two dates, inclusive.
func CardPeriodTotals(ctx context.Context, q Querier, accountID int64, start, end string) (CardTotals, error) {
	var t CardTotals
	err := q.QueryRowContext(ctx, `
		SELECT
		  COALESCE(SUM(CASE WHEN t.status = 'posted' THEN s.amount END), 0),
		  COALESCE(SUM(t.status = 'posted'), 0),
		  COALESCE(SUM(CASE WHEN t.status = 'forecast' THEN s.amount END), 0),
		  COALESCE(SUM(t.status = 'forecast'), 0),
		  COALESCE(SUM(t.status = 'forecast' AND s.amount IS NULL), 0)
		FROM splits s JOIN transactions t ON t.id = s.transaction_id
		WHERE s.account_id = ? AND t.date BETWEEN ? AND ? AND `+cardSpendingFilter,
		accountID, start, end).
		Scan(&t.Posted, &t.PostedCount, &t.Forecast, &t.ForecastCount, &t.ForecastUnknown)
	if err != nil {
		return CardTotals{}, fmt.Errorf("card period totals: %w", err)
	}
	return t, nil
}

// CardDateRange returns the first and last date of any transaction (posted or forecast) on the
// card; both are empty when it has none.
func CardDateRange(ctx context.Context, q Querier, accountID int64) (first, last string, err error) {
	var f, l sql.NullString
	err = q.QueryRowContext(ctx, `
		SELECT MIN(t.date), MAX(t.date) FROM splits s JOIN transactions t ON t.id = s.transaction_id
		WHERE s.account_id = ?`, accountID).Scan(&f, &l)
	if err != nil {
		return "", "", fmt.Errorf("card date range: %w", err)
	}
	return f.String, l.String, nil
}

// CardStatementRowItem is a transaction listed inside a statement.
type CardStatementRowItem struct {
	TransactionID int64
	Date          string
	Time          string
	Description   string
	Payee         string
	// Amount is the card split's raw amount (credits negative); nil on a forecast without one.
	Amount   *int64
	Forecast bool
	// Payment is true for a transfer into the card or another entry with no Income/Expenses split.
	Payment bool
	// InstallmentPlanID, InstallmentNo and InstallmentCount tie it to an installment plan (zeros for none).
	InstallmentPlanID int64
	InstallmentNo     int
	InstallmentCount  int
	// ScheduleID is the scheduled transaction it comes from (0 for none).
	ScheduleID int64
}

// CardPeriodRows lists a card's transactions (posted and forecast) between two dates, inclusive,
// oldest first.
func CardPeriodRows(ctx context.Context, q Querier, accountID int64, start, end string) ([]CardStatementRowItem, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT t.id, t.date, COALESCE(t.time, ''), t.description, COALESCE(p.name, ''), s.amount,
		       t.status = 'forecast', NOT `+cardSpendingFilter+`,
		       COALESCE(t.installment_plan_id, 0), COALESCE(t.installment_no, 0), COALESCE(ip.count, 0), COALESCE(t.schedule_id, 0)
		FROM splits s
		JOIN transactions t ON t.id = s.transaction_id
		LEFT JOIN payees p ON p.id = t.payee_id
		LEFT JOIN installment_plans ip ON ip.id = t.installment_plan_id
		WHERE s.account_id = ? AND t.date BETWEEN ? AND ?
		ORDER BY t.date, COALESCE(t.time, '99:99'), t.id, s.id`, accountID, start, end)
	if err != nil {
		return nil, fmt.Errorf("card period rows: %w", err)
	}
	defer rows.Close()
	var out []CardStatementRowItem
	for rows.Next() {
		var (
			it     CardStatementRowItem
			amount sql.NullInt64
		)
		if err := rows.Scan(&it.TransactionID, &it.Date, &it.Time, &it.Description, &it.Payee, &amount, &it.Forecast, &it.Payment,
			&it.InstallmentPlanID, &it.InstallmentNo, &it.InstallmentCount, &it.ScheduleID); err != nil {
			return nil, fmt.Errorf("card period rows: %w", err)
		}
		if amount.Valid {
			it.Amount = &amount.Int64
		}
		out = append(out, it)
	}
	return out, rows.Err()
}
