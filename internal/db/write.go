package db

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"sync/atomic"
)

var afterWrite atomic.Pointer[func()]

// OnWrite sets fn to run after every committed write; nil clears it. The shell uses it to tell the
// screens the ledger changed, so no screen has to be told by the code that wrote.
func OnWrite(fn func()) {
	if fn == nil {
		afterWrite.Store(nil)
		return
	}
	afterWrite.Store(&fn)
}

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
	return write(ctx, conn, fn, true)
}

// WriteQuietly is Write for a change no screen shows as ledger data (a personal preference such as
// the theme): it bumps the counter, so sync still sees it, but OnWrite is not called, so the open
// screens do not reload.
func WriteQuietly(ctx context.Context, conn TxBeginner, fn func(tx *sql.Tx) error) error {
	return write(ctx, conn, func(tx *sql.Tx) (bool, error) { return true, fn(tx) }, false)
}

func write(ctx context.Context, conn TxBeginner, fn func(tx *sql.Tx) (changed bool, err error), announce bool) error {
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
	if fn := afterWrite.Load(); announce && fn != nil {
		(*fn)()
	}
	return nil
}

// CloseFile closes a connection opened on one ledger file and removes its -wal and -shm. The WAL
// is checkpointed first and the sidecars stay when that does not finish or the close fails: a
// write still in the WAL would be lost with them. A checkpoint blocked by another connection is
// reported in its result row (busy), not as an error, so the row is read.
func CloseFile(conn *sql.DB, path string) error {
	var busy, logFrames, done int
	if err := conn.QueryRow(`PRAGMA wal_checkpoint(TRUNCATE)`).Scan(&busy, &logFrames, &done); err != nil {
		conn.Close()
		return fmt.Errorf("checkpoint %s: %w", path, err)
	}
	if busy != 0 {
		conn.Close()
		return fmt.Errorf("checkpoint %s: blocked by another connection", path)
	}
	if err := conn.Close(); err != nil {
		return fmt.Errorf("close %s: %w", path, err)
	}
	os.Remove(path + "-wal")
	os.Remove(path + "-shm")
	return nil
}
