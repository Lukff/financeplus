package db

import (
	"context"
	"database/sql"
	"fmt"
	"os"
)

// TxBeginner is satisfied by *sql.DB. Services pass the open ledger from the session holder.
type TxBeginner interface {
	BeginTx(ctx context.Context, opts *sql.TxOptions) (*sql.Tx, error)
}

// Write runs fn in one database transaction and bumps meta.change_counter once before committing.
// Any error rolls everything back. It is the only place that opens a write transaction on a
// ledger (a docscheck rule keeps it so): sync tells a changed ledger by that counter, so a write
// that skipped the bump would read as "in sync".
func Write(ctx context.Context, conn TxBeginner, fn func(tx *sql.Tx) error) error {
	return WriteIf(ctx, conn, func(tx *sql.Tx) (bool, error) { return true, fn(tx) })
}

// WriteIf is Write for writes that may turn out to change nothing: changed=false commits nothing
// and does not bump the counter.
func WriteIf(ctx context.Context, conn TxBeginner, fn func(tx *sql.Tx) (changed bool, err error)) error {
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback()
	changed, err := fn(tx)
	if err != nil || !changed {
		return err
	}
	if err := BumpChangeCounter(ctx, tx); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	return nil
}

// CloseFile closes a connection opened on one ledger file and removes its -wal and -shm. The WAL
// is checkpointed first and the sidecars stay when that or the close fails: a write still in the
// WAL would be lost with them.
func CloseFile(conn *sql.DB, path string) error {
	if _, err := conn.Exec(`PRAGMA wal_checkpoint(TRUNCATE)`); err != nil {
		conn.Close()
		return fmt.Errorf("checkpoint %s: %w", path, err)
	}
	if err := conn.Close(); err != nil {
		return fmt.Errorf("close %s: %w", path, err)
	}
	os.Remove(path + "-wal")
	os.Remove(path + "-shm")
	return nil
}
