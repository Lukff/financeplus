package db

import (
	"context"
	"database/sql"
	"fmt"
)

// Account is a row of the accounts table.
type Account struct {
	ID          int64
	ParentID    *int64
	Name        string
	Type        string
	Subtype     string
	Placeholder bool
	Hidden      bool
	Closed      bool
	// ClosingDay and DueDay are the card cycle days (1 to 31); 0 when not set.
	ClosingDay int
	DueDay     int
}

// GetAccount returns one account. A missing id returns an error wrapping sql.ErrNoRows.
func GetAccount(ctx context.Context, q Querier, id int64) (Account, error) {
	var (
		a      Account
		parent sql.NullInt64
	)
	err := q.QueryRowContext(ctx,
		`SELECT id, parent_id, name, type, COALESCE(subtype, ''), placeholder, hidden, closed,
		        COALESCE(closing_day, 0), COALESCE(due_day, 0)
		 FROM accounts WHERE id = ?`, id).
		Scan(&a.ID, &parent, &a.Name, &a.Type, &a.Subtype, &a.Placeholder, &a.Hidden, &a.Closed, &a.ClosingDay, &a.DueDay)
	if err != nil {
		return Account{}, fmt.Errorf("get account %d: %w", id, err)
	}
	if parent.Valid {
		a.ParentID = &parent.Int64
	}
	return a, nil
}

// RootAccountID returns the id of the root account of the given type (asset, liability, income,
// expense, equity).
func RootAccountID(ctx context.Context, q Querier, accountType string) (int64, error) {
	var id int64
	err := q.QueryRowContext(ctx,
		`SELECT id FROM accounts WHERE parent_id IS NULL AND type = ?`, accountType).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("root account %q: %w", accountType, err)
	}
	return id, nil
}
