package bookkeeping

import (
	"context"
	"database/sql"
	"errors"
	"sort"

	"financeplus/internal/db"
	"financeplus/internal/errs"
)

// Domain errors of the register and transaction editing.
var (
	ErrTransactionNotFound = errs.New("transaction_not_found")
	ErrNotSimpleEntry      = errs.New("transaction_not_simple")
	ErrInvalidRegisterPage = errs.New("invalid_register_page")
)

// MaxRegisterPageSize bounds one register page.
const MaxRegisterPageSize = 500

// RegisterQuery selects a page of an account's register.
type RegisterQuery struct {
	Filter db.RegisterFilter
	Limit  int // 1..MaxRegisterPageSize
	Offset int
}

// RegisterEntry is a register line in natural terms: Amount and Balance have the sign people
// expect for the account type (an asset grows with money in, a liability grows with debt).
// RawAmount and RawBalance are the underlying debit-positive figures.
type RegisterEntry struct {
	TransactionID   int64
	Date            string
	Time            *string
	Description     string
	Notes           string
	CounterpartID   int64 // 0 when Multiple
	CounterpartName string
	PayeeID         int64 // 0 when there is none
	PayeeName       string
	Multiple        bool // the transaction touches more than one other account
	SplitCount      int
	Amount          int64
	Balance         int64
	RawAmount       int64
	RawBalance      int64
	// CategoryTag is the transaction's Category tag; nil when it has none or when its splits
	// carry different ones (CategoryMultiple).
	CategoryTag      *TagInfo
	CategoryMultiple bool
	// OtherTags are the tags from non-Category groups, ordered by path.
	OtherTags []TagInfo
	// Uncategorized is set when an Income/Expenses split of the transaction has no Category tag.
	Uncategorized bool
	// ReconcileState is none, cleared or reconciled for the account's splits in the transaction
	// (a mix of states reads as cleared); ReconcileDate is the latest reconcile date, if any.
	ReconcileState string
	ReconcileDate  *string
}

// RegisterPage is a page of entries, newest first, and the number of entries matching the filter.
type RegisterPage struct {
	Entries []RegisterEntry
	Total   int
}

// Register lists the account's posted transactions, newest first, with a running balance that is
// always computed over the account's whole history.
func Register(ctx context.Context, q db.Querier, accountID int64, rq RegisterQuery) (RegisterPage, error) {
	if rq.Limit < 1 || rq.Limit > MaxRegisterPageSize || rq.Offset < 0 {
		return RegisterPage{}, ErrInvalidRegisterPage.With("limit", rq.Limit, "offset", rq.Offset)
	}
	switch rq.Filter.Reconcile {
	case "", ReconcileNone, ReconcileCleared, ReconcileReconciled:
	default:
		return RegisterPage{}, ErrInvalidReconcileState.With("state", rq.Filter.Reconcile)
	}
	acc, err := db.GetAccount(ctx, q, accountID)
	if errors.Is(err, sql.ErrNoRows) {
		return RegisterPage{}, ErrAccountNotFound.With("account_id", accountID)
	}
	if err != nil {
		return RegisterPage{}, err
	}
	rows, total, err := db.ListRegister(ctx, q, accountID, rq.Filter, rq.Limit, rq.Offset)
	if err != nil {
		return RegisterPage{}, err
	}
	txIDs := make([]int64, len(rows))
	for i, r := range rows {
		txIDs[i] = r.TransactionID
	}
	txTags, err := db.ListTransactionTags(ctx, q, txIDs)
	if err != nil {
		return RegisterPage{}, err
	}
	idx, err := LoadTagIndex(ctx, q)
	if err != nil {
		return RegisterPage{}, err
	}
	type tagSet struct {
		category []TagInfo
		others   []TagInfo
	}
	byTx := map[int64]*tagSet{}
	for _, t := range txTags {
		info, ok := idx.Get(t.TagID)
		if !ok {
			continue
		}
		set := byTx[t.TransactionID]
		if set == nil {
			set = &tagSet{}
			byTx[t.TransactionID] = set
		}
		if t.GroupKind == db.TagGroupCategory {
			set.category = append(set.category, info)
		} else {
			set.others = append(set.others, info)
		}
	}
	page := RegisterPage{Total: total, Entries: make([]RegisterEntry, 0, len(rows))}
	for _, r := range rows {
		entry := RegisterEntry{
			TransactionID: r.TransactionID, Date: r.Date, Time: r.Time,
			Description: r.Description, Notes: r.Notes,
			CounterpartID: r.CounterpartID, CounterpartName: r.CounterpartName, Multiple: r.Multiple,
			PayeeID: r.PayeeID, PayeeName: r.PayeeName,
			SplitCount: r.SplitCount,
			Amount:     natural(acc.Type, r.Amount), Balance: natural(acc.Type, r.Balance),
			RawAmount: r.Amount, RawBalance: r.Balance, Uncategorized: r.Uncategorized,
			ReconcileState: r.ReconcileState,
		}
		if r.ReconcileDate != "" {
			d := r.ReconcileDate
			entry.ReconcileDate = &d
		}
		if set := byTx[r.TransactionID]; set != nil {
			switch len(set.category) {
			case 0:
			case 1:
				c := set.category[0]
				entry.CategoryTag = &c
			default:
				entry.CategoryMultiple = true
			}
			sort.Slice(set.others, func(i, j int) bool { return set.others[i].Path < set.others[j].Path })
			entry.OtherTags = set.others
		}
		page.Entries = append(page.Entries, entry)
	}
	return page, nil
}

// UpdateTransaction rewrites a simple (two-split, posted) transaction from the same form that
// created it: date, time, description, notes, amount and the from/to accounts. Splits are updated
// in place, so memos and tags survive. Payee is left alone unless in.Payee is set.
//
// Changing the account or amount of a reconciled split fails with ErrReconciledSplit unless
// in.ConfirmReconciled is set; a split whose figures change (confirmed or cleared) goes back to
// not reconciled. It runs in one database transaction and bumps meta.change_counter.
func UpdateTransaction(ctx context.Context, conn TxBeginner, id int64, in EntryInput) error {
	if in.Amount <= 0 {
		return ErrAmountNotPositive.With("amount", in.Amount)
	}
	return inTx(ctx, conn, func(tx *sql.Tx) error {
		hdr, err := db.GetTransaction(ctx, tx, id)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrTransactionNotFound.With("transaction_id", id)
		}
		if err != nil {
			return err
		}
		splits, err := db.ListTransactionSplits(ctx, tx, id)
		if err != nil {
			return err
		}
		if hdr.Status != StatusPosted || len(splits) != 2 || splits[0].Amount == nil || splits[1].Amount == nil {
			return ErrNotSimpleEntry.With("transaction_id", id, "splits", len(splits))
		}
		// The debit split (positive) takes To, the credit split From.
		debit, credit := splits[0], splits[1]
		if *debit.Amount < *credit.Amount {
			debit, credit = credit, debit
		}
		states, err := db.ListSplitDetails(ctx, tx, id)
		if err != nil {
			return err
		}
		stateOf := map[int64]string{}
		for _, d := range states {
			stateOf[d.ID] = d.ReconcileState
		}
		txIn, to, from, err := buildEntry(ctx, tx, in, debit.AccountID, credit.AccountID)
		if err != nil {
			return err
		}
		if err := checkAccounts(ctx, tx, txIn.Splits); err != nil {
			return err
		}
		resetDebit := debit.AccountID != to || *debit.Amount != in.Amount
		resetCredit := credit.AccountID != from || *credit.Amount != -in.Amount
		var touched []int64
		for _, c := range []struct {
			id    int64
			reset bool
		}{{debit.ID, resetDebit}, {credit.ID, resetCredit}} {
			if c.reset && stateOf[c.id] == ReconcileReconciled {
				touched = append(touched, c.id)
			}
		}
		if len(touched) > 0 && !in.ConfirmReconciled {
			return ErrReconciledSplit.With("transaction_id", id, "split_ids", touched)
		}
		resetDebit = resetDebit && stateOf[debit.ID] != ReconcileNone
		resetCredit = resetCredit && stateOf[credit.ID] != ReconcileNone
		if err := db.UpdateTransactionHeader(ctx, tx, id, db.TransactionRow{
			Date: txIn.Date, Time: txIn.Time, Description: txIn.Description, Notes: txIn.Notes,
		}); err != nil {
			return err
		}
		if in.Payee != nil {
			payeeID, err := resolvePayee(ctx, tx, *in.Payee)
			if err != nil {
				return err
			}
			if err := db.SetTransactionPayee(ctx, tx, id, payeeID); err != nil {
				return err
			}
		}
		var rows []db.SplitTagRow
		if in.Tags != nil {
			if rows, err = entryTagRows(ctx, tx, in.Kind, *in.Tags); err != nil {
				return err
			}
		}
		if err := db.UpdateSplitAccountAmount(ctx, tx, debit.ID, to, in.Amount, resetDebit); err != nil {
			return err
		}
		if err := db.UpdateSplitAccountAmount(ctx, tx, credit.ID, from, -in.Amount, resetCredit); err != nil {
			return err
		}
		tagged := taggedSplit(in.Kind, debit.ID, credit.ID)
		if tagged == 0 {
			// A transfer has no category: drop tags left from when it was an expense or income.
			if err := db.ReplaceSplitTags(ctx, tx, debit.ID, nil); err != nil {
				return err
			}
			return db.ReplaceSplitTags(ctx, tx, credit.ID, nil)
		}
		// Tags live only on the Income/Expenses side; when the kind flips, the other split
		// (now a real account) must not keep them.
		other := debit.ID
		if tagged == debit.ID {
			other = credit.ID
		}
		if err := db.ReplaceSplitTags(ctx, tx, other, nil); err != nil {
			return err
		}
		if in.Tags == nil {
			return nil
		}
		return db.ReplaceSplitTags(ctx, tx, tagged, rows)
	})
}

// DeleteTransaction removes a transaction and its splits in one database transaction and bumps
// meta.change_counter. A transaction with reconciled splits is refused with ErrReconciledSplit
// unless confirmReconciled is set.
func DeleteTransaction(ctx context.Context, conn TxBeginner, id int64, confirmReconciled bool) error {
	return inTx(ctx, conn, func(tx *sql.Tx) error {
		if !confirmReconciled {
			reconciled, err := db.ListTransactionReconcile(ctx, tx, id)
			if err != nil {
				return err
			}
			if len(reconciled) > 0 {
				return ErrReconciledSplit.With("transaction_id", id, "split_ids", reconciled)
			}
		}
		ok, err := db.DeleteTransaction(ctx, tx, id)
		if err != nil {
			return err
		}
		if !ok {
			return ErrTransactionNotFound.With("transaction_id", id)
		}
		return nil
	})
}

// UncategorizedItem is an Income/Expenses split with no Category tag, in natural terms.
type UncategorizedItem struct {
	TransactionID int64
	SplitID       int64
	Date          string
	Time          *string
	Description   string
	AccountID     int64
	// Kind is "expense" or "income".
	Kind string
	// Amount is positive: money spent for an expense, money received for an income.
	Amount int64
}

// UncategorizedPage is a page of uncategorized splits, newest first, and the total count.
type UncategorizedPage struct {
	Items []UncategorizedItem
	Total int
}

// Uncategorized lists the Income/Expenses splits of posted transactions that have no Category
// tag. Forecast entries never count. It feeds the Home summary and the to-review list.
func Uncategorized(ctx context.Context, q db.Querier, limit, offset int) (UncategorizedPage, error) {
	if limit < 1 || limit > MaxRegisterPageSize || offset < 0 {
		return UncategorizedPage{}, ErrInvalidRegisterPage.With("limit", limit, "offset", offset)
	}
	rows, total, err := db.ListUncategorized(ctx, q, limit, offset)
	if err != nil {
		return UncategorizedPage{}, err
	}
	page := UncategorizedPage{Total: total, Items: make([]UncategorizedItem, 0, len(rows))}
	for _, r := range rows {
		it := UncategorizedItem{
			TransactionID: r.TransactionID, SplitID: r.SplitID, Date: r.Date, Time: r.Time,
			Description: r.Description, AccountID: r.AccountID, Kind: r.AccountType,
		}
		if r.AccountType == TypeExpense {
			it.Amount = r.Amount
		} else {
			it.Amount = -r.Amount
		}
		page.Items = append(page.Items, it)
	}
	return page, nil
}

// UncategorizedCount is the number of uncategorized splits.
func UncategorizedCount(ctx context.Context, q db.Querier) (int, error) {
	_, total, err := db.ListUncategorized(ctx, q, 1, 0)
	return total, err
}
