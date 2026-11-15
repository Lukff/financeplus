package reports

import (
	"context"
	"errors"
	"testing"
	"time"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/dates"
)

const cfToday = "2026-10-15"

func (l *ledger) cfCard(name string, closing, due int) int64 {
	l.t.Helper()
	id, err := bookkeeping.CreateAccount(context.Background(), l.conn, bookkeeping.NewAccount{Name: name,
		Kind: bookkeeping.KindCreditCard, GroupName: "G " + name, ClosingDay: closing, DueDay: due})
	if err != nil {
		l.t.Fatal(err)
	}
	return id
}

// cfForecast writes a forecast leaving (negative) or entering (positive) account acc against Expenses
// or Income; nil amount is a forecast without a value.
func (l *ledger) cfForecast(date string, acc int64, amount *int64, estimated bool) int64 {
	l.t.Helper()
	other := l.expenses
	var neg *int64
	if amount != nil {
		v := -*amount
		neg = &v
		if *amount > 0 {
			other = l.income
		}
	}
	id, err := bookkeeping.PostTransaction(context.Background(), l.conn, bookkeeping.TransactionInput{Date: date,
		Description: "fc " + date, Status: bookkeeping.StatusForecast,
		Splits: []bookkeeping.SplitInput{{AccountID: acc, Amount: amount, Estimated: estimated},
			{AccountID: other, Amount: neg, Estimated: estimated}}})
	if err != nil {
		l.t.Fatal(err)
	}
	return id
}

func (l *ledger) cfTransferForecast(date string, amount, from, to int64) int64 {
	l.t.Helper()
	id, err := bookkeeping.PostTransaction(context.Background(), l.conn, bookkeeping.TransactionInput{Date: date,
		Description: "pay", Status: bookkeeping.StatusForecast,
		Splits: []bookkeeping.SplitInput{{AccountID: to, Amount: bookkeeping.Amt(amount)},
			{AccountID: from, Amount: bookkeeping.Amt(-amount)}}})
	if err != nil {
		l.t.Fatal(err)
	}
	return id
}

func (l *ledger) cfPay(date string, amount, from, card int64, month string) {
	l.t.Helper()
	id, err := bookkeeping.PostEntry(context.Background(), l.conn, bookkeeping.EntryInput{
		Kind: bookkeeping.EntryTransfer, Amount: amount, FromID: from, ToID: card, Date: date})
	if err != nil {
		l.t.Fatal(err)
	}
	if month != "" {
		if err := bookkeeping.LinkStatementPayment(context.Background(), l.conn, card, month, id); err != nil {
			l.t.Fatal(err)
		}
	}
}

func (l *ledger) cf(f Filter, months int, opts CashFlowOptions) CashFlowResult {
	l.t.Helper()
	r, err := CashFlow(context.Background(), l.conn, f, months, cfToday, opts)
	if err != nil {
		l.t.Fatal(err)
	}
	return r
}

func cfAmt(v int64) *int64 { return &v }

func eventOn(r CashFlowResult, date, kind string) *CashFlowEvent {
	for i := range r.Events {
		if r.Events[i].Date == date && r.Events[i].Kind == kind {
			return &r.Events[i]
		}
	}
	return nil
}

func TestCashFlowStartAndForecasts(t *testing.T) {
	l := newLedger(t)
	l.earn("2026-09-01", 100000, l.bank)
	l.earn("2026-09-02", 5000, l.wallet)
	l.cfForecast("2026-10-20", l.bank, cfAmt(-3000), false) // known
	l.cfForecast("2026-10-25", l.bank, cfAmt(-4000), true)  // estimated
	l.cfForecast("2026-11-05", l.bank, cfAmt(20000), false) // income
	l.cfForecast("2026-10-30", l.bank, nil, false)          // no amount
	l.cfForecast("2026-10-01", l.bank, cfAmt(-999), false)  // overdue, never matched
	l.cfForecast("2027-11-01", l.bank, cfAmt(-1), false)    // beyond every horizon
	before := l.counter()
	r := l.cf(Filter{}, 3, CashFlowOptions{})

	home, err := bookkeeping.Home(context.Background(), l.conn, cfToday)
	if err != nil {
		t.Fatal(err)
	}
	if r.StartBalance != 105000 || r.StartBalance != home.AssetsTotal || r.Points[0].Balance != home.AssetsTotal {
		t.Errorf("start = %d / first point %d, want %d (Home)", r.StartBalance, r.Points[0].Balance, home.AssetsTotal)
	}
	if r.Points[0].Date != cfToday || r.Points[0].Kind != "start" {
		t.Errorf("first point = %+v", r.Points[0])
	}
	if len(r.Events) != 3 {
		t.Fatalf("events = %+v", r.Events)
	}
	if e := r.Events[1]; e.Amount != -4000 || !e.Estimated || e.Balance != 105000-3000-4000 {
		t.Errorf("estimated event = %+v", e)
	}
	if e := r.Events[0]; e.Estimated || e.Amount != -3000 {
		t.Errorf("known event = %+v", e)
	}
	kinds := map[string]int{}
	for _, p := range r.Pending {
		kinds[p.Kind]++
		if p.TransactionID == 0 {
			t.Errorf("pending without link: %+v", p)
		}
	}
	if kinds[PendingNoAmount] != 1 || kinds[PendingOverdue] != 1 || len(r.Pending) != 2 {
		t.Errorf("pending = %+v", r.Pending)
	}
	if last := r.Points[len(r.Points)-1]; last.Date != "2027-01-15" || last.Balance != 105000-7000+20000 {
		t.Errorf("last point = %+v", last)
	}
	if r.Lowest.Balance != 105000-7000 || r.Lowest.Date != "2026-10-25" || r.FirstNegativeDate != "" {
		t.Errorf("lowest = %+v, negative %q", r.Lowest, r.FirstNegativeDate)
	}
	if l.counter() != before {
		t.Error("cash flow bumped the change counter")
	}
	l.integrity()
}

func TestCashFlowHorizons(t *testing.T) {
	l := newLedger(t)
	l.earn("2026-09-01", 1000, l.bank)
	l.cfForecast("2027-01-10", l.bank, cfAmt(-10), false)
	l.cfForecast("2027-04-15", l.bank, cfAmt(-20), false)
	l.cfForecast("2027-10-15", l.bank, cfAmt(-30), false)
	l.cfForecast("2027-10-16", l.bank, cfAmt(-40), false)
	for months, want := range map[int]int{3: 1, 6: 2, 12: 3} {
		if got := len(l.cf(Filter{}, months, CashFlowOptions{}).Events); got != want {
			t.Errorf("horizon %d: %d events, want %d", months, got, want)
		}
	}
	if r := l.cf(Filter{}, 12, CashFlowOptions{}); r.End != "2027-10-15" || r.Points[len(r.Points)-1].Balance != 1000-60 {
		t.Errorf("12m end %s %+v", r.End, r.Points)
	}
	_, err := CashFlow(context.Background(), l.conn, Filter{}, 5, cfToday, CashFlowOptions{})
	if !errors.Is(err, ErrHorizonInvalid) {
		t.Errorf("err = %v", err)
	}
	if got := dates.AddMonthsClamped("2026-08-31", 6); got != "2027-02-28" {
		t.Errorf("clamp = %s", got)
	}
}

func TestCashFlowNegativeAndTransfers(t *testing.T) {
	l := newLedger(t)
	l.earn("2026-09-01", 10000, l.bank)
	l.cfForecast("2026-10-20", l.bank, cfAmt(-15000), false)
	l.cfForecast("2026-11-20", l.bank, cfAmt(30000), false)
	r := l.cf(Filter{}, 3, CashFlowOptions{})
	if r.FirstNegativeDate != "2026-10-20" || r.Lowest.Balance != -5000 || r.Lowest.Date != "2026-10-20" {
		t.Errorf("negative = %q lowest %+v", r.FirstNegativeDate, r.Lowest)
	}

	l.cfTransferForecast("2026-10-22", 2000, l.bank, l.wallet)
	if r := l.cf(Filter{}, 3, CashFlowOptions{}); len(r.Events) != 2 {
		t.Errorf("transfer between selected accounts should net to zero: %+v", r.Events)
	}
	if r := l.cf(Filter{AccountIDs: []int64{l.bank}}, 3, CashFlowOptions{}); len(r.Events) != 3 || r.StartBalance != 10000 {
		t.Errorf("narrowed to the bank the transfer leaves: %+v", r.Events)
	}
	if _, err := CashFlow(context.Background(), l.conn, Filter{AccountIDs: []int64{l.card}}, 3, cfToday, CashFlowOptions{}); err == nil {
		t.Error("a card is not a cash account")
	}
}

func TestCashFlowCardStatements(t *testing.T) {
	l := newLedger(t)
	l.earn("2026-09-01", 500000, l.bank)
	c := l.cfCard("Visa", 10, 20)

	t.Run("never paid needs a payer, a chosen one is used", func(t *testing.T) {
		l.spend("2026-10-05", 5000, c)
		r := l.cf(Filter{}, 3, CashFlowOptions{})
		var card *CashFlowCard
		for i := range r.Cards {
			if r.Cards[i].AccountID == c {
				card = &r.Cards[i]
			}
		}
		if card == nil || !card.NeedsPayerAccount || eventOn(r, "2026-10-20", EventStatement) != nil {
			t.Fatalf("card = %+v events %+v", card, r.Events)
		}
		r = l.cf(Filter{}, 3, CashFlowOptions{Payers: map[int64]int64{c: l.bank}})
		e := eventOn(r, "2026-10-20", EventStatement)
		if e == nil || e.Amount != -5000 || e.AccountID != l.bank || e.CardAccountID != c || e.Month != "2026-10" {
			t.Fatalf("event = %+v", e)
		}
	})

	t.Run("partly paid statement and last payer", func(t *testing.T) {
		l.cfPay("2026-10-12", 2000, l.bank, c, "2026-10")
		r := l.cf(Filter{}, 3, CashFlowOptions{})
		e := eventOn(r, "2026-10-20", EventStatement)
		if e == nil || e.Amount != -3000 {
			t.Fatalf("event = %+v", e)
		}
		for _, card := range r.Cards {
			if card.AccountID == c && (card.NeedsPayerAccount || card.PayerSource != PayerLastPayment) {
				t.Errorf("card = %+v", card)
			}
		}
		// the start balance is the Home figure, with the payment already out
		if r.StartBalance != 498000 {
			t.Errorf("start = %d", r.StartBalance)
		}
	})

	t.Run("installment forecast inside the next statement", func(t *testing.T) {
		if _, err := bookkeeping.CreateInstallmentPlan(context.Background(), l.conn, bookkeeping.InstallmentPlanInput{
			CardID: c, PurchaseDate: "2026-10-06", Count: 3, Total: 30000, Description: "TV", Today: cfToday}); err != nil {
			t.Fatal(err)
		}
		r := l.cf(Filter{}, 6, CashFlowOptions{})
		oct := eventOn(r, "2026-10-20", EventStatement)
		nov := eventOn(r, "2026-11-20", EventStatement)
		dec := eventOn(r, "2026-12-20", EventStatement)
		if oct == nil || oct.Amount != -(3000+10000) || oct.Estimated {
			t.Errorf("oct = %+v", oct)
		}
		if nov == nil || nov.Amount != -10000 || !nov.Estimated || dec == nil || dec.Amount != -10000 {
			t.Errorf("nov = %+v dec = %+v", nov, dec)
		}
	})

	t.Run("scheduled payment replaces the estimate", func(t *testing.T) {
		id := l.cfTransferForecast("2026-11-18", 12345, l.bank, c)
		r := l.cf(Filter{}, 6, CashFlowOptions{})
		if eventOn(r, "2026-11-20", EventStatement) != nil {
			t.Error("estimate still counted")
		}
		e := eventOn(r, "2026-11-18", EventForecast)
		if e == nil || e.Amount != -12345 || e.PaysCardID != c || e.TransactionID != id {
			t.Errorf("transfer event = %+v", e)
		}
		found := false
		for _, s := range r.Statements {
			if s.CardAccountID == c && s.Month == "2026-11" {
				found = s.ReplacedByScheduled && !s.Counted
			}
		}
		if !found {
			t.Errorf("statements = %+v", r.Statements)
		}
	})

	t.Run("statement due before today is listed, not counted", func(t *testing.T) {
		l.spend("2026-09-05", 7000, c)
		r := l.cf(Filter{}, 3, CashFlowOptions{})
		found := false
		for _, p := range r.Pending {
			if p.Kind == PendingStatementOverdue && p.CardAccountID == c && p.Month == "2026-09" && p.Amount != nil && *p.Amount == 7000 {
				found = true
			}
		}
		if !found {
			t.Errorf("pending = %+v", r.Pending)
		}
	})

	t.Run("two cards", func(t *testing.T) {
		c2 := l.cfCard("Master", 25, 5)
		l.spend("2026-10-10", 4000, c2)
		r := l.cf(Filter{}, 3, CashFlowOptions{Payers: map[int64]int64{c2: l.wallet}})
		e := eventOn(r, "2026-11-05", EventStatement)
		if e == nil || e.Amount != -4000 || e.AccountID != l.wallet || e.CardAccountID != c2 {
			t.Errorf("master = %+v", e)
		}
		if eventOn(r, "2026-11-20", EventStatement) != nil && eventOn(r, "2026-11-05", EventStatement).CardAccountID == c {
			t.Error("cards mixed up")
		}
	})

	t.Run("payer outside the selection leaves the cash alone", func(t *testing.T) {
		r := l.cf(Filter{AccountIDs: []int64{l.wallet}}, 3, CashFlowOptions{})
		if eventOn(r, "2026-10-20", EventStatement) != nil {
			t.Error("statement paid from the bank counted for the wallet")
		}
	})
	l.integrity()
}

func TestCashFlowTenThousandEntries(t *testing.T) {
	if testing.Short() {
		t.Skip("large ledger")
	}
	l, _ := fill(t, 10000)
	c := l.cfCard("Perf", 10, 20)
	for i := 0; i < 24; i++ {
		d := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, i*10).Format("2006-01-02")
		l.cfForecast(d, l.bank, cfAmt(-1000), false)
		l.cfForecast(d, c, cfAmt(2000), false)
	}
	start := time.Now()
	r, err := CashFlow(context.Background(), l.conn, Filter{}, 12, "2026-10-15", CashFlowOptions{Payers: map[int64]int64{c: l.bank}})
	d := time.Since(start)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("cash flow over 10k entries: %v, %d events", d, len(r.Events))
	if d > 300*time.Millisecond {
		t.Errorf("took %v, want under 300ms", d)
	}
	if issues, err := bookkeeping.CheckIntegrity(context.Background(), l.conn); err != nil || len(issues) != 0 {
		t.Errorf("integrity: %v %v", issues, err)
	}
}
