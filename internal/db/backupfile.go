package db

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
)

// BackupFile writes a consistent copy of a ledger file to dest with VACUUM INTO through a read-only
// connection: nothing is migrated or written to the source. Callers use it before an older ledger
// is migrated. The destination must not exist.
func BackupFile(ctx context.Context, path, dest string) error {
	if _, err := os.Stat(dest); err == nil {
		return ErrLedgerExists.With("path", dest)
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o700); err != nil {
		return fmt.Errorf("create backup dir: %w", err)
	}
	conn, err := sql.Open("sqlite", dsn(path)+"&mode=ro")
	if err != nil {
		return fmt.Errorf("open %s: %w", path, err)
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, `VACUUM INTO ?`, dest); err != nil {
		return fmt.Errorf("backup %s: %w", filepath.Base(path), err)
	}
	return nil
}

// FileStats is what a backup listing shows about a ledger file.
type FileStats struct {
	Transactions int64
	// LatestDate is the date of the latest transaction ("2026-10-20"), empty when there are none.
	LatestDate string
}

// ReadFileStats counts transactions and finds the latest date in a ledger file, read-only.
func ReadFileStats(ctx context.Context, path string) (FileStats, error) {
	conn, err := sql.Open("sqlite", dsn(path)+"&mode=ro")
	if err != nil {
		return FileStats{}, fmt.Errorf("open %s: %w", path, err)
	}
	defer conn.Close()
	var s FileStats
	var latest sql.NullString
	if err := conn.QueryRowContext(ctx, `SELECT COUNT(*), MAX(date) FROM transactions`).Scan(&s.Transactions, &latest); err != nil {
		return FileStats{}, fmt.Errorf("read stats of %s: %w", filepath.Base(path), err)
	}
	s.LatestDate = latest.String
	return s, nil
}
