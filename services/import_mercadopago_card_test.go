package services

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"financeplus/internal/ledgers"
)

// The Mercado Pago card invoice PDF through the service: read with its invoice summary, refused
// into a bank account, planned into the card, and an unreadable PDF reported with its code.
func TestImportServiceMercadoPagoCardInvoice(t *testing.T) {
	ctx := context.Background()
	session := ledgers.NewSession(ledgers.NewManager(t.TempDir()))
	t.Cleanup(func() { session.Close() })
	svc := NewImportService(session)
	data, err := os.ReadFile(filepath.Join("..", "testdata", "importers", "mercadopago", "card-invoice.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	entry, _ := session.Manager().Create(ctx, "Ana")
	if _, err := session.Open(ctx, entry.ID, ""); err != nil {
		t.Fatal(err)
	}
	accounts := NewAccountService(session)
	checking, err := accounts.Create(NewAccountInput{Name: "Conta", Kind: "checking", GroupName: "Bancos"})
	if err != nil {
		t.Fatal(err)
	}
	card, err := accounts.Create(NewAccountInput{Name: "Cartão", Kind: "credit_card", GroupName: "Cartões"})
	if err != nil {
		t.Fatal(err)
	}

	f, err := svc.Read(data, "fatura.pdf")
	if err != nil {
		t.Fatal(err)
	}
	s := f.Statement
	if s.Source != "mercadopago-card" || s.AccountKind != "credit_card" || s.LineCount != 13 || s.ExternalAccountID != "4821" ||
		s.Balance == nil || *s.Balance != -182750 || s.CardInvoice == nil {
		t.Fatalf("read: %+v", s)
	}
	inv := s.CardInvoice
	if inv.ClosingDate != "2026-03-27" || inv.Total != 182750 || len(inv.Cards) != 2 ||
		len(inv.SummaryOnlyCharges) != 1 || inv.SummaryOnlyCharges[0] != (ImportInvoiceCharge{Kind: "interest", Amount: 325}) {
		t.Errorf("invoice: %+v", inv)
	}

	_, err = svc.Plan(ImportRequest{Data: data, FileName: "fatura.pdf", AccountID: checking})
	if p := ToPayload(err); p.Code != "import_account_kind_mismatch" {
		t.Errorf("kind mismatch: %+v", p)
	}
	plan, err := svc.Plan(ImportRequest{Data: data, FileName: "fatura.pdf", AccountID: card})
	if err != nil || plan.Counts.New != 13 || plan.Statement.CardInvoice == nil {
		t.Fatalf("plan: %v %+v", err, plan.Counts)
	}

	_, err = svc.Read([]byte("%PDF-1.4\nnot really\n"), "x.pdf")
	if p := ToPayload(err); p.Code != "mercadopago_card_unreadable" || p.Params["reason"] != "corrupt" {
		t.Errorf("unreadable: %+v", p)
	}

	// Other statements carry no invoice summary.
	acc, err := svc.Read(readSample(t, "nubank-account.ofx"), "conta.ofx")
	if err != nil || acc.Statement.CardInvoice != nil {
		t.Errorf("ofx: %v %+v", err, acc.Statement.CardInvoice)
	}
}
