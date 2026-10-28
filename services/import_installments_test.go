package services

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"financeplus/internal/ledgers"
)

// The synthetic anticipation statement, imported into a card that knows none of its plans: every
// installment line offers a plan from its marker and no discount has a plan to join.
func TestImportServiceOffersPlansFromMarkersAndCreatesThem(t *testing.T) {
	ctx := context.Background()
	session := ledgers.NewSession(ledgers.NewManager(t.TempDir()))
	t.Cleanup(func() { session.Close() })
	entry, _ := session.Manager().Create(ctx, "Ana")
	if _, err := session.Open(ctx, entry.ID, ""); err != nil {
		t.Fatal(err)
	}
	accounts, imports := NewAccountService(session), NewImportService(session)
	card, err := accounts.Create(NewAccountInput{Name: "Cartão", Kind: "credit_card", GroupName: "Cartões", ClosingDay: 10, DueDay: 17})
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join("..", "testdata", "importers", "ofx", "nubank-card-anticipation.ofx"))
	if err != nil {
		t.Fatal(err)
	}
	req := ImportRequest{Data: data, FileName: "fatura.ofx", AccountID: card}
	plan, err := imports.Plan(req)
	if err != nil {
		t.Fatal(err)
	}
	var offers, discounts []int
	for _, l := range plan.Lines {
		if l.InstallmentOffer != nil {
			offers = append(offers, l.Index)
		}
		if l.Discount != nil {
			discounts = append(discounts, l.Index)
		}
	}
	if len(offers) == 0 || len(discounts) != 0 {
		t.Fatalf("offers %v discounts %v", offers, discounts)
	}
	first := offers[0]
	o := plan.Lines[first].InstallmentOffer
	if o.Count < 2 || o.No < 1 || o.Base == "" {
		t.Fatalf("%+v", o)
	}

	res, err := imports.Commit(ImportCommitRequest{ImportRequest: req, NewPlans: []int{first}})
	if err != nil {
		t.Fatal(err)
	}
	prev, err := imports.UndoPreview(res.BatchID)
	if err != nil || prev.PlansRemoved != 1 {
		t.Fatalf("%+v %v", prev, err)
	}
	if _, err := imports.Commit(ImportCommitRequest{ImportRequest: req, NewPlans: []int{999}}); ToPayload(err).Code != "import_invalid_decision" {
		t.Fatalf("out of range: %v", err)
	}
	undone, err := imports.Undo(ImportUndoRequest{BatchID: res.BatchID})
	if err != nil || undone.PlansRemoved != 1 {
		t.Fatalf("%+v %v", undone, err)
	}
}
