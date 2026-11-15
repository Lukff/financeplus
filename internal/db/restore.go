package db

import (
	"context"
	"database/sql"
	"fmt"
	"os"

	"modernc.org/sqlite"
)

// RestoreFile overwrites the open WAL database behind dst with the contents of srcPath using
// SQLite's online backup API in restore mode. srcPath must already pass Inspect (a non-ledger,
// empty, or newer-schema file fails before dst is touched).
//
// Using modernc.org/sqlite's (*sqlite.Conn).NewRestore via sql.Conn.Raw keeps dst open in WAL mode
// and lets SQLite replace all pages atomically inside a single pager transaction, rolling back if
// any step fails. If srcPath uses a different SQLite page size, a temporary copy inside tmpDir is
// vacuumed to match dst first because SQLite refuses page-size changes in WAL mode.
func RestoreFile(ctx context.Context, dst *sql.DB, srcPath, tmpDir string) error {
	if dst == nil {
		return fmt.Errorf("restore into %s: nil database", srcPath)
	}
	if _, err := Inspect(ctx, srcPath); err != nil {
		return err
	}
	conn, err := dst.Conn(ctx)
	if err != nil {
		return fmt.Errorf("borrow destination connection: %w", err)
	}
	defer conn.Close()

	restorePath, cleanup, err := matchPageSize(ctx, conn, srcPath, tmpDir)
	if err != nil {
		return fmt.Errorf("restore from %s: %w", srcPath, err)
	}
	defer cleanup()

	err = conn.Raw(func(driverConn any) error {
		type restorer interface {
			NewRestore(srcURI string) (*sqlite.Backup, error)
		}
		r, ok := driverConn.(restorer)
		if !ok {
			return fmt.Errorf("driver connection %T does not support NewRestore", driverConn)
		}
		b, err := r.NewRestore(dsnReadOnly(restorePath))
		if err != nil {
			return err
		}
		finished := false
		defer func() {
			if !finished {
				_ = b.Finish()
			}
		}()
		for {
			more, err := b.Step(-1)
			if err != nil {
				return err
			}
			if !more {
				break
			}
		}
		finished = true
		return b.Finish()
	})
	if err != nil {
		return fmt.Errorf("restore from %s: %w", srcPath, err)
	}
	// Best-effort checkpoint so idle disk copies reflect the restored pages without blocking readers.
	_, _ = conn.ExecContext(ctx, `PRAGMA wal_checkpoint(PASSIVE)`)
	return nil
}

// matchPageSize returns a copy of srcPath whose SQLite page size matches dstConn, or srcPath itself
// when both already match. Temporary copies live in tmpDir so startup cleanup recovers crashed runs.
func matchPageSize(ctx context.Context, dstConn *sql.Conn, srcPath, tmpDir string) (string, func(), error) {
	var dstPageSize int
	if err := dstConn.QueryRowContext(ctx, `PRAGMA page_size`).Scan(&dstPageSize); err != nil {
		return "", nil, fmt.Errorf("read destination page size: %w", err)
	}
	if dstPageSize <= 0 {
		return srcPath, func() {}, nil
	}
	srcDB, err := sql.Open("sqlite", dsnReadOnly(srcPath))
	if err != nil {
		return "", nil, fmt.Errorf("open %s: %w", srcPath, err)
	}
	defer srcDB.Close()
	srcConn, err := srcDB.Conn(ctx)
	if err != nil {
		return "", nil, fmt.Errorf("borrow source connection: %w", err)
	}
	defer srcConn.Close()

	var srcPageSize int
	if err := srcConn.QueryRowContext(ctx, `PRAGMA page_size`).Scan(&srcPageSize); err != nil {
		return "", nil, fmt.Errorf("read source page size: %w", err)
	}
	if srcPageSize == dstPageSize {
		return srcPath, func() {}, nil
	}

	if tmpDir != "" {
		if err := os.MkdirAll(tmpDir, 0o700); err != nil {
			return "", nil, fmt.Errorf("create tmp dir: %w", err)
		}
	}
	f, err := os.CreateTemp(tmpDir, "restore-pgsz-*.db")
	if err != nil {
		return "", nil, fmt.Errorf("create page-size temp file: %w", err)
	}
	tmpPath := f.Name()
	f.Close()
	os.Remove(tmpPath)

	cleanup := func() {
		_ = os.Remove(tmpPath)
		_ = os.Remove(tmpPath + "-wal")
		_ = os.Remove(tmpPath + "-shm")
	}
	if _, err := srcConn.ExecContext(ctx, fmt.Sprintf("PRAGMA page_size = %d", dstPageSize)); err != nil {
		cleanup()
		return "", nil, fmt.Errorf("set target page size: %w", err)
	}
	if _, err := srcConn.ExecContext(ctx, `VACUUM INTO ?`, tmpPath); err != nil {
		cleanup()
		return "", nil, fmt.Errorf("vacuum to match page size: %w", err)
	}
	return tmpPath, cleanup, nil
}
