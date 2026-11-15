package ledgers

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"financeplus/internal/db"
)

func TestOpenRefusesAMissingFileInsteadOfCreatingOne(t *testing.T) {
	m := newManager(t)
	e := mustCreate(t, m, "Pessoal")
	s := NewSession(m)
	if err := os.Remove(m.ledgerPath(e.ID)); err != nil {
		t.Fatal(err)
	}
	if err := m.ensureFile(e.ID); !errors.Is(err, ErrFileMissing) {
		t.Fatalf("ensureFile err = %v, want ErrFileMissing", err)
	}
	_, err := s.Open(ctx, e.ID, "")
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("Open err = %v, want ErrNotFound", err)
	}
	if _, statErr := os.Stat(m.ledgerPath(e.ID)); !os.IsNotExist(statErr) {
		t.Fatalf("an empty ledger was created: %v", statErr)
	}
}

func TestReplaceCurrentRestoresInPlaceAndKeepsSessionOpen(t *testing.T) {
	m := newManager(t)
	e := mustCreate(t, m, "Original")
	s := NewSession(m)
	if _, err := s.Open(ctx, e.ID, ""); err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	beforeDB, _ := s.DB()
	if err := db.Write(ctx, beforeDB, func(tx *sql.Tx) error {
		return db.SetMeta(ctx, tx, "local_only", "1")
	}); err != nil {
		t.Fatal(err)
	}

	srcPath := filepath.Join(t.TempDir(), "received.db")
	srcConn, err := db.CreateWithID(ctx, srcPath, e.ID, "Substituído")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Write(ctx, srcConn, func(tx *sql.Tx) error {
		return db.SetMeta(ctx, tx, "from_src", "2")
	}); err != nil {
		srcConn.Close()
		t.Fatal(err)
	}
	if err := db.CloseFile(srcConn, srcPath); err != nil {
		t.Fatal(err)
	}

	if err := s.ReplaceCurrent(ctx, srcPath); err != nil {
		t.Fatalf("ReplaceCurrent: %v", err)
	}
	if cur := s.Current(); cur == nil || cur.ID != e.ID {
		t.Fatalf("Current = %+v, want open ledger %q", cur, e.ID)
	}
	afterDB, _ := s.DB()
	if afterDB != beforeDB {
		t.Fatalf("DB handle changed across in-place replace")
	}
	if got, _ := db.GetMeta(ctx, afterDB, db.MetaDisplayName); got != "Substituído" {
		t.Errorf("display_name = %q, want Substituído", got)
	}
	if got, _ := db.GetMeta(ctx, afterDB, "from_src"); got != "2" {
		t.Errorf("from_src = %q, want 2", got)
	}
	if _, err := db.GetMeta(ctx, afterDB, "local_only"); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("local_only stayed after replace: err = %v", err)
	}
	if err := db.Write(ctx, afterDB, func(tx *sql.Tx) error {
		return db.SetMeta(ctx, tx, "after_replace", "ok")
	}); err != nil {
		t.Fatalf("Write after ReplaceCurrent: %v", err)
	}
}

func TestReplaceCurrentFailureLeavesOpenLedgerUntouched(t *testing.T) {
	m := newManager(t)
	e := mustCreate(t, m, "Original")
	s := NewSession(m)
	if _, err := s.Open(ctx, e.ID, ""); err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	live, _ := s.DB()
	if err := db.Write(ctx, live, func(tx *sql.Tx) error {
		return db.SetMeta(ctx, tx, "kept", "yes")
	}); err != nil {
		t.Fatal(err)
	}

	emptySrc := filepath.Join(t.TempDir(), "empty.db")
	if err := os.WriteFile(emptySrc, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	for _, bad := range []string{filepath.Join(t.TempDir(), "missing.db"), emptySrc} {
		if err := s.ReplaceCurrent(ctx, bad); !errors.Is(err, ErrReplaceFailed) {
			t.Errorf("ReplaceCurrent(%s): err = %v, want ErrReplaceFailed", bad, err)
		}
	}

	if cur := s.Current(); cur == nil || cur.ID != e.ID {
		t.Fatalf("Current = %+v, want open ledger %q", cur, e.ID)
	}
	afterDB, _ := s.DB()
	if afterDB != live {
		t.Fatalf("DB handle changed after failed replace")
	}
	if got, _ := db.GetMeta(ctx, afterDB, "kept"); got != "yes" {
		t.Errorf("kept = %q, want yes", got)
	}
	if err := db.Write(ctx, afterDB, func(tx *sql.Tx) error {
		return db.SetMeta(ctx, tx, "still_writable", "1")
	}); err != nil {
		t.Fatalf("Write after failed ReplaceCurrent: %v", err)
	}
}
