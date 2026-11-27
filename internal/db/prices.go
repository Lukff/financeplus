package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

const (
	PriceSourceManual = "manual"
	PriceSourceEntry  = "entry"
)

type PriceRow struct {
	ID       int64
	Date     string
	Currency string
	Num      int64
	Den      int64
	Source   string
}

func InsertPrice(ctx context.Context, e Execer, date, cur string, num, den int64) (int64, error) {
	res, err := e.ExecContext(ctx,
		`INSERT INTO prices (date, currency, num, den) VALUES (?, ?, ?, ?)`,
		date, cur, num, den)
	if err != nil {
		return 0, fmt.Errorf("insert price: %w", err)
	}
	return res.LastInsertId()
}

func DeletePrice(ctx context.Context, e Execer, id int64) (bool, error) {
	res, err := e.ExecContext(ctx, `DELETE FROM prices WHERE id = ?`, id)
	if err != nil {
		return false, fmt.Errorf("delete price: %w", err)
	}
	n, _ := res.RowsAffected()
	return n == 1, nil
}

const pricesUnion = `
	SELECT id, date, currency, num, den, 'manual' AS source
	FROM prices
	UNION ALL
	SELECT s.id, t.date, a.currency, ABS(s.amount) AS num, ABS(s.quantity) AS den, 'entry' AS source
	FROM splits s
	JOIN transactions t ON t.id = s.transaction_id
	JOIN accounts a ON a.id = s.account_id
	WHERE t.status = 'posted'
	  AND a.currency <> ?1
	  AND s.amount IS NOT NULL
	  AND s.quantity IS NOT NULL
	  AND s.quantity <> 0`

// ListPrices returns all manual and entry-derived exchange rates, newest first.
func ListPrices(ctx context.Context, q Querier, mainCurrency string) ([]PriceRow, error) {
	rows, err := q.QueryContext(ctx,
		`SELECT id, date, currency, num, den, source FROM (`+pricesUnion+`)
		 ORDER BY date DESC, (source = 'manual') DESC, id DESC`, mainCurrency)
	if err != nil {
		return nil, fmt.Errorf("list prices: %w", err)
	}
	defer rows.Close()
	var out []PriceRow
	for rows.Next() {
		var r PriceRow
		if err := rows.Scan(&r.ID, &r.Date, &r.Currency, &r.Num, &r.Den, &r.Source); err != nil {
			return nil, fmt.Errorf("list prices: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// LatestRateOnOrBefore returns the newest manual or entry-derived rate for foreignCurrency on or
// before date. Manual rates break same-day ties ahead of entry rates.
func LatestRateOnOrBefore(ctx context.Context, q Querier, mainCurrency, foreignCurrency, date string) (PriceRow, bool, error) {
	var r PriceRow
	err := q.QueryRowContext(ctx,
		`SELECT id, date, currency, num, den, source FROM (`+pricesUnion+`)
		 WHERE currency = ?2 AND date <= ?3
		 ORDER BY date DESC, (source = 'manual') DESC, id DESC
		 LIMIT 1`, mainCurrency, foreignCurrency, date).
		Scan(&r.ID, &r.Date, &r.Currency, &r.Num, &r.Den, &r.Source)
	if errors.Is(err, sql.ErrNoRows) {
		return PriceRow{}, false, nil
	}
	if err != nil {
		return PriceRow{}, false, fmt.Errorf("latest rate %s on %s: %w", foreignCurrency, date, err)
	}
	return r, true, nil
}
