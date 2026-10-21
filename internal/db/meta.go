package db

import (
	"context"
	"errors"
	"fmt"
	"strconv"
)

// Keys in the meta table.
const (
	MetaLedgerID      = "ledger_id"
	MetaDisplayName   = "display_name"
	MetaChangeCounter = "change_counter"
)

// GetMeta returns a meta value. A missing key returns an error wrapping sql.ErrNoRows.
func GetMeta(ctx context.Context, q Querier, key string) (string, error) {
	var v string
	err := q.QueryRowContext(ctx, `SELECT value FROM meta WHERE key = ?`, key).Scan(&v)
	if err != nil {
		return "", fmt.Errorf("read meta %q: %w", key, err)
	}
	return v, nil
}

// SetMeta inserts or replaces a meta value.
func SetMeta(ctx context.Context, e Execer, key, value string) error {
	_, err := e.ExecContext(ctx,
		`INSERT INTO meta (key, value) VALUES (?, ?)
		 ON CONFLICT (key) DO UPDATE SET value = excluded.value`, key, value)
	if err != nil {
		return fmt.Errorf("write meta %q: %w", key, err)
	}
	return nil
}

// BumpChangeCounter adds one to meta.change_counter. Every write path calls it inside its own
// database transaction; sync uses it to tell whether a ledger changed.
func BumpChangeCounter(ctx context.Context, e Execer) error {
	res, err := e.ExecContext(ctx,
		`UPDATE meta SET value = CAST(CAST(value AS INTEGER) + 1 AS TEXT) WHERE key = ?`, MetaChangeCounter)
	if err != nil {
		return fmt.Errorf("bump change counter: %w", err)
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return errors.New("bump change counter: meta row missing")
	}
	return nil
}

// ChangeCounter returns meta.change_counter.
func ChangeCounter(ctx context.Context, q Querier) (int64, error) {
	v, err := GetMeta(ctx, q, MetaChangeCounter)
	if err != nil {
		return 0, err
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("parse change counter %q: %w", v, err)
	}
	return n, nil
}
