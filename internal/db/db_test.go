package db

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"regexp"
	"testing"

	"financeplus/internal/errs"
)

func newLedger(t *testing.T) (*sql.DB, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "ledger.db")
	conn, err := Create(context.Background(), path, "Test ledger")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn, path
}

func TestCreateWritesIdentity(t *testing.T) {
	ctx := context.Background()
	conn, _ := newLedger(t)

	id, err := GetMeta(ctx, conn, MetaLedgerID)
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`).MatchString(id) {
		t.Errorf("ledger_id %q is not a v4 UUID", id)
	}
	if name, _ := GetMeta(ctx, conn, MetaDisplayName); name != "Test ledger" {
		t.Errorf("display_name = %q", name)
	}
	if n, err := ChangeCounter(ctx, conn); err != nil || n != 0 {
		t.Errorf("change_counter = %d, %v", n, err)
	}
}

func TestCreateRefusesExistingFileAndEmptyName(t *testing.T) {
	ctx := context.Background()
	_, path := newLedger(t)
	if _, err := Create(ctx, path, "Again"); !errors.Is(err, ErrLedgerExists) {
		t.Errorf("existing file: err = %v", err)
	}
	if _, err := Create(ctx, filepath.Join(t.TempDir(), "x.db"), "  "); err == nil {
		t.Error("empty name should be refused")
	}
}

func TestOpenIsIdempotentAndKeepsIdentity(t *testing.T) {
	ctx := context.Background()
	first, path := newLedger(t)
	want, _ := GetMeta(ctx, first, MetaLedgerID)

	for range 2 {
		conn, err := Open(ctx, path)
		if err != nil {
			t.Fatalf("Open: %v", err)
		}
		if got, _ := GetMeta(ctx, conn, MetaLedgerID); got != want {
			t.Errorf("ledger_id changed: %q != %q", got, want)
		}
		var roots int
		conn.QueryRowContext(ctx, `SELECT COUNT(*) FROM accounts WHERE parent_id IS NULL`).Scan(&roots)
		if roots != 5 {
			t.Errorf("root accounts after reopen = %d, want 5 (seed must not repeat)", roots)
		}
		conn.Close()
	}
}

func TestPragmas(t *testing.T) {
	ctx := context.Background()
	conn, _ := newLedger(t)
	var fk int
	var mode string
	conn.QueryRowContext(ctx, `PRAGMA foreign_keys`).Scan(&fk)
	conn.QueryRowContext(ctx, `PRAGMA journal_mode`).Scan(&mode)
	if fk != 1 || mode != "wal" {
		t.Errorf("foreign_keys=%d journal_mode=%q, want 1 and wal", fk, mode)
	}
}

func TestSeed(t *testing.T) {
	ctx := context.Background()
	conn, _ := newLedger(t)

	want := map[string]struct {
		typ         string
		placeholder bool
	}{
		"Assets": {"asset", true}, "Liabilities": {"liability", true}, "Income": {"income", false},
		"Expenses": {"expense", false}, "Equity": {"equity", true},
	}
	rows, err := conn.QueryContext(ctx, `SELECT name, type, placeholder FROM accounts WHERE parent_id IS NULL`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	got := 0
	for rows.Next() {
		var name, typ string
		var ph bool
		rows.Scan(&name, &typ, &ph)
		w, ok := want[name]
		if !ok || w.typ != typ || w.placeholder != ph {
			t.Errorf("unexpected root %s/%s/%v", name, typ, ph)
		}
		got++
	}
	if got != len(want) {
		t.Errorf("roots = %d, want %d", got, len(want))
	}

	var kind string
	var exclusive bool
	if err := conn.QueryRowContext(ctx, `SELECT kind, exclusive FROM tag_groups`).Scan(&kind, &exclusive); err != nil {
		t.Fatal(err)
	}
	if kind != "category" || !exclusive {
		t.Errorf("seed group = %q exclusive=%v", kind, exclusive)
	}
	var tags int
	conn.QueryRowContext(ctx, `SELECT COUNT(*) FROM tags`).Scan(&tags)
	if tags != 0 {
		t.Errorf("seed should have no tags, got %d", tags)
	}
}

func TestSchemaTooNewIsRefused(t *testing.T) {
	ctx := context.Background()
	conn, path := newLedger(t)
	supported, err := SupportedSchemaVersion()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(ctx,
		`INSERT INTO goose_db_version (version_id, is_applied) VALUES (?, 1)`, supported+1); err != nil {
		t.Fatal(err)
	}
	conn.Close()

	_, err = Open(ctx, path)
	if !errors.Is(err, ErrSchemaTooNew) {
		t.Fatalf("Open: err = %v, want ErrSchemaTooNew", err)
	}
	// The error carries what the UI needs to explain itself.
	if e, ok := errs.As(err); !ok || e.Params["found"] != supported+1 || e.Params["supported"] != supported {
		t.Errorf("params = %v", e)
	}

	if _, err := Inspect(ctx, path); !errors.Is(err, ErrSchemaTooNew) {
		t.Fatalf("Inspect: err = %v, want ErrSchemaTooNew", err)
	}
}

func TestInspect(t *testing.T) {
	ctx := context.Background()
	conn, path := newLedger(t)
	id, _ := GetMeta(ctx, conn, MetaLedgerID)
	conn.Close()

	info, err := Inspect(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	supported, _ := SupportedSchemaVersion()
	if info.LedgerID != id || info.Name != "Test ledger" || info.SchemaVersion != supported {
		t.Errorf("info = %+v", info)
	}
}

func TestInspectRejectsNonLedger(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "other.db")
	other, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	other.ExecContext(ctx, `CREATE TABLE unrelated (x INTEGER)`)
	other.Close()

	if _, err := Inspect(ctx, path); !errors.Is(err, ErrNotALedger) {
		t.Fatalf("err = %v, want ErrNotALedger", err)
	}
}

func TestBumpChangeCounter(t *testing.T) {
	ctx := context.Background()
	conn, _ := newLedger(t)
	for range 3 {
		if err := BumpChangeCounter(ctx, conn); err != nil {
			t.Fatal(err)
		}
	}
	if n, _ := ChangeCounter(ctx, conn); n != 3 {
		t.Errorf("change_counter = %d, want 3", n)
	}
}
