// Package dbtest helps tests that need ledgers from more than one app version.
package dbtest

import (
	"context"
	"database/sql"
	_ "embed"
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

//go:embed testdata/ledger-0.1.0.sql
var release010 string

// Release010ID is the ledger_id of the ledger Write010 creates.
const Release010ID = "00000000-0000-4000-8000-000000000010"

// Write010 creates at path the synthetic ledger as version 0.1.0 wrote it, without opening it with
// this build: nothing is migrated.
func Write010(t *testing.T, path string) {
	t.Helper()
	// A raw connection: foreign keys stay off while the rows load in table order.
	conn, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := conn.ExecContext(context.Background(), release010); err != nil {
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
