// Package bookkeeping is the domain core of the ledger: every transaction is written through
// PostTransaction, which validates the double-entry rules and writes inside one database
// transaction. Nothing here imports Wails or returns user-facing text.
package bookkeeping

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"financeplus/internal/db"
	"financeplus/internal/errs"
)

// Transaction statuses.
const (
	StatusPosted   = "posted"
	StatusForecast = "forecast"
)

// Currency is the only currency the app handles for now; the column exists for the future.
const Currency = "BRL"

// MaxAmount bounds a split amount in centavos (R$ 10 trillion), so sums of splits cannot
// overflow int64 and the frontend can hold any amount in a JS number.
const MaxAmount int64 = 1_000_000_000_000_000

// Domain errors. Each has a stable code the frontend translates.
var (
	ErrInvalidDate        = errs.New("invalid_date")
	ErrInvalidTime        = errs.New("invalid_time")
	ErrInvalidStatus      = errs.New("invalid_status")
	ErrTooFewSplits       = errs.New("too_few_splits")
	ErrMissingAmount      = errs.New("missing_amount")
	ErrAmountOutOfRange   = errs.New("amount_out_of_range")
	ErrUnbalanced         = errs.New("unbalanced_transaction")
	ErrAccountNotFound    = errs.New("account_not_found")
	ErrPlaceholderAccount = errs.New("placeholder_account")
)

// SplitInput is one leg of a transaction. Debits are positive, credits negative.
type SplitInput struct {
	AccountID int64
	// Amount in centavos. Nil only on forecast entries with an unknown amount (variable bills).
	Amount *int64
	// Estimated marks Amount as a guess (forecast entries only meaningful).
	Estimated bool
	Memo      string
}

// TransactionInput describes a transaction to write.
type TransactionInput struct {
	Date        string  // YYYY-MM-DD
	Time        *string // HH:MM, optional; orders entries within a day
	Description string
	PayeeID     *int64
	Notes       string
	Status      string // "" means posted
	Splits      []SplitInput
}

// TxBeginner is satisfied by *sql.DB. Services pass the open ledger from the session holder.
type TxBeginner interface {
	BeginTx(ctx context.Context, opts *sql.TxOptions) (*sql.Tx, error)
}

// Amt returns a pointer to an amount, for building SplitInput literals.
func Amt(centavos int64) *int64 { return &centavos }

// PostTransaction validates and writes a transaction and its splits in one database transaction
// and increments meta.change_counter. On any error nothing is written. It returns the new
// transaction id.
func PostTransaction(ctx context.Context, conn TxBeginner, in TransactionInput) (int64, error) {
	if in.Status == "" {
		in.Status = StatusPosted
	}
	if err := validate(in); err != nil {
		return 0, err
	}

	var id int64
	err := inTx(ctx, conn, func(tx *sql.Tx) error {
		var err error
		id, err = postInTx(ctx, tx, in)
		return err
	})
	if err != nil {
		return 0, err
	}
	return id, nil
}

// inTx runs fn in one database transaction and bumps meta.change_counter before committing. Any
// error rolls everything back.
func inTx(ctx context.Context, conn TxBeginner, fn func(tx *sql.Tx) error) error {
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback() // no-op after Commit

	if err := fn(tx); err != nil {
		return err
	}
	if err := db.BumpChangeCounter(ctx, tx); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	return nil
}

// postInTx writes a validated transaction inside an open database transaction. in must already
// have passed validate and have its status set.
func postInTx(ctx context.Context, tx *sql.Tx, in TransactionInput) (int64, error) {
	if err := checkAccounts(ctx, tx, in.Splits); err != nil {
		return 0, err
	}
	id, err := db.InsertTransaction(ctx, tx, db.TransactionRow{
		Date: in.Date, Time: in.Time, Description: in.Description,
		PayeeID: in.PayeeID, Notes: in.Notes, Status: in.Status,
	})
	if err != nil {
		return 0, err
	}
	for _, s := range in.Splits {
		if _, err := db.InsertSplit(ctx, tx, db.SplitRow{
			TransactionID: id, AccountID: s.AccountID, Amount: s.Amount,
			AmountEstimated: s.Estimated, Currency: Currency, Memo: s.Memo,
		}); err != nil {
			return 0, err
		}
	}
	return id, nil
}

// validate runs the checks that need no database.
func validate(in TransactionInput) error {
	if !validDate(in.Date) {
		return ErrInvalidDate.With("date", in.Date)
	}
	if in.Time != nil && !validClock(*in.Time) {
		return ErrInvalidTime.With("time", *in.Time)
	}
	if in.Status != StatusPosted && in.Status != StatusForecast {
		return ErrInvalidStatus.With("status", in.Status)
	}
	if len(in.Splits) < 2 {
		return ErrTooFewSplits.With("count", len(in.Splits))
	}

	var sum int64
	complete := true
	for i, s := range in.Splits {
		if s.Amount == nil {
			if in.Status == StatusPosted || s.Estimated {
				return ErrMissingAmount.With("split", i)
			}
			complete = false
			continue
		}
		if *s.Amount > MaxAmount || *s.Amount < -MaxAmount {
			return ErrAmountOutOfRange.With("split", i)
		}
		sum += *s.Amount // bounded by MaxAmount per split, so no overflow for any realistic split count
	}
	// A forecast with an unknown amount cannot balance yet; it is checked when it is posted.
	if complete && sum != 0 {
		// remaining is the signed amount a further split would need to balance the rest.
		return ErrUnbalanced.With("sum", sum, "remaining", -sum)
	}
	return nil
}

// checkAccounts verifies every split's account exists and accepts splits.
func checkAccounts(ctx context.Context, q db.Querier, splits []SplitInput) error {
	for i, s := range splits {
		acc, err := db.GetAccount(ctx, q, s.AccountID)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrAccountNotFound.With("split", i, "account_id", s.AccountID)
		}
		if err != nil {
			return err
		}
		if acc.Placeholder {
			return ErrPlaceholderAccount.With("split", i, "account_id", s.AccountID)
		}
	}
	return nil
}

func validDate(s string) bool {
	t, err := time.Parse("2006-01-02", s)
	return err == nil && t.Format("2006-01-02") == s
}

func validClock(s string) bool {
	t, err := time.Parse("15:04", s)
	return err == nil && t.Format("15:04") == s
}
