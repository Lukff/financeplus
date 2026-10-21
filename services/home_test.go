package services

import (
	"context"
	"errors"
	"testing"
	"time"

	"financeplus/internal/ledgers"
)

func TestHomeServiceNeedsAnOpenLedger(t *testing.T) {
	session := ledgers.NewSession(ledgers.NewManager(t.TempDir()))
	if _, err := NewHomeService(session).Summary(); !errors.Is(err, ledgers.ErrNoLedgerOpen) {
		t.Fatalf("Summary: %v", err)
	}
}

func TestHomeServiceSummary(t *testing.T) {
	ctx := context.Background()
	session := ledgers.NewSession(ledgers.NewManager(t.TempDir()))
	t.Cleanup(func() { session.Close() })
	entry, _ := session.Manager().Create(ctx, "Ana")
	if _, err := session.Open(ctx, entry.ID, ""); err != nil {
		t.Fatal(err)
	}
	bank, err := NewAccountService(session).Create(NewAccountInput{
		Name: "Nubank", Kind: "checking", GroupName: "Bancos",
		OpeningBalance: 100000, OpeningDate: "2026-10-01", OpeningAccountName: "Saldos iniciais",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := NewEntryService(session).Create(EntryInput{Kind: "expense", Amount: 2850, FromID: bank, Date: "2026-10-20", Description: "Almoço"}); err != nil {
		t.Fatal(err)
	}
	svc := NewHomeService(session)
	svc.now = func() time.Time { return time.Date(2026, 10, 21, 9, 0, 0, 0, time.Local) }
	h, err := svc.Summary()
	if err != nil {
		t.Fatal(err)
	}
	if h.NetWorth != 97150 || h.Expenses != 2850 || h.Today != "2026-10-21" || h.MonthStart != "2026-10-01" ||
		len(h.Assets) != 1 || h.Assets[0].Name != "Nubank" || h.Assets[0].Group != "Bancos" ||
		h.UncategorizedCount != 1 || h.UncategorizedAccountID != bank {
		t.Errorf("summary = %+v", h)
	}
}
