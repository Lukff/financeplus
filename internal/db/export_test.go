package db

import (
	"context"
	"database/sql"
)

// MigrateUpTo applies the migrations up to version on a fresh file, so tests (also of the external
// db_test package) can build a ledger as an older app version left it.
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
