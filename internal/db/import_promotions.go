package db

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"strings"
)

// Promotion is what a forecast was before an import line replaced it.
type Promotion struct {
	TransactionID int64
	BatchID       int64
	Date          string
	Time          *string
	Description   string
	PayeeID       int64 // 0 for none
	SplitA        PromotedSplit
	SplitB        PromotedSplit
	// TaggedSplitID is the split that carries the tags (0 for none); Tags are the ones it had.
	TaggedSplitID int64
	Tags          []int64
}

// PromotedSplit is a split as the forecast had it: the amount is nil while it was not defined.
type PromotedSplit struct {
	ID        int64
	Amount    *int64
	Estimated bool
}

func joinIDs(ids []int64) string {
	s := make([]string, len(ids))
	for i, id := range ids {
		s[i] = strconv.FormatInt(id, 10)
	}
	return strings.Join(s, ",")
}

func splitIDs(text string) []int64 {
	if text == "" {
		return nil
	}
	var out []int64
	for _, p := range strings.Split(text, ",") {
		if id, err := strconv.ParseInt(p, 10, 64); err == nil {
			out = append(out, id)
		}
	}
	return out
}

// InsertPromotion records what a forecast was before it was promoted.
func InsertPromotion(ctx context.Context, e Execer, p Promotion) error {
	var payee any
	if p.PayeeID != 0 {
		payee = p.PayeeID
	}
	_, err := e.ExecContext(ctx, `
		INSERT INTO import_promotions
		  (transaction_id, batch_id, original_date, original_time, original_description, original_payee_id,
		   split_a_id, split_a_amount, split_a_estimated, split_b_id, split_b_amount, split_b_estimated,
		   tagged_split_id, original_tags)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		p.TransactionID, p.BatchID, p.Date, p.Time, p.Description, payee,
		p.SplitA.ID, p.SplitA.Amount, p.SplitA.Estimated, p.SplitB.ID, p.SplitB.Amount, p.SplitB.Estimated,
		p.TaggedSplitID, joinIDs(p.Tags))
	return wrapErr("insert promotion", err)
}

// ListPromotions returns the promotions of an import batch.
func ListPromotions(ctx context.Context, q Querier, batchID int64) ([]Promotion, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT transaction_id, batch_id, original_date, original_time, original_description, COALESCE(original_payee_id, 0),
		       split_a_id, split_a_amount, split_a_estimated, split_b_id, split_b_amount, split_b_estimated,
		       tagged_split_id, original_tags
		FROM import_promotions WHERE batch_id = ? ORDER BY transaction_id`, batchID)
	if err != nil {
		return nil, fmt.Errorf("list promotions: %w", err)
	}
	defer rows.Close()
	var out []Promotion
	for rows.Next() {
		var (
			p        Promotion
			tm       sql.NullString
			aAmt     sql.NullInt64
			bAmt     sql.NullInt64
			tagsText string
		)
		if err := rows.Scan(&p.TransactionID, &p.BatchID, &p.Date, &tm, &p.Description, &p.PayeeID,
			&p.SplitA.ID, &aAmt, &p.SplitA.Estimated, &p.SplitB.ID, &bAmt, &p.SplitB.Estimated, &p.TaggedSplitID, &tagsText); err != nil {
			return nil, fmt.Errorf("list promotions: %w", err)
		}
		if tm.Valid {
			s := tm.String
			p.Time = &s
		}
		if aAmt.Valid {
			p.SplitA.Amount = &aAmt.Int64
		}
		if bAmt.Valid {
			p.SplitB.Amount = &bAmt.Int64
		}
		p.Tags = splitIDs(tagsText)
		out = append(out, p)
	}
	return out, rows.Err()
}

// DeletePromotion forgets a promotion (after it was undone).
func DeletePromotion(ctx context.Context, e Execer, transactionID int64) error {
	_, err := e.ExecContext(ctx, `DELETE FROM import_promotions WHERE transaction_id = ?`, transactionID)
	return wrapErr("delete promotion", err)
}

// SetSplitAmountOrNull sets the amount of a split (nil clears it) and the estimated flag.
func SetSplitAmountOrNull(ctx context.Context, e Execer, splitID int64, amount *int64, estimated bool) error {
	_, err := e.ExecContext(ctx, `UPDATE splits SET amount = ?, amount_estimated = ? WHERE id = ?`, amount, estimated, splitID)
	return wrapErr("set split amount", err)
}

// ForecastCandidate is a forecast transaction on an account that an imported line could replace.
type ForecastCandidate struct {
	TransactionID int64
	Date          string
	Description   string
	PayeeID       int64
	PayeeName     string
	// Amount is the raw amount of the account's split (debit positive); nil while it is not defined.
	Amount *int64
	// ExpectedSign is +1 when the account is the debit side of the forecast (the first split) and -1
	// when it is the credit side: the direction a matching line must have.
	ExpectedSign int
	Estimated    bool
	ScheduleID   int64
	PlanID       int64
	PlanNo       int
	PlanCount    int
	PlanName     string
}

// ListForecastCandidates returns the forecast transactions that touch an account, oldest first.
func ListForecastCandidates(ctx context.Context, q Querier, accountID int64) ([]ForecastCandidate, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT t.id, t.date, t.description, COALESCE(t.payee_id, 0), COALESCE(p.name, ''), s.amount,
		       CASE WHEN s.id = (SELECT MIN(z.id) FROM splits z WHERE z.transaction_id = t.id) THEN 1 ELSE -1 END,
		       s.amount_estimated, COALESCE(t.schedule_id, 0), COALESCE(t.installment_plan_id, 0),
		       COALESCE(t.installment_no, 0), COALESCE(ip.count, 0), COALESCE(ip.description, '')
		FROM splits s
		JOIN transactions t ON t.id = s.transaction_id
		LEFT JOIN payees p ON p.id = t.payee_id
		LEFT JOIN installment_plans ip ON ip.id = t.installment_plan_id
		WHERE s.account_id = ? AND t.status = 'forecast'
		  AND (SELECT COUNT(*) FROM splits z WHERE z.transaction_id = t.id) = 2
		  AND (t.schedule_id IS NOT NULL OR (t.installment_plan_id IS NOT NULL AND t.installment_no IS NOT NULL))
		ORDER BY t.date, t.id`, accountID)
	if err != nil {
		return nil, fmt.Errorf("list forecast candidates: %w", err)
	}
	defer rows.Close()
	var out []ForecastCandidate
	for rows.Next() {
		var (
			c   ForecastCandidate
			amt sql.NullInt64
		)
		if err := rows.Scan(&c.TransactionID, &c.Date, &c.Description, &c.PayeeID, &c.PayeeName, &amt, &c.ExpectedSign,
			&c.Estimated, &c.ScheduleID, &c.PlanID, &c.PlanNo, &c.PlanCount, &c.PlanName); err != nil {
			return nil, fmt.Errorf("list forecast candidates: %w", err)
		}
		if amt.Valid {
			c.Amount = &amt.Int64
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// ClearTransactionImportBatch detaches a transaction from its import batch.
func ClearTransactionImportBatch(ctx context.Context, e Execer, transactionID int64) error {
	_, err := e.ExecContext(ctx, `UPDATE transactions SET import_batch_id = NULL WHERE id = ?`, transactionID)
	return wrapErr("clear transaction import batch", err)
}

// InsertImportCreatedPlan records that a batch created an installment plan.
func InsertImportCreatedPlan(ctx context.Context, e Execer, batchID, planID int64) error {
	_, err := e.ExecContext(ctx, `INSERT INTO import_created_plans (plan_id, batch_id) VALUES (?, ?)`, planID, batchID)
	return wrapErr("insert import created plan", err)
}

// ListImportCreatedPlans returns the plans a batch created.
func ListImportCreatedPlans(ctx context.Context, q Querier, batchID int64) ([]int64, error) {
	rows, err := q.QueryContext(ctx, `SELECT plan_id FROM import_created_plans WHERE batch_id = ? ORDER BY plan_id`, batchID)
	if err != nil {
		return nil, fmt.Errorf("list import created plans: %w", err)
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
