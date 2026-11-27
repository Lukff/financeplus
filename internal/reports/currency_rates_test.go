package reports

import (
	"context"
	"errors"
	"testing"

	"financeplus/internal/bookkeeping"
)

// usdAccount opens a USD checking account with $1,000.00 worth R$ 5,000.00 on 2026-01-10 (rate 5).
func (l *ledger) usdAccount() int64 {
	l.t.Helper()
	opening, main := int64(100000), int64(500000)
	id, err := bookkeeping.CreateAccount(context.Background(), l.conn, bookkeeping.NewAccount{Name: "USD",
		Kind: bookkeeping.KindChecking, Currency: "USD", GroupName: "G USD", OpeningBalance: &opening,
		OpeningMainAmount: &main, OpeningDate: "2026-01-10", OpeningDescription: "Opening",
		OpeningAccountName: "Opening balances"})
	if err != nil {
		l.t.Fatal(err)
	}
	return id
}

// spendUSD spends dollars from acc, worth `main` reais.
func (l *ledger) spendUSD(date string, dollars, main, acc int64) {
	l.t.Helper()
	if _, err := bookkeeping.PostEntry(context.Background(), l.conn, bookkeeping.EntryInput{
		Kind: bookkeeping.EntryExpense, Amount: main, FromQuantity: dollars, FromID: acc, Date: date}); err != nil {
		l.t.Fatal(err)
	}
}

// Net worth converts the dollar balance at each month's last known rate: the opening's (5) in
// January, the February spending's (6) from then on.
func TestNetWorthConvertsOtherCurrenciesAtEachMonthsRate(t *testing.T) {
	l := newLedger(t)
	usd := l.usdAccount()
	l.spendUSD("2026-02-05", 10000, 60000, usd) // $100 = R$ 600 (rate 6)

	s, err := NetWorth(context.Background(), l.conn, Filter{From: "2026-01-01", To: "2026-03-31"}, "2026-03-20")
	if err != nil {
		t.Fatal(err)
	}
	got := nets(s.Points)
	want := map[string]int64{"2026-01": 500000, "2026-02": 540000, "2026-03": 540000}
	for month, v := range want {
		if got[month] != v {
			t.Errorf("%s: net %d, want %d (all %v)", month, got[month], v, got)
		}
	}
	if len(s.MissingRateCurrencies) != 0 {
		t.Errorf("MissingRateCurrencies = %v", s.MissingRateCurrencies)
	}

	// A manual rate later in March moves the March point only.
	if _, err := bookkeeping.AddRate(context.Background(), l.conn, "2026-03-15", "USD", "5,50"); err != nil {
		t.Fatal(err)
	}
	got = nets(l.netWorth(Filter{From: "2026-01-01", To: "2026-03-31"}, "2026-03-20"))
	if got["2026-02"] != 540000 || got["2026-03"] != 495000 {
		t.Errorf("after the manual rate: %v", got)
	}
}

// The cash flow starts from the dollar balance at the newest rate and converts a dollar forecast
// the same way.
func TestCashFlowConvertsOtherCurrencies(t *testing.T) {
	l := newLedger(t)
	usd := l.usdAccount()
	l.spendUSD("2026-02-05", 10000, 60000, usd) // newest rate: 6

	dollars, main := int64(-5000), int64(-30000) // -$50 forecast
	if _, err := bookkeeping.PostTransaction(context.Background(), l.conn, bookkeeping.TransactionInput{
		Date: "2026-10-20", Description: "fc usd", Status: bookkeeping.StatusForecast,
		Splits: []bookkeeping.SplitInput{{AccountID: usd, Amount: &main, Quantity: &dollars},
			{AccountID: l.expenses, Amount: bookkeeping.Amt(30000)}}}); err != nil {
		t.Fatal(err)
	}

	r := l.cf(Filter{AccountIDs: []int64{usd}}, 3, CashFlowOptions{})
	if r.StartBalance != 540000 { // $900 at 6
		t.Fatalf("StartBalance = %d, want 540000", r.StartBalance)
	}
	if last := r.Points[len(r.Points)-1].Balance; last != 540000-30000 {
		t.Errorf("end balance = %d, want %d", last, 540000-30000)
	}
	var account *CashAccount
	for i := range r.Accounts {
		if r.Accounts[i].ID == usd {
			account = &r.Accounts[i]
		}
	}
	if account == nil || account.Currency != "USD" || account.Balance != 90000 || account.MissingRate {
		t.Errorf("USD account in the picker: %+v", account)
	}
}

// A dollar forecast before any dollar rate exists cannot be converted: the projection leaves it out
// and names the currency, instead of counting it as zero reais.
func TestCashFlowLeavesOutForecastsWithoutARate(t *testing.T) {
	l := newLedger(t)
	usd, err := bookkeeping.CreateAccount(context.Background(), l.conn, bookkeeping.NewAccount{Name: "USD",
		Kind: bookkeeping.KindChecking, Currency: "USD", GroupName: "G USD"})
	if err != nil {
		t.Fatal(err)
	}
	dollars, main := int64(-5000), int64(-30000)
	if _, err := bookkeeping.PostTransaction(context.Background(), l.conn, bookkeeping.TransactionInput{
		Date: "2026-10-20", Description: "fc usd", Status: bookkeeping.StatusForecast,
		Splits: []bookkeeping.SplitInput{{AccountID: usd, Amount: &main, Quantity: &dollars},
			{AccountID: l.expenses, Amount: bookkeeping.Amt(30000)}}}); err != nil {
		t.Fatal(err)
	}

	r := l.cf(Filter{AccountIDs: []int64{usd}}, 3, CashFlowOptions{})
	if len(r.MissingRateCurrencies) != 1 || r.MissingRateCurrencies[0] != "USD" {
		t.Errorf("MissingRateCurrencies = %v, want [USD]", r.MissingRateCurrencies)
	}
	if last := r.Points[len(r.Points)-1].Balance; last != 0 {
		t.Errorf("end balance = %d, want 0 (the forecast is left out)", last)
	}
}

// A dollar loan counts on the liabilities side, converted like the assets.
func TestNetWorthConvertsADollarLoan(t *testing.T) {
	l := newLedger(t)
	l.usdAccount()                            // +R$ 5,000.00
	owed, main := int64(20000), int64(100000) // $200 owed, R$ 1,000.00 (rate 5)
	if _, err := bookkeeping.CreateAccount(context.Background(), l.conn, bookkeeping.NewAccount{Name: "Loan",
		Kind: bookkeeping.KindLoan, Currency: "USD", GroupName: "G Loan", OpeningBalance: &owed,
		OpeningMainAmount: &main, OpeningDate: "2026-01-12", OpeningDescription: "Opening",
		OpeningAccountName: "Opening balances"}); err != nil {
		t.Fatal(err)
	}
	ps := l.netWorth(Filter{From: "2026-01-01", To: "2026-01-31"}, "2026-01-31")
	if len(ps) != 1 || ps[0].Assets != 500000 || ps[0].Liabilities != 100000 || ps[0].Net != 400000 {
		t.Fatalf("January = %+v", ps)
	}
}

// An account whose only dollar rate is dated after today has a balance but no rate yet: the cash
// flow marks it and leaves it out of the start balance.
func TestCashFlowMarksAnAccountWithoutARateYet(t *testing.T) {
	l := newLedger(t)
	opening, main := int64(10000), int64(55000)
	usd, err := bookkeeping.CreateAccount(context.Background(), l.conn, bookkeeping.NewAccount{Name: "USD",
		Kind: bookkeeping.KindChecking, Currency: "USD", GroupName: "G USD", OpeningBalance: &opening,
		OpeningMainAmount: &main, OpeningDate: "2026-12-01", OpeningDescription: "Opening",
		OpeningAccountName: "Opening balances"})
	if err != nil {
		t.Fatal(err)
	}
	r := l.cf(Filter{AccountIDs: []int64{usd}}, 3, CashFlowOptions{}) // today is 2026-10-15
	if r.StartBalance != 0 || len(r.MissingRateCurrencies) != 1 || r.MissingRateCurrencies[0] != "USD" {
		t.Errorf("StartBalance %d, MissingRateCurrencies %v", r.StartBalance, r.MissingRateCurrencies)
	}
	for _, a := range r.Accounts {
		if a.ID == usd && !a.MissingRate {
			t.Errorf("USD account not marked: %+v", a)
		}
	}
	if _, err := CashFlow(context.Background(), l.conn, Filter{}, 3, "2026-13-01", CashFlowOptions{}); !errors.Is(err, ErrTodayInvalid) {
		t.Errorf("invalid today: %v", err)
	}
}
