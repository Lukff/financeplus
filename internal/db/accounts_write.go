package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// AccountRow is an account with its raw balance: the sum of its own posted splits, debits
// positive and credits negative (forecast entries never count).
type AccountRow struct {
	Account
	Balance int64
}

// ListAccountRows returns every account with its raw balance, in id order.
func ListAccountRows(ctx context.Context, q Querier) ([]AccountRow, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT a.id, a.parent_id, a.name, a.type, COALESCE(a.subtype, ''), a.placeholder, a.hidden, a.closed,
		       COALESCE(a.closing_day, 0), COALESCE(a.due_day, 0),
		       COALESCE(SUM(CASE WHEN t.status = 'posted' THEN s.amount END), 0)
		FROM accounts a
		LEFT JOIN splits s ON s.account_id = a.id
		LEFT JOIN transactions t ON t.id = s.transaction_id
		GROUP BY a.id
		ORDER BY a.id`)
	if err != nil {
		return nil, fmt.Errorf("list accounts: %w", err)
	}
	defer rows.Close()
	var out []AccountRow
	for rows.Next() {
		var (
			r      AccountRow
			parent sql.NullInt64
		)
		if err := rows.Scan(&r.ID, &parent, &r.Name, &r.Type, &r.Subtype, &r.Placeholder, &r.Hidden, &r.Closed, &r.ClosingDay, &r.DueDay, &r.Balance); err != nil {
			return nil, fmt.Errorf("list accounts: %w", err)
		}
		if parent.Valid {
			r.ParentID = &parent.Int64
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// NewAccountRow is an account to insert.
type NewAccountRow struct {
	ParentID    *int64
	Name        string
	Type        string
	Subtype     string // empty means none
	Placeholder bool
	// ClosingDay and DueDay set the card cycle; 0 means none.
	ClosingDay int
	DueDay     int
}

// InsertAccount inserts an account and returns its id.
func InsertAccount(ctx context.Context, e Execer, a NewAccountRow) (int64, error) {
	var subtype any
	if a.Subtype != "" {
		subtype = a.Subtype
	}
	res, err := e.ExecContext(ctx,
		`INSERT INTO accounts (parent_id, name, type, subtype, placeholder, closing_day, due_day)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		a.ParentID, a.Name, a.Type, subtype, a.Placeholder, nullDay(a.ClosingDay), nullDay(a.DueDay))
	if err != nil {
		return 0, fmt.Errorf("insert account: %w", err)
	}
	return res.LastInsertId()
}

const touched = `updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')`

// SetAccountName renames an account.
func SetAccountName(ctx context.Context, e Execer, id int64, name string) error {
	_, err := e.ExecContext(ctx, `UPDATE accounts SET name = ?, `+touched+` WHERE id = ?`, name, id)
	return wrapErr("rename account", err)
}

func nullDay(d int) any {
	if d == 0 {
		return nil
	}
	return d
}

// SetCardSettings sets the card cycle days; 0 clears one.
func SetCardSettings(ctx context.Context, e Execer, id int64, closingDay, dueDay int) error {
	_, err := e.ExecContext(ctx, `UPDATE accounts SET closing_day = ?, due_day = ?, `+touched+` WHERE id = ?`,
		nullDay(closingDay), nullDay(dueDay), id)
	return wrapErr("set card settings", err)
}

// SetAccountParent moves an account under another parent.
func SetAccountParent(ctx context.Context, e Execer, id, parentID int64) error {
	_, err := e.ExecContext(ctx, `UPDATE accounts SET parent_id = ?, `+touched+` WHERE id = ?`, parentID, id)
	return wrapErr("move account", err)
}

// SetAccountHidden hides or shows an account.
func SetAccountHidden(ctx context.Context, e Execer, id int64, v bool) error {
	_, err := e.ExecContext(ctx, `UPDATE accounts SET hidden = ?, `+touched+` WHERE id = ?`, v, id)
	return wrapErr("hide account", err)
}

// SetAccountPlaceholder marks or unmarks an account as a container that takes no splits.
func SetAccountPlaceholder(ctx context.Context, e Execer, id int64, v bool) error {
	_, err := e.ExecContext(ctx, `UPDATE accounts SET placeholder = ?, `+touched+` WHERE id = ?`, v, id)
	return wrapErr("mark placeholder", err)
}

// SetAccountClosed closes or reopens an account.
func SetAccountClosed(ctx context.Context, e Execer, id int64, v bool) error {
	_, err := e.ExecContext(ctx, `UPDATE accounts SET closed = ?, `+touched+` WHERE id = ?`, v, id)
	return wrapErr("close account", err)
}

// DeleteAccount deletes an account row. The foreign keys refuse it if splits or children exist.
func DeleteAccount(ctx context.Context, e Execer, id int64) error {
	_, err := e.ExecContext(ctx, `DELETE FROM accounts WHERE id = ?`, id)
	return wrapErr("delete account", err)
}

func wrapErr(what string, err error) error {
	if err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	return nil
}

func count(ctx context.Context, q Querier, what, query string, args ...any) (int, error) {
	var n int
	if err := q.QueryRowContext(ctx, query, args...).Scan(&n); err != nil {
		return 0, fmt.Errorf("%s: %w", what, err)
	}
	return n, nil
}

// CountAccountSplits counts the splits (posted or forecast) on one account.
func CountAccountSplits(ctx context.Context, q Querier, id int64) (int, error) {
	return count(ctx, q, "count splits", `SELECT COUNT(*) FROM splits WHERE account_id = ?`, id)
}

// CountChildAccounts counts an account's children.
func CountChildAccounts(ctx context.Context, q Querier, id int64) (int, error) {
	return count(ctx, q, "count children", `SELECT COUNT(*) FROM accounts WHERE parent_id = ?`, id)
}

// CountOpenChildAccounts counts an account's children that are not closed.
func CountOpenChildAccounts(ctx context.Context, q Querier, id int64) (int, error) {
	return count(ctx, q, "count open children", `SELECT COUNT(*) FROM accounts WHERE parent_id = ? AND closed = 0`, id)
}

// SiblingNameTaken reports whether another account under the same parent already has the name
// (ignoring case). exceptID is the account being renamed or moved, or 0.
func SiblingNameTaken(ctx context.Context, q Querier, parentID *int64, name string, exceptID int64) (bool, error) {
	n, err := count(ctx, q, "sibling name", `
		SELECT COUNT(*) FROM accounts
		WHERE COALESCE(parent_id, 0) = COALESCE(?, 0) AND name = ? COLLATE NOCASE AND id <> ?`,
		parentID, name, exceptID)
	return n > 0, err
}

// SubtreeBalance is the raw posted balance of an account and all its descendants.
func SubtreeBalance(ctx context.Context, q Querier, id int64) (int64, error) {
	var v int64
	err := q.QueryRowContext(ctx, `
		WITH RECURSIVE sub(id) AS (
			SELECT ? UNION ALL SELECT a.id FROM accounts a JOIN sub ON a.parent_id = sub.id
		)
		SELECT COALESCE(SUM(s.amount), 0)
		FROM splits s JOIN transactions t ON t.id = s.transaction_id
		WHERE t.status = 'posted' AND s.account_id IN (SELECT id FROM sub)`, id).Scan(&v)
	if err != nil {
		return 0, fmt.Errorf("subtree balance: %w", err)
	}
	return v, nil
}

// IsDescendant reports whether candidate is id itself or lies below it in the tree.
func IsDescendant(ctx context.Context, q Querier, id, candidate int64) (bool, error) {
	n, err := count(ctx, q, "descendant check", `
		WITH RECURSIVE sub(id) AS (
			SELECT ? UNION ALL SELECT a.id FROM accounts a JOIN sub ON a.parent_id = sub.id
		)
		SELECT COUNT(*) FROM sub WHERE id = ?`, id, candidate)
	return n > 0, err
}

// FindGroupAccount returns the container (placeholder) under a root whose subtype is key: the
// groups the app creates on demand ("bank", "credit_card", ...). Renaming one does not hide it.
func FindGroupAccount(ctx context.Context, q Querier, rootID int64, key string) (int64, bool, error) {
	var id int64
	err := q.QueryRowContext(ctx,
		`SELECT id FROM accounts WHERE parent_id = ? AND placeholder = 1 AND subtype = ? ORDER BY id LIMIT 1`,
		rootID, key).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("find group %q: %w", key, err)
	}
	return id, true, nil
}

// OpeningBalancesSubtype marks the Equity account that receives opening balances.
const OpeningBalancesSubtype = "opening_balances"

// FindOpeningAccount returns the Equity account that receives opening balances, if it exists.
func FindOpeningAccount(ctx context.Context, q Querier) (int64, bool, error) {
	var id int64
	err := q.QueryRowContext(ctx,
		`SELECT id FROM accounts WHERE type = 'equity' AND subtype = ? ORDER BY id LIMIT 1`,
		OpeningBalancesSubtype).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("find opening account: %w", err)
	}
	return id, true, nil
}

// OpeningEntry is an account's opening balance as stored: a posted transaction with exactly two
// splits, one on the account and one on the opening balances account.
type OpeningEntry struct {
	TransactionID  int64
	Date           string
	Time           *string
	Description    string
	Notes          string
	AccountSplitID int64
	// Amount is the raw amount of the account's split (debits positive).
	Amount         int64
	ReconcileState string // of the account's split
	EquitySplitID  int64
}

// FindOpeningEntry returns the opening balance entry of an account against the opening balances
// account openingID: the earliest (date, id) posted transaction made of exactly those two splits.
// Forecast entries are never an opening balance.
func FindOpeningEntry(ctx context.Context, q Querier, accountID, openingID int64) (OpeningEntry, bool, error) {
	var (
		e  OpeningEntry
		tm sql.NullString
	)
	err := q.QueryRowContext(ctx,
		`SELECT t.id, t.date, t.time, t.description, t.notes, a.id, a.amount, a.reconcile_state, o.id
		 FROM transactions t
		 JOIN splits a ON a.transaction_id = t.id AND a.account_id = ?
		 JOIN splits o ON o.transaction_id = t.id AND o.account_id = ?
		 WHERE t.status = 'posted' AND a.amount IS NOT NULL
		   AND (SELECT COUNT(*) FROM splits x WHERE x.transaction_id = t.id) = 2
		 ORDER BY t.date, t.id LIMIT 1`, accountID, openingID).
		Scan(&e.TransactionID, &e.Date, &tm, &e.Description, &e.Notes, &e.AccountSplitID, &e.Amount,
			&e.ReconcileState, &e.EquitySplitID)
	if errors.Is(err, sql.ErrNoRows) {
		return OpeningEntry{}, false, nil
	}
	if err != nil {
		return OpeningEntry{}, false, fmt.Errorf("find opening entry of account %d: %w", accountID, err)
	}
	if tm.Valid {
		e.Time = &tm.String
	}
	return e, true, nil
}

// EarliestEntryDate returns the date of the account's earliest posted transaction other than
// exceptTx (0 excludes nothing), or "" when there is none. Forecast entries are left out.
func EarliestEntryDate(ctx context.Context, q Querier, accountID, exceptTx int64) (string, error) {
	var d sql.NullString
	err := q.QueryRowContext(ctx,
		`SELECT MIN(t.date) FROM transactions t JOIN splits s ON s.transaction_id = t.id
		 WHERE s.account_id = ? AND t.status = 'posted' AND t.id <> ?`, accountID, exceptTx).Scan(&d)
	if err != nil {
		return "", fmt.Errorf("earliest entry of account %d: %w", accountID, err)
	}
	return d.String, nil
}
