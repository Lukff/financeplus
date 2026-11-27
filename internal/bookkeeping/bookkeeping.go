// Package bookkeeping is the domain core of the ledger: every transaction is written through
// PostTransaction, which validates the double-entry rules and writes inside one database
// transaction. Nothing here imports Wails or returns user-facing text.
package bookkeeping

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"financeplus/internal/dates"
	"financeplus/internal/db"
	"financeplus/internal/errs"
)

const (
	StatusPosted   = "posted"
	StatusForecast = "forecast"
)

// MaxAmount bounds a split amount in minor units (10 trillion), so sums of splits cannot
// overflow int64 and the frontend can hold any amount in a JS number.
const MaxAmount int64 = 1_000_000_000_000_000

var (
	ErrInvalidDate              = errs.New("invalid_date")
	ErrInvalidTime              = errs.New("invalid_time")
	ErrInvalidStatus            = errs.New("invalid_status")
	ErrTooFewSplits             = errs.New("too_few_splits")
	ErrMissingAmount            = errs.New("missing_amount")
	ErrAmountOutOfRange         = errs.New("amount_out_of_range")
	ErrUnbalanced               = errs.New("unbalanced_transaction")
	ErrAccountNotFound          = errs.New("account_not_found")
	ErrPlaceholderAccount       = errs.New("placeholder_account")
	ErrCurrencyNotAllowed       = errs.New("currency_not_allowed")
	ErrCurrencyImmutable        = errs.New("account_currency_immutable")
	ErrInvalidQuantity          = errs.New("invalid_split_quantity")
	ErrBatchCounterpartCurrency = errs.New("batch_counterpart_currency")
	ErrMissingMainAmount        = errs.New("missing_main_amount")
)

// SplitInput is one leg of a transaction. Debits are positive, credits negative.
type SplitInput struct {
	AccountID int64
	// Amount in the ledger's main currency minor units. Nil only on unknown-amount forecasts.
	Amount *int64
	// Quantity in the account's currency minor units. Nil defaults to Amount on main-currency
	// accounts; required and non-zero with the same sign as Amount on foreign-currency accounts.
	Quantity *int64
	// Estimated marks Amount as a guess (forecast entries only meaningful).
	Estimated bool
	Memo      string
}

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
type TxBeginner = db.TxBeginner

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
	return db.Write(ctx, conn, fn)
}

// postInTx writes a validated transaction inside an open database transaction. in must already
// have passed validate and have its status set.
func postInTx(ctx context.Context, tx *sql.Tx, in TransactionInput) (int64, error) {
	quantities, err := resolveSplitQuantities(ctx, tx, in.Splits)
	if err != nil {
		return 0, err
	}
	id, err := db.InsertTransaction(ctx, tx, db.TransactionRow{
		Date: in.Date, Time: in.Time, Description: in.Description,
		PayeeID: in.PayeeID, Notes: in.Notes, Status: in.Status,
	})
	if err != nil {
		return 0, err
	}
	for i, s := range in.Splits {
		if _, err := db.InsertSplit(ctx, tx, db.SplitRow{
			TransactionID: id, AccountID: s.AccountID, Amount: s.Amount, Quantity: quantities[i],
			AmountEstimated: s.Estimated, Memo: s.Memo,
		}); err != nil {
			return 0, err
		}
	}
	return id, nil
}

// resolveSplitQuantities checks that every split's account exists and is not a placeholder, and
// resolves/validates each split's Quantity against the account's currency and the ledger's main
// currency.
func resolveSplitQuantities(ctx context.Context, q db.Querier, splits []SplitInput) ([]*int64, error) {
	mainCur, err := db.LedgerCurrency(ctx, q)
	if err != nil {
		return nil, err
	}
	out := make([]*int64, len(splits))
	for i, s := range splits {
		acc, err := db.GetAccount(ctx, q, s.AccountID)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrAccountNotFound.With("split", i, "account_id", s.AccountID)
		}
		if err != nil {
			return nil, err
		}
		if acc.Placeholder {
			return nil, ErrPlaceholderAccount.With("split", i, "account_id", s.AccountID)
		}
		if s.Amount == nil {
			if s.Quantity != nil {
				return nil, ErrInvalidQuantity.With("split", i)
			}
			continue
		}
		if acc.Currency == mainCur {
			if s.Quantity != nil && *s.Quantity != *s.Amount {
				return nil, ErrInvalidQuantity.With("split", i)
			}
			v := *s.Amount
			out[i] = &v
			continue
		}
		if s.Quantity == nil || *s.Quantity == 0 || *s.Quantity > MaxAmount || *s.Quantity < -MaxAmount {
			return nil, ErrInvalidQuantity.With("split", i)
		}
		if (*s.Quantity > 0) != (*s.Amount > 0) {
			return nil, ErrInvalidQuantity.With("split", i)
		}
		v := *s.Quantity
		out[i] = &v
	}
	return out, nil
}

func validate(in TransactionInput) error {
	if !dates.Valid(in.Date) {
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

func validClock(s string) bool {
	t, err := time.Parse("15:04", s)
	return err == nil && t.Format("15:04") == s
}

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
