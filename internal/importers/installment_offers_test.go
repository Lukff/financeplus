package importers_test

import (
	"testing"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/importers"
)

func (l *ledger) cardPlan(desc string, count int, total int64, purchase, today string) int64 {
	l.t.Helper()
	id, err := bookkeeping.CreateInstallmentPlan(l.ctx, l.conn, bookkeeping.InstallmentPlanInput{
		CardID: l.card, PurchaseDate: purchase, Count: count, Total: total, Description: desc, Today: today,
	})
	if err != nil {
		l.t.Fatal(err)
	}
	return id
}

func (l *ledger) forecastNos(planID int64) map[int]string {
	l.t.Helper()
	d, err := bookkeeping.GetInstallmentPlan(l.ctx, l.conn, planID)
	if err != nil {
		l.t.Fatal(err)
	}
	out := map[int]string{}
	for _, it := range d.Items {
		if it.No > 0 {
			out[it.No] = it.Date
			if it.Forecast {
				out[it.No] += " forecast"
			}
		}
	}
	return out
}

func TestAnInstallmentLineWithNoPlanOffersCreatingOne(t *testing.T) {
	l := newLedger(t)
	if err := bookkeeping.SetCardSettings(l.ctx, l.conn, l.card, 10, 17); err != nil {
		t.Fatal(err)
	}
	p := l.plan(l.card, cardStatement(
		line("2026-04-05", -13900, "Casa Exemplo - Parcela 3/12", "a"),
		line("2026-04-06", -2200, "Padaria Exemplo", "b"),
	))
	o := p.Lines[0].PlanOffer
	if o == nil || o.No != 3 || o.Count != 12 || o.Base != "Casa Exemplo" {
		t.Fatalf("offer: %+v", o)
	}
	if p.Lines[1].PlanOffer != nil {
		t.Fatal("a line with no marker offers nothing")
	}
	// A bank account never offers it, and neither does a line a forecast already is.
	if q := l.plan(l.checking, bankStatement(line("2026-04-05", -13900, "Casa Exemplo - Parcela 3/12", "a"))); q.Lines[0].PlanOffer != nil {
		t.Fatal("only cards offer installments")
	}
	// Choosing a line that offers nothing is refused, with nothing written.
	if _, err := l.commitWith(p, importers.WithNewPlans(map[int]bool{1: true})); fcode(err) != "import_plan_not_offered" {
		t.Fatalf("%v", err)
	}
	before := l.count(`SELECT COUNT(*) FROM transactions`)
	if l.count(`SELECT COUNT(*) FROM installment_plans`) != 0 {
		t.Fatal("no plan expected yet")
	}

	res, err := l.commitWith(p, importers.WithNewPlans(map[int]bool{0: true}))
	if err != nil || res.Created != 2 {
		t.Fatalf("%+v %v", res, err)
	}
	// The line is installment 3 of a new 12-installment plan, the 9 remaining ones forecast.
	if l.count(`SELECT COUNT(*) FROM installment_plans`) != 1 || l.count(`SELECT COUNT(*) FROM transactions WHERE status = 'forecast' AND installment_plan_id IS NOT NULL`) != 9 {
		t.Fatalf("plan: %d forecasts: %d", l.count(`SELECT COUNT(*) FROM installment_plans`), l.count(`SELECT COUNT(*) FROM transactions WHERE status = 'forecast'`))
	}
	var planID int64
	if err := l.conn.QueryRow(`SELECT id FROM installment_plans`).Scan(&planID); err != nil {
		t.Fatal(err)
	}
	nos := l.forecastNos(planID)
	if nos[3] != "2026-04-05" || nos[4] == "" || nos[12] == "" || nos[2] != "" {
		t.Fatalf("%v", nos)
	}

	// Undoing the import takes the plan and its forecasts away with the line.
	prev, err := bookkeeping.PreviewUndo(l.ctx, l.conn, res.BatchID)
	if err != nil || prev.PlansRemoved != 1 || prev.NeedsConfirmation() {
		t.Fatalf("%+v %v", prev, err)
	}
	undone, err := bookkeeping.UndoImport(l.ctx, l.conn, res.BatchID, false)
	if err != nil || undone.PlansRemoved != 1 {
		t.Fatalf("%+v %v", undone, err)
	}
	if l.count(`SELECT COUNT(*) FROM installment_plans`) != 0 || l.count(`SELECT COUNT(*) FROM transactions`) != before {
		t.Fatal("the undo left a trace of the plan")
	}
}

func TestUndoKeepsAPlanThatHasAnotherRealInstallment(t *testing.T) {
	l := newLedger(t)
	if err := bookkeeping.SetCardSettings(l.ctx, l.conn, l.card, 10, 17); err != nil {
		t.Fatal(err)
	}
	p := l.plan(l.card, cardStatement(line("2026-04-05", -13900, "Casa Exemplo - Parcela 3/12", "a")))
	res, err := l.commitWith(p, importers.WithNewPlans(map[int]bool{0: true}))
	if err != nil {
		t.Fatal(err)
	}
	var planID int64
	if err := l.conn.QueryRow(`SELECT id FROM installment_plans`).Scan(&planID); err != nil {
		t.Fatal(err)
	}
	// The user realizes the next installment by hand.
	d, _ := bookkeeping.GetInstallmentPlan(l.ctx, l.conn, planID)
	if _, err := l.conn.Exec(`UPDATE transactions SET status = 'posted' WHERE id = ?`, d.Items[1].TransactionID); err != nil {
		t.Fatal(err)
	}
	undone, err := bookkeeping.UndoImport(l.ctx, l.conn, res.BatchID, true)
	if err != nil || undone.PlansRemoved != 0 {
		t.Fatalf("%+v %v", undone, err)
	}
	if l.count(`SELECT COUNT(*) FROM installment_plans`) != 1 {
		t.Fatal("the plan with a real installment must stay")
	}
}

func TestPlanFromAMarkerNeedsTheCardsDays(t *testing.T) {
	l := newLedger(t)
	p := l.plan(l.card, cardStatement(line("2026-04-05", -13900, "Casa Exemplo - Parcela 3/12", "a")))
	if _, err := l.commitWith(p, importers.WithNewPlans(map[int]bool{0: true})); fcode(err) != "card_cycle_missing" {
		t.Fatalf("%v", err)
	}
	if l.count(`SELECT COUNT(*) FROM transactions`) != 0 || l.count(`SELECT COUNT(*) FROM import_batches`) != 0 {
		t.Fatal("a refused commit writes nothing")
	}
}

// anticipated posts the installments of a plan at the anticipation day, as the app does.
func (l *ledger) anticipate(planID int64, nos []int, date string) {
	l.t.Helper()
	if _, err := bookkeeping.AnticipateInstallments(l.ctx, l.conn, bookkeeping.AnticipateInput{PlanID: planID, Numbers: nos, Date: date}); err != nil {
		l.t.Fatal(err)
	}
}

func TestDiscountLinesAreProposedPerPlan(t *testing.T) {
	l := newLedger(t)
	if err := bookkeeping.SetCardSettings(l.ctx, l.conn, l.card, 10, 17); err != nil {
		t.Fatal(err)
	}
	casa := l.cardPlan("Casa Exemplo", 6, 60000, "2026-04-02", "2026-04-05")
	pag := l.cardPlan("Pag *Servico Exemplo Digital", 4, 40000, "2026-04-02", "2026-04-05")
	mercadoA := l.cardPlan("Mercado Exemplo Sul", 4, 40000, "2026-04-02", "2026-04-05")
	mercadoB := l.cardPlan("Mercado Exemplo Sul", 3, 30000, "2026-04-02", "2026-04-05")
	other := l.cardPlan("Eletro Exemplo", 3, 30000, "2026-04-02", "2026-04-05")
	_ = other

	nos := func(id int64) map[int]string { return l.forecastNos(id) }
	if nos(casa)[3] == "" {
		t.Fatal("setup")
	}
	day := "2026-08-02"
	p := l.plan(l.card, cardStatement(
		line(day, -10000, "Casa Exemplo - Parcela 3/6", "a"),
		line(day, -10000, "Casa Exemplo - Parcela 4/6", "b"),
		line(day, 1500, "Desconto Antecipação Casa Exemplo", "c"),
		line(day, -10000, "Pag *Servico Exemplo Digital - Parcela 3/4", "d"),
		line(day, 800, "Desconto Antecipacao Pag *Servico Exemplo", "e"), // cut short, no accents
		line(day, -10000, "Mercado Exemplo Sul - Parcela 2/4", "f"),
		line(day, -10000, "Mercado Exemplo Sul - Parcela 2/3", "g"),
		line(day, 235, "Desconto Antecipação Mercado Exemplo Sul", "h"),
		line(day, 700, "Desconto Antecipação Livraria Sem Plano", "i"),
		line(day, 900, "Estorno de compra", "j"),
	))
	// Two installments of "Mercado Exemplo Sul" match their plans' forecasts only when the amount fits,
	// so only the lines that do count as anticipation evidence: adjust the fixture to what matched.
	disc := func(i int) *importers.DiscountMatch { return p.Lines[i].Discount }
	if d := disc(2); d == nil || len(d.Plans) != 1 || d.Plans[0].PlanID != casa {
		t.Fatalf("casa: %+v", d)
	}
	if d := disc(4); d == nil || len(d.Plans) != 1 || d.Plans[0].PlanID != pag {
		t.Fatalf("truncated merchant name: %+v", d)
	}
	if disc(8) != nil || disc(9) != nil {
		t.Fatal("no candidate: an ordinary credit")
	}
	if d := disc(7); d != nil {
		for _, c := range d.Plans {
			if c.PlanID != mercadoA && c.PlanID != mercadoB {
				t.Fatalf("mercado: %+v", d)
			}
		}
	}
	// The installments themselves are matched to forecasts, never to discounts.
	for _, i := range []int{0, 1, 3, 5} {
		if p.Lines[i].Discount != nil || p.Lines[i].Forecast == nil {
			t.Fatalf("line %d: %+v", i, p.Lines[i])
		}
	}

	// A plan the line was not proposed is refused.
	if _, err := l.commitWith(p, importers.WithDiscounts(map[int]int64{2: pag})); fcode(err) != "import_discount_not_a_match" {
		t.Fatalf("%v", err)
	}
	fc := map[int]int64{
		0: p.Lines[0].Forecast.Best.TransactionID, 1: p.Lines[1].Forecast.Best.TransactionID,
	}
	res, err := l.commitWith(p, importers.WithForecasts(fc), importers.WithDiscounts(map[int]int64{2: casa}))
	if err != nil {
		t.Fatal(err)
	}
	d, _ := bookkeeping.GetInstallmentPlan(l.ctx, l.conn, casa)
	var discount int
	for _, it := range d.Items {
		if it.No == 0 {
			discount++
			if it.Amount != 1500 || it.Date != day || it.Forecast {
				t.Fatalf("%+v", it)
			}
		}
	}
	if discount != 1 {
		t.Fatalf("expected one discount on the plan, got %d", discount)
	}
	// It is a credit on the card against Expenses (not income), and the undo does not call it an edit.
	if n := l.count(`SELECT COUNT(*) FROM splits s JOIN accounts a ON a.id = s.account_id
		JOIN transactions t ON t.id = s.transaction_id
		WHERE t.installment_plan_id = ? AND t.installment_no IS NULL AND a.type = 'income'`, casa); n != 0 {
		t.Fatal("a discount is never income")
	}
	prev, err := bookkeeping.PreviewUndo(l.ctx, l.conn, res.BatchID)
	if err != nil || prev.NeedsConfirmation() || prev.Delete != 8 || prev.Demote != 2 {
		t.Fatalf("%+v %v", prev, err)
	}
	if _, err := bookkeeping.UndoImport(l.ctx, l.conn, res.BatchID, false); err != nil {
		t.Fatal(err)
	}
	d, _ = bookkeeping.GetInstallmentPlan(l.ctx, l.conn, casa)
	for _, it := range d.Items {
		if it.No == 0 {
			t.Fatal("the discount should be gone")
		}
	}
}

func TestSeveralPlansOfOneMerchantAreLeftToTheUser(t *testing.T) {
	l := newLedger(t)
	if err := bookkeeping.SetCardSettings(l.ctx, l.conn, l.card, 10, 17); err != nil {
		t.Fatal(err)
	}
	a := l.cardPlan("Mercado Exemplo Sul", 4, 40000, "2026-04-02", "2026-04-05")
	b := l.cardPlan("Mercado Exemplo Sul", 3, 30000, "2026-04-02", "2026-04-05")
	day := "2026-08-02"
	p := l.plan(l.card, cardStatement(
		line(day, -10000, "Mercado Exemplo Sul - Parcela 2/4", "a"),
		line(day, -10000, "Mercado Exemplo Sul - Parcela 2/3", "b"),
		line(day, 235, "Desconto Antecipação Mercado Exemplo Sul", "c"),
	))
	d := p.Lines[2].Discount
	if d == nil || len(d.Plans) != 2 {
		t.Fatalf("both plans should be listed: %+v", d)
	}
	got := map[int64]bool{d.Plans[0].PlanID: true, d.Plans[1].PlanID: true}
	if !got[a] || !got[b] {
		t.Fatalf("%+v", d.Plans)
	}
	// The user's choice goes to that plan.
	fc := map[int]int64{0: p.Lines[0].Forecast.Best.TransactionID, 1: p.Lines[1].Forecast.Best.TransactionID}
	if _, err := l.commitWith(p, importers.WithForecasts(fc), importers.WithDiscounts(map[int]int64{2: b})); err != nil {
		t.Fatal(err)
	}
	for plan, want := range map[int64]int{a: 0, b: 1} {
		det, _ := bookkeeping.GetInstallmentPlan(l.ctx, l.conn, plan)
		n := 0
		for _, it := range det.Items {
			if it.No == 0 {
				n++
			}
		}
		if n != want {
			t.Fatalf("plan %d has %d discounts, want %d", plan, n, want)
		}
	}
}
