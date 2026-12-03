package db

import (
	"context"
	"database/sql"
	"io/fs"
)

// MigrateUpTo applies the migrations up to version on a fresh file, so tests can build a ledger
// as an older app version left it. The app itself never calls it.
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

// Migrations is the set of migration files in use, under "migrations/".
func Migrations() fs.FS { return migrationFiles }

// SetMigrations replaces them and returns the undo. Only tests call it, through dbtest.
func SetMigrations(files fs.FS) (restore func()) {
	previous := migrationFiles
	migrationFiles = files
	return func() { migrationFiles = previous }
}
