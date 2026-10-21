package services

import (
	"context"
	"testing"

	"financeplus/internal/ledgers"
)

func TestRegisterServiceEndToEnd(t *testing.T) {
	ctx := context.Background()
	session := ledgers.NewSession(ledgers.NewManager(t.TempDir()))
	t.Cleanup(func() { session.Close() })
	reg := NewRegisterService(session)

	_, err := reg.List(RegisterQuery{AccountID: 1, Limit: 10})
	if got := ToPayload(err); got.Code != "no_ledger_open" {
		t.Fatalf("without a ledger: %+v", got)
	}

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
	id, err := NewEntryService(session).Create(EntryInput{Kind: "expense", Amount: 2850, FromID: bank, Date: "2026-10-20", Time: "12:30", Description: "Almoço"})
	if err != nil {
		t.Fatal(err)
	}
	page, err := reg.List(RegisterQuery{AccountID: bank, Limit: 10, Text: "almo"})
	if err != nil || page.Total != 1 || page.Entries[0].Balance != 100000-2850 || page.Entries[0].Time != "12:30" {
		t.Fatalf("list: %v %+v", err, page)
	}
	if err := reg.Update(id, EntryInput{Kind: "expense", Amount: 1000, FromID: bank, Date: "2026-10-20", Description: "Café"}); err != nil {
		t.Fatal(err)
	}
	page, _ = reg.List(RegisterQuery{AccountID: bank, Limit: 10})
	if page.Entries[0].Description != "Café" || page.Entries[0].Balance != 99000 || page.Entries[0].Time != "" {
		t.Errorf("after update: %+v", page.Entries[0])
	}
	if got := ToPayload(reg.Update(999, EntryInput{Kind: "expense", Amount: 1, FromID: bank, Date: "2026-10-20"})); got.Code != "transaction_not_found" {
		t.Errorf("update unknown: %+v", got)
	}
	if err := reg.Delete(id, false); err != nil {
		t.Fatal(err)
	}
	if got := ToPayload(reg.Delete(id, false)); got.Code != "transaction_not_found" {
		t.Errorf("delete again: %+v", got)
	}
	_, err = reg.List(RegisterQuery{AccountID: bank})
	if got := ToPayload(err); got.Code != "invalid_register_page" {
		t.Errorf("limit 0: %+v", got)
	}
}
