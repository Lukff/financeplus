package db

import (
	"context"
	"database/sql"
	"fmt"
)

// InstallmentPlan is a row of installment_plans with its tags.
type InstallmentPlan struct {
	ID           int64
	AccountID    int64
	PurchaseDate string
	Count        int
	Total        int64
	Description  string
	PayeeID      int64 // 0 for none
	Ended        bool
	TagIDs       []int64
}

// InsertInstallmentPlan inserts a plan (without tags) and returns its id.
func InsertInstallmentPlan(ctx context.Context, e Execer, p InstallmentPlan) (int64, error) {
	var payee any
	if p.PayeeID != 0 {
		payee = p.PayeeID
	}
	res, err := e.ExecContext(ctx,
		`INSERT INTO installment_plans (account_id, purchase_date, count, total, description, payee_id)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		p.AccountID, p.PurchaseDate, p.Count, p.Total, p.Description, payee)
	if err != nil {
		return 0, fmt.Errorf("insert installment plan: %w", err)
	}
	return res.LastInsertId()
}

// UpdateInstallmentPlan rewrites the count, total, payee and ended flag of a plan.
func UpdateInstallmentPlan(ctx context.Context, e Execer, p InstallmentPlan) error {
	var payee any
	if p.PayeeID != 0 {
		payee = p.PayeeID
	}
	_, err := e.ExecContext(ctx,
		`UPDATE installment_plans SET count = ?, total = ?, payee_id = ?, ended = ? WHERE id = ?`,
		p.Count, p.Total, payee, p.Ended, p.ID)
	return wrapErr("update installment plan", err)
}

// DeleteInstallmentPlan deletes a plan; its transactions keep existing, detached.
func DeleteInstallmentPlan(ctx context.Context, e Execer, id int64) error {
	_, err := e.ExecContext(ctx, `DELETE FROM installment_plans WHERE id = ?`, id)
	return wrapErr("delete installment plan", err)
}

// ReplaceInstallmentPlanTags sets the tags of a plan.
func ReplaceInstallmentPlanTags(ctx context.Context, e Execer, planID int64, tagIDs []int64) error {
	if _, err := e.ExecContext(ctx, `DELETE FROM installment_plan_tags WHERE plan_id = ?`, planID); err != nil {
		return fmt.Errorf("clear plan tags: %w", err)
	}
	for _, t := range tagIDs {
		if _, err := e.ExecContext(ctx, `INSERT INTO installment_plan_tags (plan_id, tag_id) VALUES (?, ?)`, planID, t); err != nil {
			return fmt.Errorf("insert plan tag: %w", err)
		}
	}
	return nil
}

// GetInstallmentPlan returns a plan with its tags; a missing id wraps sql.ErrNoRows.
func GetInstallmentPlan(ctx context.Context, q Querier, id int64) (InstallmentPlan, error) {
	var (
		p     InstallmentPlan
		payee sql.NullInt64
	)
	err := q.QueryRowContext(ctx,
		`SELECT id, account_id, purchase_date, count, total, description, payee_id, ended
		 FROM installment_plans WHERE id = ?`, id).
		Scan(&p.ID, &p.AccountID, &p.PurchaseDate, &p.Count, &p.Total, &p.Description, &payee, &p.Ended)
	if err != nil {
		return InstallmentPlan{}, fmt.Errorf("get installment plan %d: %w", id, err)
	}
	p.PayeeID = payee.Int64
	rows, err := q.QueryContext(ctx, `SELECT tag_id FROM installment_plan_tags WHERE plan_id = ? ORDER BY tag_id`, id)
	if err != nil {
		return InstallmentPlan{}, fmt.Errorf("plan tags: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var t int64
		if err := rows.Scan(&t); err != nil {
			return InstallmentPlan{}, err
		}
		p.TagIDs = append(p.TagIDs, t)
	}
	return p, rows.Err()
}

// ListCardPlans returns the ids of a card's plans that are not ended.
func ListCardPlans(ctx context.Context, q Querier, accountID int64) ([]int64, error) {
	rows, err := q.QueryContext(ctx, `SELECT id FROM installment_plans WHERE account_id = ? AND ended = 0 ORDER BY id`, accountID)
	if err != nil {
		return nil, fmt.Errorf("list card plans: %w", err)
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// PlanTransaction is a transaction of a plan: an installment (No > 0) or its discount (No == 0).
type PlanTransaction struct {
	TransactionID int64
	No            int
	Date          string
	Description   string
	Forecast      bool
	// Amount is the card split's raw amount: negative for an installment (a purchase), positive for
	// a discount.
	Amount int64
}

// ListPlanTransactions returns the transactions of a plan: installments by number, then discounts
// by date.
func ListPlanTransactions(ctx context.Context, q Querier, planID, cardID int64) ([]PlanTransaction, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT t.id, COALESCE(t.installment_no, 0), t.date, t.description, t.status = 'forecast', COALESCE(s.amount, 0)
		FROM transactions t
		JOIN splits s ON s.transaction_id = t.id AND s.account_id = ?
		WHERE t.installment_plan_id = ?
		ORDER BY t.installment_no IS NULL, t.installment_no, t.date, t.id`, cardID, planID)
	if err != nil {
		return nil, fmt.Errorf("list plan transactions: %w", err)
	}
	defer rows.Close()
	var out []PlanTransaction
	for rows.Next() {
		var p PlanTransaction
		if err := rows.Scan(&p.TransactionID, &p.No, &p.Date, &p.Description, &p.Forecast, &p.Amount); err != nil {
			return nil, fmt.Errorf("list plan transactions: %w", err)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// SetTransactionPlan links a transaction to a plan with its installment number (0 for none, as for a
// discount); planID 0 detaches it.
func SetTransactionPlan(ctx context.Context, e Execer, transactionID, planID int64, no int) error {
	var plan, n any
	if planID != 0 {
		plan = planID
		if no != 0 {
			n = no
		}
	}
	_, err := e.ExecContext(ctx, `UPDATE transactions SET installment_plan_id = ?, installment_no = ? WHERE id = ?`, plan, n, transactionID)
	return wrapErr("set transaction plan", err)
}

// TransactionPlan returns the plan and installment number of a transaction (zeros for none).
func TransactionPlan(ctx context.Context, q Querier, transactionID int64) (planID int64, no int, err error) {
	var p, n sql.NullInt64
	err = q.QueryRowContext(ctx, `SELECT installment_plan_id, installment_no FROM transactions WHERE id = ?`, transactionID).Scan(&p, &n)
	if err != nil {
		return 0, 0, fmt.Errorf("transaction plan: %w", err)
	}
	return p.Int64, int(n.Int64), nil
}

// SetTransactionStatusAndDate turns a forecast into a posted transaction (or the reverse) and moves it
// to a date. The posted amount trigger still applies.
func SetTransactionStatusAndDate(ctx context.Context, e Execer, id int64, status, date string) error {
	_, err := e.ExecContext(ctx,
		`UPDATE transactions SET status = ?, date = ?, updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now') WHERE id = ?`,
		status, date, id)
	return wrapErr("set transaction status", err)
}

// SetTransactionDate moves a transaction to another date.
func SetTransactionDate(ctx context.Context, e Execer, id int64, date string) error {
	_, err := e.ExecContext(ctx,
		`UPDATE transactions SET date = ?, updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now') WHERE id = ?`, date, id)
	return wrapErr("set transaction date", err)
}
