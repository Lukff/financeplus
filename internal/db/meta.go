package db

import (
	"context"
	"database/sql"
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

// Meta keys for the optional open password (M1-S13).
const MetaOpenPassword = "open_password_hash"

// ReadMetaReadOnly reads one meta value from a ledger file through a short-lived read-only
// connection, without opening the ledger as the active session. ok is false when the key is
// not set.
func ReadMetaReadOnly(ctx context.Context, path, key string) (value string, ok bool, err error) {
	conn, err := sql.Open("sqlite", dsn(path)+"&mode=ro")
	if err != nil {
		return "", false, fmt.Errorf("open %s: %w", path, err)
	}
	defer conn.Close()
	err = conn.QueryRowContext(ctx, `SELECT value FROM meta WHERE key = ?`, key).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("read meta %q: %w", key, err)
	}
	return value, true, nil
}

// DeleteMeta removes a meta key (a missing key is not an error).
func DeleteMeta(ctx context.Context, e Execer, key string) error {
	if _, err := e.ExecContext(ctx, `DELETE FROM meta WHERE key = ?`, key); err != nil {
		return fmt.Errorf("delete meta %q: %w", key, err)
	}
	return nil
}
