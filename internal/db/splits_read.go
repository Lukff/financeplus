package db

import (
	"context"
	"database/sql"
	"fmt"
)

// SplitIDOf returns the split of a transaction on an account.
func SplitIDOf(ctx context.Context, q Querier, transactionID, accountID int64) (int64, error) {
	var id int64
	err := q.QueryRowContext(ctx, `SELECT id FROM splits WHERE transaction_id = ? AND account_id = ?`,
		transactionID, accountID).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("split of transaction %d on account %d: %w", transactionID, accountID, err)
	}
	return id, nil
}

// SplitAccountID returns the account of a split.
func SplitAccountID(ctx context.Context, q Querier, splitID int64) (int64, error) {
	var id int64
	if err := q.QueryRowContext(ctx, `SELECT account_id FROM splits WHERE id = ?`, splitID).Scan(&id); err != nil {
		return 0, fmt.Errorf("account of split %d: %w", splitID, err)
	}
	return id, nil
}

// SplitAmount is a split's account and amount; Amount is nil for a forecast without a value yet.
type SplitAmount struct {
	ID        int64
	AccountID int64
	Amount    *int64
	Estimated bool
}

// SplitAmounts returns a transaction's splits in id order.
func SplitAmounts(ctx context.Context, q Querier, transactionID int64) ([]SplitAmount, error) {
	rows, err := q.QueryContext(ctx,
		`SELECT id, account_id, amount, amount_estimated FROM splits WHERE transaction_id = ? ORDER BY id`, transactionID)
	if err != nil {
		return nil, fmt.Errorf("splits of transaction %d: %w", transactionID, err)
	}
	defer rows.Close()
	var out []SplitAmount
	for rows.Next() {
		var (
			s   SplitAmount
			amt sql.NullInt64
		)
		if err := rows.Scan(&s.ID, &s.AccountID, &amt, &s.Estimated); err != nil {
			return nil, err
		}
		if amt.Valid {
			s.Amount = &amt.Int64
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// MetaWithPrefix returns the meta rows whose key starts with prefix, by full key.
func MetaWithPrefix(ctx context.Context, q Querier, prefix string) (map[string]string, error) {
	rows, err := q.QueryContext(ctx, `SELECT key, value FROM meta WHERE substr(key, 1, ?) = ?`, len(prefix), prefix)
	if err != nil {
		return nil, fmt.Errorf("meta %q: %w", prefix, err)
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var key, value string
		if err := rows.Scan(&key, &value); err != nil {
			return nil, fmt.Errorf("meta %q: %w", prefix, err)
		}
		out[key] = value
	}
	return out, rows.Err()
}
