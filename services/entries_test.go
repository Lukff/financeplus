package services

import (
	"context"
	"testing"

	"financeplus/internal/ledgers"
)

func TestEntryServiceEndToEnd(t *testing.T) {
	ctx := context.Background()
	session := ledgers.NewSession(ledgers.NewManager(t.TempDir()))
	t.Cleanup(func() { session.Close() })
	entries := NewEntryService(session)
	accounts := NewAccountService(session)

	_, err := entries.Create(EntryInput{Kind: "expense", Amount: 100, Date: "2026-10-20"})
	if got := ToPayload(err); got.Code != "no_ledger_open" {
		t.Fatalf("without a ledger: %+v", got)
	}

	entry, _ := session.Manager().Create(ctx, "Ana")
	if _, err := session.Open(ctx, entry.ID, ""); err != nil {
		t.Fatal(err)
	}
	bank, err := accounts.Create(NewAccountInput{
		Name: "Nubank", Kind: "checking", GroupName: "Bancos",
		OpeningBalance: 100000, OpeningDate: "2026-10-01", OpeningAccountName: "Saldos iniciais",
	})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := entries.Create(EntryInput{Kind: "expense", Amount: 2850, FromID: bank, Date: "2026-10-20", Time: "12:30", Description: "Almoço"}); err != nil {
		t.Fatal(err)
	}
	list, _ := accounts.List()
	for _, a := range list {
		if a.ID == bank && a.Balance != 100000-2850 {
			t.Errorf("balance = %d", a.Balance)
		}
	}

	_, err = entries.Create(EntryInput{Kind: "expense", Amount: 0, FromID: bank, Date: "2026-10-20"})
	if got := ToPayload(err); got.Code != "amount_not_positive" {
		t.Errorf("payload = %+v", got)
	}
	_, err = entries.Create(EntryInput{Kind: "transfer", Amount: 5, FromID: bank, ToID: bank, Date: "2026-10-20"})
	if got := ToPayload(err); got.Code != "entry_same_account" {
		t.Errorf("payload = %+v", got)
	}
}
