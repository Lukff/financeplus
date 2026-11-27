package bookkeeping

import (
	"context"
	"database/sql"
	"errors"
	"sort"

	"financeplus/internal/db"
	"financeplus/internal/errs"
)

var (
	ErrTransactionNotFound = errs.New("transaction_not_found")
	ErrNotSimpleEntry      = errs.New("transaction_not_simple")
	ErrInvalidRegisterPage = errs.New("invalid_register_page")
)

const MaxRegisterPageSize = 500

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
	MainAmount      int64
	RawBalance      int64
	// Tags are the distinct tags on the transaction's splits, ordered by path.
	Tags []TagInfo
	// Untagged is set when an Income/Expenses split of the transaction has no tags.
	Untagged bool
	// ReconcileState is none, cleared or reconciled for the account's splits in the transaction
	// (a mix of states reads as cleared); ReconcileDate is the latest reconcile date, if any.
	ReconcileState string
	ReconcileDate  *string
	// InstallmentPlanID, InstallmentNo and InstallmentCount say that the transaction is installment
	// "No of Count" of a plan (zeros for none; No is zero for the plan's discount).
	InstallmentPlanID int64
	InstallmentNo     int
	InstallmentCount  int
	// ScheduleID and ScheduleName name the schedule the transaction belongs to (0 and empty for none).
	ScheduleID   int64
	ScheduleName string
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
	byTx := map[int64][]TagInfo{}
	for _, t := range txTags {
		if info, ok := idx.Get(t.TagID); ok {
			byTx[t.TransactionID] = append(byTx[t.TransactionID], info)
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
			RawAmount: r.Amount, MainAmount: r.MainAmount, RawBalance: r.Balance, Untagged: r.Untagged,
			ReconcileState:    r.ReconcileState,
			InstallmentPlanID: r.InstallmentPlanID, InstallmentNo: r.InstallmentNo, InstallmentCount: r.InstallmentCount,
			ScheduleID: r.ScheduleID, ScheduleName: r.ScheduleName,
		}
		if r.ReconcileDate != "" {
			d := r.ReconcileDate
			entry.ReconcileDate = &d
		}
		if tags := byTx[r.TransactionID]; tags != nil {
			sort.Slice(tags, func(i, j int) bool { return tags[i].Path < tags[j].Path })
			entry.Tags = tags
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
	if err := checkEntryAmount(in); err != nil {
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
		if hdr.Status == StatusForecast {
			return updateOneOff(ctx, tx, id, in)
		}
		if in.Forecast {
			// A posted entry never turns back into a forecast.
			return ErrInvalidStatus.With("transaction_id", id, "status", StatusForecast)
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
		if _, err := resolveSplitQuantities(ctx, tx, txIn.Splits); err != nil {
			return err
		}
		toQty := *txIn.Splits[0].Quantity
		fromQty := *txIn.Splits[1].Quantity
		resetDebit, resetCredit, err := checkSimpleReconciled(id, debit, credit, to, from, in.Amount, toQty, fromQty, stateOf, in.ConfirmReconciled)
		if err != nil {
			return err
		}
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
		var rows []int64
		if in.TagIDs != nil {
			if rows, err = entryTagIDs(ctx, tx, in.Kind, in.TagIDs); err != nil {
				return err
			}
		}
		if err := db.UpdateSplitAccountAmount(ctx, tx, debit.ID, to, in.Amount, toQty, resetDebit); err != nil {
			return err
		}
		if err := db.UpdateSplitAccountAmount(ctx, tx, credit.ID, from, -in.Amount, fromQty, resetCredit); err != nil {
			return err
		}
		return replaceEntryTags(ctx, tx, in, rows, debit.ID, credit.ID)
	})
}

func checkSimpleReconciled(id int64, debit, credit db.SplitRecord, to, from, amt, toQty, fromQty int64, stateOf map[int64]string, confirm bool) (bool, bool, error) {
	resetDebit := debit.AccountID != to || *debit.Amount != amt || debit.Quantity == nil || *debit.Quantity != toQty
	resetCredit := credit.AccountID != from || *credit.Amount != -amt || credit.Quantity == nil || *credit.Quantity != fromQty
	var touched []int64
	for _, c := range []struct {
		id    int64
		reset bool
	}{{debit.ID, resetDebit}, {credit.ID, resetCredit}} {
		if c.reset && stateOf[c.id] == ReconcileReconciled {
			touched = append(touched, c.id)
		}
	}
	if len(touched) > 0 && !confirm {
		return false, false, ErrReconciledSplit.With("transaction_id", id, "split_ids", touched)
	}
	return resetDebit && stateOf[debit.ID] != ReconcileNone, resetCredit && stateOf[credit.ID] != ReconcileNone, nil
}

// replaceEntryTags puts an edited entry's tags (rows, already checked) on its Income/Expenses split
// and clears them from the other one.
func replaceEntryTags(ctx context.Context, tx *sql.Tx, in EntryInput, rows []int64, debitID, creditID int64) error {
	tagged := taggedSplit(in.Kind, debitID, creditID)
	if tagged == 0 {
		// A transfer has no tags: drop those left from when it was an expense or income.
		if err := db.ReplaceSplitTags(ctx, tx, debitID, nil); err != nil {
			return err
		}
		return db.ReplaceSplitTags(ctx, tx, creditID, nil)
	}
	// Tags live only on the Income/Expenses side; when the kind flips, the other split (now a real
	// account) must not keep them.
	other := debitID
	if tagged == debitID {
		other = creditID
	}
	if err := db.ReplaceSplitTags(ctx, tx, other, nil); err != nil {
		return err
	}
	if in.TagIDs == nil {
		return nil
	}
	return db.ReplaceSplitTags(ctx, tx, tagged, rows)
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

// UntaggedItem is an Income/Expenses split with no tags, in natural terms.
type UntaggedItem struct {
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

// UntaggedPage is a page of untagged splits, newest first, and the total count.
type UntaggedPage struct {
	Items []UntaggedItem
	Total int
}

// Untagged lists the Income/Expenses splits of posted transactions that have no tags. Forecast
// entries never count.
func Untagged(ctx context.Context, q db.Querier, limit, offset int) (UntaggedPage, error) {
	if limit < 1 || limit > MaxRegisterPageSize || offset < 0 {
		return UntaggedPage{}, ErrInvalidRegisterPage.With("limit", limit, "offset", offset)
	}
	rows, total, err := db.ListUntagged(ctx, q, limit, offset)
	if err != nil {
		return UntaggedPage{}, err
	}
	page := UntaggedPage{Total: total, Items: make([]UntaggedItem, 0, len(rows))}
	for _, r := range rows {
		it := UntaggedItem{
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

// UntaggedCount is the number of transactions with an untagged Income/Expenses split: the size of
// the to-review list (ReviewCount).
func UntaggedCount(ctx context.Context, q db.Querier) (int, error) {
	return ReviewCount(ctx, q)
}

// UpcomingEntry is a forecast entry of an account in natural terms (Amount is nil while unknown).
type UpcomingEntry struct {
	TransactionID     int64
	Date              string
	Description       string
	PayeeName         string
	Amount            *int64
	Estimated         bool
	InstallmentPlanID int64
	InstallmentNo     int
	InstallmentCount  int
	ScheduleID        int64
}

// Upcoming lists the forecast entries touching an account, oldest first. They are not part of the
// register's balance; the register shows them as "Previsto" above the posted ones.
func Upcoming(ctx context.Context, q db.Querier, accountID int64) ([]UpcomingEntry, error) {
	acc, err := db.GetAccount(ctx, q, accountID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrAccountNotFound.With("account_id", accountID)
	}
	if err != nil {
		return nil, err
	}
	rows, err := db.ListUpcoming(ctx, q, accountID)
	if err != nil {
		return nil, err
	}
	out := make([]UpcomingEntry, len(rows))
	for i, r := range rows {
		e := UpcomingEntry{
			TransactionID: r.TransactionID, Date: r.Date, Description: r.Description, PayeeName: r.PayeeName,
			Estimated: r.Estimated, InstallmentPlanID: r.InstallmentPlanID, InstallmentNo: r.InstallmentNo,
			InstallmentCount: r.InstallmentCount, ScheduleID: r.ScheduleID,
		}
		if r.Amount != nil {
			v := natural(acc.Type, *r.Amount)
			e.Amount = &v
		}
		out[i] = e
	}
	return out, nil
}
