package bookkeeping

import (
	"context"
	"database/sql"

	"financeplus/internal/dates"
	"financeplus/internal/db"
)

// RealizeInput turns a forecast occurrence into the real transaction.
type RealizeInput struct {
	TransactionID int64
	Date          string // YYYY-MM-DD
	Amount        int64  // main currency minor units, > 0
	Quantity      int64  // account currency minor units (0 defaults to Amount on main-currency accounts)
}

func setAmounts(ctx context.Context, tx *sql.Tx, id int64, amount, quantity int64) ([]db.SplitRecord, error) {
	splits, err := db.ListTransactionSplits(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if len(splits) != 2 {
		return nil, ErrForecastNotFound.With("transaction_id", id)
	}
	mainCur, err := db.LedgerCurrency(ctx, tx)
	if err != nil {
		return nil, err
	}
	curs := make([]string, len(splits))
	hasForeign := false
	for i, sp := range splits {
		acc, err := db.GetAccount(ctx, tx, sp.AccountID)
		if err != nil {
			return nil, err
		}
		curs[i] = acc.Currency
		if acc.Currency != mainCur {
			hasForeign = true
		}
	}
	if !hasForeign {
		if quantity == 0 {
			quantity = amount
		}
		if quantity != amount {
			return nil, ErrInvalidQuantity.With("split", 0)
		}
	} else if quantity <= 0 || quantity > MaxAmount {
		return nil, ErrInvalidQuantity.With("split", 0)
	}
	for i, sp := range splits {
		sign := int64(1)
		if i == 1 {
			sign = -1
		}
		q := amount
		if curs[i] != mainCur {
			q = quantity
		}
		if err := db.SetSplitAmount(ctx, tx, sp.ID, sign*amount, sign*q, false); err != nil {
			return nil, err
		}
	}
	return splits, nil
}

// RealizeForecast posts a forecast occurrence of a schedule, or a one-off forecast, with the real
// date and amount, keeping its link to the schedule. It returns ErrForecastNotFound for anything
// else.
func RealizeForecast(ctx context.Context, conn TxBeginner, in RealizeInput) error {
	if in.Amount <= 0 || in.Amount > MaxAmount {
		return ErrAmountNotPositive.With("amount", in.Amount)
	}
	if !dates.Valid(in.Date) {
		return ErrInvalidDate.With("date", in.Date)
	}
	return inTx(ctx, conn, func(tx *sql.Tx) error {
		if _, err := forecastOrigin(ctx, tx, in.TransactionID); err != nil {
			return err
		}
		if _, err := setAmounts(ctx, tx, in.TransactionID, in.Amount, in.Quantity); err != nil {
			return err
		}
		return db.SetTransactionStatusAndDate(ctx, tx, in.TransactionID, StatusPosted, in.Date)
	})
}

// UpdateOccurrenceInput changes only one forecast occurrence ("mudar só esta"). Empty or nil fields
// are left alone.
type UpdateOccurrenceInput struct {
	TransactionID int64
	Date          string
	Amount        *int64
	Quantity      *int64
	TagIDs        *[]int64
}

// UpdateOccurrence changes the date, amount or tags of one forecast occurrence without touching the
// schedule or its other occurrences. A given amount makes it a fixed one.
func UpdateOccurrence(ctx context.Context, conn TxBeginner, in UpdateOccurrenceInput) error {
	if in.Amount != nil && (*in.Amount <= 0 || *in.Amount > MaxAmount) {
		return ErrAmountNotPositive.With("amount", *in.Amount)
	}
	if in.Date != "" && !dates.Valid(in.Date) {
		return ErrInvalidDate.With("date", in.Date)
	}
	return inTx(ctx, conn, func(tx *sql.Tx) error {
		o, err := forecastOrigin(ctx, tx, in.TransactionID)
		if err != nil {
			return err
		}
		kind, err := forecastKind(ctx, tx, o, in.TransactionID)
		if err != nil {
			return err
		}
		if in.Date != "" {
			if err := db.SetTransactionDate(ctx, tx, in.TransactionID, in.Date); err != nil {
				return err
			}
		}
		if in.Amount != nil {
			qty := int64(0)
			if in.Quantity != nil {
				qty = *in.Quantity
			}
			if _, err := setAmounts(ctx, tx, in.TransactionID, *in.Amount, qty); err != nil {
				return err
			}
		}
		if in.TagIDs != nil {
			rows, err := entryTagIDs(ctx, tx, kind, *in.TagIDs)
			if err != nil {
				return err
			}
			if i := taggedIndex(string(kind)); i >= 0 {
				splits, err := db.ListTransactionSplits(ctx, tx, in.TransactionID)
				if err != nil {
					return err
				}
				return db.ReplaceSplitTags(ctx, tx, splits[i].ID, rows)
			}
		}
		return nil
	})
}
