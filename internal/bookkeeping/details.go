package bookkeeping

import (
	"context"
	"database/sql"
	"errors"
	"sort"
	"strings"

	"financeplus/internal/db"
	"financeplus/internal/errs"
)

var (
	ErrTransactionNotPosted = errs.New("transaction_not_posted")
	ErrDuplicateSplit       = errs.New("duplicate_split")
	ErrZeroAmount           = errs.New("zero_amount_split")
	ErrSplitTagsNotAllowed  = errs.New("split_tags_not_allowed")
	// ErrReconciledSplit is returned when an edit would change the account or amount of a
	// reconciled split, or remove it, and ConfirmReconciled is not set. Params: transaction_id
	// and split_ids (the affected reconciled splits).
	ErrReconciledSplit = errs.New("reconciled_split")
)

const (
	ReconcileNone       = "none"
	ReconcileCleared    = "cleared"
	ReconcileReconciled = "reconciled"
)

// SplitDetail is one split of a transaction, resolved for display.
type SplitDetail struct {
	ID              int64
	AccountID       int64
	AccountPath     string
	AccountType     string
	AccountCurrency string
	// Amount is raw in the main currency: debits positive, credits negative. Nil only on forecast entries.
	Amount *int64
	// Quantity is raw in the account's currency: debits positive, credits negative.
	Quantity  *int64
	Estimated bool
	Memo      string
	// ReconcileState is none, cleared or reconciled; ReconcileDate is set when reconciled.
	ReconcileState string
	ReconcileDate  *string
	// Tags are the split's tags, ordered by path (at most one per tree).
	Tags []TagInfo
}

// TransactionDetail is a full transaction: header and splits ordered by split id.
type TransactionDetail struct {
	ID          int64
	Date        string
	Time        *string
	Description string
	Notes       string
	Status      string
	PayeeID     *int64 // payees are per transaction, not per split
	PayeeName   string // empty when PayeeID is nil
	// ScheduleID and ScheduleName name the schedule the transaction belongs to (0 and empty for none).
	ScheduleID   int64
	ScheduleName string
	Splits       []SplitDetail
}

func GetTransactionDetail(ctx context.Context, q db.Querier, id int64) (TransactionDetail, error) {
	hdr, err := db.GetTransaction(ctx, q, id)
	if errors.Is(err, sql.ErrNoRows) {
		return TransactionDetail{}, ErrTransactionNotFound.With("transaction_id", id)
	}
	if err != nil {
		return TransactionDetail{}, err
	}
	rows, err := db.ListSplitDetails(ctx, q, id)
	if err != nil {
		return TransactionDetail{}, err
	}
	tagRows, err := db.ListSplitTagsOfTransaction(ctx, q, id)
	if err != nil {
		return TransactionDetail{}, err
	}
	idx, err := LoadTagIndex(ctx, q)
	if err != nil {
		return TransactionDetail{}, err
	}
	var payeeName string
	if hdr.PayeeID != nil {
		p, err := loadPayee(ctx, q, *hdr.PayeeID)
		if err != nil {
			return TransactionDetail{}, err
		}
		payeeName = p.Name
	}
	scheduleID, scheduleName, err := db.TransactionScheduleName(ctx, q, id)
	if err != nil {
		return TransactionDetail{}, err
	}
	d := TransactionDetail{
		ID: id, Date: hdr.Date, Time: hdr.Time, Description: hdr.Description, Notes: hdr.Notes,
		Status: hdr.Status, PayeeID: hdr.PayeeID, PayeeName: payeeName,
		ScheduleID: scheduleID, ScheduleName: scheduleName, Splits: make([]SplitDetail, 0, len(rows)),
	}
	for _, r := range rows {
		d.Splits = append(d.Splits, SplitDetail{
			ID: r.ID, AccountID: r.AccountID, AccountPath: r.AccountPath, AccountType: r.AccountType,
			AccountCurrency: r.AccountCurrency, Amount: r.Amount, Quantity: r.Quantity,
			Estimated: r.Estimated, Memo: r.Memo,
			ReconcileState: r.ReconcileState, ReconcileDate: r.ReconcileDate,
		})
	}
	bySplit := make(map[int64]*SplitDetail, len(d.Splits))
	for i := range d.Splits {
		bySplit[d.Splits[i].ID] = &d.Splits[i]
	}
	for _, t := range tagRows {
		s := bySplit[t.SplitID]
		info, ok := idx.Get(t.TagID)
		if s == nil || !ok {
			continue
		}
		s.Tags = append(s.Tags, info)
	}
	for i := range d.Splits {
		o := d.Splits[i].Tags
		sort.Slice(o, func(a, b int) bool { return o[a].Path < o[b].Path })
	}
	return d, nil
}

// TransactionHeader is the editable header of a transaction. Status is left alone.
type TransactionHeader struct {
	Date        string  // YYYY-MM-DD
	Time        *string // HH:MM, optional
	Description string
	Notes       string
	// Payee sets the payee (see PayeeRef). Nil means none on a new transaction and "leave it
	// alone" on an update; a non-nil value replaces it (an empty reference clears).
	Payee *PayeeRef
}

// SplitEdit is the desired state of one split. ID 0 adds a new split; an ID of the transaction
// keeps that split (and its reconcile state) and rewrites the rest.
type SplitEdit struct {
	ID        int64
	AccountID int64
	// Amount is raw minor units in the ledger's main currency, debit positive, credit negative; must not be zero.
	Amount int64
	// Quantity is raw minor units in the account's currency. Nil defaults to Amount on main-currency
	// accounts and is required on foreign-currency accounts.
	Quantity *int64
	Memo     string
	// TagIDs are the split's complete tag set (at most one per tree): they replace the current
	// tags, so an empty value clears them. Tags are allowed only on Income/Expenses splits.
	TagIDs []int64
}

// SplitsUpdate is a full rewrite of a transaction: header plus the desired splits.
type SplitsUpdate struct {
	Header TransactionHeader
	Splits []SplitEdit
	// ConfirmReconciled allows changing the account or amount of, or removing, reconciled
	// splits. Without it such an edit fails with ErrReconciledSplit.
	ConfirmReconciled bool
}

// NewTransaction creates a transaction with any number of splits.
type NewTransaction struct {
	Header TransactionHeader
	Splits []SplitEdit // IDs are ignored
}

func (h TransactionHeader) clean() TransactionHeader {
	h.Description = strings.TrimSpace(h.Description)
	h.Notes = strings.TrimSpace(h.Notes)
	return h
}

func prepare(h TransactionHeader, edits []SplitEdit) (TransactionInput, error) {
	in := TransactionInput{
		Date: h.Date, Time: h.Time, Description: h.Description, Notes: h.Notes, Status: StatusPosted,
		Splits: make([]SplitInput, len(edits)),
	}
	for i, s := range edits {
		if s.Amount == 0 {
			return TransactionInput{}, ErrZeroAmount.With("split", i)
		}
		in.Splits[i] = SplitInput{AccountID: s.AccountID, Amount: Amt(s.Amount), Quantity: s.Quantity, Memo: strings.TrimSpace(s.Memo)}
	}
	if err := validate(in); err != nil {
		return TransactionInput{}, err
	}
	return in, nil
}

// splitTagRows validates each split's tags: they must resolve (existence, one per tree) and
// only Income/Expenses splits may carry them.
func splitTagRows(ctx context.Context, q db.Querier, edits []SplitEdit) ([][]int64, error) {
	out := make([][]int64, len(edits))
	for i, s := range edits {
		if len(s.TagIDs) == 0 {
			continue
		}
		acc, err := db.GetAccount(ctx, q, s.AccountID)
		if err != nil {
			return nil, err
		}
		if acc.Type != TypeIncome && acc.Type != TypeExpense {
			return nil, ErrSplitTagsNotAllowed.With("split", i, "account_id", s.AccountID, "type", acc.Type)
		}
		rows, err := resolveSplitTags(ctx, q, s.TagIDs)
		if err != nil {
			return nil, err
		}
		out[i] = rows
	}
	return out, nil
}

// checkNotClosed refuses closed accounts for new usage. A split that already used the account
// (kept maps split id to its current account id) may keep it.
func checkNotClosed(ctx context.Context, q db.Querier, edits []SplitEdit, kept map[int64]int64) error {
	for i, s := range edits {
		if s.ID != 0 && kept[s.ID] == s.AccountID {
			continue
		}
		acc, err := db.GetAccount(ctx, q, s.AccountID)
		if err != nil {
			return err
		}
		if acc.Closed {
			return ErrAccountClosed.With("split", i, "account_id", s.AccountID)
		}
	}
	return nil
}

// CreateTransaction writes a new posted transaction with any number of splits (the split flow)
// and their tags in one database transaction, bumping meta.change_counter. Closed and
// placeholder accounts are refused.
func CreateTransaction(ctx context.Context, conn TxBeginner, in NewTransaction) (int64, error) {
	txIn, err := prepare(in.Header.clean(), in.Splits)
	if err != nil {
		return 0, err
	}
	var id int64
	err = inTx(ctx, conn, func(tx *sql.Tx) error {
		if _, err := resolveSplitQuantities(ctx, tx, txIn.Splits); err != nil {
			return err
		}
		if err := checkNotClosed(ctx, tx, in.Splits, nil); err != nil {
			return err
		}
		tagRows, err := splitTagRows(ctx, tx, in.Splits)
		if err != nil {
			return err
		}
		if in.Header.Payee != nil {
			if txIn.PayeeID, err = resolvePayee(ctx, tx, *in.Header.Payee); err != nil {
				return err
			}
		}
		if id, err = postInTx(ctx, tx, txIn); err != nil {
			return err
		}
		stored, err := db.ListTransactionSplits(ctx, tx, id)
		if err != nil {
			return err
		}
		for i, s := range stored { // inserted in order, so ids ascend with the input
			if len(tagRows[i]) == 0 {
				continue
			}
			if err := db.ReplaceSplitTags(ctx, tx, s.ID, tagRows[i]); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return id, nil
}

// UpdateTransactionSplits rewrites a posted transaction: header and the full set of splits, in
// one database transaction that bumps meta.change_counter. On any error nothing is written.
//
// Splits in the edit with an ID are updated in place (so their reconcile state is kept unless
// their account or amount changes); splits with ID 0 are added; existing splits missing from
// the edit are removed. Rules: at least two splits, none zero, summing to zero (ErrUnbalanced
// carries "sum" and "remaining"); accounts must exist, not be placeholders, and not be closed
// unless the split already used them; tags follow resolveSplitTags and go only on
// Income/Expenses splits; forecast transactions are refused (ErrTransactionNotPosted).
//
// Reconciled splits: changing the account or amount of one, or removing it, fails with
// ErrReconciledSplit unless ConfirmReconciled is set; when confirmed (and for cleared splits)
// the split's reconcile state goes back to none, since it no longer matches the statement. Memo
// and tag edits never touch reconcile state.
func UpdateTransactionSplits(ctx context.Context, conn TxBeginner, id int64, in SplitsUpdate) error {
	h := in.Header.clean()
	txIn, err := prepare(h, in.Splits)
	if err != nil {
		return err
	}
	return inTx(ctx, conn, func(tx *sql.Tx) error {
		hdr, err := db.GetTransaction(ctx, tx, id)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrTransactionNotFound.With("transaction_id", id)
		}
		if err != nil {
			return err
		}
		if hdr.Status != StatusPosted {
			return ErrTransactionNotPosted.With("transaction_id", id, "status", hdr.Status)
		}
		existing, err := db.ListSplitDetails(ctx, tx, id)
		if err != nil {
			return err
		}
		byID := make(map[int64]db.SplitDetailRow, len(existing))
		kept := make(map[int64]int64, len(existing))
		for _, s := range existing {
			byID[s.ID] = s
			kept[s.ID] = s.AccountID
		}
		seen := map[int64]*SplitEdit{}
		for i, s := range in.Splits {
			if s.ID == 0 {
				continue
			}
			if _, ok := byID[s.ID]; !ok {
				return ErrSplitNotFound.With("split_id", s.ID, "transaction_id", id)
			}
			if seen[s.ID] != nil {
				return ErrDuplicateSplit.With("split_id", s.ID)
			}
			seen[s.ID] = &in.Splits[i]
		}
		quantities, err := resolveSplitQuantities(ctx, tx, txIn.Splits)
		if err != nil {
			return err
		}
		if err := checkNotClosed(ctx, tx, in.Splits, kept); err != nil {
			return err
		}
		tagRows, err := splitTagRows(ctx, tx, in.Splits)
		if err != nil {
			return err
		}

		reset, err := checkSplitReconciledChanges(id, existing, seen, quantities, in.Splits, in.ConfirmReconciled)
		if err != nil {
			return err
		}

		if err := db.UpdateTransactionHeader(ctx, tx, id, db.TransactionRow{
			Date: h.Date, Time: h.Time, Description: h.Description, Notes: h.Notes,
		}); err != nil {
			return err
		}
		if h.Payee != nil {
			payeeID, err := resolvePayee(ctx, tx, *h.Payee)
			if err != nil {
				return err
			}
			if err := db.SetTransactionPayee(ctx, tx, id, payeeID); err != nil {
				return err
			}
		}
		for _, old := range existing {
			if seen[old.ID] == nil {
				if err := db.DeleteSplit(ctx, tx, old.ID); err != nil {
					return err
				}
			}
		}
		for i, s := range in.Splits {
			splitID := s.ID
			memo := txIn.Splits[i].Memo
			qty := quantities[i]
			if splitID == 0 {
				splitID, err = db.InsertSplit(ctx, tx, db.SplitRow{
					TransactionID: id, AccountID: s.AccountID, Amount: Amt(s.Amount),
					Quantity: qty, Memo: memo,
				})
			} else {
				err = db.UpdateSplitFull(ctx, tx, splitID, s.AccountID, s.Amount, *qty, memo, reset[splitID])
			}
			if err != nil {
				return err
			}
			if err := db.ReplaceSplitTags(ctx, tx, splitID, tagRows[i]); err != nil {
				return err
			}
		}
		return nil
	})
}

func checkSplitReconciledChanges(txID int64, existing []db.SplitDetailRow, seen map[int64]*SplitEdit, quantities []*int64, edits []SplitEdit, confirm bool) (map[int64]bool, error) {
	newQtyByID := map[int64]int64{}
	for i, s := range edits {
		if s.ID != 0 {
			newQtyByID[s.ID] = *quantities[i]
		}
	}
	var touched []int64
	reset := map[int64]bool{}
	for _, old := range existing {
		edit := seen[old.ID]
		changed := edit == nil || edit.AccountID != old.AccountID || old.Amount == nil || *old.Amount != edit.Amount ||
			old.Quantity == nil || *old.Quantity != newQtyByID[old.ID]
		if !changed || old.ReconcileState == ReconcileNone {
			continue
		}
		if old.ReconcileState == ReconcileReconciled {
			touched = append(touched, old.ID)
		}
		reset[old.ID] = true
	}
	if len(touched) > 0 && !confirm {
		return nil, ErrReconciledSplit.With("transaction_id", txID, "split_ids", touched)
	}
	return reset, nil
}
