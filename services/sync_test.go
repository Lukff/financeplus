package services

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"financeplus/internal/errs"
	"financeplus/internal/ledgers"
)

func TestSyncServiceConfigureStatusDisable(t *testing.T) {
	session := ledgers.NewSession(ledgers.NewManager(t.TempDir()))
	t.Cleanup(func() { session.Close() })
	svc := NewSyncService(session)

	if _, err := svc.Status(); !errors.Is(err, ledgers.ErrNoLedgerOpen) {
		t.Fatalf("without a ledger: %v", err)
	}
	e, err := session.Manager().Create(t.Context(), "Ana")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := session.Open(t.Context(), e.ID, ""); err != nil {
		t.Fatal(err)
	}
	if st, err := svc.Status(); err != nil || st.State != "off" {
		t.Fatalf("status = %+v, %v", st, err)
	}
	if set, err := svc.Settings(); err != nil || set != nil {
		t.Fatalf("settings = %+v, %v", set, err)
	}

	if _, err := svc.Configure(filepath.Join(t.TempDir(), "nope")); !errors.Is(err, errs.New("sync_folder_unavailable")) {
		t.Fatalf("missing folder: %v", err)
	}
	folder := t.TempDir()
	st, err := svc.Configure(folder)
	if err != nil || st.State != "not_sent" || st.Folder != folder || !st.AskOnClose {
		t.Fatalf("configure = %+v, %v", st, err)
	}
	if err := svc.SetAskOnClose(false); err != nil {
		t.Fatal(err)
	}
	if set, _ := svc.Settings(); set == nil || set.AskOnClose || set.LastSyncAt != "" {
		t.Errorf("settings = %+v", set)
	}

	if err := os.WriteFile(filepath.Join(folder, e.ID+".fpl.age"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if st, _ := svc.Status(); st.State != "both_changed" || st.RemoteModifiedAt == "" {
		t.Errorf("status with a folder file = %+v", st)
	}
	if err := svc.Disable(); err != nil {
		t.Fatal(err)
	}
	if st, _ := svc.Status(); st.State != "off" {
		t.Errorf("after Disable: %+v", st)
	}
	if err := svc.SetAskOnClose(true); !errors.Is(err, errs.New("sync_not_configured")) {
		t.Errorf("SetAskOnClose when off: %v", err)
	}
}

func TestSyncServiceSend(t *testing.T) {
	session := ledgers.NewSession(ledgers.NewManager(t.TempDir()))
	t.Cleanup(func() { session.Close() })
	svc := NewSyncService(session)
	e, _ := session.Manager().Create(t.Context(), "Ana")
	if _, err := session.Open(t.Context(), e.ID, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Send("a passphrase", false, false); !errors.Is(err, errs.New("sync_not_configured")) {
		t.Fatalf("not configured: %v", err)
	}
	if _, err := svc.Configure(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Send("short", false, false); !errors.Is(err, errs.New("sync_passphrase_too_short")) {
		t.Fatalf("short: %v", err)
	}
	res, err := svc.Send("a passphrase", false, false)
	if err != nil || res.Outcome != "sent" || res.Status.State != "in_sync" || res.Status.LastSyncAt == "" {
		t.Fatalf("send = %+v, %v", res, err)
	}
	if res, _ := svc.Send("a passphrase", false, false); res.Outcome != "in_sync" {
		t.Errorf("second send = %+v", res)
	}
}

func TestSyncServiceAddFromFolderRefusals(t *testing.T) {
	session := ledgers.NewSession(ledgers.NewManager(t.TempDir()))
	svc := NewSyncService(session)
	if _, err := svc.AddFromFolder("", "", false); !errors.Is(err, errs.New("sync_folder_unavailable")) {
		t.Errorf("no folder: %v", err)
	}
	if _, err := svc.AddFromFolder(t.TempDir(), "x", false); !errors.Is(err, errs.New("sync_remote_missing")) {
		t.Errorf("empty folder: %v", err)
	}
}
