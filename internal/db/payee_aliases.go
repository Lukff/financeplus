package db

import (
	"context"
	"database/sql"
	"fmt"
)

const (
	AliasEquals     = "equals"
	AliasStartsWith = "starts_with"
	AliasContains   = "contains"
)

// PayeeAlias stores a normalized Pattern.
type PayeeAlias struct {
	ID                 int64
	Pattern            string
	MatchType          string
	PayeeID            int64
	CreatedFromBatchID int64 // 0 when it was not created by an import
	CreatedAt          string
}

const aliasColumns = `id, pattern, match_type, payee_id, created_from_batch_id, created_at`

func scanAlias(s scanner) (PayeeAlias, error) {
	var a PayeeAlias
	var batch sql.NullInt64
	err := s.Scan(&a.ID, &a.Pattern, &a.MatchType, &a.PayeeID, &batch, &a.CreatedAt)
	a.CreatedFromBatchID = batch.Int64
	return a, err
}

// ListPayeeAliases returns every alias, oldest first (by id).
func ListPayeeAliases(ctx context.Context, q Querier) ([]PayeeAlias, error) {
	rows, err := q.QueryContext(ctx, `SELECT `+aliasColumns+` FROM payee_aliases ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("list payee aliases: %w", err)
	}
	defer rows.Close()
	var out []PayeeAlias
	for rows.Next() {
		a, err := scanAlias(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// GetPayeeAlias wraps sql.ErrNoRows when missing.
func GetPayeeAlias(ctx context.Context, q Querier, id int64) (PayeeAlias, error) {
	a, err := scanAlias(q.QueryRowContext(ctx, `SELECT `+aliasColumns+` FROM payee_aliases WHERE id = ?`, id))
	if err != nil {
		return PayeeAlias{}, fmt.Errorf("get payee alias %d: %w", id, err)
	}
	return a, nil
}

// FindPayeeAlias returns ok == false when none matches.
func FindPayeeAlias(ctx context.Context, q Querier, pattern, matchType string) (a PayeeAlias, ok bool, err error) {
	a, err = scanAlias(q.QueryRowContext(ctx,
		`SELECT `+aliasColumns+` FROM payee_aliases WHERE pattern = ? AND match_type = ?`, pattern, matchType))
	if err == sql.ErrNoRows {
		return PayeeAlias{}, false, nil
	}
	if err != nil {
		return PayeeAlias{}, false, fmt.Errorf("find payee alias: %w", err)
	}
	return a, true, nil
}

// InsertPayeeAlias ignores ID and CreatedAt; a zero CreatedFromBatchID stores NULL.
func InsertPayeeAlias(ctx context.Context, e Execer, a PayeeAlias) (int64, error) {
	var batch any
	if a.CreatedFromBatchID != 0 {
		batch = a.CreatedFromBatchID
	}
	res, err := e.ExecContext(ctx,
		`INSERT INTO payee_aliases (pattern, match_type, payee_id, created_from_batch_id) VALUES (?, ?, ?, ?)`,
		a.Pattern, a.MatchType, a.PayeeID, batch)
	if err != nil {
		return 0, fmt.Errorf("insert payee alias: %w", err)
	}
	return res.LastInsertId()
}

func UpdatePayeeAlias(ctx context.Context, e Execer, id int64, pattern, matchType string, payeeID int64) error {
	if _, err := e.ExecContext(ctx,
		`UPDATE payee_aliases SET pattern = ?, match_type = ?, payee_id = ? WHERE id = ?`,
		pattern, matchType, payeeID, id); err != nil {
		return fmt.Errorf("update payee alias: %w", err)
	}
	return nil
}

// DeletePayeeAlias leaves transactions unchanged.
func DeletePayeeAlias(ctx context.Context, e Execer, id int64) error {
	if _, err := e.ExecContext(ctx, `DELETE FROM payee_aliases WHERE id = ?`, id); err != nil {
		return fmt.Errorf("delete payee alias: %w", err)
	}
	return nil
}

func DeletePayeeAliasesOf(ctx context.Context, e Execer, payeeID int64) error {
	if _, err := e.ExecContext(ctx, `DELETE FROM payee_aliases WHERE payee_id = ?`, payeeID); err != nil {
		return fmt.Errorf("delete payee aliases: %w", err)
	}
	return nil
}

// MovePayeeAliases points the aliases of payee from at payee into (a merge). Pattern and match type
// are unique across payees, so nothing can clash; the cleanup after the update is a safety net.
func MovePayeeAliases(ctx context.Context, e Execer, from, into int64) error {
	if _, err := e.ExecContext(ctx, `UPDATE OR IGNORE payee_aliases SET payee_id = ? WHERE payee_id = ?`, into, from); err != nil {
		return fmt.Errorf("move payee aliases: %w", err)
	}
	return DeletePayeeAliasesOf(ctx, e, from)
}

// RepointImportPayees makes the import lines that assigned payee from, and the transfer links that
// removed it, say payee into (a merge).
func RepointImportPayees(ctx context.Context, e Execer, from, into int64) error {
	if _, err := e.ExecContext(ctx, `UPDATE import_lines SET assigned_payee_id = ? WHERE assigned_payee_id = ?`, into, from); err != nil {
		return fmt.Errorf("repoint import payees: %w", err)
	}
	if _, err := e.ExecContext(ctx, `UPDATE import_line_links SET previous_payee_id = ? WHERE previous_payee_id = ?`, into, from); err != nil {
		return fmt.Errorf("repoint link payees: %w", err)
	}
	return nil
}
