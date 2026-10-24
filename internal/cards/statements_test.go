package cards_test

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/cards"
	"financeplus/internal/db"
	"financeplus/internal/errs"
)

type fixture struct {
	t       *testing.T
	conn    *sql.DB
	bank    int64
	card    int64
	expense int64
}

func newFixture(t *testing.T, closing, due int) *fixture {
	t.Helper()
	ctx := context.Background()
	conn, err := db.Create(ctx, filepath.Join(t.TempDir(), "ledger.db"), "Test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	f := &fixture{t: t, conn: conn}
	if f.bank, err = bookkeeping.CreateAccount(ctx, conn, bookkeeping.NewAccount{Name: "Banco", Kind: bookkeeping.KindChecking, GroupName: "Bancos"}); err != nil {
		t.Fatal(err)
	}
	if f.card, err = bookkeeping.CreateAccount(ctx, conn, bookkeeping.NewAccount{
		Name: "Cartão", Kind: bookkeeping.KindCreditCard, GroupName: "Cartões", ClosingDay: closing, DueDay: due,
	}); err != nil {
		t.Fatal(err)
	}
	if f.expense, err = db.RootAccountID(ctx, conn, "expense"); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *fixture) purchase(amount int64, date, desc string) int64 {
	f.t.Helper()
	id, err := bookkeeping.PostEntry(context.Background(), f.conn, bookkeeping.EntryInput{
		Kind: bookkeeping.EntryExpense, Amount: amount, FromID: f.card, Date: date, Description: desc,
	})
	if err != nil {
		f.t.Fatal(err)
	}
	return id
}

func (f *fixture) refund(amount int64, date string) {
	f.t.Helper()
	_, err := bookkeeping.PostTransaction(context.Background(), f.conn, bookkeeping.TransactionInput{
		Date: date, Description: "Estorno",
		Splits: []bookkeeping.SplitInput{
			{AccountID: f.card, Amount: bookkeeping.Amt(amount)}, {AccountID: f.expense, Amount: bookkeeping.Amt(-amount)},
		},
	})
	if err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) payment(amount int64, date string) {
	f.t.Helper()
	_, err := bookkeeping.PostEntry(context.Background(), f.conn, bookkeeping.EntryInput{
		Kind: bookkeeping.EntryTransfer, Amount: amount, FromID: f.bank, ToID: f.card, Date: date, Description: "Pagamento da fatura",
	})
	if err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) forecast(amount *int64, date, desc string) {
	f.t.Helper()
	var card *int64
	var exp *int64
	if amount != nil {
		c, e := -*amount, *amount
		card, exp = &c, &e
	}
	_, err := bookkeeping.PostTransaction(context.Background(), f.conn, bookkeeping.TransactionInput{
		Date: date, Description: desc, Status: bookkeeping.StatusForecast,
		Splits: []bookkeeping.SplitInput{{AccountID: f.card, Amount: card}, {AccountID: f.expense, Amount: exp}},
	})
	if err != nil {
		f.t.Fatal(err)
	}
}

func TestOverviewTotalsAndMembership(t *testing.T) {
	f := newFixture(t, 10, 17)
	ctx := context.Background()
	f.purchase(10000, "2026-02-11", "first day of March statement")
	f.purchase(2500, "2026-03-10", "closing day, still March")
	f.purchase(4000, "2026-03-11", "April statement")
	f.refund(1000, "2026-03-05")
	f.payment(9000, "2026-03-20") // a payment never counts in a total
	f.purchase(7000, "2026-04-02", "April, open")

	ov, err := cards.StatementsOverview(ctx, f.conn, f.card, "2026-04-05")
	if err != nil {
		t.Fatal(err)
	}
	if ov.Open.Month != "2026-04" || ov.Open.State != cards.StateOpen || ov.Open.Start != "2026-03-11" || ov.Open.End != "2026-04-10" {
		t.Fatalf("open: %+v", ov.Open)
	}
	if ov.Open.Total != 4000+7000 || ov.Open.Due != "2026-04-17" {
		t.Fatalf("open total/due: %+v", ov.Open)
	}
	if len(ov.Closed) != 1 || ov.Closed[0].Month != "2026-03" {
		t.Fatalf("closed: %+v", ov.Closed)
	}
	// March: 10000 + 2500 - 1000 refund, the payment excluded.
	if got := ov.Closed[0]; got.Total != 11500 || got.State != cards.StateClosed || got.PostedCount != 3 {
		t.Fatalf("march: %+v", got)
	}
}

func TestOverviewForecastIsApartFromTheTotal(t *testing.T) {
	f := newFixture(t, 10, 17)
	ctx := context.Background()
	f.purchase(3000, "2026-04-02", "posted")
	f.forecast(bookkeeping.Amt(5000), "2026-04-08", "estimated, same statement")
	f.forecast(bookkeeping.Amt(2000), "2026-05-05", "next statement")
	f.forecast(nil, "2026-06-05", "unknown amount")

	ov, err := cards.StatementsOverview(ctx, f.conn, f.card, "2026-04-05")
	if err != nil {
		t.Fatal(err)
	}
	if ov.Open.Total != 3000 || ov.Open.Forecast != 5000 || ov.Open.ForecastCount != 1 {
		t.Fatalf("open: %+v", ov.Open)
	}
	if len(ov.Future) != 2 {
		t.Fatalf("future: %+v", ov.Future)
	}
	if ov.Future[0].Month != "2026-05" || ov.Future[0].Forecast != 2000 || ov.Future[0].Total != 0 {
		t.Fatalf("future[0]: %+v", ov.Future[0])
	}
	if ov.Future[1].Month != "2026-06" || ov.Future[1].ForecastUnknown != 1 || ov.Future[1].Forecast != 0 {
		t.Fatalf("future[1]: %+v", ov.Future[1])
	}
	// Forecasts never touch the card's balance.
	var balance int64
	if err := f.conn.QueryRow(`SELECT COALESCE(SUM(s.amount),0) FROM splits s JOIN transactions t ON t.id=s.transaction_id
		WHERE s.account_id = ? AND t.status = 'posted'`, f.card).Scan(&balance); err != nil || balance != -3000 {
		t.Fatalf("balance %d %v", balance, err)
	}
}

func TestStatementOnTheClosingDayIsStillOpen(t *testing.T) {
	f := newFixture(t, 10, 17)
	f.purchase(100, "2026-04-10", "x")
	ov, err := cards.StatementsOverview(context.Background(), f.conn, f.card, "2026-04-10")
	if err != nil {
		t.Fatal(err)
	}
	if ov.Open.Month != "2026-04" || ov.Open.State != cards.StateOpen {
		t.Fatalf("%+v", ov.Open)
	}
	ov, _ = cards.StatementsOverview(context.Background(), f.conn, f.card, "2026-04-11")
	if ov.Open.Month != "2026-05" || len(ov.Closed) != 1 || ov.Closed[0].Month != "2026-04" {
		t.Fatalf("%+v", ov)
	}
}

func TestStatedDatesOverrideAndAreFlagged(t *testing.T) {
	f := newFixture(t, 10, 17)
	ctx := context.Background()
	f.purchase(100, "2026-03-11", "after computed closing")
	f.purchase(200, "2026-03-13", "next statement")
	if err := db.UpsertCardStatement(ctx, f.conn, db.CardStatementRow{
		AccountID: f.card, ClosingMonth: "2026-03", ClosingDate: "2026-03-12", DueDate: "2026-03-22",
	}); err != nil {
		t.Fatal(err)
	}
	ov, err := cards.StatementsOverview(ctx, f.conn, f.card, "2026-04-20")
	if err != nil {
		t.Fatal(err)
	}
	var march *cards.Statement
	for i := range ov.Closed {
		if ov.Closed[i].Month == "2026-03" {
			march = &ov.Closed[i]
		}
	}
	if march == nil || march.End != "2026-03-12" || march.Due != "2026-03-22" || march.Total != 100 || march.BankClosing != "2026-03-12" {
		t.Fatalf("march: %+v", march)
	}
	// Upserting again keeps a due date when the new row has none.
	if err := db.UpsertCardStatement(ctx, f.conn, db.CardStatementRow{AccountID: f.card, ClosingMonth: "2026-03", ClosingDate: "2026-03-12"}); err != nil {
		t.Fatal(err)
	}
	rows, _ := db.ListCardStatements(ctx, f.conn, f.card)
	if rows["2026-03"].DueDate != "2026-03-22" {
		t.Fatalf("due lost: %+v", rows["2026-03"])
	}
}

func TestStatementRowsMarkForecastAndPayments(t *testing.T) {
	f := newFixture(t, 10, 17)
	ctx := context.Background()
	f.purchase(3000, "2026-04-02", "purchase")
	f.refund(500, "2026-04-03")
	f.payment(1000, "2026-04-04")
	f.forecast(bookkeeping.Amt(900), "2026-04-08", "planned")
	f.forecast(nil, "2026-04-09", "unknown")

	rows, err := cards.StatementRows(ctx, f.conn, f.card, "2026-04")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 5 {
		t.Fatalf("rows: %+v", rows)
	}
	type want struct {
		desc     string
		amount   *int64
		forecast bool
		payment  bool
	}
	for i, w := range []want{
		{"purchase", bookkeeping.Amt(3000), false, false},
		{"Estorno", bookkeeping.Amt(-500), false, false},
		{"Pagamento da fatura", bookkeeping.Amt(-1000), false, true},
		{"planned", bookkeeping.Amt(900), true, false},
		{"unknown", nil, true, false},
	} {
		r := rows[i]
		if r.Description != w.desc || r.Forecast != w.forecast || r.Payment != w.payment || (r.Amount == nil) != (w.amount == nil) ||
			(w.amount != nil && *r.Amount != *w.amount) {
			t.Errorf("row %d: %+v", i, r)
		}
	}
}

func TestErrors(t *testing.T) {
	f := newFixture(t, 10, 17)
	ctx := context.Background()
	for _, c := range []struct {
		name string
		id   int64
		code string
	}{
		{"not a card", f.bank, "card_not_a_card"},
		{"missing account", 9999, "card_not_a_card"},
	} {
		_, err := cards.StatementsOverview(ctx, f.conn, c.id, "2026-04-01")
		var e *errs.Error
		if !errors.As(err, &e) || e.Code != c.code {
			t.Errorf("%s: %v", c.name, err)
		}
	}
	// A card without settings.
	bare, err := bookkeeping.CreateAccount(ctx, f.conn, bookkeeping.NewAccount{Name: "Sem ciclo", Kind: bookkeeping.KindCreditCard})
	if err != nil {
		t.Fatal(err)
	}
	_, err = cards.StatementsOverview(ctx, f.conn, bare, "2026-04-01")
	var e *errs.Error
	if !errors.As(err, &e) || e.Code != "card_cycle_missing" {
		t.Fatalf("no settings: %v", err)
	}
	// Settings can be set later, and refused on other accounts.
	if err := bookkeeping.SetCardSettings(ctx, f.conn, bare, 5, 12); err != nil {
		t.Fatal(err)
	}
	if _, err := cards.StatementsOverview(ctx, f.conn, bare, "2026-04-01"); err != nil {
		t.Fatal(err)
	}
	if err := bookkeeping.SetCardSettings(ctx, f.conn, f.bank, 5, 12); !errors.As(err, &e) || e.Code != "card_not_a_card" {
		t.Fatalf("bank: %v", err)
	}
	if err := bookkeeping.SetCardSettings(ctx, f.conn, bare, 0, 12); !errors.As(err, &e) || e.Code != "card_settings_invalid" {
		t.Fatalf("half settings: %v", err)
	}
	if err := bookkeeping.SetCardSettings(ctx, f.conn, bare, 0, 0); err != nil {
		t.Fatalf("clear: %v", err)
	}
	if _, err := bookkeeping.CreateAccount(ctx, f.conn, bookkeeping.NewAccount{Name: "Outra", Kind: bookkeeping.KindChecking, ClosingDay: 5, DueDay: 10}); !errors.As(err, &e) || e.Code != "card_not_a_card" {
		t.Fatalf("checking with days: %v", err)
	}
}

func TestLedgersNeverMix(t *testing.T) {
	a := newFixture(t, 10, 17)
	b := newFixture(t, 25, 5)
	a.purchase(5000, "2026-04-02", "only in A")
	ovB, err := cards.StatementsOverview(context.Background(), b.conn, b.card, "2026-04-05")
	if err != nil {
		t.Fatal(err)
	}
	if ovB.Open.Total != 0 || len(ovB.Closed) != 0 {
		t.Fatalf("B sees A: %+v", ovB)
	}
}
