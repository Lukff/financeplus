package db

import (
	"context"
	"fmt"
)

// Payee is a row of the payees table.
type Payee struct {
	ID   int64
	Name string
}

// PayeeUsage is a payee with the number of transactions that reference it.
type PayeeUsage struct {
	Payee
	Uses int
}

// ListPayees returns every payee with its transaction count, ordered by name then id. Matching
// by accent-insensitive name happens in the caller: SQLite folds only ASCII case.
func ListPayees(ctx context.Context, q Querier) ([]PayeeUsage, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT p.id, p.name, (SELECT COUNT(*) FROM transactions t WHERE t.payee_id = p.id)
		FROM payees p ORDER BY p.name COLLATE NOCASE, p.id`)
	if err != nil {
		return nil, fmt.Errorf("list payees: %w", err)
	}
	defer rows.Close()
	var out []PayeeUsage
	for rows.Next() {
		var p PayeeUsage
		if err := rows.Scan(&p.ID, &p.Name, &p.Uses); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// GetPayee returns a payee. A missing id returns an error wrapping sql.ErrNoRows.
func GetPayee(ctx context.Context, q Querier, id int64) (Payee, error) {
	var p Payee
	if err := q.QueryRowContext(ctx, `SELECT id, name FROM payees WHERE id = ?`, id).Scan(&p.ID, &p.Name); err != nil {
		return Payee{}, fmt.Errorf("get payee %d: %w", id, err)
	}
	return p, nil
}

// InsertPayee inserts a payee and returns its id.
func InsertPayee(ctx context.Context, e Execer, name string) (int64, error) {
	res, err := e.ExecContext(ctx, `INSERT INTO payees (name) VALUES (?)`, name)
	if err != nil {
		return 0, fmt.Errorf("insert payee: %w", err)
	}
	return res.LastInsertId()
}

// RenamePayee changes a payee's name.
func RenamePayee(ctx context.Context, e Execer, id int64, name string) error {
	if _, err := e.ExecContext(ctx, `UPDATE payees SET name = ? WHERE id = ?`, name, id); err != nil {
		return fmt.Errorf("rename payee: %w", err)
	}
	return nil
}

// DeletePayee removes a payee; the foreign key refuses it while transactions reference it.
func DeletePayee(ctx context.Context, e Execer, id int64) error {
	if _, err := e.ExecContext(ctx, `DELETE FROM payees WHERE id = ?`, id); err != nil {
		return fmt.Errorf("delete payee: %w", err)
	}
	return nil
}

// CountPayeeUses is the number of transactions referencing the payee.
func CountPayeeUses(ctx context.Context, q Querier, id int64) (int, error) {
	var n int
	err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM transactions WHERE payee_id = ?`, id).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("count payee uses: %w", err)
	}
	return n, nil
}

// ReassignPayee points every transaction of payee from at payee to and returns how many moved.
func ReassignPayee(ctx context.Context, e Execer, from, to int64) (int, error) {
	res, err := e.ExecContext(ctx,
		`UPDATE transactions SET payee_id = ?, updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
		 WHERE payee_id = ?`, to, from)
	if err != nil {
		return 0, fmt.Errorf("reassign payee: %w", err)
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}

// SetTransactionPayee sets (or, with nil, clears) a transaction's payee.
func SetTransactionPayee(ctx context.Context, e Execer, transactionID int64, payeeID *int64) error {
	_, err := e.ExecContext(ctx,
		`UPDATE transactions SET payee_id = ?, updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
		 WHERE id = ?`, payeeID, transactionID)
	if err != nil {
		return fmt.Errorf("set transaction payee: %w", err)
	}
	return nil
}
