// Package dbtest helps tests that need ledgers from more than one app version.
package dbtest

import (
	"context"
	"io/fs"
	"testing"
	"testing/fstest"

	"financeplus/internal/db"
)

// MakePreRelease rewrites the version history of a closed ledger to what a development build, from
// before the baseline, left behind.
func MakePreRelease(t *testing.T, path string) {
	t.Helper()
	ctx := context.Background()
	conn, err := db.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(ctx, `UPDATE goose_db_version SET version_id = 27 WHERE version_id > 0`); err != nil {
		conn.Close()
		t.Fatal(err)
	}
	if err := db.CloseFile(conn, path); err != nil {
		t.Fatal(err)
	}
}

// NewerApp makes this test run as a later app version that ships one more migration, so a ledger
// created before the call is an older one. The change ends with the test. Not for parallel tests.
func NewerApp(t *testing.T) {
	t.Helper()
	current := db.Migrations()
	files := fstest.MapFS{
		"migrations/09999_dbtest.sql": &fstest.MapFile{Data: []byte(
			"-- +goose Up\nCREATE TABLE dbtest_newer (id INTEGER PRIMARY KEY);\n")},
	}
	names, err := fs.Glob(current, "migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		data, err := fs.ReadFile(current, name)
		if err != nil {
			t.Fatal(err)
		}
		files[name] = &fstest.MapFile{Data: data}
	}
	t.Cleanup(db.SetMigrations(files))
}
