package db

import (
	"context"
	"database/sql"
)

// MigrateUpTo applies the migrations up to version on a fresh file, so tests (of this package and
// of the ones that handle ledgers from an older app version: receive, backups) can build a ledger
// as that version left it. The app itself never calls it.
func MigrateUpTo(ctx context.Context, path string, version int64) (*sql.DB, error) {
	conn, err := sql.Open("sqlite", dsn(path))
	if err != nil {
		return nil, err
	}
	provider, err := newProvider(conn)
	if err != nil {
		conn.Close()
		return nil, err
	}
	if _, err := provider.UpTo(ctx, version); err != nil {
		conn.Close()
		return nil, err
	}
	return conn, nil
}
