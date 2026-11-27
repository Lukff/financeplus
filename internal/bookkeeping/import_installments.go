package bookkeeping

import (
	"context"
	"database/sql"
	"errors"

	"financeplus/internal/db"
	"financeplus/internal/installment"
)

// PlanFromImportedLine turns a transaction the import just created (an installment of a card purchase
// whose plan was never registered, "Parcela 3/10") into an installment of a new plan: the remaining
// installments become forecasts in the following statements, with the payee and tags of the line.
// The batch remembers the plan, so undoing the import takes it away again. The card needs its closing
// and due day.
func (w *ImportWriter) PlanFromImportedLine(batchID, transactionID int64) (int64, error) {
	t, err := db.GetTransaction(w.ctx, w.tx, transactionID)
	if err != nil {
		return 0, err
	}
	m, ok := installment.Parse(t.Description)
	if !ok {
		return 0, ErrPlanInvalidSelection.With("transaction_id", transactionID)
	}
	planID, err := groupInTx(w.ctx, w.tx, GroupInstallmentsInput{
		TransactionIDs: []int64{transactionID}, Count: m.Count, CreateRemaining: true, OnlyAfter: true,
	})
	if err != nil {
		return 0, err
	}
	return planID, db.InsertImportCreatedPlan(w.ctx, w.tx, batchID, planID)
}

// ImportedDiscount is what PostDiscount gave the transaction, for the import line to record.
type ImportedDiscount struct {
	TransactionID int64
	PayeeID       int64 // 0 for none
	TagIDs        []int64
}

// PostDiscount records an imported credit as the discount of an installment plan: a credit on the
// card against the plan's Expenses account, with the plan's tags and payee, linked to the plan like the
// one "Antecipar parcelas" records. The batch owns it, so the undo deletes it like any created line.
func (w *ImportWriter) PostDiscount(batchID, accountID, planID int64, date, time string, amount, quantity int64, description string) (ImportedDiscount, error) {
	d, err := GetInstallmentPlan(w.ctx, w.tx, planID)
	if err != nil {
		return ImportedDiscount{}, err
	}
	if d.Plan.AccountID != accountID || quantity <= 0 {
		return ImportedDiscount{}, ErrPlanInvalidSelection.With("plan_id", planID, "account_id", accountID)
	}
	pw, err := planWriterOf(w.ctx, w.tx, d.Plan, installmentsOf(d.Items))
	if err != nil {
		return ImportedDiscount{}, err
	}
	in := TransactionInput{
		Date: date, Description: description, PayeeID: pw.payeeID, Status: StatusPosted,
		Splits: []SplitInput{
			{AccountID: accountID, Amount: Amt(amount), Quantity: Amt(quantity)},
			{AccountID: pw.expenseID, Amount: Amt(-amount), Quantity: Amt(-amount)},
		},
	}
	if time != "" {
		t := time
		in.Time = &t
	}
	if err := validate(in); err != nil {
		return ImportedDiscount{}, err
	}
	id, err := postInTx(w.ctx, w.tx, in)
	if err != nil {
		return ImportedDiscount{}, err
	}
	if err := db.SetTransactionPlan(w.ctx, w.tx, id, planID, 0); err != nil {
		return ImportedDiscount{}, err
	}
	if err := db.SetTransactionImportBatch(w.ctx, w.tx, id, batchID); err != nil {
		return ImportedDiscount{}, err
	}
	if len(pw.tagIDs) > 0 {
		splits, err := db.ListTransactionSplits(w.ctx, w.tx, id)
		if err != nil {
			return ImportedDiscount{}, err
		}
		if err := db.ReplaceSplitTags(w.ctx, w.tx, splits[1].ID, pw.tagIDs); err != nil {
			return ImportedDiscount{}, err
		}
	}
	out := ImportedDiscount{TransactionID: id, TagIDs: pw.tagIDs}
	if pw.payeeID != nil {
		out.PayeeID = *pw.payeeID
	}
	return out, nil
}

// removeCreatedPlans takes away the plans an import created when the undo left nothing but their
// forecast installments: those forecasts and the plan go. A plan that kept something real (another
// installment, a discount) stays as it is.
func removeCreatedPlans(ctx context.Context, tx *sql.Tx, batchID int64) error {
	ids, err := db.ListImportCreatedPlans(ctx, tx, batchID)
	if err != nil {
		return err
	}
	for _, id := range ids {
		d, err := GetInstallmentPlan(ctx, tx, id)
		if err != nil {
			if errors.Is(err, ErrPlanNotFound) {
				continue
			}
			return err
		}
		onlyForecasts := true
		for _, it := range d.Items {
			if !it.Forecast || it.No == 0 {
				onlyForecasts = false
			}
		}
		if !onlyForecasts {
			continue
		}
		for _, it := range d.Items {
			if _, err := db.DeleteTransaction(ctx, tx, it.TransactionID); err != nil {
				return err
			}
		}
		if err := db.DeleteInstallmentPlan(ctx, tx, id); err != nil {
			return err
		}
	}
	return nil
}

// countRemovablePlans says how many plans created by the batch removeCreatedPlans would remove, given
// the transactions the undo deletes.
func countRemovablePlans(ctx context.Context, q db.Querier, batchID int64, deleted []int64) (int, error) {
	ids, err := db.ListImportCreatedPlans(ctx, q, batchID)
	if err != nil {
		return 0, err
	}
	gone := map[int64]bool{}
	for _, id := range deleted {
		gone[id] = true
	}
	n := 0
	for _, id := range ids {
		d, err := GetInstallmentPlan(ctx, q, id)
		if err != nil {
			if errors.Is(err, ErrPlanNotFound) {
				continue
			}
			return 0, err
		}
		only := true
		for _, it := range d.Items {
			if !gone[it.TransactionID] && (!it.Forecast || it.No == 0) {
				only = false
			}
		}
		if only {
			n++
		}
	}
	return n, nil
}
