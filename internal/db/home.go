package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// HomeBalanceRow is a real account (asset or liability) with its raw posted balance.
type HomeBalanceRow struct {
	ID       int64
	Name     string
	Type     string // asset | liability
	Currency string
	// Group is the name of the parent when it is not a root account, else empty.
	Group   string
	Subtype string
	// Raw is the sum of the account's own posted splits in its currency: debits positive, credits negative.
	Raw int64
}

// ListHomeBalances returns the real accounts the Home summary lists: asset and liability accounts
// that are not placeholders and that are neither hidden nor closed unless they hold a balance.
// Only posted splits count.
func ListHomeBalances(ctx context.Context, q Querier) ([]HomeBalanceRow, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT a.id, a.name, a.type, a.currency, COALESCE(p.name, ''), COALESCE(a.subtype, ''),
		       COALESCE(SUM(CASE WHEN t.status = 'posted' THEN s.quantity END), 0) AS raw
		FROM accounts a
		LEFT JOIN accounts p ON p.id = a.parent_id AND p.parent_id IS NOT NULL
		LEFT JOIN splits s ON s.account_id = a.id
		LEFT JOIN transactions t ON t.id = s.transaction_id
		WHERE a.type IN ('asset', 'liability') AND a.placeholder = 0
		GROUP BY a.id
		HAVING (a.hidden = 0 AND a.closed = 0) OR raw <> 0
		ORDER BY a.type, COALESCE(p.name, '') COLLATE NOCASE, a.name COLLATE NOCASE, a.id`)
	if err != nil {
		return nil, fmt.Errorf("home balances: %w", err)
	}
	defer rows.Close()
	var out []HomeBalanceRow
	for rows.Next() {
		var r HomeBalanceRow
		if err := rows.Scan(&r.ID, &r.Name, &r.Type, &r.Currency, &r.Group, &r.Subtype, &r.Raw); err != nil {
			return nil, fmt.Errorf("home balances: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// RawTotalByType returns the raw posted balance of every account of the type (placeholders,
// hidden and closed ones included, so the totals never depend on what is listed).
func RawTotalByType(ctx context.Context, q Querier, accountType string) (int64, error) {
	var total int64
	err := q.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(s.amount), 0)
		FROM splits s
		JOIN transactions t ON t.id = s.transaction_id AND t.status = 'posted'
		JOIN accounts a ON a.id = s.account_id
		WHERE a.type = ?`, accountType).Scan(&total)
	if err != nil {
		return 0, fmt.Errorf("total by type %q: %w", accountType, err)
	}
	return total, nil
}

// RawTotalByTypeBetween is RawTotalByType restricted to transactions dated from..to (inclusive,
// YYYY-MM-DD).
func RawTotalByTypeBetween(ctx context.Context, q Querier, accountType, from, to string) (int64, error) {
	var total int64
	err := q.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(s.amount), 0)
		FROM splits s
		JOIN transactions t ON t.id = s.transaction_id AND t.status = 'posted'
		JOIN accounts a ON a.id = s.account_id
		WHERE a.type = ? AND t.date >= ? AND t.date <= ?`, accountType, from, to).Scan(&total)
	if err != nil {
		return 0, fmt.Errorf("period total by type %q: %w", accountType, err)
	}
	return total, nil
}

// TopUntaggedAccount returns the real account (asset or liability) paired with the most
// untagged Income/Expenses splits, and that count; 0, 0 when there are none.
func TopUntaggedAccount(ctx context.Context, q Querier) (int64, int, error) {
	var (
		id    int64
		count int
	)
	err := q.QueryRowContext(ctx, `
		SELECT y.account_id, COUNT(DISTINCT x.id) AS n
		FROM splits x
		JOIN splits y ON y.transaction_id = x.transaction_id AND y.id <> x.id
		JOIN accounts b ON b.id = y.account_id AND b.type IN ('asset', 'liability')
		WHERE `+untaggedSplit+`
		GROUP BY y.account_id
		ORDER BY n DESC, y.account_id
		LIMIT 1`).Scan(&id, &count)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, 0, nil
	}
	if err != nil {
		return 0, 0, fmt.Errorf("top untagged account: %w", err)
	}
	return id, count, nil
}
