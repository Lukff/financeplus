package bookkeeping_test

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/db"
	"financeplus/internal/errs"
	"financeplus/internal/schedule"
	"financeplus/internal/schedule/businessday"
)

type schedFixture struct {
	t       *testing.T
	conn    *sql.DB
	bank    int64
	expense int64
	income  int64
}

func newSchedFixture(t *testing.T) *schedFixture {
	t.Helper()
	ctx := context.Background()
	conn, err := db.Create(ctx, filepath.Join(t.TempDir(), "ledger.db"), "Test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	f := &schedFixture{t: t, conn: conn}
	if f.bank, err = bookkeeping.CreateAccount(ctx, conn, bookkeeping.NewAccount{Name: "Banco", Kind: bookkeeping.KindChecking, GroupName: "Bancos"}); err != nil {
		t.Fatal(err)
	}
	if f.expense, err = db.RootAccountID(ctx, conn, "expense"); err != nil {
		t.Fatal(err)
	}
	if f.income, err = db.RootAccountID(ctx, conn, "income"); err != nil {
		t.Fatal(err)
	}
	return f
}

func rule(t *testing.T, text string) schedule.Rule {
	t.Helper()
	r, err := schedule.ParseRule(text)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func (f *schedFixture) rent(today string, adjust businessday.Mode) bookkeeping.ScheduleInput {
	return bookkeeping.ScheduleInput{
		Name: "Aluguel", Kind: bookkeeping.EntryExpense, FromID: f.bank, ToID: f.expense,
		AmountState: bookkeeping.AmountFixed, Amount: 150000, Rule: rule(f.t, "5 *"), Adjust: adjust, Today: today,
		Payee: &bookkeeping.PayeeRef{Name: "Imobiliária Exemplo"},
	}
}

func (f *schedFixture) create(in bookkeeping.ScheduleInput) int64 {
	f.t.Helper()
	id, err := bookkeeping.CreateSchedule(context.Background(), f.conn, in)
	if err != nil {
		f.t.Fatal(err)
	}
	return id
}

func (f *schedFixture) occurrences(id int64) []db.Occurrence {
	f.t.Helper()
	o, err := db.ListOccurrences(context.Background(), f.conn, id)
	if err != nil {
		f.t.Fatal(err)
	}
	return o
}

func (f *schedFixture) integrity() {
	f.t.Helper()
	issues, err := bookkeeping.CheckIntegrity(context.Background(), f.conn)
	if err != nil || len(issues) != 0 {
		f.t.Fatalf("integrity: %+v %v", issues, err)
	}
}

func (f *schedFixture) balance(account int64) int64 {
	f.t.Helper()
	var b int64
	if err := f.conn.QueryRow(`SELECT COALESCE(SUM(s.amount),0) FROM splits s JOIN transactions t ON t.id = s.transaction_id
		WHERE s.account_id = ? AND t.status = 'posted'`, account).Scan(&b); err != nil {
		f.t.Fatal(err)
	}
	return b
}

func errCode(err error) string {
	var e *errs.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

func TestCreateGeneratesTwelveMonthsAdjustedToBusinessDays(t *testing.T) {
	f := newSchedFixture(t)
	id := f.create(f.rent("2026-04-05", businessday.Next))
	occ := f.occurrences(id)
	// April 5th 2026 to April 5th 2027 inclusive: 13 occurrences, all forecast.
	if len(occ) != 13 {
		t.Fatalf("got %d occurrences", len(occ))
	}
	got := map[string]string{}
	for _, o := range occ {
		if !o.Forecast || o.Amount != 150000 {
			t.Errorf("occurrence %+v", o)
		}
		got[o.Nominal] = o.Date
	}
	// The nominal date stays; the date moves to the next business day: Sunday 04-05 -> Monday 04-06,
	// Sunday 07-05 -> Monday 07-06, Friday 06-05 stays.
	for nominal, want := range map[string]string{
		"2026-04-05": "2026-04-06", "2026-06-05": "2026-06-05", "2026-07-05": "2026-07-06", "2027-01-05": "2027-01-05",
	} {
		if got[nominal] != want {
			t.Errorf("nominal %s landed on %s, want %s", nominal, got[nominal], want)
		}
	}
	// Forecasts are out of every balance, and the ledger is sound.
	if f.balance(f.bank) != 0 {
		t.Fatalf("a forecast moved the balance: %d", f.balance(f.bank))
	}
	f.integrity()
}

func TestAScheduleStartedInThePastDoesNotFloodTheListWithOverdueEntries(t *testing.T) {
	f := newSchedFixture(t)
	in := f.rent("2026-04-05", businessday.None)
	in.Rule.Start = "2025-01-05" // the rent has run for a year already
	id := f.create(in)
	for _, o := range f.occurrences(id) {
		if o.Nominal < "2026-04-05" {
			t.Fatalf("an occurrence from the past was generated: %+v", o)
		}
	}
}

func TestTopUpIsIdempotentAndExtendsTheHorizon(t *testing.T) {
	f := newSchedFixture(t)
	ctx := context.Background()
	id := f.create(f.rent("2026-04-05", businessday.None))
	before := f.counter()
	n, err := bookkeeping.TopUpSchedules(ctx, f.conn, "2026-04-05")
	if err != nil || n != 0 || f.counter() != before {
		t.Fatalf("same day: %d %v (counter %d -> %d)", n, err, before, f.counter())
	}
	// Two months later the horizon moved: May 5th and June 5th of 2027 appear, nothing is duplicated.
	n, err = bookkeeping.TopUpSchedules(ctx, f.conn, "2026-06-10")
	if err != nil || n != 1 {
		t.Fatalf("later: %d %v", n, err)
	}
	occ := f.occurrences(id)
	seen := map[string]int{}
	for _, o := range occ {
		seen[o.Nominal]++
	}
	for nominal, c := range seen {
		if c != 1 {
			t.Errorf("%s generated %d times", nominal, c)
		}
	}
	if len(occ) != 15 || seen["2027-06-05"] != 1 {
		t.Fatalf("occurrences after the top-up: %d", len(occ))
	}
	f.integrity()
}

func (f *schedFixture) counter() int64 {
	f.t.Helper()
	n, err := db.ChangeCounter(context.Background(), f.conn)
	if err != nil {
		f.t.Fatal(err)
	}
	return n
}

func TestRealizeKeepsTheLinkAndTakesTheRealAmount(t *testing.T) {
	f := newSchedFixture(t)
	ctx := context.Background()
	id := f.create(f.rent("2026-04-05", businessday.None))
	first := f.occurrences(id)[0]
	if err := bookkeeping.RealizeForecast(ctx, f.conn, bookkeeping.RealizeInput{TransactionID: first.TransactionID, Date: "2026-04-07", Amount: 152500}); err != nil {
		t.Fatal(err)
	}
	occ := f.occurrences(id)[0]
	if occ.Forecast || occ.Date != "2026-04-07" || occ.Amount != 152500 || occ.Nominal != "2026-04-05" {
		t.Fatalf("realized: %+v", occ)
	}
	if f.balance(f.bank) != -152500 {
		t.Fatalf("bank balance %d", f.balance(f.bank))
	}
	f.integrity()
	// Realizing again, or something that is not a forecast, is refused.
	if err := bookkeeping.RealizeForecast(ctx, f.conn, bookkeeping.RealizeInput{TransactionID: first.TransactionID, Date: "2026-04-07", Amount: 1}); errCode(err) != "forecast_not_found" {
		t.Fatalf("twice: %v", err)
	}
	// A top-up does not generate the realized occurrence again.
	if _, err := bookkeeping.TopUpSchedules(ctx, f.conn, "2026-06-10"); err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, o := range f.occurrences(id) {
		if o.Nominal == "2026-04-05" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("nominal 2026-04-05 has %d transactions", count)
	}
}

func TestUnknownAndEstimatedAmounts(t *testing.T) {
	f := newSchedFixture(t)
	ctx := context.Background()
	in := f.rent("2026-04-05", businessday.None)
	in.Name, in.Rule = "Luz", rule(t, "10 *")
	in.AmountState, in.Amount = bookkeeping.AmountUnknown, 0
	id := f.create(in)
	var nulls int
	if err := f.conn.QueryRow(`SELECT COUNT(*) FROM splits s JOIN transactions t ON t.id = s.transaction_id WHERE t.schedule_id = ? AND s.amount IS NULL`, id).Scan(&nulls); err != nil || nulls != 24 {
		t.Fatalf("splits without an amount: %d %v", nulls, err)
	}
	f.integrity()

	// No estimate until something is realized; then the average of the last three.
	if _, ok, err := bookkeeping.ScheduleEstimate(ctx, f.conn, id); err != nil || ok {
		t.Fatalf("estimate before: %v %v", ok, err)
	}
	for i, amount := range []int64{10000, 12000, 14000, 16000} {
		o := f.occurrences(id)[i]
		if err := bookkeeping.RealizeForecast(ctx, f.conn, bookkeeping.RealizeInput{TransactionID: o.TransactionID, Date: o.Date, Amount: amount}); err != nil {
			t.Fatal(err)
		}
	}
	avg, ok, err := bookkeeping.ScheduleEstimate(ctx, f.conn, id)
	if err != nil || !ok || avg != 14000 {
		t.Fatalf("estimate: %d %v %v", avg, ok, err)
	}
	f.integrity()

	// An estimated amount is flagged until the real one arrives.
	est := f.rent("2026-04-05", businessday.None)
	est.Name, est.AmountState = "Água", bookkeeping.AmountEstimated
	estID := f.create(est)
	var flagged int
	_ = f.conn.QueryRow(`SELECT COUNT(*) FROM splits s JOIN transactions t ON t.id = s.transaction_id WHERE t.schedule_id = ? AND s.amount_estimated = 1`, estID).Scan(&flagged)
	if flagged != 26 {
		t.Fatalf("estimated splits: %d", flagged)
	}
	first := f.occurrences(estID)[0]
	if err := bookkeeping.RealizeForecast(ctx, f.conn, bookkeeping.RealizeInput{TransactionID: first.TransactionID, Date: first.Date, Amount: 9000}); err != nil {
		t.Fatal(err)
	}
	_ = f.conn.QueryRow(`SELECT COUNT(*) FROM splits WHERE transaction_id = ? AND amount_estimated = 1`, first.TransactionID).Scan(&flagged)
	if flagged != 0 {
		t.Fatal("a realized occurrence is no longer an estimate")
	}
}

func TestSkipSurvivesRegenerationAndDeleteDoesNot(t *testing.T) {
	f := newSchedFixture(t)
	ctx := context.Background()
	id := f.create(f.rent("2026-04-05", businessday.None))
	occ := f.occurrences(id)
	skipped, deleted := occ[1], occ[2]
	if err := bookkeeping.SkipOccurrence(ctx, f.conn, skipped.TransactionID); err != nil {
		t.Fatal(err)
	}
	if err := bookkeeping.DeleteOccurrence(ctx, f.conn, deleted.TransactionID); err != nil {
		t.Fatal(err)
	}
	if len(f.occurrences(id)) != 11 {
		t.Fatalf("after skip and delete: %d", len(f.occurrences(id)))
	}
	// Editing the schedule regenerates: the deleted one comes back, the skipped one stays away.
	in := f.rent("2026-04-05", businessday.None)
	in.Amount = 160000
	if err := bookkeeping.UpdateSchedule(ctx, f.conn, id, in, bookkeeping.ScopeNext); err != nil {
		t.Fatal(err)
	}
	have := map[string]int64{}
	for _, o := range f.occurrences(id) {
		have[o.Nominal] = o.Amount
	}
	if _, ok := have[skipped.Nominal]; ok {
		t.Errorf("the skipped occurrence %s came back", skipped.Nominal)
	}
	if have[deleted.Nominal] != 160000 || len(have) != 12 {
		t.Errorf("regenerated: %v", have)
	}
	f.integrity()
}

func TestEditScopeNextLeavesOverdueAlone(t *testing.T) {
	f := newSchedFixture(t)
	ctx := context.Background()
	id := f.create(f.rent("2026-04-05", businessday.None))
	// A month later nothing was realized: April 5th is overdue.
	in := f.rent("2026-05-10", businessday.None)
	in.Amount = 170000
	if err := bookkeeping.UpdateSchedule(ctx, f.conn, id, in, bookkeeping.ScopeNext); err != nil {
		t.Fatal(err)
	}
	amounts := map[string]int64{}
	for _, o := range f.occurrences(id) {
		amounts[o.Nominal] = o.Amount
	}
	if amounts["2026-04-05"] != 150000 || amounts["2026-05-05"] != 150000 || amounts["2026-06-05"] != 170000 {
		t.Fatalf("scope next: %v", amounts)
	}
	// The same edit with scope all also rewrites the overdue ones.
	if err := bookkeeping.UpdateSchedule(ctx, f.conn, id, in, bookkeeping.ScopeAll); err != nil {
		t.Fatal(err)
	}
	amounts = map[string]int64{}
	for _, o := range f.occurrences(id) {
		amounts[o.Nominal] = o.Amount
	}
	if amounts["2026-04-05"] != 170000 || amounts["2026-05-05"] != 170000 {
		t.Fatalf("scope all: %v", amounts)
	}
	f.integrity()
}

func TestRealizedOccurrencesAreNeverTouchedByAnEdit(t *testing.T) {
	f := newSchedFixture(t)
	ctx := context.Background()
	id := f.create(f.rent("2026-04-05", businessday.None))
	first := f.occurrences(id)[0]
	if err := bookkeeping.RealizeForecast(ctx, f.conn, bookkeeping.RealizeInput{TransactionID: first.TransactionID, Date: "2026-04-05", Amount: 150000}); err != nil {
		t.Fatal(err)
	}
	in := f.rent("2026-04-20", businessday.None)
	in.Amount = 999
	if err := bookkeeping.UpdateSchedule(ctx, f.conn, id, in, bookkeeping.ScopeAll); err != nil {
		t.Fatal(err)
	}
	if got := f.occurrences(id)[0]; got.Forecast || got.Amount != 150000 {
		t.Fatalf("the realized one changed: %+v", got)
	}
	if f.balance(f.bank) != -150000 {
		t.Fatalf("bank %d", f.balance(f.bank))
	}
	f.integrity()
}

func TestPauseRemovesTheFutureAndResumeBringsItBack(t *testing.T) {
	f := newSchedFixture(t)
	ctx := context.Background()
	id := f.create(f.rent("2026-04-05", businessday.None))
	if err := bookkeeping.SetSchedulePaused(ctx, f.conn, id, true, "2026-04-05"); err != nil {
		t.Fatal(err)
	}
	if n := len(f.occurrences(id)); n != 0 {
		t.Fatalf("paused, %d left", n)
	}
	// While paused nothing is generated.
	if n, _ := bookkeeping.TopUpSchedules(ctx, f.conn, "2026-09-01"); n != 0 || len(f.occurrences(id)) != 0 {
		t.Fatalf("top-up of a paused schedule: %d", n)
	}
	if err := bookkeeping.SetSchedulePaused(ctx, f.conn, id, false, "2026-09-01"); err != nil {
		t.Fatal(err)
	}
	occ := f.occurrences(id)
	if len(occ) == 0 || occ[0].Nominal != "2026-09-05" {
		t.Fatalf("resumed: %+v", occ)
	}
	f.integrity()
}

func TestDeleteScheduleKeepsWhatWasRealized(t *testing.T) {
	f := newSchedFixture(t)
	ctx := context.Background()
	id := f.create(f.rent("2026-04-05", businessday.None))
	first := f.occurrences(id)[0]
	if err := bookkeeping.RealizeForecast(ctx, f.conn, bookkeeping.RealizeInput{TransactionID: first.TransactionID, Date: "2026-04-05", Amount: 150000}); err != nil {
		t.Fatal(err)
	}
	if err := bookkeeping.DeleteSchedule(ctx, f.conn, id); err != nil {
		t.Fatal(err)
	}
	var forecasts, posted, linked int
	_ = f.conn.QueryRow(`SELECT COUNT(*) FROM transactions WHERE status = 'forecast'`).Scan(&forecasts)
	_ = f.conn.QueryRow(`SELECT COUNT(*) FROM transactions WHERE status = 'posted'`).Scan(&posted)
	_ = f.conn.QueryRow(`SELECT COUNT(*) FROM transactions WHERE schedule_id IS NOT NULL`).Scan(&linked)
	if forecasts != 0 || posted != 1 || linked != 0 {
		t.Fatalf("forecasts %d posted %d linked %d", forecasts, posted, linked)
	}
	if err := bookkeeping.DeleteSchedule(ctx, f.conn, id); errCode(err) != "schedule_not_found" {
		t.Fatalf("twice: %v", err)
	}
	f.integrity()
}

func TestUpdateOneOccurrence(t *testing.T) {
	f := newSchedFixture(t)
	ctx := context.Background()
	tag, err := bookkeeping.CreateTag(ctx, f.conn, bookkeeping.NewTag{Name: "moradia"})
	if err != nil {
		t.Fatal(err)
	}
	id := f.create(f.rent("2026-04-05", businessday.None))
	occ := f.occurrences(id)
	amount := int64(155000)
	tags := []int64{tag}
	if err := bookkeeping.UpdateOccurrence(ctx, f.conn, bookkeeping.UpdateOccurrenceInput{
		TransactionID: occ[1].TransactionID, Date: "2026-05-12", Amount: &amount, TagIDs: &tags,
	}); err != nil {
		t.Fatal(err)
	}
	got := f.occurrences(id)
	if got[1].Date != "2026-05-12" || got[1].Amount != 155000 || got[0].Amount != 150000 || got[2].Amount != 150000 {
		t.Fatalf("only the second one changes: %+v", got[:3])
	}
	splits, _ := db.ListTransactionSplits(ctx, f.conn, occ[1].TransactionID)
	if ids, _ := db.SplitTagIDs(ctx, f.conn, splits[0].ID); len(ids) != 1 || ids[0] != tag {
		t.Fatalf("tags: %v", ids)
	}
	bad := int64(0)
	if err := bookkeeping.UpdateOccurrence(ctx, f.conn, bookkeeping.UpdateOccurrenceInput{TransactionID: occ[1].TransactionID, Amount: &bad}); errCode(err) != "amount_not_positive" {
		t.Fatalf("zero amount: %v", err)
	}
	f.integrity()
}

func TestScheduleRefusals(t *testing.T) {
	f := newSchedFixture(t)
	ctx := context.Background()
	try := func(name string, mut func(*bookkeeping.ScheduleInput), want string) {
		t.Helper()
		in := f.rent("2026-04-05", businessday.None)
		mut(&in)
		if _, err := bookkeeping.CreateSchedule(ctx, f.conn, in); errCode(err) != want {
			t.Errorf("%s: got %v, want %s", name, err, want)
		}
	}
	try("empty name", func(in *bookkeeping.ScheduleInput) { in.Name = "  " }, "schedule_name_invalid")
	try("zero fixed amount", func(in *bookkeeping.ScheduleInput) { in.Amount = 0 }, "schedule_amount_invalid")
	try("unknown with an amount", func(in *bookkeeping.ScheduleInput) { in.AmountState = bookkeeping.AmountUnknown }, "schedule_amount_invalid")
	try("unknown state", func(in *bookkeeping.ScheduleInput) { in.AmountState = "maybe" }, "schedule_amount_invalid")
	try("bad adjust", func(in *bookkeeping.ScheduleInput) { in.Adjust = "sideways" }, "rule_invalid")
	try("bad rule", func(in *bookkeeping.ScheduleInput) { in.Rule = schedule.Rule{} }, "rule_invalid")
	try("the expense must go to an expense account", func(in *bookkeeping.ScheduleInput) { in.ToID = f.bank }, "entry_account_type")
	savings, err := bookkeeping.CreateAccount(ctx, f.conn, bookkeeping.NewAccount{Name: "Poupança", Kind: bookkeeping.KindSavings})
	if err != nil {
		t.Fatal(err)
	}
	try("tags on a transfer", func(in *bookkeeping.ScheduleInput) {
		in.Kind, in.ToID, in.TagIDs = bookkeeping.EntryTransfer, savings, []int64{1}
	}, "entry_tags_not_allowed")
	try("bad date", func(in *bookkeeping.ScheduleInput) { in.Today = "05/04/2026" }, "invalid_date")
	var n int
	_ = f.conn.QueryRow(`SELECT COUNT(*) FROM scheduled_transactions`).Scan(&n)
	if n != 0 {
		t.Fatalf("a refusal left %d schedules", n)
	}
	// A posted transaction is not a forecast occurrence.
	posted, err := bookkeeping.PostEntry(ctx, f.conn, bookkeeping.EntryInput{Kind: bookkeeping.EntryExpense, Amount: 100, FromID: f.bank, Date: "2026-04-01", Description: "x"})
	if err != nil {
		t.Fatal(err)
	}
	if err := bookkeeping.SkipOccurrence(ctx, f.conn, posted); errCode(err) != "forecast_not_found" {
		t.Fatalf("skip a posted one: %v", err)
	}
	if err := bookkeeping.RealizeForecast(ctx, f.conn, bookkeeping.RealizeInput{TransactionID: posted, Date: "2026-04-01", Amount: 1}); errCode(err) != "forecast_not_found" {
		t.Fatalf("realize a posted one: %v", err)
	}
	f.integrity()
}

func TestSummaryAndDueLists(t *testing.T) {
	f := newSchedFixture(t)
	ctx := context.Background()
	id := f.create(f.rent("2026-04-05", businessday.None))
	// On May 12th: April 5th and May 5th are overdue, June 5th is the next one.
	sums, err := bookkeeping.ListSchedules(ctx, f.conn, "2026-05-12")
	if err != nil || len(sums) != 1 {
		t.Fatalf("%+v %v", sums, err)
	}
	if sums[0].Schedule.ID != id || sums[0].Overdue != 2 || sums[0].NextDate != "2026-06-05" {
		t.Fatalf("summary: %+v", sums[0])
	}
	due, err := bookkeeping.DueForecasts(ctx, f.conn, "2026-05-12", 30)
	if err != nil {
		t.Fatal(err)
	}
	// Overdue (04-05, 05-05) plus what falls in the next 30 days (06-05 is 24 days ahead).
	if len(due) != 3 || due[0].Date != "2026-04-05" || due[2].Date != "2026-06-05" {
		t.Fatalf("due: %+v", due)
	}
}

func TestPreviewOccurrences(t *testing.T) {
	f := newSchedFixture(t)
	ctx := context.Background()
	got, err := bookkeeping.PreviewOccurrences(ctx, f.conn, rule(t, "5 *"), businessday.Next, "2026-04-05", 4)
	if err != nil {
		t.Fatal(err)
	}
	want := [][2]string{{"2026-04-05", "2026-04-06"}, {"2026-05-05", "2026-05-05"}, {"2026-06-05", "2026-06-05"}, {"2026-07-05", "2026-07-06"}}
	if len(got) != 4 {
		t.Fatalf("%+v", got)
	}
	for i, w := range want {
		if got[i].Nominal != w[0] || got[i].Date != w[1] {
			t.Errorf("%d: %+v, want %v", i, got[i], w)
		}
	}
	// A sparse rule still finds its dates (a leap day).
	leap, err := bookkeeping.PreviewOccurrences(ctx, f.conn, rule(t, "29 2"), businessday.None, "2026-04-05", 2)
	if err != nil || len(leap) != 2 || leap[0].Nominal != "2028-02-29" || leap[1].Nominal != "2032-02-29" {
		t.Fatalf("leap: %+v %v", leap, err)
	}
	// Nothing was written.
	var n int
	_ = f.conn.QueryRow(`SELECT COUNT(*) FROM scheduled_transactions`).Scan(&n)
	if n != 0 {
		t.Fatal("a preview wrote")
	}
}

func TestACardAccountCanBeTheSourceOfASubscription(t *testing.T) {
	f := newSchedFixture(t)
	ctx := context.Background()
	card, err := bookkeeping.CreateAccount(ctx, f.conn, bookkeeping.NewAccount{
		Name: "Cartão", Kind: bookkeeping.KindCreditCard, GroupName: "Cartões", ClosingDay: 10, DueDay: 17,
	})
	if err != nil {
		t.Fatal(err)
	}
	in := f.rent("2026-04-05", businessday.None)
	in.Name, in.FromID, in.Amount, in.Rule = "Streaming", card, 3990, rule(t, "12 *")
	id := f.create(in)
	if len(f.occurrences(id)) != 12 {
		t.Fatalf("%d occurrences", len(f.occurrences(id)))
	}
	f.integrity()
}

func (f *schedFixture) spend(amount int64, date, desc, payee string) int64 {
	f.t.Helper()
	in := bookkeeping.EntryInput{Kind: bookkeeping.EntryExpense, Amount: amount, FromID: f.bank, Date: date, Description: desc}
	if payee != "" {
		in.Payee = &bookkeeping.PayeeRef{Name: payee}
	}
	id, err := bookkeeping.PostEntry(context.Background(), f.conn, in)
	if err != nil {
		f.t.Fatal(err)
	}
	return id
}

func TestDetectCreateFromSuggestionAndDismiss(t *testing.T) {
	f := newSchedFixture(t)
	ctx := context.Background()
	var ids []int64
	for _, d := range []string{"2026-01-12", "2026-02-12", "2026-03-12", "2026-04-12"} {
		ids = append(ids, f.spend(3990, d, "Streaming Exemplo", "Streaming Exemplo"))
	}
	f.spend(1500, "2026-03-20", "Café", "Cafeteria")
	f.spend(1700, "2026-04-02", "Café", "Cafeteria")

	got, err := bookkeeping.DetectSchedules(ctx, f.conn, "2026-04-20")
	if err != nil || len(got) != 1 {
		t.Fatalf("%+v %v", got, err)
	}
	s := got[0]
	if s.Rule.String() != "12 *" || s.Amount != 3990 || s.Next != "2026-05-12" || len(s.TransactionIDs) != 4 || s.FromID != f.bank {
		t.Fatalf("%+v", s)
	}

	// Dismissing hides it (and is reversible).
	if err := bookkeeping.DismissSuggestion(ctx, f.conn, s.Key, "Streaming Exemplo"); err != nil {
		t.Fatal(err)
	}
	if got, _ := bookkeeping.DetectSchedules(ctx, f.conn, "2026-04-20"); len(got) != 0 {
		t.Fatalf("dismissed came back: %+v", got)
	}
	dismissed, _ := bookkeeping.DismissedSuggestions(ctx, f.conn)
	if len(dismissed) != 1 || dismissed[0].Key != s.Key || dismissed[0].Label != "Streaming Exemplo" {
		t.Fatalf("dismissed: %+v", dismissed)
	}
	if err := bookkeeping.RestoreSuggestion(ctx, f.conn, s.Key); err != nil {
		t.Fatal(err)
	}
	if err := bookkeeping.RestoreSuggestion(ctx, f.conn, s.Key); errCode(err) != "suggestion_not_dismissed" {
		t.Fatalf("restore twice: %v", err)
	}
	if got, _ := bookkeeping.DetectSchedules(ctx, f.conn, "2026-04-20"); len(got) != 1 {
		t.Fatalf("restored: %+v", got)
	}

	// Creating the schedule from it links the past occurrences without moving any money, and the
	// suggestion is gone.
	before := f.balance(f.bank)
	in := bookkeeping.ScheduleInput{
		Name: "Streaming", Kind: bookkeeping.EntryKind(s.Kind), FromID: s.FromID, ToID: s.ToID, AmountState: s.AmountState, Amount: s.Amount,
		Payee: &bookkeeping.PayeeRef{Name: "Streaming Exemplo"}, Rule: s.Rule, Adjust: "none", Today: "2026-04-20",
	}
	in.Rule.Start = s.Next
	id, linked, err := bookkeeping.CreateScheduleFromSuggestion(ctx, f.conn, in, s.TransactionIDs)
	if err != nil || linked != 4 {
		t.Fatalf("create: %d %d %v", id, linked, err)
	}
	if f.balance(f.bank) != before {
		t.Fatal("linking moved money")
	}
	var linkedRows int
	_ = f.conn.QueryRow(`SELECT COUNT(*) FROM transactions WHERE schedule_id = ? AND status = 'posted'`, id).Scan(&linkedRows)
	if linkedRows != 4 {
		t.Fatalf("linked: %d", linkedRows)
	}
	if got, _ := bookkeeping.DetectSchedules(ctx, f.conn, "2026-04-20"); len(got) != 0 {
		t.Fatalf("a covered series is suggested again: %+v", got)
	}
	// The generated forecasts start after the last occurrence: nothing duplicates the linked dates.
	for _, o := range f.occurrences(id) {
		if o.Forecast && o.Nominal <= "2026-04-12" {
			t.Fatalf("a forecast on an occurrence that already happened: %+v", o)
		}
	}
	_ = ids
	f.integrity()
}

func TestTheRegisterNamesAndFiltersTheScheduleOfAnEntry(t *testing.T) {
	f := newSchedFixture(t)
	ctx := context.Background()
	id := f.create(f.rent("2026-04-05", businessday.None))
	first := f.occurrences(id)[0]
	if err := bookkeeping.RealizeForecast(ctx, f.conn, bookkeeping.RealizeInput{TransactionID: first.TransactionID, Date: "2026-04-05", Amount: 150000}); err != nil {
		t.Fatal(err)
	}
	f.spend(4000, "2026-04-06", "Padaria", "")

	page, err := bookkeeping.Register(ctx, f.conn, f.bank, bookkeeping.RegisterQuery{Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	names := map[int64]string{}
	for _, e := range page.Entries {
		names[e.TransactionID] = e.ScheduleName
		if (e.ScheduleID == id) != (e.TransactionID == first.TransactionID) {
			t.Fatalf("schedule id %d on %d", e.ScheduleID, e.TransactionID)
		}
	}
	if names[first.TransactionID] != "Aluguel" || len(page.Entries) != 2 {
		t.Fatalf("names %v", names)
	}

	sid := id
	only, err := bookkeeping.Register(ctx, f.conn, f.bank, bookkeeping.RegisterQuery{Filter: db.RegisterFilter{ScheduleID: &sid}, Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	if only.Total != 1 || only.Entries[0].TransactionID != first.TransactionID {
		t.Fatalf("filtered %+v", only)
	}

	d, err := bookkeeping.GetTransactionDetail(ctx, f.conn, first.TransactionID)
	if err != nil {
		t.Fatal(err)
	}
	if d.ScheduleID != id || d.ScheduleName != "Aluguel" {
		t.Fatalf("detail schedule %d %q", d.ScheduleID, d.ScheduleName)
	}

	if err := bookkeeping.DeleteSchedule(ctx, f.conn, id); err != nil {
		t.Fatal(err)
	}
	after, err := bookkeeping.Register(ctx, f.conn, f.bank, bookkeeping.RegisterQuery{Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	if len(after.Entries) != 2 {
		t.Fatalf("entries after delete %d", len(after.Entries))
	}
	for _, e := range after.Entries {
		if e.ScheduleID != 0 || e.ScheduleName != "" {
			t.Fatalf("link kept after delete: %+v", e)
		}
	}
	f.integrity()
}
