package services

import (
	"context"
	"errors"
	"testing"

	"financeplus/internal/errs"
	"financeplus/internal/ledgers"
)

func TestPreferenceService(t *testing.T) {
	ctx := context.Background()
	session := ledgers.NewSession(ledgers.NewManager(t.TempDir()))
	t.Cleanup(func() { session.Close() })
	svc := NewPreferenceService(session)
	if _, err := svc.All(); !errors.Is(err, ledgers.ErrNoLedgerOpen) {
		t.Fatalf("All without a ledger: %v", err)
	}
	entry, _ := session.Manager().Create(ctx, "Ana")
	if _, err := session.Open(ctx, entry.ID, ""); err != nil {
		t.Fatal(err)
	}
	if all, err := svc.All(); err != nil || len(all) != 0 {
		t.Fatalf("All = %v, %v", all, err)
	}
	before, _ := session.ChangeCounter(ctx)
	if got, err := svc.Set("theme", "dark"); err != nil || got != "dark" {
		t.Fatalf("Set = %q, %v", got, err)
	}
	if _, err := svc.Set("theme", "dark"); err != nil {
		t.Fatal(err)
	}
	if after, _ := session.ChangeCounter(ctx); after != before+1 {
		t.Errorf("counter %d -> %d, want +1", before, after)
	}
	if all, _ := svc.All(); all["theme"] != "dark" {
		t.Errorf("All = %v", all)
	}
	var coded *errs.Error
	if _, err := svc.Set("sidebar", "x"); !errors.As(err, &coded) || coded.Code != "preference_unknown" {
		t.Errorf("unknown key: %v", err)
	}
	if _, err := svc.Set("theme", "neon"); !errors.As(err, &coded) || coded.Code != "preference_invalid" {
		t.Errorf("bad value: %v", err)
	}
}
