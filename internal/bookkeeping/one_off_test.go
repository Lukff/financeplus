package bookkeeping_test

import (
	"context"
	"testing"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/db"
	"financeplus/internal/schedule/businessday"
)

func (f *schedFixture) oneOff(in bookkeeping.EntryInput) int64 {
	f.t.Helper()
	in.Forecast = true
	id, err := bookkeeping.PostEntry(context.Background(), f.conn, in)
	if err != nil {
		f.t.Fatal(err)
	}
	return id
}

// splitAmounts returns the amount (nil while unknown) and estimated flag of each split, by account.
func (f *schedFixture) splitAmounts(tx int64) map[int64]struct {
	amount    *int64
	estimated bool
} {
	f.t.Helper()
	rows, err := f.conn.Query(`SELECT account_id, amount, amount_estimated FROM splits WHERE transaction_id = ?`, tx)
	if err != nil {
		f.t.Fatal(err)
	}
	defer rows.Close()
	out := map[int64]struct {
		amount    *int64
		estimated bool
	}{}
	for rows.Next() {
		var (
			acc int64
			amt *int64
			est bool
		)
		if err := rows.Scan(&acc, &amt, &est); err != nil {
			f.t.Fatal(err)
		}
		out[acc] = struct {
			amount    *int64
			estimated bool
		}{amt, est}
	}
	return out
}

func (f *schedFixture) txStatus(tx int64) (status string, date string, scheduleID *int64) {
	f.t.Helper()
	if err := f.conn.QueryRow(`SELECT status, date, schedule_id FROM transactions WHERE id = ?`, tx).Scan(&status, &date, &scheduleID); err != nil {
		f.t.Fatal(err)
	}
	return
}

func TestOneOffForecastsAreWrittenWithEachKindOfAmount(t *testing.T) {
	f := newSchedFixture(t)
	ctx := context.Background()
	savings, err := bookkeeping.CreateAccount(ctx, f.conn, bookkeeping.NewAccount{Name: "Poupança", Kind: bookkeeping.KindSavings, GroupName: "Bancos"})
	if err != nil {
		t.Fatal(err)
	}
	party, err := bookkeeping.CreateTag(ctx, f.conn, bookkeeping.NewTag{Name: "festa"})
	if err != nil {
		t.Fatal(err)
	}

	fixed := f.oneOff(bookkeeping.EntryInput{Kind: bookkeeping.EntryExpense, Amount: 60000, FromID: f.bank,
		Date: "2026-12-05", Description: "Decoração", TagIDs: []int64{party}})
	estimated := f.oneOff(bookkeeping.EntryInput{Kind: bookkeeping.EntryExpense, Amount: 250000, FromID: f.bank,
		Date: "2026-12-05", Description: "Buffet", AmountState: bookkeeping.AmountEstimated})
	unknown := f.oneOff(bookkeeping.EntryInput{Kind: bookkeeping.EntryExpense, FromID: f.bank,
		Date: "2026-12-13", Description: "Som", AmountState: bookkeeping.AmountUnknown})
	transfer := f.oneOff(bookkeeping.EntryInput{Kind: bookkeeping.EntryTransfer, Amount: 120000, FromID: f.bank, ToID: savings,
		Date: "2026-12-10", Description: "Guardar"})

	for _, id := range []int64{fixed, estimated, unknown, transfer} {
		if status, _, sched := f.txStatus(id); status != "forecast" || sched != nil {
			t.Fatalf("%d: %s %v", id, status, sched)
		}
	}
	if s := f.splitAmounts(fixed); *s[f.bank].amount != -60000 || *s[f.expense].amount != 60000 || s[f.bank].estimated {
		t.Fatalf("fixed: %+v", s)
	}
	if s := f.splitAmounts(estimated); *s[f.bank].amount != -250000 || !s[f.bank].estimated || !s[f.expense].estimated {
		t.Fatalf("estimated: %+v", s)
	}
	if s := f.splitAmounts(unknown); s[f.bank].amount != nil || s[f.expense].amount != nil {
		t.Fatalf("unknown: %+v", s)
	}
	if s := f.splitAmounts(transfer); *s[savings].amount != 120000 || *s[f.bank].amount != -120000 {
		t.Fatalf("transfer: %+v", s)
	}
	var tagged int
	if err := f.conn.QueryRow(`SELECT COUNT(*) FROM split_tags st JOIN splits s ON s.id = st.split_id
		WHERE s.transaction_id = ? AND s.account_id = ? AND st.tag_id = ?`, fixed, f.expense, party).Scan(&tagged); err != nil || tagged != 1 {
		t.Fatalf("the tag goes on the Expenses split: %d %v", tagged, err)
	}
	// Forecasts never count in balances.
	if f.balance(f.bank) != 0 || f.balance(savings) != 0 {
		t.Fatal("a forecast counted in a balance")
	}
	f.integrity()

	for _, c := range []struct {
		name string
		in   bookkeeping.EntryInput
		code string
	}{
		{"unknown with an amount", bookkeeping.EntryInput{Amount: 100, AmountState: bookkeeping.AmountUnknown}, "forecast_amount_state"},
		{"a state that does not exist", bookkeeping.EntryInput{Amount: 100, AmountState: "maybe"}, "forecast_amount_state"},
		{"fixed without an amount", bookkeeping.EntryInput{AmountState: bookkeeping.AmountFixed}, "amount_not_positive"},
		{"estimated without an amount", bookkeeping.EntryInput{AmountState: bookkeeping.AmountEstimated}, "amount_not_positive"},
	} {
		in := c.in
		in.Kind, in.FromID, in.Date, in.Forecast = bookkeeping.EntryExpense, f.bank, "2026-12-01", true
		if _, err := bookkeeping.PostEntry(ctx, f.conn, in); errCode(err) != c.code {
			t.Errorf("%s: %v", c.name, err)
		}
	}
}

func TestOneOffForecastsTakeTheForecastActions(t *testing.T) {
	f := newSchedFixture(t)
	ctx := context.Background()
	party, err := bookkeeping.CreateTag(ctx, f.conn, bookkeeping.NewTag{Name: "festa"})
	if err != nil {
		t.Fatal(err)
	}
	unknown := f.oneOff(bookkeeping.EntryInput{Kind: bookkeeping.EntryExpense, FromID: f.bank,
		Date: "2026-12-13", Description: "Som", AmountState: bookkeeping.AmountUnknown})

	// Adjusting the amount, date and tags of a one-off: its kind comes from its accounts.
	amount := int64(80000)
	tags := []int64{party}
	if err := bookkeeping.UpdateOccurrence(ctx, f.conn, bookkeeping.UpdateOccurrenceInput{
		TransactionID: unknown, Date: "2026-12-14", Amount: &amount, TagIDs: &tags}); err != nil {
		t.Fatal(err)
	}
	if s := f.splitAmounts(unknown); *s[f.expense].amount != 80000 || s[f.expense].estimated {
		t.Fatalf("adjusted: %+v", s)
	}
	if status, date, _ := f.txStatus(unknown); status != "forecast" || date != "2026-12-14" {
		t.Fatalf("%s %s", status, date)
	}

	// Realizing posts it with the real date and amount.
	if err := bookkeeping.RealizeForecast(ctx, f.conn, bookkeeping.RealizeInput{TransactionID: unknown, Date: "2026-12-15", Amount: 85000}); err != nil {
		t.Fatal(err)
	}
	if status, date, _ := f.txStatus(unknown); status != "posted" || date != "2026-12-15" || f.balance(f.bank) != -85000 {
		t.Fatalf("%s %s %d", status, date, f.balance(f.bank))
	}
	// Once posted it is no longer a forecast.
	if err := bookkeeping.RealizeForecast(ctx, f.conn, bookkeeping.RealizeInput{TransactionID: unknown, Date: "2026-12-15", Amount: 1}); errCode(err) != "forecast_not_found" {
		t.Fatalf("realize twice: %v", err)
	}

	// Skipping and deleting a one-off both remove it; no skip is recorded, there is no rule.
	skipped := f.oneOff(bookkeeping.EntryInput{Kind: bookkeeping.EntryExpense, Amount: 100, FromID: f.bank, Date: "2026-12-20"})
	deleted := f.oneOff(bookkeeping.EntryInput{Kind: bookkeeping.EntryIncome, Amount: 100, ToID: f.bank, Date: "2026-12-21"})
	if err := bookkeeping.SkipOccurrence(ctx, f.conn, skipped); err != nil {
		t.Fatal(err)
	}
	if err := bookkeeping.DeleteOccurrence(ctx, f.conn, deleted); err != nil {
		t.Fatal(err)
	}
	var left, skips int
	if err := f.conn.QueryRow(`SELECT (SELECT COUNT(*) FROM transactions WHERE id IN (?, ?)), (SELECT COUNT(*) FROM scheduled_skips)`,
		skipped, deleted).Scan(&left, &skips); err != nil || left != 0 || skips != 0 {
		t.Fatalf("left %d skips %d %v", left, skips, err)
	}
	f.integrity()
}

func TestEditingAOneOffForecastKeepsItAForecastUntilItHappens(t *testing.T) {
	f := newSchedFixture(t)
	ctx := context.Background()
	id := f.oneOff(bookkeeping.EntryInput{Kind: bookkeeping.EntryExpense, Amount: 250000, FromID: f.bank,
		Date: "2026-12-05", Description: "Buffet", AmountState: bookkeeping.AmountEstimated})

	// Still a forecast: the amount becomes unknown, the date moves.
	if err := bookkeeping.UpdateTransaction(ctx, f.conn, id, bookkeeping.EntryInput{Kind: bookkeeping.EntryExpense, FromID: f.bank,
		Date: "2026-12-06", Description: "Buffet", Forecast: true, AmountState: bookkeeping.AmountUnknown}); err != nil {
		t.Fatal(err)
	}
	if s := f.splitAmounts(id); s[f.bank].amount != nil || s[f.expense].amount != nil {
		t.Fatalf("unknown: %+v", s)
	}
	if status, date, _ := f.txStatus(id); status != "forecast" || date != "2026-12-06" {
		t.Fatalf("%s %s", status, date)
	}
	// Back to an estimate, then posted from the same form with Forecast off.
	if err := bookkeeping.UpdateTransaction(ctx, f.conn, id, bookkeeping.EntryInput{Kind: bookkeeping.EntryExpense, Amount: 240000, FromID: f.bank,
		Date: "2026-12-06", Description: "Buffet", Forecast: true, AmountState: bookkeeping.AmountEstimated}); err != nil {
		t.Fatal(err)
	}
	if s := f.splitAmounts(id); *s[f.expense].amount != 240000 || !s[f.expense].estimated {
		t.Fatalf("estimated: %+v", s)
	}
	if err := bookkeeping.UpdateTransaction(ctx, f.conn, id, bookkeeping.EntryInput{Kind: bookkeeping.EntryExpense, Amount: 239000, FromID: f.bank,
		Date: "2026-12-07", Description: "Buffet"}); err != nil {
		t.Fatal(err)
	}
	if status, date, _ := f.txStatus(id); status != "posted" || date != "2026-12-07" || f.balance(f.bank) != -239000 {
		t.Fatalf("%s %s %d", status, date, f.balance(f.bank))
	}
	if s := f.splitAmounts(id); s[f.expense].estimated {
		t.Fatal("a posted entry kept the estimated flag")
	}
	// A posted entry never turns back into a forecast.
	if err := bookkeeping.UpdateTransaction(ctx, f.conn, id, bookkeeping.EntryInput{Kind: bookkeeping.EntryExpense, Amount: 239000, FromID: f.bank,
		Date: "2026-12-07", Forecast: true}); errCode(err) != "invalid_status" {
		t.Fatalf("posted to forecast: %v", err)
	}
	// A schedule's occurrence is changed through its own actions, not the entry form.
	sched := f.create(f.rent("2026-11-01", businessday.None))
	occ := f.occurrences(sched)[0].TransactionID
	if err := bookkeeping.UpdateTransaction(ctx, f.conn, occ, bookkeeping.EntryInput{Kind: bookkeeping.EntryExpense, Amount: 1, FromID: f.bank,
		Date: "2026-12-05", Forecast: true}); errCode(err) != "transaction_not_simple" {
		t.Fatalf("schedule occurrence: %v", err)
	}
	f.integrity()
}

func TestOneOffForecastsAreUpcomingButNotDueBills(t *testing.T) {
	f := newSchedFixture(t)
	ctx := context.Background()
	savings, err := bookkeeping.CreateAccount(ctx, f.conn, bookkeeping.NewAccount{Name: "Poupança", Kind: bookkeeping.KindSavings, GroupName: "Bancos"})
	if err != nil {
		t.Fatal(err)
	}
	sched := f.create(f.rent("2026-11-01", businessday.None))
	expense := f.oneOff(bookkeeping.EntryInput{Kind: bookkeeping.EntryExpense, Amount: 60000, FromID: f.bank, Date: "2026-11-03", Description: "Decoração"})
	income := f.oneOff(bookkeeping.EntryInput{Kind: bookkeeping.EntryIncome, Amount: 30000, ToID: f.bank, Date: "2026-11-04", Description: "Reembolso"})
	transfer := f.oneOff(bookkeeping.EntryInput{Kind: bookkeeping.EntryTransfer, Amount: 120000, FromID: f.bank, ToID: savings, Date: "2026-11-06", Description: "Guardar"})

	// The Contas fixas due list keeps only the recurring bills.
	bills, err := bookkeeping.DueForecasts(ctx, f.conn, "2026-11-01", 10)
	if err != nil || len(bills) != 1 || bills[0].ScheduleID != sched {
		t.Fatalf("due bills: %+v %v", bills, err)
	}
	due, err := db.ListScheduleForecasts(ctx, f.conn, "2026-11-11")
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[int64]db.ScheduleForecast{}
	for _, d := range due {
		kinds[d.TransactionID] = d
	}
	if kinds[expense].Kind != "expense" || kinds[income].Kind != "income" || kinds[transfer].Kind != "transfer" {
		t.Fatalf("%+v", due)
	}
	if kinds[expense].ScheduleID != 0 || kinds[expense].Amount != 60000 {
		t.Fatalf("%+v", kinds[expense])
	}
	if len(due) != 4 || due[2].ScheduleID != sched {
		t.Fatalf("the rent occurrence of 05/11 is listed too: %+v", due)
	}

	home, err := bookkeeping.HomeUpcoming(ctx, f.conn, "2026-11-01", 10)
	if err != nil {
		t.Fatal(err)
	}
	found := 0
	for _, h := range home {
		if h.TransactionID == expense || h.TransactionID == income || h.TransactionID == transfer {
			found++
		}
	}
	if found != 3 {
		t.Fatalf("home upcoming: %+v", home)
	}
}

func TestOneOffsListsOnlyOneOffsWithTheTagTotals(t *testing.T) {
	f := newSchedFixture(t)
	ctx := context.Background()
	savings, err := bookkeeping.CreateAccount(ctx, f.conn, bookkeeping.NewAccount{Name: "Poupança", Kind: bookkeeping.KindSavings, GroupName: "Bancos"})
	if err != nil {
		t.Fatal(err)
	}
	party, err := bookkeeping.CreateTag(ctx, f.conn, bookkeeping.NewTag{Name: "festa"})
	if err != nil {
		t.Fatal(err)
	}
	food, err := bookkeeping.CreateTag(ctx, f.conn, bookkeeping.NewTag{Name: "comida", ParentID: party})
	if err != nil {
		t.Fatal(err)
	}
	other, err := bookkeeping.CreateTag(ctx, f.conn, bookkeeping.NewTag{Name: "viagem"})
	if err != nil {
		t.Fatal(err)
	}
	f.create(f.rent("2026-11-01", businessday.None)) // schedule forecasts never show here

	decor := f.oneOff(bookkeeping.EntryInput{Kind: bookkeeping.EntryExpense, Amount: 60000, FromID: f.bank,
		Date: "2026-11-20", Description: "Decoração", TagIDs: []int64{party}})
	buffet := f.oneOff(bookkeeping.EntryInput{Kind: bookkeeping.EntryExpense, Amount: 250000, FromID: f.bank,
		Date: "2026-12-05", Description: "Buffet", TagIDs: []int64{food}, AmountState: bookkeeping.AmountEstimated})
	sound := f.oneOff(bookkeeping.EntryInput{Kind: bookkeeping.EntryExpense, FromID: f.bank,
		Date: "2026-12-13", Description: "Som", TagIDs: []int64{party}, AmountState: bookkeeping.AmountUnknown})
	gift := f.oneOff(bookkeeping.EntryInput{Kind: bookkeeping.EntryIncome, Amount: 10000, ToID: f.bank,
		Date: "2026-12-14", Description: "Vaquinha", TagIDs: []int64{party}})
	f.oneOff(bookkeeping.EntryInput{Kind: bookkeeping.EntryExpense, Amount: 99900, FromID: f.bank,
		Date: "2026-12-01", Description: "Passagem", TagIDs: []int64{other}})
	f.oneOff(bookkeeping.EntryInput{Kind: bookkeeping.EntryTransfer, Amount: 120000, FromID: f.bank, ToID: savings,
		Date: "2026-12-02", Description: "Guardar"})
	if _, err := bookkeeping.PostEntry(ctx, f.conn, bookkeeping.EntryInput{Kind: bookkeeping.EntryExpense, Amount: 80000,
		FromID: f.bank, Date: "2026-11-10", Description: "Convites", TagIDs: []int64{food}}); err != nil {
		t.Fatal(err)
	}

	all, err := bookkeeping.ListOneOffs(ctx, f.conn, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(all.Items) != 6 || all.Posted != 0 || all.PostedCount != 0 {
		t.Fatalf("all one-offs, no posted totals without a tag: %+v", all)
	}
	for _, it := range all.Items {
		if it.Kind == "transfer" && it.AccountName != "Banco" {
			t.Fatalf("a transfer shows the account it leaves: %+v", it)
		}
	}

	l, err := bookkeeping.ListOneOffs(ctx, f.conn, party)
	if err != nil {
		t.Fatal(err)
	}
	var ids []int64
	for _, it := range l.Items {
		ids = append(ids, it.TransactionID)
	}
	if len(ids) != 4 || ids[0] != decor || ids[1] != buffet || ids[2] != sound || ids[3] != gift {
		t.Fatalf("the tag and its descendants, oldest first: %v", ids)
	}
	if l.Planned != 60000+250000-10000 || l.Unknown != 1 {
		t.Fatalf("planned %d unknown %d", l.Planned, l.Unknown)
	}
	if l.Posted != 80000 || l.PostedCount != 1 {
		t.Fatalf("posted %d (%d)", l.Posted, l.PostedCount)
	}
	if tags := l.Tags[buffet]; len(tags) != 1 || tags[0].ID != food || l.Items[0].AccountName != "Banco" {
		t.Fatalf("tags %+v item %+v", tags, l.Items[0])
	}
}
