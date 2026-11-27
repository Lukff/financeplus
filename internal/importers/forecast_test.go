package importers_test

import (
	"errors"
	"testing"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/db"
	"financeplus/internal/errs"
	"financeplus/internal/importers"
	"financeplus/internal/schedule"
	"financeplus/internal/schedule/businessday"
)

func fcode(err error) string {
	var e *errs.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

func (l *ledger) schedule(name, state string, amount int64, day, payee string) int64 {
	l.t.Helper()
	r, err := schedule.ParseRule(day + " *")
	if err != nil {
		l.t.Fatal(err)
	}
	in := bookkeeping.ScheduleInput{
		Name: name, Kind: bookkeeping.EntryExpense, FromID: l.checking, AmountState: state, Amount: amount, Rule: r,
		Adjust: businessday.None, Today: "2026-04-01",
	}
	if payee != "" {
		in.Payee = &bookkeeping.PayeeRef{Name: payee}
	}
	id, err := bookkeeping.CreateSchedule(l.ctx, l.conn, in)
	if err != nil {
		l.t.Fatal(err)
	}
	return id
}

func (l *ledger) forecastOf(scheduleID int64, nominal string) int64 {
	l.t.Helper()
	occ, err := db.ListOccurrences(l.ctx, l.conn, scheduleID)
	if err != nil {
		l.t.Fatal(err)
	}
	for _, o := range occ {
		if o.Nominal == nominal {
			return o.TransactionID
		}
	}
	l.t.Fatalf("no occurrence %s", nominal)
	return 0
}

// recognize makes lines whose text starts with `text` propose the payee, as an alias would.
func (l *ledger) recognize(payee, text string) {
	l.t.Helper()
	p, err := bookkeeping.CreatePayee(l.ctx, l.conn, payee)
	if err != nil && p.ID == 0 {
		l.t.Fatal(err)
	}
	if _, err := bookkeeping.CreateAlias(l.ctx, l.conn, bookkeeping.AliasInput{Pattern: text, MatchType: bookkeeping.MatchContains, PayeeID: l.payeeID(payee)}); err != nil {
		l.t.Fatal(err)
	}
}

func oneLine(date string, amount int64, desc string) importers.Statement {
	return bankStatement(line(date, amount, desc, ""))
}

func (l *ledger) status(tx int64) string {
	l.t.Helper()
	var s string
	if err := l.conn.QueryRow(`SELECT status FROM transactions WHERE id = ?`, tx).Scan(&s); err != nil {
		l.t.Fatal(err)
	}
	return s
}

func TestALineSeemingToBeAForecastIsProposedNeverMergedSilently(t *testing.T) {
	l := newLedger(t)
	sched := l.schedule("Aluguel", "fixed", 150000, "5", "Imobiliária Exemplo")
	fc := l.forecastOf(sched, "2026-04-05")

	p := l.plan(l.checking, oneLine("2026-04-07", -150000, "TED IMOBILIARIA EXEMPLO"))
	m := p.Lines[0].Forecast
	if m == nil || m.Best.TransactionID != fc || m.Best.ScheduleID != sched || len(m.Alternatives) != 0 {
		t.Fatalf("match: %+v", m)
	}
	if m.Confidence != importers.MatchLow {
		t.Fatalf("the payee is not recognized yet, the match is not sure: %+v", m)
	}
	// Committing without the decision creates a new transaction and leaves the forecast alone.
	if res := l.commit(p, nil); res.Created != 1 {
		t.Fatalf("%+v", res)
	}
	if l.status(fc) != "forecast" {
		t.Fatal("the forecast was merged without a decision")
	}
}

func TestMatchRules(t *testing.T) {
	cases := []struct {
		name           string
		state          string
		amount         int64
		day            string
		payee          string
		date           string
		lineAmount     int64
		desc           string
		wantMatch      bool
		wantConfidence string
	}{
		{"recognized payee, same amount, inside the window", "fixed", 150000, "5", "Imobiliária Exemplo", "2026-04-06", -150000, "TED IMOBILIARIA EXEMPLO", true, importers.MatchHigh},
		{"a fixed amount must be equal", "fixed", 150000, "5", "Imobiliária Exemplo", "2026-04-06", -152500, "TED IMOBILIARIA EXEMPLO", false, ""},
		{"seven days away still matches", "fixed", 150000, "5", "Imobiliária Exemplo", "2026-04-12", -150000, "TED IMOBILIARIA EXEMPLO", true, importers.MatchHigh},
		{"beyond the window", "fixed", 150000, "5", "Imobiliária Exemplo", "2026-04-13", -150000, "TED IMOBILIARIA EXEMPLO", false, ""},
		{"the direction must agree", "fixed", 150000, "5", "Imobiliária Exemplo", "2026-04-06", 150000, "TED IMOBILIARIA EXEMPLO", false, ""},
		{"an unrecognized payee is a low-confidence match", "fixed", 150000, "5", "Imobiliária Exemplo", "2026-04-06", -150000, "TRANSFERENCIA XYZ", true, importers.MatchLow},
		{"an estimate matches within 10%", "estimated", 10000, "10", "", "2026-04-10", -10900, "COMPANHIA DE LUZ", true, importers.MatchLow},
		{"an estimate does not match beyond 10%", "estimated", 10000, "10", "", "2026-04-10", -11100, "COMPANHIA DE LUZ", false, ""},
		{"an amount not defined yet takes any", "unknown", 0, "12", "", "2026-04-11", -98700, "COMPANHIA DE AGUA", true, importers.MatchLow},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			l := newLedger(t)
			l.recognize("Imobiliária Exemplo", "imobiliaria exemplo")
			l.schedule("Agendado", c.state, c.amount, c.day, c.payee)
			m := l.plan(l.checking, oneLine(c.date, c.lineAmount, c.desc)).Lines[0].Forecast
			if (m != nil) != c.wantMatch {
				t.Fatalf("match %+v, want %v", m, c.wantMatch)
			}
			if m != nil && m.Confidence != c.wantConfidence {
				t.Fatalf("confidence %s, want %s", m.Confidence, c.wantConfidence)
			}
		})
	}
}

func TestSeveralEqualCandidatesAreListed(t *testing.T) {
	l := newLedger(t)
	l.schedule("Assinatura A", "fixed", 3990, "10", "")
	l.schedule("Assinatura B", "fixed", 3990, "11", "")
	m := l.plan(l.checking, oneLine("2026-04-10", -3990, "ASSINATURA")).Lines[0].Forecast
	if m == nil || len(m.Alternatives) != 1 || m.Confidence != importers.MatchLow {
		t.Fatalf("%+v", m)
	}
}

func TestAForecastServesOneLineOnly(t *testing.T) {
	l := newLedger(t)
	l.schedule("Assinatura", "fixed", 3990, "10", "")
	p := l.plan(l.checking, bankStatement(
		line("2026-04-10", -3990, "ASSINATURA EXEMPLO", ""),
		line("2026-04-11", -3990, "ASSINATURA EXEMPLO", "other"),
	))
	if p.Lines[0].Forecast == nil || p.Lines[1].Forecast != nil {
		t.Fatalf("first %+v second %+v", p.Lines[0].Forecast, p.Lines[1].Forecast)
	}
	// And a commit that points two lines at one forecast is refused.
	fc := p.Lines[0].Forecast.Best.TransactionID
	if _, err := l.commitWith(p, importers.WithForecasts(map[int]int64{0: fc, 1: fc})); fcode(err) != "import_forecast_not_a_match" {
		t.Fatalf("two lines, one forecast: %v", err)
	}
}

func TestPromotingAForecastReplacesItAndKeepsTheLink(t *testing.T) {
	l := newLedger(t)
	l.recognize("Imobiliária Exemplo", "imobiliaria exemplo")
	sched := l.schedule("Aluguel", "fixed", 150000, "5", "Imobiliária Exemplo")
	fc := l.forecastOf(sched, "2026-04-05")
	next := l.forecastOf(sched, "2026-05-05")
	tag := l.tag("moradia")
	before := l.count(`SELECT COUNT(*) FROM transactions`)

	p := l.plan(l.checking, oneLine("2026-04-07", -150000, "TED IMOBILIARIA EXEMPLO"))
	if p.Lines[0].Forecast == nil || p.Lines[0].Forecast.Confidence != importers.MatchHigh {
		t.Fatalf("%+v", p.Lines[0].Forecast)
	}
	res, err := l.commitWith(p, importers.WithForecasts(map[int]int64{0: fc}), importers.WithTags(importers.TagChoices{0: {tag}}))
	if err != nil || res.Created != 1 {
		t.Fatalf("%+v %v", res, err)
	}
	// No new transaction: the forecast became the real one, with the line's date, text and amount.
	if l.count(`SELECT COUNT(*) FROM transactions`) != before {
		t.Fatal("a promoted forecast created a transaction")
	}
	var date, desc, status string
	var scheduleID int64
	if err := l.conn.QueryRow(`SELECT date, description, status, schedule_id FROM transactions WHERE id = ?`, fc).Scan(&date, &desc, &status, &scheduleID); err != nil {
		t.Fatal(err)
	}
	if date != "2026-04-07" || desc != "TED IMOBILIARIA EXEMPLO" || status != "posted" || scheduleID != sched {
		t.Fatalf("%s %q %s %d", date, desc, status, scheduleID)
	}
	if got := l.splitsOf(fc); got[l.checking] != -150000 {
		t.Fatalf("splits: %v", got)
	}
	if l.balance(l.checking) != -150000 {
		t.Fatalf("balance %d", l.balance(l.checking))
	}
	// The next occurrence is still a forecast; a re-import of the file is all duplicates.
	if l.status(next) != "forecast" {
		t.Fatal("the next occurrence changed")
	}
	if again := l.plan(l.checking, oneLine("2026-04-07", -150000, "TED IMOBILIARIA EXEMPLO")); again.Counts.Duplicate != 1 {
		t.Fatalf("%+v", again.Counts)
	}
	// A forecast that is not a proposal of the line is refused.
	p2 := l.plan(l.checking, oneLine("2026-04-30", -777, "OUTRA COISA"))
	if _, err := l.commitWith(p2, importers.WithForecasts(map[int]int64{0: next})); fcode(err) != "import_forecast_not_a_match" {
		t.Fatalf("a forecast the plan did not propose: %v", err)
	}
}

func TestUndoPutsThePromotedForecastBack(t *testing.T) {
	l := newLedger(t)
	sched := l.schedule("Luz", "unknown", 0, "10", "")
	fc := l.forecastOf(sched, "2026-04-10")
	before := l.count(`SELECT COUNT(*) FROM transactions`)

	p := l.plan(l.checking, oneLine("2026-04-12", -98700, "COMPANHIA DE LUZ"))
	res, err := l.commitWith(p, importers.WithForecasts(map[int]int64{0: fc}))
	if err != nil || l.status(fc) != "posted" {
		t.Fatalf("%+v %v", res, err)
	}
	prev, err := bookkeeping.PreviewUndo(l.ctx, l.conn, res.BatchID)
	if err != nil || prev.Demote != 1 || prev.Delete != 0 || prev.NeedsConfirmation() {
		t.Fatalf("preview: %+v %v", prev, err)
	}
	undone, err := bookkeeping.UndoImport(l.ctx, l.conn, res.BatchID, false)
	if err != nil || undone.Demoted != 1 || undone.Deleted != 0 {
		t.Fatalf("undo: %+v %v", undone, err)
	}
	// Back to the forecast it was: its date, with no amount defined yet, no batch, still linked.
	var date, desc, status string
	var scheduleID int64
	var batch *int64
	if err := l.conn.QueryRow(`SELECT date, description, status, schedule_id, import_batch_id FROM transactions WHERE id = ?`, fc).
		Scan(&date, &desc, &status, &scheduleID, &batch); err != nil {
		t.Fatal(err)
	}
	if date != "2026-04-10" || desc != "Luz" || status != "forecast" || scheduleID != sched || batch != nil {
		t.Fatalf("%s %q %s %d %v", date, desc, status, scheduleID, batch)
	}
	if n := l.count(`SELECT COUNT(*) FROM splits WHERE transaction_id = ? AND amount IS NULL`, fc); n != 2 {
		t.Fatalf("the amounts should be undefined again: %d", n)
	}
	if l.count(`SELECT COUNT(*) FROM transactions`) != before || l.balance(l.checking) != 0 {
		t.Fatal("the undo left a trace")
	}
	// The line can be imported again, and promote again.
	again := l.plan(l.checking, oneLine("2026-04-12", -98700, "COMPANHIA DE LUZ"))
	if again.Counts.New != 1 || again.Lines[0].Forecast == nil {
		t.Fatalf("%+v", again.Lines[0])
	}
}

func TestUndoAskForConfirmationWhenAPromotedForecastWasEdited(t *testing.T) {
	l := newLedger(t)
	sched := l.schedule("Aluguel", "fixed", 150000, "5", "")
	fc := l.forecastOf(sched, "2026-04-05")
	p := l.plan(l.checking, oneLine("2026-04-05", -150000, "ALUGUEL"))
	res, err := l.commitWith(p, importers.WithForecasts(map[int]int64{0: fc}))
	if err != nil {
		t.Fatal(err)
	}
	if err := bookkeeping.UpdateTransaction(l.ctx, l.conn, fc, bookkeeping.EntryInput{
		Kind: bookkeeping.EntryExpense, Amount: 151000, FromID: l.checking, Date: "2026-04-05", Description: "ALUGUEL",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := bookkeeping.UndoImport(l.ctx, l.conn, res.BatchID, false); fcode(err) != "import_undo_needs_confirmation" {
		t.Fatalf("edited afterwards: %v", err)
	}
	if _, err := bookkeeping.UndoImport(l.ctx, l.conn, res.BatchID, true); err != nil {
		t.Fatal(err)
	}
	if l.status(fc) != "forecast" {
		t.Fatal("confirmed undo should demote it")
	}
}

func cardStatement(lines ...importers.StatementLine) importers.Statement {
	return importers.Statement{
		Info:  importers.StatementInfo{SourceID: "ofx", AccountKind: importers.KindCreditCard, Currency: "BRL"},
		Lines: lines,
	}
}

func TestAnInstallmentArrivingEarlyMatchesByItsMarker(t *testing.T) {
	l := newLedger(t)
	if err := bookkeeping.SetCardSettings(l.ctx, l.conn, l.card, 10, 17); err != nil {
		t.Fatal(err)
	}
	planID, err := bookkeeping.CreateInstallmentPlan(l.ctx, l.conn, bookkeeping.InstallmentPlanInput{
		CardID: l.card, PurchaseDate: "2026-04-02", Count: 4, Total: 40000, Description: "Fogão Exemplo", Today: "2026-04-05",
	})
	if err != nil {
		t.Fatal(err)
	}
	detail, err := bookkeeping.GetInstallmentPlan(l.ctx, l.conn, planID)
	if err != nil {
		t.Fatal(err)
	}
	third, fourth := detail.Items[2], detail.Items[3]
	if !third.Forecast || !fourth.Forecast || third.Date != "2026-06-02" {
		t.Fatalf("%+v %+v", third, fourth)
	}

	// The bank bills installments 3 and 4 now (an anticipation), two months before their dates.
	p := l.plan(l.card, cardStatement(
		line("2026-04-05", -10000, "Fogão Exemplo - Parcela 3/4", "a"),
		line("2026-04-05", -10000, "Fogão Exemplo - Parcela 4/4", "b"),
		line("2026-04-05", -10000, "Fogão Exemplo - Parcela 2/5", "c"),
	))
	m0, m1 := p.Lines[0].Forecast, p.Lines[1].Forecast
	if m0 == nil || m0.Best.TransactionID != third.TransactionID || !m0.Anticipated || m0.Confidence != importers.MatchHigh || m0.Best.InstallmentNo != 3 {
		t.Fatalf("third: %+v", m0)
	}
	if m1 == nil || m1.Best.TransactionID != fourth.TransactionID {
		t.Fatalf("fourth: %+v", m1)
	}
	if p.Lines[2].Forecast != nil {
		t.Fatalf("another purchase's installment must not match: %+v", p.Lines[2].Forecast)
	}
	// A different amount does not match even with the marker.
	if q := l.plan(l.card, cardStatement(line("2026-04-05", -10100, "Fogão Exemplo - Parcela 3/4", "d"))); q.Lines[0].Forecast != nil {
		t.Fatalf("%+v", q.Lines[0].Forecast)
	}

	res, err := l.commitWith(p, importers.WithForecasts(map[int]int64{0: third.TransactionID, 1: fourth.TransactionID}))
	if err != nil || res.Created != 3 {
		t.Fatalf("%+v %v", res, err)
	}
	after, _ := bookkeeping.GetInstallmentPlan(l.ctx, l.conn, planID)
	for _, it := range after.Items {
		switch it.No {
		case 3, 4:
			if it.Forecast || it.Date != "2026-04-05" || it.Amount != -10000 {
				t.Errorf("installment %d: %+v", it.No, it)
			}
		case 2:
			if !it.Forecast {
				t.Errorf("installment 2 should still be forecast: %+v", it)
			}
		}
	}
}

func TestForecastsBeforeThePeriodThatNothingMatchesAreListedOverdue(t *testing.T) {
	l := newLedger(t)
	l.schedule("Aluguel", "fixed", 150000, "5", "")
	st := oneLine("2026-06-20", -777, "OUTRA COISA")
	st.Info.PeriodStart, st.Info.PeriodEnd = "2026-06-01", "2026-06-20"
	p := l.plan(l.checking, st)
	var dates []string
	for _, c := range p.Overdue {
		dates = append(dates, c.Date)
	}
	// 04-05, 05-05 and 06-05 are more than the matching window before the statement's end and nothing
	// in the file is them; 07-05 is still to come.
	if len(dates) != 3 || dates[0] != "2026-04-05" || dates[1] != "2026-05-05" || dates[2] != "2026-06-05" {
		t.Fatalf("overdue: %v", dates)
	}
	// A forecast that a line is proposed to replace is not overdue.
	st2 := oneLine("2026-04-06", -150000, "ALUGUEL")
	st2.Info.PeriodStart, st2.Info.PeriodEnd = "2026-06-01", "2026-06-20"
	st2.Lines = append(st2.Lines, line("2026-06-20", -1, "X", "z"))
	for _, c := range l.plan(l.checking, st2).Overdue {
		if c.Date == "2026-04-05" {
			t.Fatal("a proposed forecast was listed overdue")
		}
	}
}

func TestAOneOffForecastIsMatchedPromotedAndPutBackByUndo(t *testing.T) {
	l := newLedger(t)
	fc, err := bookkeeping.PostEntry(l.ctx, l.conn, bookkeeping.EntryInput{Kind: bookkeeping.EntryExpense, Amount: 250000,
		FromID: l.checking, Date: "2026-04-05", Description: "Buffet", Forecast: true, AmountState: bookkeeping.AmountEstimated})
	if err != nil {
		t.Fatal(err)
	}
	p := l.plan(l.checking, oneLine("2026-04-07", -260000, "BUFFET EXEMPLO"))
	if p.Lines[0].Forecast == nil || p.Lines[0].Forecast.Best.TransactionID != fc || p.Lines[0].Forecast.Best.ScheduleID != 0 {
		t.Fatalf("%+v", p.Lines[0].Forecast)
	}
	res, err := l.commitWith(p, importers.WithForecasts(map[int]int64{0: fc}))
	if err != nil || l.status(fc) != "posted" || l.balance(l.checking) != -260000 {
		t.Fatalf("%+v %v", res, err)
	}
	if _, err := bookkeeping.UndoImport(l.ctx, l.conn, res.BatchID, false); err != nil {
		t.Fatal(err)
	}
	var date, desc string
	if err := l.conn.QueryRow(`SELECT date, description FROM transactions WHERE id = ?`, fc).Scan(&date, &desc); err != nil {
		t.Fatal(err)
	}
	if l.status(fc) != "forecast" || date != "2026-04-05" || desc != "Buffet" || l.balance(l.checking) != 0 {
		t.Fatalf("%s %s %q", l.status(fc), date, desc)
	}
	if n := l.count(`SELECT COUNT(*) FROM splits WHERE transaction_id = ? AND amount_estimated = 1 AND ABS(amount) = 250000`, fc); n != 2 {
		t.Fatalf("the estimate should be back: %d", n)
	}
}
