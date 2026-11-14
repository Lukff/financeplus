package cards_test

import (
	"context"
	"testing"

	"financeplus/internal/bookkeeping"
)

func (f *fixture) descriptions(plan int64) map[int]string {
	f.t.Helper()
	out := map[int]string{}
	for _, it := range f.detail(plan).Items {
		if it.No > 0 {
			out[it.No] = it.Description
		}
	}
	return out
}

func (f *fixture) describe(id int64, text string) {
	f.t.Helper()
	if _, err := f.conn.Exec(`UPDATE transactions SET description = ? WHERE id = ?`, text, id); err != nil {
		f.t.Fatal(err)
	}
}

func wantDescriptions(t *testing.T, got map[int]string, want map[int]string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("descriptions %v, want %v", got, want)
	}
	for no, w := range want {
		if got[no] != w {
			t.Fatalf("installment %d: %q, want %q (all: %v)", no, got[no], w, got)
		}
	}
}

func TestDetachRewritesTheGeneratedDescriptions(t *testing.T) {
	f := newFixture(t, 10, 17)
	ctx := context.Background()
	id := f.plan(3, 9000, "2026-03-02") // 1 and 2 posted, 3 forecast
	items := f.detail(id).Items
	before := f.counter()
	if _, err := bookkeeping.DetachInstallment(ctx, f.conn, items[1].TransactionID); err != nil {
		t.Fatal(err)
	}
	if f.counter() != before+1 {
		t.Fatalf("change_counter %d -> %d", before, f.counter())
	}
	wantDescriptions(t, f.descriptions(id), map[int]string{1: "Fogão Exemplo - Parcela 1/2", 2: "Fogão Exemplo - Parcela 2/2"})
	var detached string
	_ = f.conn.QueryRow(`SELECT description FROM transactions WHERE id = ?`, items[1].TransactionID).Scan(&detached)
	if detached != "Fogão Exemplo - Parcela 2/3" {
		t.Fatalf("detached one: %q", detached)
	}
	f.integrity()
}

func TestResizeRewritesPostedAndForecastDescriptions(t *testing.T) {
	f := newFixture(t, 10, 17)
	ctx := context.Background()
	id := f.plan(4, 10000, "2026-03-05") // 1 and 2 posted
	before := f.counter()
	if err := bookkeeping.ResizeInstallmentPlan(ctx, f.conn, id, 6, 12000); err != nil {
		t.Fatal(err)
	}
	if f.counter() != before+1 {
		t.Fatalf("change_counter %d -> %d", before, f.counter())
	}
	want := map[int]string{}
	for n := 1; n <= 6; n++ {
		want[n] = "Fogão Exemplo - Parcela " + string(rune('0'+n)) + "/6"
	}
	wantDescriptions(t, f.descriptions(id), want)
	f.integrity()
}

func TestEditedAndBankTextsAreKeptAndStaleOnesFixed(t *testing.T) {
	f := newFixture(t, 10, 17)
	ctx := context.Background()
	id := f.plan(4, 10000, "2026-03-05")
	items := f.detail(id).Items
	f.describe(items[0].TransactionID, "Fogão da cozinha")            // edited by the user
	f.describe(items[1].TransactionID, "LOJA EXEMPLO PARC 02/04")     // the bank's own text
	f.describe(items[2].TransactionID, "Fogão Exemplo - Parcela 9/9") // stale from an older change
	if err := bookkeeping.ResizeInstallmentPlan(ctx, f.conn, id, 5, 12500); err != nil {
		t.Fatal(err)
	}
	got := f.descriptions(id)
	if got[1] != "Fogão da cozinha" || got[2] != "LOJA EXEMPLO PARC 02/04" || got[3] != "Fogão Exemplo - Parcela 3/5" || got[5] != "Fogão Exemplo - Parcela 5/5" {
		t.Fatalf("descriptions: %v", got)
	}
	f.integrity()
}

func TestGroupFollowsMarkedDescriptions(t *testing.T) {
	f := newFixture(t, 10, 17)
	ctx := context.Background()
	a := f.purchase(1000, "2026-02-05", "Compra - Parcela 3/3")
	b := f.purchase(1000, "2026-03-05", "Compra")
	before := f.counter()
	id, err := bookkeeping.GroupAsInstallments(ctx, f.conn, bookkeeping.GroupInstallmentsInput{TransactionIDs: []int64{b, a}})
	if err != nil {
		t.Fatal(err)
	}
	if f.counter() != before+1 {
		t.Fatalf("change_counter %d -> %d", before, f.counter())
	}
	// The marked line follows the plan's numbers; the one without a marker keeps its text.
	wantDescriptions(t, f.descriptions(id), map[int]string{1: "Compra - Parcela 1/2", 2: "Compra"})
	f.integrity()
}

func TestCancelEditAndAnticipateKeepDescriptionsConsistent(t *testing.T) {
	f := newFixture(t, 10, 17)
	ctx := context.Background()
	id := f.plan(4, 10000, "2026-03-05")
	amount := int64(3000)
	if err := bookkeeping.EditInstallments(ctx, f.conn, bookkeeping.EditInstallmentsInput{PlanID: id, Numbers: []int{4}, Amount: &amount}); err != nil {
		t.Fatal(err)
	}
	if _, err := bookkeeping.AnticipateInstallments(ctx, f.conn, bookkeeping.AnticipateInput{PlanID: id, Numbers: []int{3}, Date: today, Discount: 100}); err != nil {
		t.Fatal(err)
	}
	if _, err := bookkeeping.CancelRemainingInstallments(ctx, f.conn, id); err != nil {
		t.Fatal(err)
	}
	wantDescriptions(t, f.descriptions(id), map[int]string{1: "Fogão Exemplo - Parcela 1/4", 2: "Fogão Exemplo - Parcela 2/4", 3: "Fogão Exemplo - Parcela 3/4"})
	f.integrity()
}
