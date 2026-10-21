package services

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"financeplus/internal/db"
	"financeplus/internal/ledgers"
)

func newLedgerService(t *testing.T) *LedgerService {
	t.Helper()
	s := ledgers.NewSession(ledgers.NewManager(t.TempDir()))
	t.Cleanup(func() { s.Close() })
	return NewLedgerService(s)
}

func TestLedgerLifecycleThroughTheService(t *testing.T) {
	svc := newLedgerService(t)

	if list, err := svc.List(); err != nil || len(list) != 0 {
		t.Fatalf("first run: %v, %v", list, err)
	}
	if svc.Current() != nil {
		t.Fatal("nothing should be open at first")
	}

	ana, err := svc.Create("Ana")
	if err != nil || ana.Name != "Ana" || ana.LastOpened != "" {
		t.Fatalf("Create = %+v, %v", ana, err)
	}
	bruna, _ := svc.Create("Bruna")

	opened, err := svc.Open(ana.ID)
	if err != nil || opened.LastOpened == "" {
		t.Fatalf("Open = %+v, %v", opened, err)
	}
	if cur := svc.Current(); cur == nil || cur.ID != ana.ID {
		t.Fatalf("Current = %+v", cur)
	}

	// Switching: opening another replaces it; closing returns to none.
	if _, err := svc.Open(bruna.ID); err != nil {
		t.Fatal(err)
	}
	if cur := svc.Current(); cur == nil || cur.ID != bruna.ID {
		t.Fatalf("Current after switch = %+v", cur)
	}
	if err := svc.Close(); err != nil || svc.Current() != nil {
		t.Fatalf("Close: %v, current %+v", err, svc.Current())
	}

	list, _ := svc.List()
	if len(list) != 2 || list[0].ID != bruna.ID {
		t.Fatalf("list should put the last opened first: %+v", list)
	}

	renamed, err := svc.Rename(ana.ID, "Ana Maria")
	if err != nil || renamed.Name != "Ana Maria" {
		t.Fatalf("Rename = %+v, %v", renamed, err)
	}
	if err := svc.Delete(ana.ID, "Ana"); !errors.Is(err, ledgers.ErrConfirmationMismatch) {
		t.Fatalf("Delete with the old name: %v", err)
	}
	if err := svc.Delete(ana.ID, "Ana Maria"); err != nil {
		t.Fatal(err)
	}
	if list, _ := svc.List(); len(list) != 1 {
		t.Fatalf("after delete: %+v", list)
	}
}

func TestLedgerErrorsReachTheFrontendAsCodes(t *testing.T) {
	svc := newLedgerService(t)
	svc.Create("Ana")
	_, err := svc.Create("ana")
	if got := ToPayload(err); got.Code != "ledger_name_taken" {
		t.Errorf("payload = %+v", got)
	}
	_, err = svc.Open("nope")
	if got := ToPayload(err); got.Code != "ledger_not_found" {
		t.Errorf("payload = %+v", got)
	}
}

func TestInspectLedgerFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "l.db")
	conn, err := db.Create(context.Background(), path, "Family")
	if err != nil {
		t.Fatal(err)
	}
	conn.Close()

	svc := newLedgerService(t)
	info, err := svc.InspectLedgerFile(path)
	if err != nil || info.Name != "Family" || info.LedgerID == "" || info.SchemaVersion < 1 {
		t.Fatalf("info = %+v, %v", info, err)
	}
	if _, err := svc.InspectLedgerFile(filepath.Join(t.TempDir(), "missing.db")); err == nil {
		t.Error("a missing file should fail")
	}
}
