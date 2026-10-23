package bookkeeping

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"financeplus/internal/db"
	"financeplus/internal/errs"
)

// Domain errors of statement imports on the ledger side.
var (
	// ErrTransferNotEligible: the transaction cannot be turned into a transfer to the account (it
	// is not a two-split posted transaction whose other side is an Income or Expenses account).
	ErrTransferNotEligible = errs.New("import_transfer_not_eligible")

	// Refusals of the other account chosen for an imported line (a transfer between the user's own
	// accounts). Each carries account_id; the pipeline adds the line (from 1).

	// ErrCounterpartSameAccount: the other account is the target account itself.
	ErrCounterpartSameAccount = errs.New("import_counterpart_same_account")
	// ErrCounterpartNotFound: the other account does not exist.
	ErrCounterpartNotFound = errs.New("import_counterpart_not_found")
	// ErrCounterpartNotReal: the other account is not a real account (asset or liability) (param type).
	ErrCounterpartNotReal = errs.New("import_counterpart_not_real")
	// ErrCounterpartPlaceholder: the other account is a placeholder (a group).
	ErrCounterpartPlaceholder = errs.New("import_counterpart_placeholder")
	// ErrCounterpartClosed: the other account is closed.
	ErrCounterpartClosed = errs.New("import_counterpart_closed")
	// ErrCounterpartWithPayeeOrTags: the line has another account and also a payee or tags; a transfer
	// between the user's own accounts carries neither.
	ErrCounterpartWithPayeeOrTags = errs.New("import_counterpart_with_payee_or_tags")
)

// ImportWriter is the write side of one statement import. It lives inside a single database
// transaction opened by WriteImport, so the batch, its lines and every transaction they create or
// change are committed together, with one meta.change_counter bump, or not at all.
type ImportWriter struct {
	ctx context.Context
	tx  *sql.Tx
	// tagMeta is loaded on the first line that carries tags.
	tagMeta map[int64]tagMeta
}

// WriteImport runs fn inside one database transaction and bumps meta.change_counter before
// committing. Any error returned by fn rolls everything back. fn must not commit or roll back the
// transaction itself.
func WriteImport(ctx context.Context, conn TxBeginner, fn func(w *ImportWriter) error) error {
	return inTx(ctx, conn, func(tx *sql.Tx) error {
		return fn(&ImportWriter{ctx: ctx, tx: tx})
	})
}

// Tx is the open transaction, for reading the ledger and writing the import tables
// (internal/db import functions). Transactions and splits are written only through the
// ImportWriter methods.
func (w *ImportWriter) Tx() db.Tx { return w.tx }

// ImportedLine is a statement line to record as a posted transaction.
type ImportedLine struct {
	AccountID   int64
	Date        string // YYYY-MM-DD
	Time        string // HH:MM, empty when none
	Amount      int64  // signed centavos from the account's perspective
	Description string // kept verbatim
	// PayeeID is the payee to give the transaction (from ResolvePayee); nil for none.
	PayeeID *int64
	// TagIDs are the tags for the counterpart split; they must exist, at most one per tree.
	TagIDs []int64
	// CounterpartAccountID, when set, is another real account of the user's: the transaction is
	// then a transfer between AccountID and it (no Income/Expenses split, no payee, no tags).
	CounterpartAccountID int64
}

// PostImported writes a posted transaction for a statement line with two splits: the account with
// the line's signed amount, and the Income root (positive amounts) or the Expenses root (negative
// and zero amounts) as counterpart. The counterpart split carries the line's tags, the transaction
// has the payee of the line when there is one, and is linked to the batch. It returns the new
// transaction id.
//
// With a CounterpartAccountID the counterpart is that account instead: the transaction is a
// transfer between the user's own accounts (money came from it for a positive amount, went to it
// for a negative one), with no payee and no tags. The account is checked with CheckCounterpart, and
// a payee or tags on such a line are refused (ErrCounterpartWithPayeeOrTags).
func (w *ImportWriter) PostImported(batchID int64, l ImportedLine) (int64, error) {
	var counterpart int64
	if l.CounterpartAccountID != 0 {
		if l.PayeeID != nil || len(l.TagIDs) > 0 {
			return 0, ErrCounterpartWithPayeeOrTags.With("account_id", l.CounterpartAccountID)
		}
		if err := CheckCounterpart(w.ctx, w.tx, l.AccountID, l.CounterpartAccountID); err != nil {
			return 0, err
		}
		counterpart = l.CounterpartAccountID
	} else {
		rootType := TypeExpense
		if l.Amount > 0 {
			rootType = TypeIncome
		}
		var err error
		if counterpart, err = db.RootAccountID(w.ctx, w.tx, rootType); err != nil {
			return 0, err
		}
	}
	in := TransactionInput{
		Date:        l.Date,
		Description: l.Description,
		PayeeID:     l.PayeeID,
		Status:      StatusPosted,
		Splits: []SplitInput{
			{AccountID: l.AccountID, Amount: Amt(l.Amount)},
			{AccountID: counterpart, Amount: Amt(-l.Amount)},
		},
	}
	if l.Time != "" {
		t := l.Time
		in.Time = &t
	}
	if err := validate(in); err != nil {
		return 0, err
	}
	var tags []int64
	var err error
	if len(l.TagIDs) > 0 {
		if w.tagMeta == nil {
			if w.tagMeta, err = loadTagMeta(w.ctx, w.tx); err != nil {
				return 0, err
			}
		}
		if tags, err = checkLineTags(l.TagIDs, w.tagMeta); err != nil {
			return 0, err
		}
	}
	id, err := postInTx(w.ctx, w.tx, in)
	if err != nil {
		return 0, err
	}
	if err := db.SetTransactionImportBatch(w.ctx, w.tx, id, batchID); err != nil {
		return 0, err
	}
	if len(tags) > 0 {
		var splitID int64
		if err := w.tx.QueryRowContext(w.ctx, `SELECT id FROM splits WHERE transaction_id = ? AND account_id = ?`,
			id, counterpart).Scan(&splitID); err != nil {
			return 0, fmt.Errorf("imported counterpart split: %w", err)
		}
		if err := db.ReplaceSplitTags(w.ctx, w.tx, splitID, tags); err != nil {
			return 0, err
		}
	}
	return id, nil
}

// CheckCounterpart refuses an account that cannot be the other side of an imported line turned
// into a transfer: it must exist, differ from the target account, be real (asset or liability),
// open and not a placeholder. Accounts carry no currency yet (the ledger is BRL only, see
// Currency), so there is no currency to compare.
func CheckCounterpart(ctx context.Context, q db.Querier, targetID, accountID int64) error {
	if accountID == targetID {
		return ErrCounterpartSameAccount.With("account_id", accountID)
	}
	a, err := db.GetAccount(ctx, q, accountID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrCounterpartNotFound.With("account_id", accountID)
	}
	if err != nil {
		return err
	}
	switch {
	case !isReal(a.Type):
		return ErrCounterpartNotReal.With("account_id", a.ID, "type", a.Type)
	case a.Placeholder:
		return ErrCounterpartPlaceholder.With("account_id", a.ID)
	case a.Closed:
		return ErrCounterpartClosed.With("account_id", a.ID)
	}
	return nil
}

// TransferCounterpart returns the split of a transaction that LinkTransfer would move to the
// account receiving amount: the transaction must be posted and have exactly two splits, one
// carrying -amount on a real account other than accountID and the other carrying amount on an
// Income or Expenses account. ok is false when the transaction is not eligible.
func TransferCounterpart(ctx context.Context, q db.Querier, transactionID, accountID, amount int64) (splitID int64, ok bool, err error) {
	t, err := db.GetTransaction(ctx, q, transactionID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	if t.Status != StatusPosted {
		return 0, false, nil
	}
	splits, err := db.ListSplitDetails(ctx, q, transactionID)
	if err != nil {
		return 0, false, err
	}
	if len(splits) != 2 {
		return 0, false, nil
	}
	for i, s := range splits {
		other := splits[1-i]
		if s.Amount == nil || other.Amount == nil || *s.Amount != amount || *other.Amount != -amount {
			continue
		}
		if (s.AccountType == TypeIncome || s.AccountType == TypeExpense) &&
			isReal(other.AccountType) && other.AccountID != accountID {
			return s.ID, true, nil
		}
	}
	return 0, false, nil
}

// LinkTransfer turns an earlier transaction (imported into another account) into a transfer to
// accountID: its Income/Expenses split moves to accountID, keeping the amount, and loses its tags
// (transfers carry no tags). The transaction stays balanced; nothing new is created. It
// returns where the split was before (LineID unset), for the import to record so an undo can put
// it back.
func (w *ImportWriter) LinkTransfer(transactionID, accountID, amount int64) (db.ImportLineLink, error) {
	splitID, ok, err := TransferCounterpart(w.ctx, w.tx, transactionID, accountID, amount)
	if err != nil {
		return db.ImportLineLink{}, err
	}
	if !ok {
		return db.ImportLineLink{}, ErrTransferNotEligible.With("transaction_id", transactionID, "account_id", accountID)
	}
	if err := checkAccounts(w.ctx, w.tx, []SplitInput{{AccountID: accountID}}); err != nil {
		return db.ImportLineLink{}, err
	}
	link := db.ImportLineLink{SplitID: splitID}
	if err := w.tx.QueryRowContext(w.ctx, `SELECT account_id FROM splits WHERE id = ?`, splitID).
		Scan(&link.PreviousAccountID); err != nil {
		return db.ImportLineLink{}, fmt.Errorf("link transfer: %w", err)
	}
	if link.PreviousTagIDs, err = db.SplitTagIDs(w.ctx, w.tx, splitID); err != nil {
		return db.ImportLineLink{}, err
	}
	if err := db.UpdateSplitAccountAmount(w.ctx, w.tx, splitID, accountID, amount, true); err != nil {
		return db.ImportLineLink{}, err
	}
	return link, db.ReplaceSplitTags(w.ctx, w.tx, splitID, nil)
}
