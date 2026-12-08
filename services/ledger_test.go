package services

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/zalando/go-keyring"

	"financeplus/internal/config"
	"financeplus/internal/db"
	"financeplus/internal/errs"
	"financeplus/internal/ledgers"
)

func newLedgerService(t *testing.T) *LedgerService {
	t.Helper()
	keyring.MockInit()
	m := ledgers.NewManager(t.TempDir())
	m.SetVault(config.LedgerPasswords{})
	s := ledgers.NewSession(m)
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

	ana, err := svc.Create("Ana", "", "", "")
	if err != nil || ana.Name != "Ana" || ana.LastOpened != "" {
		t.Fatalf("Create = %+v, %v", ana, err)
	}
	bruna, _ := svc.Create("Bruna", "USD", "", "")
	if bruna.Currency != "USD" {
		t.Fatalf("bruna.Currency = %q, want USD", bruna.Currency)
	}

	opened, err := svc.Open(ana.ID, "")
	if err != nil || opened.LastOpened == "" {
		t.Fatalf("Open = %+v, %v", opened, err)
	}
	if cur := svc.Current(); cur == nil || cur.ID != ana.ID {
		t.Fatalf("Current = %+v", cur)
	}

	if _, err := svc.Open(bruna.ID, ""); err != nil {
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
	svc.Create("Ana", "", "", "")
	_, err := svc.Create("ana", "", "", "")
	if got := ToPayload(err); got.Code != "ledger_name_taken" {
		t.Errorf("payload = %+v", got)
	}
	_, err = svc.Open("nope", "")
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

func TestLedgerPasswordThroughTheService(t *testing.T) {
	svc := newLedgerService(t)
	svc.session.Manager().SetFailureDelay(0)
	ana, _ := svc.Create("Ana", "", "", "")
	bruna, _ := svc.Create("Bruna", "", "", "")

	locked, err := svc.SetPassword(ana.ID, "ana-secret")
	if err != nil || !locked.Locked {
		t.Fatalf("SetPassword = %+v, %v", locked, err)
	}
	list, _ := svc.List()
	flags := map[string]bool{}
	for _, l := range list {
		flags[l.Name] = l.Locked
	}
	if !flags["Ana"] || flags["Bruna"] {
		t.Fatalf("locked flags = %v", flags)
	}

	for _, pw := range []string{"", "wrong-pass"} {
		_, err := svc.Open(ana.ID, pw)
		var de *errs.Error
		if !errors.As(err, &de) || de.Code != "ledger_password_invalid" || len(de.Params) != 0 {
			t.Fatalf("Open(%q) err = %v", pw, err)
		}
	}
	if svc.Current() != nil {
		t.Fatal("nothing should be open after failures")
	}
	if _, err := svc.Open(bruna.ID, ""); err != nil {
		t.Fatalf("an unlocked ledger needs no password: %v", err)
	}
	if got, err := svc.Open(ana.ID, "ana-secret"); err != nil || !got.Locked {
		t.Fatalf("Open right password = %+v, %v", got, err)
	}
	if _, err := svc.ChangePassword(ana.ID, "ana-secret", "ana-secret-2"); err != nil {
		t.Fatal(err)
	}
	if got, err := svc.RemovePassword(ana.ID, "ana-secret-2"); err != nil || got.Locked {
		t.Fatalf("RemovePassword = %+v, %v", got, err)
	}
}
