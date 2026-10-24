package services

import (
	"context"
	"errors"
	"testing"
	"time"

	"financeplus/internal/ledgers"
)

func TestCardServiceStatementsEndToEnd(t *testing.T) {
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
	accounts, entries := NewAccountService(session), NewEntryService(session)
	cardsSvc := NewCardService(session)
	cardsSvc.now = func() time.Time { return time.Date(2026, 4, 5, 15, 0, 0, 0, time.UTC) }

	card, err := accounts.Create(NewAccountInput{Name: "Cartão", Kind: "credit_card", GroupName: "Cartões", ClosingDay: 10, DueDay: 17})
	if err != nil {
		t.Fatal(err)
	}
	list, _ := accounts.List()
	var found bool
	for _, a := range list {
		if a.ID == card {
			found = true
			if a.ClosingDay != 10 || a.DueDay != 17 {
				t.Fatalf("view: %+v", a)
			}
		}
	}
	if !found {
		t.Fatal("card not listed")
	}
	if _, err := entries.Create(EntryInput{Kind: "expense", Amount: 5990, FromID: card, Date: "2026-04-02", Description: "Mercado"}); err != nil {
		t.Fatal(err)
	}

	v, err := cardsSvc.Statements(card)
	if err != nil {
		t.Fatal(err)
	}
	if v.Open.Month != "2026-04" || v.Open.Total != 5990 || v.Open.End != "2026-04-10" || v.Open.Due != "2026-04-17" || v.Open.DaysLeft != 5 {
		t.Fatalf("open: %+v", v.Open)
	}
	if v.Future == nil || v.Closed == nil {
		t.Fatal("lists must be empty arrays, not null")
	}
	rows, err := cardsSvc.StatementRows(card, "2026-04")
	if err != nil || len(rows) != 1 || rows[0].Description != "Mercado" || rows[0].Amount == nil || *rows[0].Amount != 5990 {
		t.Fatalf("rows: %+v %v", rows, err)
	}

	// A card without a cycle and an account that is not a card answer with stable codes.
	bare, _ := accounts.Create(NewAccountInput{Name: "Sem ciclo", Kind: "credit_card"})
	if _, err := cardsSvc.Statements(bare); ToPayload(err).Code != "card_cycle_missing" {
		t.Fatalf("bare: %v", err)
	}
	if err := accounts.SetCardSettings(bare, 5, 12); err != nil {
		t.Fatal(err)
	}
	if _, err := cardsSvc.Statements(bare); err != nil {
		t.Fatal(err)
	}
	bank, _ := accounts.Create(NewAccountInput{Name: "Banco", Kind: "checking", GroupName: "Bancos"})
	if _, err := cardsSvc.Statements(bank); ToPayload(err).Code != "card_not_a_card" {
		t.Fatalf("bank: %v", err)
	}
}

func TestCardServiceNeedsAnOpenLedger(t *testing.T) {
	svc := NewCardService(ledgers.NewSession(ledgers.NewManager(t.TempDir())))
	if _, err := svc.Statements(1); !errors.Is(err, ledgers.ErrNoLedgerOpen) {
		t.Fatalf("got %v", err)
	}
}

func TestHomeShowsTheOpenStatementOfACard(t *testing.T) {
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
	accounts, entries, home := NewAccountService(session), NewEntryService(session), NewHomeService(session)
	home.now = func() time.Time { return time.Date(2026, 4, 5, 9, 0, 0, 0, time.UTC) }

	card, _ := accounts.Create(NewAccountInput{Name: "Cartão", Kind: "credit_card", GroupName: "Cartões", ClosingDay: 10, DueDay: 17})
	bare, _ := accounts.Create(NewAccountInput{Name: "Sem ciclo", Kind: "credit_card"})
	if _, err := entries.Create(EntryInput{Kind: "expense", Amount: 5990, FromID: card, Date: "2026-04-02", Description: "Mercado"}); err != nil {
		t.Fatal(err)
	}
	// The bare card carries a balance so the Home lists it.
	if _, err := entries.Create(EntryInput{Kind: "expense", Amount: 100, FromID: bare, Date: "2026-04-02", Description: "x"}); err != nil {
		t.Fatal(err)
	}
	sum, err := home.Summary()
	if err != nil {
		t.Fatal(err)
	}
	var withLine, without int
	for _, a := range sum.Liabilities {
		switch {
		case a.ID == card && a.Statement != nil && a.Statement.Total == 5990 && a.Statement.Due == "2026-04-17":
			withLine++
		case a.ID == bare && a.Statement == nil:
			without++
		}
	}
	if withLine != 1 || without != 1 {
		t.Fatalf("liabilities: %+v", sum.Liabilities)
	}
}

func TestCardServicePaysAStatement(t *testing.T) {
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
	accounts, entries, svc := NewAccountService(session), NewEntryService(session), NewCardService(session)
	svc.now = func() time.Time { return time.Date(2026, 4, 12, 9, 0, 0, 0, time.UTC) }
	card, _ := accounts.Create(NewAccountInput{Name: "Cartão", Kind: "credit_card", GroupName: "Cartões", ClosingDay: 10, DueDay: 17})
	bank, _ := accounts.Create(NewAccountInput{Name: "Banco", Kind: "checking", GroupName: "Bancos"})
	if _, err := entries.Create(EntryInput{Kind: "expense", Amount: 8000, FromID: card, Date: "2026-04-02", Description: "Mercado"}); err != nil {
		t.Fatal(err)
	}

	v, _ := svc.Statements(card)
	closed := v.Closed
	if len(closed) != 1 || closed[0].Month != "2026-04" || closed[0].Remaining != 8000 || closed[0].PaymentState != "" {
		t.Fatalf("closed: %+v", closed)
	}
	id, err := svc.Pay(PayStatementInput{CardID: card, Month: "2026-04", FromID: bank, Date: "2026-04-17", Amount: 3000, Description: "Pagamento da fatura"})
	if err != nil {
		t.Fatal(err)
	}
	v, _ = svc.Statements(card)
	if got := v.Closed[0]; got.PaymentState != "partial" || got.Paid != 3000 || got.Remaining != 5000 || got.PaidCount != 1 {
		t.Fatalf("partial: %+v", got)
	}
	pays, err := svc.StatementPayments(card, "2026-04")
	if err != nil || len(pays) != 1 || pays[0].TransactionID != id || pays[0].Amount != 3000 {
		t.Fatalf("payments: %+v %v", pays, err)
	}
	if err := svc.UnlinkPayment(id); err != nil {
		t.Fatal(err)
	}
	sug, err := svc.SuggestedPayments(card, "2026-04")
	if err != nil || len(sug) != 1 || sug[0].TransactionID != id {
		t.Fatalf("suggestions: %+v %v", sug, err)
	}
	if err := svc.LinkPayment(card, "2026-04", id); err != nil {
		t.Fatal(err)
	}
	if err := svc.LinkPayment(card, "2026-04", id); ToPayload(err).Code != "statement_payment_linked_already" {
		t.Fatalf("relink: %v", err)
	}
	if _, err := svc.Pay(PayStatementInput{CardID: card, Month: "2026-04", FromID: card, Date: "2026-04-17", Amount: 1, Description: "x"}); ToPayload(err).Code != "statement_payment_account_invalid" {
		t.Fatalf("from card: %v", err)
	}
}
