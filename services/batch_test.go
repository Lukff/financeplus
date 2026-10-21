package services

import (
	"context"
	"testing"

	"financeplus/internal/ledgers"
)

func TestBatchServiceEndToEnd(t *testing.T) {
	ctx := context.Background()
	session := ledgers.NewSession(ledgers.NewManager(t.TempDir()))
	t.Cleanup(func() { session.Close() })
	svc := NewBatchService(session)

	if _, err := svc.Delete([]int64{1}, false); ToPayload(err).Code != "no_ledger_open" {
		t.Fatalf("without a ledger: %v", err)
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
	entries := NewEntryService(session)
	var ids []int64
	for _, d := range []string{"2026-10-10", "2026-10-11", "2026-10-12"} {
		id, err := entries.Create(EntryInput{Kind: "expense", Amount: 1000, FromID: bank, Date: d, Description: "Mercado"})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}

	reg := NewRegisterService(session)
	sel, err := reg.SelectAll(RegisterQuery{AccountID: bank, Text: "mercado"})
	if err != nil || sel.Count != 3 || sel.Total != -3000 || sel.TransactionIDs[0] != ids[2] {
		t.Fatalf("select all: %v %+v", err, sel)
	}
	sum, err := svc.Summary(bank, ids[:2])
	if err != nil || sum.Count != 2 || sum.Total != -2000 {
		t.Fatalf("summary: %v %+v", err, sum)
	}

	res, err := svc.Update(ids, BatchChangesInput{Description: "Feira", Date: "2026-10-15", PayeeName: "Feira livre"})
	if err != nil || res.Count != 3 {
		t.Fatalf("update: %v %+v", err, res)
	}
	page, _ := reg.List(RegisterQuery{AccountID: bank, Limit: 10, Text: "feira"})
	if page.Total != 3 || page.Entries[0].Payee == nil || page.Entries[0].Date != "2026-10-15" {
		t.Errorf("after update: %+v", page)
	}
	if _, err := svc.Update(nil, BatchChangesInput{Date: "2026-10-15"}); ToPayload(err).Code != "batch_empty" {
		t.Errorf("empty: %v", err)
	}
	if _, err := svc.Update(ids, BatchChangesInput{}); ToPayload(err).Code != "batch_no_changes" {
		t.Errorf("no changes: %v", err)
	}
	p := ToPayload(func() error { _, err := svc.Delete([]int64{ids[0], 999}, false); return err }())
	if p.Code != "batch_not_found" || p.Params["count"] != 1 {
		t.Errorf("delete missing: %+v", p)
	}
	res, err = svc.Delete(ids, false)
	if err != nil || res.Count != 3 {
		t.Fatalf("delete: %v %+v", err, res)
	}
	if page, _ := reg.List(RegisterQuery{AccountID: bank, Limit: 10, Text: "feira"}); page.Total != 0 {
		t.Errorf("still listed: %+v", page)
	}
}
