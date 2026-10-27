package cards_test

import (
	"context"
	"errors"
	"testing"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/cards"
	"financeplus/internal/db"
	"financeplus/internal/errs"
)

const today = "2026-04-05"

func (f *fixture) plan(count int, total int64, purchase string) int64 {
	f.t.Helper()
	id, err := bookkeeping.CreateInstallmentPlan(context.Background(), f.conn, bookkeeping.InstallmentPlanInput{
		CardID: f.card, PurchaseDate: purchase, Count: count, Total: total, Description: "Fogão Exemplo",
		Payee: &bookkeeping.PayeeRef{Name: "Loja Exemplo"}, Today: today,
	})
	if err != nil {
		f.t.Fatal(err)
	}
	return id
}

func (f *fixture) detail(plan int64) bookkeeping.PlanDetail {
	f.t.Helper()
	d, err := bookkeeping.GetInstallmentPlan(context.Background(), f.conn, plan)
	if err != nil {
		f.t.Fatal(err)
	}
	return d
}

func (f *fixture) integrity() {
	f.t.Helper()
	issues, err := bookkeeping.CheckIntegrity(context.Background(), f.conn)
	if err != nil || len(issues) != 0 {
		f.t.Fatalf("integrity: %+v %v", issues, err)
	}
}

func code(err error) string {
	var e *errs.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

func TestSplitTotalPutsTheRemainderOnTheFirst(t *testing.T) {
	got := bookkeeping.SplitTotal(10000, 3)
	if got[0] != 3334 || got[1] != 3333 || got[2] != 3333 {
		t.Fatalf("%v", got)
	}
	var sum int64
	for _, v := range bookkeeping.SplitTotal(99999, 7) {
		sum += v
	}
	if sum != 99999 {
		t.Fatalf("sum %d", sum)
	}
}

func TestCreatePlanPostsThePastAndForecastsTheFuture(t *testing.T) {
	f := newFixture(t, 10, 17)
	ctx := context.Background()
	id := f.plan(4, 10000, "2026-03-05") // 03-05 (posted), 04-05 (posted: today), 05-05, 06-05 (forecast)
	d := f.detail(id)
	if d.Plan.Count != 4 || d.Plan.Total != 10000 || len(d.Items) != 4 {
		t.Fatalf("plan: %+v", d)
	}
	wantDates := []string{"2026-03-05", "2026-04-05", "2026-05-05", "2026-06-05"}
	wantAmounts := []int64{2500, 2500, 2500, 2500}
	for i, it := range d.Items {
		if it.No != i+1 || it.Date != wantDates[i] || -it.Amount != wantAmounts[i] || it.Forecast != (i >= 2) {
			t.Errorf("installment %d: %+v", i+1, it)
		}
	}
	if d.Items[0].Description != "Fogão Exemplo - Parcela 1/4" {
		t.Errorf("description: %q", d.Items[0].Description)
	}
	// Posted ones count in their statements; forecast ones are apart.
	ov, err := cards.StatementsOverview(ctx, f.conn, f.card, today)
	if err != nil {
		t.Fatal(err)
	}
	if ov.Open.Month != "2026-04" || ov.Open.Total != 2500 {
		t.Fatalf("open: %+v", ov.Open)
	}
	if len(ov.Future) != 2 || ov.Future[0].Month != "2026-05" || ov.Future[0].Forecast != 2500 || ov.Future[0].Total != 0 {
		t.Fatalf("future: %+v", ov.Future)
	}
	// The card's balance counts the posted installments only; the integrity check is clean.
	if f.balance(f.card) != -5000 {
		t.Fatalf("balance %d", f.balance(f.card))
	}
	f.integrity()
}

func TestCreatePlanWithTheRemainderAndTags(t *testing.T) {
	f := newFixture(t, 10, 17)
	ctx := context.Background()
	tag, err := bookkeeping.CreateTag(ctx, f.conn, bookkeeping.NewTag{Name: "casa"})
	if err != nil {
		t.Fatal(err)
	}
	id, err := bookkeeping.CreateInstallmentPlan(ctx, f.conn, bookkeeping.InstallmentPlanInput{
		CardID: f.card, PurchaseDate: "2026-04-02", Count: 3, Total: 10000, Description: "Geladeira", TagIDs: []int64{tag}, Today: today,
	})
	if err != nil {
		t.Fatal(err)
	}
	d := f.detail(id)
	if -d.Items[0].Amount != 3334 || -d.Items[1].Amount != 3333 || -d.Items[2].Amount != 3333 {
		t.Fatalf("amounts: %+v", d.Items)
	}
	// Every installment carries the tag on its Expenses split.
	for _, it := range d.Items {
		splits, _ := db.ListTransactionSplits(ctx, f.conn, it.TransactionID)
		got, _ := db.SplitTagIDs(ctx, f.conn, splits[0].ID)
		if len(got) != 1 || got[0] != tag {
			t.Errorf("tags of installment %d: %v", it.No, got)
		}
	}
	if len(d.Plan.TagIDs) != 1 {
		t.Fatalf("plan tags: %v", d.Plan.TagIDs)
	}
}

func TestCreatePlanRefusals(t *testing.T) {
	f := newFixture(t, 10, 17)
	ctx := context.Background()
	base := bookkeeping.InstallmentPlanInput{CardID: f.card, PurchaseDate: "2026-04-02", Count: 3, Total: 9000, Description: "x", Today: today}
	try := func(name string, mut func(*bookkeeping.InstallmentPlanInput), want string) {
		t.Helper()
		in := base
		mut(&in)
		if _, err := bookkeeping.CreateInstallmentPlan(ctx, f.conn, in); code(err) != want {
			t.Errorf("%s: got %v, want %s", name, err, want)
		}
	}
	try("one installment", func(in *bookkeeping.InstallmentPlanInput) { in.Count = 1 }, "installment_count_invalid")
	try("49 installments", func(in *bookkeeping.InstallmentPlanInput) { in.Count = 49 }, "installment_count_invalid")
	try("zero total", func(in *bookkeeping.InstallmentPlanInput) { in.Total = 0 }, "installment_amount_invalid")
	try("less than a centavo each", func(in *bookkeeping.InstallmentPlanInput) { in.Total = 2 }, "installment_amount_invalid")
	try("not a card", func(in *bookkeeping.InstallmentPlanInput) { in.CardID = f.bank }, "card_not_a_card")
	try("bad date", func(in *bookkeeping.InstallmentPlanInput) { in.PurchaseDate = "02/04/2026" }, "invalid_date")
	try("no description", func(in *bookkeeping.InstallmentPlanInput) { in.Description = " " }, "installment_amount_invalid")
	try("expense account is not an expense", func(in *bookkeeping.InstallmentPlanInput) { in.ExpenseID = f.bank }, "entry_account_type")
	bare, err := bookkeeping.CreateAccount(ctx, f.conn, bookkeeping.NewAccount{Name: "Sem ciclo", Kind: bookkeeping.KindCreditCard})
	if err != nil {
		t.Fatal(err)
	}
	try("card without a cycle", func(in *bookkeeping.InstallmentPlanInput) { in.CardID = bare }, "card_cycle_missing")
	var n int
	if err := f.conn.QueryRow(`SELECT COUNT(*) FROM installment_plans`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("a refusal left %d plans", n)
	}
	f.integrity()
}

func TestPreviewWritesNothing(t *testing.T) {
	f := newFixture(t, 10, 17)
	rows, err := bookkeeping.PreviewInstallments(context.Background(), f.conn, bookkeeping.InstallmentPlanInput{
		CardID: f.card, PurchaseDate: "2026-04-02", Count: 3, Total: 10000, Description: "x", Today: today,
	})
	if err != nil || len(rows) != 3 || rows[0].Amount != 3334 || rows[0].Forecast || !rows[1].Forecast || rows[1].Date != "2026-05-02" {
		t.Fatalf("%+v %v", rows, err)
	}
	var n int
	_ = f.conn.QueryRow(`SELECT COUNT(*) FROM transactions`).Scan(&n)
	if n != 0 {
		t.Fatalf("%d transactions written", n)
	}
}

func TestAnticipateMovesInstallmentsAndRecordsTheDiscount(t *testing.T) {
	f := newFixture(t, 10, 17)
	ctx := context.Background()
	id := f.plan(4, 10000, "2026-04-02") // 04-02 posted; 05-02, 06-02, 07-02 forecast
	disc, err := bookkeeping.AnticipateInstallments(ctx, f.conn, bookkeeping.AnticipateInput{
		PlanID: id, Numbers: []int{3, 4}, Date: "2026-04-05", Discount: 300,
	})
	if err != nil || disc == 0 {
		t.Fatalf("anticipate: %d %v", disc, err)
	}
	d := f.detail(id)
	byNo := map[int]struct {
		date     string
		amount   int64
		forecast bool
	}{}
	var discounts int
	for _, it := range d.Items {
		if it.No == 0 {
			discounts++
			if it.Amount != 300 || it.Date != "2026-04-05" || it.Forecast || it.Description != "Desconto Antecipação Fogão Exemplo" {
				t.Errorf("discount: %+v", it)
			}
			continue
		}
		byNo[it.No] = struct {
			date     string
			amount   int64
			forecast bool
		}{it.Date, -it.Amount, it.Forecast}
	}
	if discounts != 1 {
		t.Fatalf("discounts: %d", discounts)
	}
	// 3 and 4 are posted on the anticipation day at their full value; 2 stays forecast.
	if b := byNo[3]; b.forecast || b.date != "2026-04-05" || b.amount != 2500 {
		t.Errorf("3: %+v", b)
	}
	if b := byNo[4]; b.forecast || b.date != "2026-04-05" || b.amount != 2500 {
		t.Errorf("4: %+v", b)
	}
	if b := byNo[2]; !b.forecast || b.date != "2026-05-02" {
		t.Errorf("2: %+v", b)
	}
	// The open statement now holds installment 1 (2500) + 3 + 4 (5000) - the discount (300); the
	// discount lowers spending, the future statements lost installments 3 and 4.
	ov, err := cards.StatementsOverview(ctx, f.conn, f.card, today)
	if err != nil {
		t.Fatal(err)
	}
	if ov.Open.Total != 2500+5000-300 {
		t.Fatalf("open total %d", ov.Open.Total)
	}
	if len(ov.Future) != 1 || ov.Future[0].Month != "2026-05" {
		t.Fatalf("future: %+v", ov.Future)
	}
	f.integrity()

	// Refusals: an installment that is already posted, an unknown one, a discount above the sum.
	if _, err := bookkeeping.AnticipateInstallments(ctx, f.conn, bookkeeping.AnticipateInput{PlanID: id, Numbers: []int{1}, Date: "2026-04-05"}); code(err) != "installment_plan_invalid_selection" {
		t.Errorf("posted: %v", err)
	}
	if _, err := bookkeeping.AnticipateInstallments(ctx, f.conn, bookkeeping.AnticipateInput{PlanID: id, Numbers: []int{9}, Date: "2026-04-05"}); code(err) != "installment_plan_invalid_selection" {
		t.Errorf("unknown: %v", err)
	}
	if _, err := bookkeeping.AnticipateInstallments(ctx, f.conn, bookkeeping.AnticipateInput{PlanID: id, Numbers: []int{2}, Date: "2026-04-05", Discount: 9999}); code(err) != "installment_discount_invalid" {
		t.Errorf("discount: %v", err)
	}
	// A second anticipation of the remaining one, with no discount.
	if disc, err := bookkeeping.AnticipateInstallments(ctx, f.conn, bookkeeping.AnticipateInput{PlanID: id, Numbers: []int{2}, Date: "2026-04-06"}); err != nil || disc != 0 {
		t.Fatalf("second: %d %v", disc, err)
	}
	f.integrity()
}

func TestCancelKeepsTheRealizedOnes(t *testing.T) {
	f := newFixture(t, 10, 17)
	ctx := context.Background()
	id := f.plan(4, 10000, "2026-04-02")
	n, err := bookkeeping.CancelRemainingInstallments(ctx, f.conn, id)
	if err != nil || n != 3 {
		t.Fatalf("cancel: %d %v", n, err)
	}
	d := f.detail(id)
	if len(d.Items) != 1 || d.Items[0].Forecast || !d.Plan.Ended {
		t.Fatalf("after cancel: %+v", d)
	}
	f.integrity()
}

func TestResizeRewritesOnlyTheForecast(t *testing.T) {
	f := newFixture(t, 10, 17)
	ctx := context.Background()
	id := f.plan(4, 10000, "2026-03-05") // 1 and 2 posted (2500 each), 3 and 4 forecast
	// Six installments of a purchase that now costs 12000: 5000 posted, 7000 over 4 forecast ones.
	if err := bookkeeping.ResizeInstallmentPlan(ctx, f.conn, id, 6, 12000); err != nil {
		t.Fatal(err)
	}
	d := f.detail(id)
	if d.Plan.Count != 6 || d.Plan.Total != 12000 || len(d.Items) != 6 {
		t.Fatalf("plan: %+v", d.Plan)
	}
	var sum int64
	for _, it := range d.Items {
		sum += -it.Amount
		if it.No <= 2 && (it.Forecast || -it.Amount != 2500) {
			t.Errorf("realized installment %d was touched: %+v", it.No, it)
		}
	}
	if sum != 12000 || -d.Items[2].Amount != 1750 {
		t.Fatalf("sum %d, third %d", sum, -d.Items[2].Amount)
	}
	// Shrinking below a realized number is refused and writes nothing.
	if err := bookkeeping.ResizeInstallmentPlan(ctx, f.conn, id, 3, 9000); err != nil {
		t.Fatalf("3 installments should be fine (1 and 2 are posted): %v", err)
	}
	if err := bookkeeping.ResizeInstallmentPlan(ctx, f.conn, id, 2, 5000); err != nil {
		t.Fatalf("2 installments, both posted: %v", err)
	}
	if err := bookkeeping.ResizeInstallmentPlan(ctx, f.conn, id, 2, 4000); code(err) != "installment_amount_invalid" {
		t.Fatalf("total below what was posted: %v", err)
	}
	f.integrity()
}

func TestResizeRefusesToDropARealizedInstallment(t *testing.T) {
	f := newFixture(t, 10, 17)
	ctx := context.Background()
	id := f.plan(4, 10000, "2026-04-02")
	if _, err := bookkeeping.AnticipateInstallments(ctx, f.conn, bookkeeping.AnticipateInput{PlanID: id, Numbers: []int{4}, Date: today}); err != nil {
		t.Fatal(err)
	}
	if err := bookkeeping.ResizeInstallmentPlan(ctx, f.conn, id, 3, 7500); code(err) != "installment_plan_has_posted" {
		t.Fatalf("got %v", err)
	}
	if d := f.detail(id); d.Plan.Count != 4 || len(d.Items) != 4 {
		t.Fatalf("a refusal changed the plan: %+v", d.Plan)
	}
}

func TestEditFollowingInstallments(t *testing.T) {
	f := newFixture(t, 10, 17)
	ctx := context.Background()
	tag, _ := bookkeeping.CreateTag(ctx, f.conn, bookkeeping.NewTag{Name: "eletro"})
	id := f.plan(4, 10000, "2026-04-02")
	amount := int64(3000)
	tags := []int64{tag}
	if err := bookkeeping.EditInstallments(ctx, f.conn, bookkeeping.EditInstallmentsInput{
		PlanID: id, Numbers: []int{3, 4}, Amount: &amount, TagIDs: &tags, UpdatePlanDefaults: true,
	}); err != nil {
		t.Fatal(err)
	}
	d := f.detail(id)
	if -d.Items[2].Amount != 3000 || -d.Items[3].Amount != 3000 || -d.Items[1].Amount != 2500 {
		t.Fatalf("amounts: %+v", d.Items)
	}
	if d.Plan.Total != 2500+2500+3000+3000+(10000-7500-2500)*0 {
		// first installment is 2500: total = 2500 + 2500 + 3000 + 3000
		t.Fatalf("total %d", d.Plan.Total)
	}
	if len(d.Plan.TagIDs) != 1 {
		t.Fatalf("plan tags: %v", d.Plan.TagIDs)
	}
	// A realized installment cannot be edited this way.
	if err := bookkeeping.EditInstallments(ctx, f.conn, bookkeeping.EditInstallmentsInput{PlanID: id, Numbers: []int{1}, Amount: &amount}); code(err) != "installment_plan_has_posted" {
		t.Fatalf("realized: %v", err)
	}
	bad := int64(0)
	if err := bookkeeping.EditInstallments(ctx, f.conn, bookkeeping.EditInstallmentsInput{PlanID: id, Numbers: []int{3}, Amount: &bad}); code(err) != "installment_amount_invalid" {
		t.Fatalf("zero: %v", err)
	}
	f.integrity()
}

func TestChangingTheCardDaysMovesTheForecastDates(t *testing.T) {
	f := newFixture(t, 10, 17)
	ctx := context.Background()
	id := f.plan(3, 9000, "2026-04-02")
	if err := bookkeeping.SetCardSettings(ctx, f.conn, f.card, 25, 5); err != nil {
		t.Fatal(err)
	}
	d := f.detail(id)
	// With closing day 25 the purchase of 04-02 is still in April's statement; the following ones
	// stay one per statement.
	cal, err := cards.LoadCalendar(ctx, f.conn, f.card)
	if err != nil {
		t.Fatal(err)
	}
	first, _ := cal.StatementOf(d.Items[0].Date)
	for i, it := range d.Items {
		if m, _ := cal.StatementOf(it.Date); m != cards.AddMonths(first, i) {
			t.Errorf("installment %d on %s is in %s, want %s", it.No, it.Date, m, cards.AddMonths(first, i))
		}
	}
	f.integrity()
}

func TestGroupImportedInstallmentsWithMarkers(t *testing.T) {
	f := newFixture(t, 10, 17)
	ctx := context.Background()
	a := f.purchase(3350, "2026-03-05", "Loja Exemplo - Parcela 2/5")
	b := f.purchase(3350, "2026-04-05", "Loja Exemplo - Parcela 3/5")
	id, err := bookkeeping.GroupAsInstallments(ctx, f.conn, bookkeeping.GroupInstallmentsInput{
		TransactionIDs: []int64{b, a}, CreateRemaining: true, Today: today,
	})
	if err != nil {
		t.Fatal(err)
	}
	d := f.detail(id)
	if d.Plan.Count != 5 || d.Plan.Description != "Loja Exemplo" || len(d.Items) != 5 {
		t.Fatalf("plan: %+v items %d", d.Plan, len(d.Items))
	}
	for _, it := range d.Items {
		switch it.No {
		case 2, 3:
			if it.Forecast || it.TransactionID != map[int]int64{2: a, 3: b}[it.No] {
				t.Errorf("grouped installment %d: %+v", it.No, it)
			}
		case 1, 4, 5:
			if !it.Forecast && it.No != 1 {
				t.Errorf("installment %d should be forecast: %+v", it.No, it)
			}
		}
	}
	// The forecast ones are 1, 4 and 5: the total is the amount of the last grouped line times 5,
	// so 3 x 3350 are left to split.
	var forecast int64
	for _, it := range d.Items {
		if it.Forecast {
			forecast += -it.Amount
		}
	}
	if d.Plan.Total != 3350*5 || forecast != 3350*3 {
		t.Fatalf("total %d forecast %d", d.Plan.Total, forecast)
	}
	f.integrity()

	// The same transaction cannot join a second plan.
	if _, err := bookkeeping.GroupAsInstallments(ctx, f.conn, bookkeeping.GroupInstallmentsInput{TransactionIDs: []int64{a, b}}); code(err) != "installment_plan_invalid_selection" {
		t.Fatalf("regroup: %v", err)
	}
}

func TestGroupWithoutMarkersNumbersByDate(t *testing.T) {
	f := newFixture(t, 10, 17)
	ctx := context.Background()
	a := f.purchase(1000, "2026-02-05", "Compra")
	b := f.purchase(1000, "2026-03-05", "Compra")
	c := f.purchase(1000, "2026-04-05", "Compra")
	id, err := bookkeeping.GroupAsInstallments(ctx, f.conn, bookkeeping.GroupInstallmentsInput{TransactionIDs: []int64{c, a, b}})
	if err != nil {
		t.Fatal(err)
	}
	d := f.detail(id)
	if d.Plan.Count != 3 || d.Items[0].TransactionID != a || d.Items[2].TransactionID != c || d.Plan.Total != 3000 {
		t.Fatalf("%+v %+v", d.Plan, d.Items)
	}
	// Refusals: a refund-like line, one selected line, a forecast.
	refund := f.refundID(500, "2026-04-06")
	if _, err := bookkeeping.GroupAsInstallments(ctx, f.conn, bookkeeping.GroupInstallmentsInput{TransactionIDs: []int64{refund, f.purchase(100, "2026-04-07", "x")}}); code(err) != "installment_plan_invalid_selection" {
		t.Fatalf("refund: %v", err)
	}
	if _, err := bookkeeping.GroupAsInstallments(ctx, f.conn, bookkeeping.GroupInstallmentsInput{TransactionIDs: []int64{a}}); code(err) != "installment_plan_invalid_selection" {
		t.Fatalf("one line: %v", err)
	}
	f.integrity()
}

func (f *fixture) refundID(amount int64, date string) int64 {
	f.t.Helper()
	id, err := bookkeeping.PostTransaction(context.Background(), f.conn, bookkeeping.TransactionInput{
		Date: date, Description: "Estorno",
		Splits: []bookkeeping.SplitInput{
			{AccountID: f.card, Amount: bookkeeping.Amt(amount)}, {AccountID: f.expense, Amount: bookkeeping.Amt(-amount)},
		},
	})
	if err != nil {
		f.t.Fatal(err)
	}
	return id
}

func TestDetachRenumbersWhatIsLeft(t *testing.T) {
	f := newFixture(t, 10, 17)
	ctx := context.Background()
	id := f.plan(3, 9000, "2026-04-02")
	d := f.detail(id)
	left, err := bookkeeping.DetachInstallment(ctx, f.conn, d.Items[1].TransactionID)
	if err != nil || left != id {
		t.Fatalf("detach: %d %v", left, err)
	}
	d = f.detail(id)
	if d.Plan.Count != 2 || d.Plan.Total != 6000 || len(d.Items) != 2 || d.Items[1].No != 2 {
		t.Fatalf("after: %+v %+v", d.Plan, d.Items)
	}
	// The detached transaction still exists, with no plan.
	var n int
	_ = f.conn.QueryRow(`SELECT COUNT(*) FROM transactions WHERE installment_plan_id IS NULL`).Scan(&n)
	if n != 1 {
		t.Fatalf("detached transactions: %d", n)
	}
	// Detaching everything removes the plan.
	for _, it := range d.Items {
		if _, err := bookkeeping.DetachInstallment(ctx, f.conn, it.TransactionID); err != nil {
			t.Fatal(err)
		}
	}
	_ = f.conn.QueryRow(`SELECT COUNT(*) FROM installment_plans`).Scan(&n)
	if n != 0 {
		t.Fatalf("plans left: %d", n)
	}
	if _, err := bookkeeping.DetachInstallment(ctx, f.conn, d.Items[0].TransactionID); code(err) != "installment_plan_invalid_selection" {
		t.Fatalf("not in a plan: %v", err)
	}
	f.integrity()
}

func TestDeletingAPlanTransactionKeepsThePlanConsistent(t *testing.T) {
	f := newFixture(t, 10, 17)
	ctx := context.Background()
	id := f.plan(3, 9000, "2026-04-02")
	d := f.detail(id)
	if err := bookkeeping.DeleteTransaction(ctx, f.conn, d.Items[0].TransactionID, false); err != nil {
		t.Fatal(err)
	}
	if got := f.detail(id); len(got.Items) != 2 {
		t.Fatalf("items after delete: %d", len(got.Items))
	}
	f.integrity()
}
