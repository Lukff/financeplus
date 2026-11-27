package bookkeeping

import (
	"context"
	"database/sql"
	"strings"

	"financeplus/internal/currency"
	"financeplus/internal/dates"
	"financeplus/internal/db"
	"financeplus/internal/errs"
)

var (
	ErrRateNotFound     = errs.New("rate_not_found")
	ErrRateSameCurrency = errs.New("rate_same_currency")
)

// ListRates returns all manual and entry-derived exchange rates against the ledger's main currency, newest first.
func ListRates(ctx context.Context, q db.Querier) ([]db.PriceRow, error) {
	mainCur, err := db.LedgerCurrency(ctx, q)
	if err != nil {
		return nil, err
	}
	return db.ListPrices(ctx, q, mainCur)
}

// AddRate parses a positive major-unit decimal rate (how many main-currency units equal 1 unit of foreignCur),
// reduces it to a minor-unit ratio, and stores it as a manual rate in prices.
func AddRate(ctx context.Context, conn TxBeginner, date, foreignCur, majorRate string) (int64, error) {
	if !dates.Valid(date) {
		return 0, ErrInvalidDate.With("date", date)
	}
	if !currency.Known(foreignCur) {
		return 0, currency.ErrUnknownCurrency.With("currency", foreignCur)
	}
	norm := strings.ReplaceAll(strings.TrimSpace(majorRate), ",", ".")
	var id int64
	err := inTx(ctx, conn, func(tx *sql.Tx) error {
		mainCur, err := db.LedgerCurrency(ctx, tx)
		if err != nil {
			return err
		}
		if foreignCur == mainCur {
			return ErrRateSameCurrency.With("currency", foreignCur)
		}
		ratio, err := currency.MinorRatioFromDecimal(norm, mainCur, foreignCur)
		if err != nil {
			return err
		}
		id, err = db.InsertPrice(ctx, tx, date, foreignCur, ratio.Num, ratio.Den)
		return err
	})
	if err != nil {
		return 0, err
	}
	return id, nil
}

// DeleteRate removes a manual exchange rate by id.
func DeleteRate(ctx context.Context, conn TxBeginner, id int64) error {
	return inTx(ctx, conn, func(tx *sql.Tx) error {
		ok, err := db.DeletePrice(ctx, tx, id)
		if err != nil {
			return err
		}
		if !ok {
			return ErrRateNotFound.With("rate_id", id)
		}
		return nil
	})
}
