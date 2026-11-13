package services

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"financeplus/internal/errs"
	"financeplus/internal/ledgers"
)

func TestHomeServiceLayoutAndUpcoming(t *testing.T) {
	ctx := context.Background()
	session := ledgers.NewSession(ledgers.NewManager(t.TempDir()))
	t.Cleanup(func() { session.Close() })
	svc := NewHomeService(session)
	svc.now = func() time.Time { return time.Date(2026, 10, 21, 9, 0, 0, 0, time.Local) }
	if _, err := svc.Layout(); !errors.Is(err, ledgers.ErrNoLedgerOpen) {
		t.Fatalf("Layout without a ledger: %v", err)
	}
	entry, _ := session.Manager().Create(ctx, "Ana")
	if _, err := session.Open(ctx, entry.ID, ""); err != nil {
		t.Fatal(err)
	}

	def, err := svc.Layout()
	if err != nil || !slices.Equal(def, []string{"spending", "networth", "upcoming", "cashflow"}) {
		t.Fatalf("default layout = %v, %v", def, err)
	}
	before, _ := session.ChangeCounter(ctx)
	got, err := svc.SetLayout([]string{"upcoming", "bogus", "budget"}) // budget is retired: read as spending
	if err != nil || !slices.Equal(got, []string{"upcoming", "spending"}) {
		t.Fatalf("SetLayout = %v, %v", got, err)
	}
	after, _ := session.ChangeCounter(ctx)
	if after != before+1 {
		t.Errorf("counter %d -> %d, want +1", before, after)
	}
	if again, _ := svc.Layout(); !slices.Equal(again, got) {
		t.Errorf("Layout = %v", again)
	}

	var coded *errs.Error
	if _, err := svc.SetLayout(make([]string, 100)); !errors.As(err, &coded) || coded.Code != "home_layout_invalid" {
		t.Errorf("too many ids: %v", err)
	}

	items, err := svc.Upcoming(5)
	if err != nil || len(items) != 0 {
		t.Errorf("Upcoming on an empty ledger = %v, %v", items, err)
	}
}
