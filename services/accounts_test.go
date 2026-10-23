package services

import (
	"context"
	"errors"
	"testing"

	"financeplus/internal/ledgers"
)

func TestAccountServiceNeedsAnOpenLedger(t *testing.T) {
	session := ledgers.NewSession(ledgers.NewManager(t.TempDir()))
	svc := NewAccountService(session)
	if _, err := svc.List(); !errors.Is(err, ledgers.ErrNoLedgerOpen) {
		t.Fatalf("List: %v", err)
	}
	_, err := svc.Create(NewAccountInput{Name: "X", Kind: "cash", GroupName: "G"})
	if got := ToPayload(err); got.Code != "no_ledger_open" {
		t.Errorf("payload = %+v", got)
	}
}

func TestAccountServiceFlowInsideAnOpenLedger(t *testing.T) {
	ctx := context.Background()
	session := ledgers.NewSession(ledgers.NewManager(t.TempDir()))
	t.Cleanup(func() { session.Close() })
	entry, err := session.Manager().Create(ctx, "Ana")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := session.Open(ctx, entry.ID, ""); err != nil {
		t.Fatal(err)
	}
	svc := NewAccountService(session)

	list, err := svc.List()
	if err != nil || len(list) != 5 {
		t.Fatalf("fresh ledger: %d accounts, %v", len(list), err)
	}
	for _, a := range list {
		if !a.Root || a.ParentID != 0 || a.Depth != 0 {
			t.Errorf("root = %+v", a)
		}
	}

	sug, err := svc.Suggest("checking")
	if err != nil || sug.Type != "asset" || sug.GroupKey != "bank" || sug.GroupID != 0 {
		t.Fatalf("suggestion = %+v, %v", sug, err)
	}

	id, err := svc.Create(NewAccountInput{
		Name: "Nubank", Kind: "checking", GroupName: "Bancos",
		OpeningBalance: 250000, OpeningDate: "2026-10-01",
		OpeningDescription: "Saldo inicial", OpeningAccountName: "Saldos iniciais",
	})
	if err != nil {
		t.Fatal(err)
	}
	list, _ = svc.List()
	var found *AccountView
	for i := range list {
		if list[i].ID == id {
			found = &list[i]
		}
	}
	if found == nil || found.Balance != 250000 || found.Depth != 2 || found.Type != "asset" {
		t.Fatalf("created account = %+v", found)
	}

	if err := svc.Rename(id, "Nubank PJ"); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetHidden(id, true); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetClosed(id, true); err == nil {
		t.Fatal("closing with a balance must fail")
	} else if got := ToPayload(err); got.Code != "account_balance_not_zero" {
		t.Errorf("payload = %+v", got)
	}
	if err := svc.Delete(id); err == nil {
		t.Fatal("deleting an account with entries must fail")
	} else if got := ToPayload(err); got.Code != "account_has_splits" {
		t.Errorf("payload = %+v", got)
	}
	if err := svc.Rename(list[0].ID, "Mine"); err == nil {
		t.Fatal("renaming a root must fail")
	} else if got := ToPayload(err); got.Code != "root_account_fixed" {
		t.Errorf("payload = %+v", got)
	}
}

func TestAccountServiceOpeningBalance(t *testing.T) {
	ctx := context.Background()
	session := ledgers.NewSession(ledgers.NewManager(t.TempDir()))
	t.Cleanup(func() { session.Close() })
	entry, err := session.Manager().Create(ctx, "Ana")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := session.Open(ctx, entry.ID, ""); err != nil {
		t.Fatal(err)
	}
	svc := NewAccountService(session)
	card, err := svc.Create(NewAccountInput{Name: "Cartão", Kind: "credit_card", GroupName: "Cartões"})
	if err != nil {
		t.Fatal(err)
	}
	if o, err := svc.OpeningBalance(card); err != nil || o.Exists || o.Balance != 0 {
		t.Fatalf("none yet: %+v %v", o, err)
	}
	in := OpeningBalanceInput{AccountID: card, Amount: 45000, Date: "2026-09-30", OpeningDescription: "Saldo inicial", OpeningAccountName: "Saldos iniciais"}
	r, err := svc.SetOpeningBalance(in)
	if err != nil || r.Outcome != "created" || r.TransactionID == 0 {
		t.Fatalf("set: %+v %v", r, err)
	}
	o, err := svc.OpeningBalance(card)
	if err != nil || !o.Exists || o.Amount != 45000 || o.Balance != 45000 || o.Date != "2026-09-30" {
		t.Fatalf("read: %+v %v", o, err)
	}
	in.Amount = 0
	if r, err := svc.SetOpeningBalance(in); err != nil || r.Outcome != "removed" {
		t.Fatalf("remove: %+v %v", r, err)
	}
	in.Amount, in.Date = 100, "2026-13-01"
	if _, err := svc.SetOpeningBalance(in); ToPayload(err).Code != "invalid_date" {
		t.Errorf("bad date payload: %+v", ToPayload(err))
	}
}
