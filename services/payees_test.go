package services

import (
	"context"
	"testing"

	"financeplus/internal/ledgers"
)

func TestPayeeServiceEndToEnd(t *testing.T) {
	ctx := context.Background()
	session := ledgers.NewSession(ledgers.NewManager(t.TempDir()))
	t.Cleanup(func() { session.Close() })
	payees := NewPayeeService(session)
	entries := NewEntryService(session)
	register := NewRegisterService(session)
	accounts := NewAccountService(session)
	transactions := NewTransactionService(session)

	if _, err := payees.List(); ToPayload(err).Code != "no_ledger_open" {
		t.Fatalf("without a ledger: %v", err)
	}
	entry, _ := session.Manager().Create(ctx, "Ana")
	if _, err := session.Open(ctx, entry.ID, ""); err != nil {
		t.Fatal(err)
	}
	bank, err := accounts.Create(NewAccountInput{Name: "Nubank", Kind: "checking", GroupName: "Bancos",
		OpeningBalance: 100000, OpeningDate: "2026-10-01", OpeningAccountName: "Saldos iniciais"})
	if err != nil {
		t.Fatal(err)
	}

	// Create on the fly through an entry, reuse by a differently written name, select by id.
	a, err := entries.Create(EntryInput{Kind: "expense", Amount: 1000, FromID: bank, Date: "2026-10-20",
		Description: "Almoço", PayeeName: "Restaurante Sabor"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := entries.Create(EntryInput{Kind: "expense", Amount: 500, FromID: bank, Date: "2026-10-21",
		PayeeName: "restaurante SABOR"}); err != nil {
		t.Fatal(err)
	}
	list, err := payees.List()
	if err != nil || len(list) != 1 || list[0].Uses != 2 {
		t.Fatalf("list = %+v %v", list, err)
	}
	pid := list[0].ID

	if found, _ := payees.Search("RESTAURANTE", 0); len(found) != 1 || found[0].ID != pid {
		t.Errorf("search = %+v", found)
	}
	if found, _ := payees.Search("zzz", 5); len(found) != 0 {
		t.Errorf("search none = %+v", found)
	}

	page, err := register.List(RegisterQuery{AccountID: bank, Limit: 10, PayeeID: &pid})
	if err != nil || page.Total != 2 || page.Entries[0].Payee == nil || page.Entries[0].Payee.Name != "Restaurante Sabor" {
		t.Fatalf("register = %+v %v", page, err)
	}
	if all, _ := register.List(RegisterQuery{AccountID: bank, Limit: 10}); all.Total != 3 || all.Entries[2].Payee != nil {
		t.Errorf("unfiltered = %+v", all)
	}
	if got, _ := register.List(RegisterQuery{AccountID: bank, Limit: 10, Text: "ALMOCO"}); got.Total != 1 {
		t.Errorf("accent-insensitive text = %+v", got)
	}

	// Edit through the register form: payee left alone, replaced and cleared.
	edit := EntryInput{Kind: "expense", Amount: 1000, FromID: bank, Date: "2026-10-20", Description: "Almoço"}
	if err := register.Update(a, edit); err != nil {
		t.Fatal(err)
	}
	if d, _ := transactions.Get(a); d.PayeeID != pid || d.PayeeName != "Restaurante Sabor" {
		t.Errorf("left alone: %+v", d)
	}
	zero := int64(0)
	edit.PayeeID = &zero
	if err := register.Update(a, edit); err != nil {
		t.Fatal(err)
	}
	if d, _ := transactions.Get(a); d.PayeeID != 0 || d.PayeeName != "" {
		t.Errorf("cleared: %+v", d)
	}

	// Details panel: set by name on a multi-split update.
	d, _ := transactions.Get(a)
	in := TransactionInput{Date: d.Date, Description: d.Description, PayeeName: "Padaria"}
	for _, s := range d.Splits {
		in.Splits = append(in.Splits, SplitInput{ID: s.ID, AccountID: s.AccountID, Amount: *s.Amount})
	}
	if err := transactions.Update(a, in); err != nil {
		t.Fatal(err)
	}
	if d, _ := transactions.Get(a); d.PayeeName != "Padaria" {
		t.Errorf("details payee = %+v", d)
	}

	// Rename, duplicate refusal, merge, delete refusal.
	if _, err := payees.Create("PADARIA"); ToPayload(err).Code != "payee_name_taken" {
		t.Errorf("duplicate: %v", err)
	}
	if err := payees.Rename(pid, "Sabor & Cia"); err != nil {
		t.Fatal(err)
	}
	if err := payees.Delete(pid); ToPayload(err).Code != "payee_in_use" {
		t.Errorf("delete in use: %v", err)
	}
	list, _ = payees.List()
	var padaria int64
	for _, p := range list {
		if p.Name == "Padaria" {
			padaria = p.ID
		}
	}
	res, err := payees.Merge(padaria, pid)
	if err != nil || res.Moved != 1 {
		t.Fatalf("merge = %+v %v", res, err)
	}
	if _, err := payees.Merge(pid, pid); ToPayload(err).Code != "payee_merge_same" {
		t.Errorf("merge same: %v", err)
	}
	extra, err := payees.Create("Sem uso")
	if err != nil {
		t.Fatal(err)
	}
	if err := payees.Delete(extra.ID); err != nil {
		t.Fatal(err)
	}
	if list, _ := payees.List(); len(list) != 1 || list[0].Uses != 2 {
		t.Errorf("final list = %+v", list)
	}
}
