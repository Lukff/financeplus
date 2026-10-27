package bookkeeping

import (
	"context"
	"database/sql"
	"errors"

	"financeplus/internal/db"
	"financeplus/internal/errs"
)

// ErrForecastMismatch: the forecast an import line should replace does not fit it (it is not a
// forecast of that account with two parts, or the line goes the other way).
var ErrForecastMismatch = errs.New("import_forecast_mismatch")

// PromoteInput is an import line that replaces a forecast transaction.
type PromoteInput struct {
	TransactionID int64
	AccountID     int64  // the account the file belongs to
	Date          string // YYYY-MM-DD
	Time          string // HH:MM, empty when none
	// Amount is signed from the account's side (a purchase on a card is negative).
	Amount      int64
	Description string
	// PayeeID, when set, replaces the forecast's payee; nil keeps it.
	PayeeID *int64
	// TagIDs, when not empty, replace the tags of the forecast; empty keeps them.
	TagIDs []int64
}

type promotedSplitRow struct {
	id        int64
	accountID int64
	amount    *int64
	estimated bool
}

func loadTwoSplits(ctx context.Context, tx *sql.Tx, id int64) ([]promotedSplitRow, error) {
	rows, err := tx.QueryContext(ctx, `SELECT id, account_id, amount, amount_estimated FROM splits WHERE transaction_id = ? ORDER BY id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []promotedSplitRow
	for rows.Next() {
		var (
			r   promotedSplitRow
			amt sql.NullInt64
		)
		if err := rows.Scan(&r.id, &r.accountID, &amt, &r.estimated); err != nil {
			return nil, err
		}
		if amt.Valid {
			r.amount = &amt.Int64
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// PromoteForecast turns a forecast transaction into the real one an import line describes: the
// line's date, description and amount, the forecast's payee and tags unless the line brings its own,
// and its link to the schedule or the installment plan untouched. What the forecast was is kept so
// undoing the import can bring it back. The transaction belongs to the batch from now on.
func (w *ImportWriter) PromoteForecast(batchID int64, in PromoteInput) error {
	mismatch := func() error {
		return ErrForecastMismatch.With("transaction_id", in.TransactionID, "account_id", in.AccountID)
	}
	t, err := db.GetTransaction(w.ctx, w.tx, in.TransactionID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrTransactionNotFound.With("transaction_id", in.TransactionID)
	}
	if err != nil {
		return err
	}
	if t.Status != StatusForecast || in.Amount == 0 {
		return mismatch()
	}
	splits, err := loadTwoSplits(w.ctx, w.tx, in.TransactionID)
	if err != nil {
		return err
	}
	if len(splits) != 2 {
		return mismatch()
	}
	mine, other := 0, 1
	if splits[1].accountID == in.AccountID {
		mine, other = 1, 0
	} else if splits[0].accountID != in.AccountID {
		return mismatch()
	}
	// The first split is the debit: the account is on that side for a positive amount.
	if (mine == 0) != (in.Amount > 0) {
		return mismatch()
	}

	// What the forecast was, before anything changes.
	promo := db.Promotion{
		TransactionID: in.TransactionID, BatchID: batchID, Date: t.Date, Time: t.Time, Description: t.Description,
		SplitA: db.PromotedSplit{ID: splits[0].id, Amount: splits[0].amount, Estimated: splits[0].estimated},
		SplitB: db.PromotedSplit{ID: splits[1].id, Amount: splits[1].amount, Estimated: splits[1].estimated},
	}
	if t.PayeeID != nil {
		promo.PayeeID = *t.PayeeID
	}
	otherAcc, err := db.GetAccount(w.ctx, w.tx, splits[other].accountID)
	if err != nil {
		return err
	}
	if otherAcc.Type == TypeExpense || otherAcc.Type == TypeIncome {
		promo.TaggedSplitID = splits[other].id
		if promo.Tags, err = db.SplitTagIDs(w.ctx, w.tx, promo.TaggedSplitID); err != nil {
			return err
		}
	}

	// The real amounts first (a posted transaction needs them), then the status.
	if err := db.SetSplitAmountOrNull(w.ctx, w.tx, splits[mine].id, Amt(in.Amount), false); err != nil {
		return err
	}
	if err := db.SetSplitAmountOrNull(w.ctx, w.tx, splits[other].id, Amt(-in.Amount), false); err != nil {
		return err
	}
	hdr := db.TransactionRow{Date: in.Date, Description: in.Description, Notes: t.Notes, Status: StatusPosted}
	if in.Time != "" {
		tm := in.Time
		hdr.Time = &tm
	}
	if err := db.UpdateTransactionHeader(w.ctx, w.tx, in.TransactionID, hdr); err != nil {
		return err
	}
	if err := db.SetTransactionStatusAndDate(w.ctx, w.tx, in.TransactionID, StatusPosted, in.Date); err != nil {
		return err
	}
	if in.PayeeID != nil {
		if err := db.SetTransactionPayee(w.ctx, w.tx, in.TransactionID, in.PayeeID); err != nil {
			return err
		}
	}
	if len(in.TagIDs) > 0 && promo.TaggedSplitID != 0 {
		if w.tagMeta == nil {
			if w.tagMeta, err = loadTagMeta(w.ctx, w.tx); err != nil {
				return err
			}
		}
		tags, err := checkLineTags(in.TagIDs, w.tagMeta)
		if err != nil {
			return err
		}
		if err := db.ReplaceSplitTags(w.ctx, w.tx, promo.TaggedSplitID, tags); err != nil {
			return err
		}
	}
	if err := db.SetTransactionImportBatch(w.ctx, w.tx, in.TransactionID, batchID); err != nil {
		return err
	}
	return db.InsertPromotion(w.ctx, w.tx, promo)
}

// demote turns a promoted transaction back into the forecast it was (undoing the import).
func demote(ctx context.Context, tx *sql.Tx, p db.Promotion) error {
	t, err := db.GetTransaction(ctx, tx, p.TransactionID)
	if err != nil {
		return err
	}
	// Forecast first: the amounts may go back to "not defined yet", which only a forecast may have.
	if err := db.SetTransactionStatusAndDate(ctx, tx, p.TransactionID, StatusForecast, p.Date); err != nil {
		return err
	}
	if err := db.SetSplitAmountOrNull(ctx, tx, p.SplitA.ID, p.SplitA.Amount, p.SplitA.Estimated); err != nil {
		return err
	}
	if err := db.SetSplitAmountOrNull(ctx, tx, p.SplitB.ID, p.SplitB.Amount, p.SplitB.Estimated); err != nil {
		return err
	}
	if err := db.UpdateTransactionHeader(ctx, tx, p.TransactionID, db.TransactionRow{
		Date: p.Date, Time: p.Time, Description: p.Description, Notes: t.Notes, Status: StatusForecast,
	}); err != nil {
		return err
	}
	var payee *int64
	if p.PayeeID != 0 {
		payee = &p.PayeeID
	}
	if err := db.SetTransactionPayee(ctx, tx, p.TransactionID, payee); err != nil {
		return err
	}
	if p.TaggedSplitID != 0 {
		tags, err := db.ExistingTagIDs(ctx, tx, p.Tags)
		if err != nil {
			return err
		}
		meta, err := loadTagMeta(ctx, tx)
		if err != nil {
			return err
		}
		if err := db.ReplaceSplitTags(ctx, tx, p.TaggedSplitID, firstPerTree(tags, meta)); err != nil {
			return err
		}
	}
	if err := db.ClearTransactionImportBatch(ctx, tx, p.TransactionID); err != nil {
		return err
	}
	return db.DeletePromotion(ctx, tx, p.TransactionID)
}
