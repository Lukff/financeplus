package bookkeeping

import (
	"context"
	"database/sql"
	"errors"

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
	Multiple        bool // the transaction touches more than one other account
	SplitCount      int
	Amount          int64
	Balance         int64
	RawAmount       int64
	RawBalance      int64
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
	page := RegisterPage{Total: total, Entries: make([]RegisterEntry, 0, len(rows))}
	for _, r := range rows {
		page.Entries = append(page.Entries, RegisterEntry{
			TransactionID: r.TransactionID, Date: r.Date, Time: r.Time,
			Description: r.Description, Notes: r.Notes,
			CounterpartID: r.CounterpartID, CounterpartName: r.CounterpartName, Multiple: r.Multiple,
			SplitCount: r.SplitCount,
			Amount:     natural(acc.Type, r.Amount), Balance: natural(acc.Type, r.Balance),
			RawAmount: r.Amount, RawBalance: r.Balance,
		})
	}
	return page, nil
}

// UpdateTransaction rewrites a simple (two-split, posted) transaction from the same form that
// created it: date, time, description, notes, amount and the from/to accounts. Splits are updated
// in place, so memos, tags and reconcile state survive. Payee is left alone. It runs in one
// database transaction and bumps meta.change_counter.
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
		txIn, to, from, err := buildEntry(ctx, tx, in, debit.AccountID, credit.AccountID)
		if err != nil {
			return err
		}
		if err := checkAccounts(ctx, tx, txIn.Splits); err != nil {
			return err
		}
		if err := db.UpdateTransactionHeader(ctx, tx, id, db.TransactionRow{
			Date: txIn.Date, Time: txIn.Time, Description: txIn.Description, Notes: txIn.Notes,
		}); err != nil {
			return err
		}
		if err := db.UpdateSplitAccountAmount(ctx, tx, debit.ID, to, in.Amount); err != nil {
			return err
		}
		return db.UpdateSplitAccountAmount(ctx, tx, credit.ID, from, -in.Amount)
	})
}

// DeleteTransaction removes a transaction and its splits in one database transaction and bumps
// meta.change_counter.
func DeleteTransaction(ctx context.Context, conn TxBeginner, id int64) error {
	return inTx(ctx, conn, func(tx *sql.Tx) error {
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
