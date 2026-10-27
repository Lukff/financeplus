package services

import (
	"context"
	"testing"
	"time"

	"financeplus/internal/ledgers"
)

func TestInstallmentServiceEndToEnd(t *testing.T) {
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
	accounts, svc := NewAccountService(session), NewInstallmentService(session)
	svc.now = func() time.Time { return time.Date(2026, 4, 5, 9, 0, 0, 0, time.UTC) }
	card, _ := accounts.Create(NewAccountInput{Name: "Cartão", Kind: "credit_card", GroupName: "Cartões", ClosingDay: 10, DueDay: 17})

	in := InstallmentInput{CardID: card, PurchaseDate: "2026-04-02", Count: 4, Total: 10000, Description: "Fogão", PayeeName: "Loja Exemplo"}
	rows, err := svc.Preview(in)
	if err != nil || len(rows) != 4 || rows[0].Amount != 2500 || rows[0].Forecast || !rows[1].Forecast || rows[1].Month != "2026-05" {
		t.Fatalf("preview: %+v %v", rows, err)
	}
	id, err := svc.Create(in)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := svc.Plan(id)
	if err != nil || plan.Count != 4 || plan.Paid != 2500 || plan.Left != 7500 || plan.PayeeName != "Loja Exemplo" || plan.CardName != "Cartão" {
		t.Fatalf("plan: %+v %v", plan, err)
	}
	ref, err := svc.PlanOf(plan.Installments[2].TransactionID)
	if err != nil || ref.PlanID != id || ref.No != 3 || ref.Count != 4 {
		t.Fatalf("planOf: %+v %v", ref, err)
	}

	disc, err := svc.Anticipate(AnticipateInput{PlanID: id, Numbers: []int{3, 4}, Date: "2026-04-05", Discount: 200})
	if err != nil || disc == 0 {
		t.Fatalf("anticipate: %d %v", disc, err)
	}
	plan, _ = svc.Plan(id)
	if plan.Paid != 7500 || plan.Left != 2500 || plan.DiscountTotal != 200 || len(plan.Discounts) != 1 {
		t.Fatalf("after anticipating: %+v", plan)
	}

	// Edit the installment still to come, then cancel it.
	amount := int64(2000)
	if err := svc.Edit(EditInput{PlanID: id, Number: 2, Scope: "following", Amount: &amount}); err != nil {
		t.Fatal(err)
	}
	plan, _ = svc.Plan(id)
	if plan.Left != 2000 {
		t.Fatalf("after edit: %+v", plan)
	}
	if n, err := svc.CancelRemaining(id); err != nil || n != 1 {
		t.Fatalf("cancel: %d %v", n, err)
	}
	if err := svc.Edit(EditInput{PlanID: id, Number: 1, Scope: "one", Amount: &amount}); ToPayload(err).Code != "installment_plan_has_posted" {
		t.Fatalf("editing a realized one: %v", err)
	}
	if _, err := svc.Plan(9999); ToPayload(err).Code != "installment_plan_not_found" {
		t.Fatalf("missing plan: %v", err)
	}
}
