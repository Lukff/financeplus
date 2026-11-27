package bookkeeping_test

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/currency"
	"financeplus/internal/db"
	"financeplus/internal/schedule"
)

func openUSDTestLedger(t *testing.T) (*sql.DB, context.Context) {
	t.Helper()
	ctx := context.Background()
	conn, err := db.CreateWithCurrency(ctx, filepath.Join(t.TempDir(), "usd.db"), "id-usd", "USD Ledger", "USD")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn, ctx
}

func openBRLTestLedger(t *testing.T) (*sql.DB, context.Context) {
	t.Helper()
	ctx := context.Background()
	conn, err := db.CreateWithCurrency(ctx, filepath.Join(t.TempDir(), "brl.db"), "id-brl", "BRL Ledger", "BRL")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn, ctx
}

func assertCleanIntegrity(t *testing.T, ctx context.Context, conn *sql.DB) {
	t.Helper()
	issues, err := bookkeeping.CheckIntegrity(ctx, conn)
	if err != nil {
		t.Fatalf("CheckIntegrity: %v", err)
	}
	if len(issues) != 0 {
		t.Fatalf("CheckIntegrity issues = %+v", issues)
	}
}

func TestUSDLedgerAndForeignAccountLifecycle(t *testing.T) {
	conn, ctx := openUSDTestLedger(t)

	// Root accounts should all be USD.
	nodes, err := bookkeeping.ListAccounts(ctx, conn)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range nodes {
		if n.Currency != "USD" {
			t.Fatalf("root %s has currency %q, want USD", n.Name, n.Currency)
		}
	}

	// Disallowed foreign kinds.
	for _, k := range []bookkeeping.Kind{bookkeeping.KindCreditCard, bookkeeping.KindIncomeSource} {
		_, err := bookkeeping.CreateAccount(ctx, conn, bookkeeping.NewAccount{
			Name: "Bad", Kind: k, GroupName: "Cards", Currency: "BRL",
		})
		if !errors.Is(err, bookkeeping.ErrCurrencyNotAllowed) {
			t.Errorf("CreateAccount(%s, BRL) err = %v, want ErrCurrencyNotAllowed", k, err)
		}
	}

	// Foreign account with opening balance requires OpeningMainAmount.
	_, err = bookkeeping.CreateAccount(ctx, conn, bookkeeping.NewAccount{
		Name: "Nubank BRL", Kind: bookkeeping.KindChecking, GroupName: "Banks", Currency: "BRL",
		OpeningBalance: bookkeeping.Amt(55000), OpeningDate: "2026-01-01",
		OpeningDescription: "Opening", OpeningAccountName: "Opening Balances",
	})
	if !errors.Is(err, bookkeeping.ErrMissingMainAmount) {
		t.Fatalf("missing OpeningMainAmount err = %v, want ErrMissingMainAmount", err)
	}

	// Create foreign BRL account with opening balance (R$ 550.00 = US$ 100.00).
	brlID, err := bookkeeping.CreateAccount(ctx, conn, bookkeeping.NewAccount{
		Name: "Nubank BRL", Kind: bookkeeping.KindChecking, GroupName: "Banks", Currency: "BRL",
		OpeningBalance: bookkeeping.Amt(55000), OpeningMainAmount: bookkeeping.Amt(10000),
		OpeningDate: "2026-01-01", OpeningDescription: "Opening", OpeningAccountName: "Opening Balances",
	})
	if err != nil {
		t.Fatalf("CreateAccount foreign: %v", err)
	}
	assertCleanIntegrity(t, ctx, conn)

	// Currency cannot change once account has splits.
	if err := bookkeeping.SetAccountCurrency(ctx, conn, brlID, "USD"); !errors.Is(err, bookkeeping.ErrCurrencyImmutable) {
		t.Fatalf("SetAccountCurrency after splits = %v, want ErrCurrencyImmutable", err)
	}

	// Currency CAN change before splits.
	eurID, err := bookkeeping.CreateAccount(ctx, conn, bookkeeping.NewAccount{
		Name: "Wise", Kind: bookkeeping.KindChecking, GroupName: "Banks", Currency: "EUR",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := bookkeeping.SetAccountCurrency(ctx, conn, eurID, "GBP"); err != nil {
		t.Fatalf("SetAccountCurrency before splits: %v", err)
	}
	// Unknown currency refused.
	if err := bookkeeping.SetAccountCurrency(ctx, conn, eurID, "XYZ"); !errors.Is(err, currency.ErrUnknownCurrency) {
		t.Fatalf("unknown currency err = %v", err)
	}

	// OpeningBalance read & update on foreign account.
	ob, err := bookkeeping.GetOpeningBalance(ctx, conn, brlID)
	if err != nil || ob.Currency != "BRL" || ob.Amount != 55000 || ob.MainAmount != 10000 {
		t.Fatalf("GetOpeningBalance = %+v, %v", ob, err)
	}
	res, err := bookkeeping.SetOpeningBalance(ctx, conn, bookkeeping.OpeningBalanceInput{
		AccountID: brlID, Amount: 60000, MainAmount: bookkeeping.Amt(11000), Date: "2026-01-01",
		Description: "Opening", OpeningAccountName: "Opening Balances",
	})
	if err != nil || res.Outcome != bookkeeping.OpeningUpdated {
		t.Fatalf("SetOpeningBalance = %+v, %v", res, err)
	}
	assertCleanIntegrity(t, ctx, conn)
}

func TestForeignEntriesSplitsBatchCloseAndReconcile(t *testing.T) {
	conn, ctx := openBRLTestLedger(t)

	checkingBRL, err := bookkeeping.CreateAccount(ctx, conn, bookkeeping.NewAccount{
		Name: "Itaú", Kind: bookkeeping.KindChecking, GroupName: "Bancos",
	})
	if err != nil {
		t.Fatal(err)
	}
	otherBRL, err := bookkeeping.CreateAccount(ctx, conn, bookkeeping.NewAccount{
		Name: "Nubank", Kind: bookkeeping.KindChecking, GroupName: "Bancos",
	})
	if err != nil {
		t.Fatal(err)
	}
	wiseUSD, err := bookkeeping.CreateAccount(ctx, conn, bookkeeping.NewAccount{
		Name: "Wise USD", Kind: bookkeeping.KindChecking, GroupName: "Bancos", Currency: "USD",
	})
	if err != nil {
		t.Fatal(err)
	}

	// Foreign expense without FromQuantity is refused.
	_, err = bookkeeping.PostEntry(ctx, conn, bookkeeping.EntryInput{
		Kind: bookkeeping.EntryExpense, Amount: 5500, FromID: wiseUSD, Date: "2026-02-01", Description: "Lunch",
	})
	if !errors.Is(err, bookkeeping.ErrInvalidQuantity) {
		t.Fatalf("foreign expense without qty err = %v", err)
	}

	// Transfer BRL -> USD: R$ 550.00 -> US$ 100.00.
	txTransfer, err := bookkeeping.PostEntry(ctx, conn, bookkeeping.EntryInput{
		Kind: bookkeeping.EntryTransfer, Amount: 55000, ToQuantity: 10000,
		FromID: checkingBRL, ToID: wiseUSD, Date: "2026-02-01", Description: "Cambio",
	})
	if err != nil {
		t.Fatalf("PostEntry transfer: %v", err)
	}

	// Expense from USD: US$ 20.00 = R$ 110.00.
	txExp, err := bookkeeping.PostEntry(ctx, conn, bookkeeping.EntryInput{
		Kind: bookkeeping.EntryExpense, Amount: 11000, FromQuantity: 2000,
		FromID: wiseUSD, Date: "2026-02-02", Description: "SaaS",
	})
	if err != nil {
		t.Fatalf("PostEntry expense: %v", err)
	}

	// UpdateTransaction on USD expense: US$ 25.00 = R$ 137.50.
	if err := bookkeeping.UpdateTransaction(ctx, conn, txExp, bookkeeping.EntryInput{
		Kind: bookkeeping.EntryExpense, Amount: 13750, FromQuantity: 2500,
		FromID: wiseUSD, Date: "2026-02-02", Description: "SaaS updated",
	}); err != nil {
		t.Fatalf("UpdateTransaction: %v", err)
	}

	// Advanced splits via CreateTransaction and UpdateTransactionSplits.
	expRoot, _ := db.RootAccountID(ctx, conn, bookkeeping.TypeExpense)
	txSplit, err := bookkeeping.CreateTransaction(ctx, conn, bookkeeping.NewTransaction{
		Header: bookkeeping.TransactionHeader{Date: "2026-02-03", Description: "Split USD"},
		Splits: []bookkeeping.SplitEdit{
			{AccountID: wiseUSD, Amount: -5500, Quantity: bookkeeping.Amt(-1000)},
			{AccountID: expRoot, Amount: 3000},
			{AccountID: expRoot, Amount: 2500},
		},
	})
	if err != nil {
		t.Fatalf("CreateTransaction: %v", err)
	}
	det, err := bookkeeping.GetTransactionDetail(ctx, conn, txSplit)
	if err != nil || det.Splits[0].AccountCurrency != "USD" || *det.Splits[0].Quantity != -1000 {
		t.Fatalf("GetTransactionDetail = %+v, %v", det, err)
	}

	// ListAccounts: Bancos placeholder (BRL) sums checkingBRL + otherBRL, excludes wiseUSD.
	nodes, err := bookkeeping.ListAccounts(ctx, conn)
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]bookkeeping.AccountNode{}
	for _, n := range nodes {
		byName[n.Name] = n
	}
	// wiseUSD balance = +10000 - 2500 - 1000 = +6500 (US$ 65.00)
	if byName["Wise USD"].Balance != 6500 || byName["Wise USD"].Currency != "USD" {
		t.Fatalf("Wise USD node = %+v", byName["Wise USD"])
	}
	// Bancos (BRL) total = -55000 (checkingBRL) + 35750 (wiseUSD 6500 * 5.50) = -19250.
	if byName["Bancos"].Total != -19250 {
		t.Fatalf("Bancos total = %d, want -19250", byName["Bancos"].Total)
	}

	// BatchUpdate refuses moving counterpart to an account in another currency.
	_, err = bookkeeping.BatchUpdate(ctx, conn, []int64{txTransfer}, bookkeeping.BatchChanges{
		Counterpart: &bookkeeping.CounterpartChange{RegisterAccountID: checkingBRL, AccountID: otherBRL},
	})
	if !errors.Is(err, bookkeeping.ErrBatchCounterpartCurrency) {
		t.Fatalf("BatchUpdate currency mismatch err = %v, want ErrBatchCounterpartCurrency", err)
	}

	// SetAccountClosed refuses closing wiseUSD while it has non-zero balance.
	if err := bookkeeping.SetAccountClosed(ctx, conn, wiseUSD, true); !errors.Is(err, bookkeeping.ErrBalanceNotZero) {
		t.Fatalf("SetAccountClosed wiseUSD err = %v", err)
	}

	// ReconcileStart on wiseUSD uses quantity (6500), not amount.
	rec, err := bookkeeping.ReconcileStart(ctx, conn, wiseUSD, "2026-02-28", 6500)
	if err != nil || len(rec.Candidates) != 3 {
		t.Fatalf("ReconcileStart = %+v, %v", rec, err)
	}
	var sumCand int64
	for _, c := range rec.Candidates {
		sumCand += c.Amount
	}
	if sumCand != 6500 {
		t.Fatalf("reconcile candidates sum = %d, want 6500", sumCand)
	}

	assertCleanIntegrity(t, ctx, conn)
}

func TestCheckIntegrityCurrencyInvariants(t *testing.T) {
	conn, ctx := openBRLTestLedger(t)
	wiseUSD, err := bookkeeping.CreateAccount(ctx, conn, bookkeeping.NewAccount{
		Name: "Wise", Kind: bookkeeping.KindChecking, GroupName: "Bancos", Currency: "USD",
	})
	if err != nil {
		t.Fatal(err)
	}
	// Insert invalid price directly to verify CheckIntegrity catches it.
	if _, err := conn.ExecContext(ctx, `INSERT INTO prices (date, currency, num, den) VALUES ('2026-01-01', 'BRL', 1, 1)`); err != nil {
		t.Fatal(err)
	}
	// Insert foreign split with wrong sign via raw SQL.
	txID, _ := db.InsertTransaction(ctx, conn, db.TransactionRow{Date: "2026-01-02", Description: "Bad", Status: "posted"})
	expRoot, _ := db.RootAccountID(ctx, conn, bookkeeping.TypeExpense)
	if _, err := conn.ExecContext(ctx, `INSERT INTO splits (transaction_id, account_id, amount, quantity) VALUES (?, ?, -100, 50), (?, ?, 100, 100)`, txID, wiseUSD, txID, expRoot); err != nil {
		t.Fatal(err)
	}

	issues, err := bookkeeping.CheckIntegrity(ctx, conn)
	if err != nil {
		t.Fatal(err)
	}
	codes := map[string]bool{}
	for _, is := range issues {
		codes[is.Code] = true
	}
	if !codes[bookkeeping.IssueInvalidPrice] || !codes[bookkeeping.IssueForeignSplitInvalidQuantity] {
		t.Fatalf("expected invalid_price and foreign_split_invalid_quantity, got %+v", issues)
	}
}

func TestForeignScheduleEstimateAndDetection(t *testing.T) {
	conn, ctx := openBRLTestLedger(t)
	wiseUSD, err := bookkeeping.CreateAccount(ctx, conn, bookkeeping.NewAccount{
		Name: "Wise USD", Kind: bookkeeping.KindChecking, GroupName: "Bancos", Currency: "USD",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.InsertPrice(ctx, conn, "2026-01-01", "USD", 5, 1); err != nil {
		t.Fatal(err)
	}
	schedID, err := bookkeeping.CreateSchedule(ctx, conn, bookkeeping.ScheduleInput{
		Name:        "Cloud USD",
		Kind:        bookkeeping.EntryExpense,
		FromID:      wiseUSD,
		AmountState: bookkeeping.AmountFixed,
		Amount:      2000, // $20.00 USD
		Rule:        schedule.Rule{Day: schedule.DayPart{Kind: schedule.DaysList, Days: []int{10}}, Month: schedule.MonthPart{Kind: schedule.MonthsAny}, Start: "2026-01-10"},
		Today:       "2026-01-05",
	})
	if err != nil {
		t.Fatalf("CreateSchedule foreign: %v", err)
	}
	due, err := bookkeeping.DueForecasts(ctx, conn, "2026-01-05", 60)
	if err != nil || len(due) == 0 {
		t.Fatalf("DueForecasts = %+v, %v", due, err)
	}
	if due[0].Currency != "USD" || due[0].Amount != 2000 {
		t.Fatalf("DueForecasts[0] = %+v, want USD 2000", due[0])
	}
	// Realize 3 occurrences with varying BRL exchange rates (R$ 100, R$ 110, R$ 120) for $20.00 USD.
	for i, brlAmt := range []int64{10000, 11000, 12000} {
		if i >= len(due) {
			break
		}
		if err := bookkeeping.RealizeForecast(ctx, conn, bookkeeping.RealizeInput{
			TransactionID: due[i].TransactionID,
			Date:          due[i].Date,
			Amount:        brlAmt,
			Quantity:      2000,
		}); err != nil {
			t.Fatalf("RealizeForecast %d: %v", i, err)
		}
	}
	avg, ok, err := bookkeeping.ScheduleEstimate(ctx, conn, schedID)
	if err != nil || !ok || avg != 2000 {
		t.Fatalf("ScheduleEstimate = %d, %v, %v (want 2000)", avg, ok, err)
	}

	// DetectSchedules compares quantity ($15.00 USD each) even when BRL swings >3% (R$ 75 -> R$ 90).
	for i, d := range []struct {
		date string
		brl  int64
	}{
		{"2026-01-15", 7500},
		{"2026-02-15", 8200},
		{"2026-03-15", 9000},
	} {
		if _, err := bookkeeping.PostEntry(ctx, conn, bookkeeping.EntryInput{
			Kind:         bookkeeping.EntryExpense,
			Amount:       d.brl,
			FromQuantity: 1500,
			FromID:       wiseUSD,
			Date:         d.date,
			Description:  "Streaming USD",
		}); err != nil {
			t.Fatalf("PostEntry %d: %v", i, err)
		}
	}
	found, err := bookkeeping.DetectSchedules(ctx, conn, "2026-04-01")
	if err != nil {
		t.Fatalf("DetectSchedules: %v", err)
	}
	var sawStreaming bool
	for _, s := range found {
		if s.Description == "Streaming USD" && s.Amount == 1500 {
			sawStreaming = true
		}
	}
	if !sawStreaming {
		t.Fatalf("expected Streaming USD suggestion at 1500 USD despite BRL FX swings, got %+v", found)
	}
	assertCleanIntegrity(t, ctx, conn)
}

func TestTwoForeignCurrencyTransfer(t *testing.T) {
	conn, ctx := openBRLTestLedger(t)
	wiseUSD, err := bookkeeping.CreateAccount(ctx, conn, bookkeeping.NewAccount{
		Name: "Wise USD", Kind: bookkeeping.KindChecking, GroupName: "Bancos", Currency: "USD",
	})
	if err != nil {
		t.Fatal(err)
	}
	wiseEUR, err := bookkeeping.CreateAccount(ctx, conn, bookkeeping.NewAccount{
		Name: "Wise EUR", Kind: bookkeeping.KindChecking, GroupName: "Bancos", Currency: "EUR",
	})
	if err != nil {
		t.Fatal(err)
	}

	// Missing main-currency amount is refused.
	if _, err := bookkeeping.PostEntry(ctx, conn, bookkeeping.EntryInput{
		Kind:         bookkeeping.EntryTransfer,
		Amount:       0,
		FromQuantity: 10000,
		ToQuantity:   9200,
		FromID:       wiseUSD,
		ToID:         wiseEUR,
		Date:         "2026-02-10",
		Description:  "USD to EUR",
	}); !errors.Is(err, bookkeeping.ErrAmountNotPositive) {
		t.Fatalf("missing main amount err = %v, want ErrAmountNotPositive", err)
	}

	// Explicit main-currency amount succeeds and stores both foreign quantities.
	txID, err := bookkeeping.PostEntry(ctx, conn, bookkeeping.EntryInput{
		Kind:         bookkeeping.EntryTransfer,
		Amount:       55000,
		FromQuantity: 10000,
		ToQuantity:   9200,
		FromID:       wiseUSD,
		ToID:         wiseEUR,
		Date:         "2026-02-10",
		Description:  "USD to EUR",
	})
	if err != nil {
		t.Fatalf("PostEntry USD->EUR: %v", err)
	}
	det, err := bookkeeping.GetTransactionDetail(ctx, conn, txID)
	if err != nil || len(det.Splits) != 2 {
		t.Fatalf("GetTransactionDetail = %+v, %v", det, err)
	}
	// Splits are To (debit) first, From (credit) second.
	if *det.Splits[0].Amount != 55000 || *det.Splits[0].Quantity != 9200 ||
		*det.Splits[1].Amount != -55000 || *det.Splits[1].Quantity != -10000 {
		t.Fatalf("splits = %+v", det.Splits)
	}
	assertCleanIntegrity(t, ctx, conn)
}

func TestRatesCRUDAndCombinedList(t *testing.T) {
	conn, ctx := openBRLTestLedger(t)
	wiseUSD, err := bookkeeping.CreateAccount(ctx, conn, bookkeeping.NewAccount{
		Name: "Wise USD", Kind: bookkeeping.KindChecking, GroupName: "Bancos", Currency: "USD",
	})
	if err != nil {
		t.Fatal(err)
	}

	// Same-currency and invalid-date checks.
	if _, err := bookkeeping.AddRate(ctx, conn, "2026-02-01", "BRL", "1.00"); !errors.Is(err, bookkeeping.ErrRateSameCurrency) {
		t.Fatalf("same currency err = %v, want ErrRateSameCurrency", err)
	}
	if _, err := bookkeeping.AddRate(ctx, conn, "bad-date", "USD", "5.50"); !errors.Is(err, bookkeeping.ErrInvalidDate) {
		t.Fatalf("bad date err = %v, want ErrInvalidDate", err)
	}

	// Add manual rate with Brazilian decimal comma.
	id, err := bookkeeping.AddRate(ctx, conn, "2026-02-05", "USD", "5,50")
	if err != nil {
		t.Fatalf("AddRate: %v", err)
	}
	// Entry-derived rate on the same day.
	if _, err := bookkeeping.PostEntry(ctx, conn, bookkeeping.EntryInput{
		Kind: bookkeeping.EntryExpense, Amount: 5600, FromQuantity: 1000, FromID: wiseUSD,
		Date: "2026-02-05", Description: "Lunch",
	}); err != nil {
		t.Fatal(err)
	}

	rates, err := bookkeeping.ListRates(ctx, conn)
	if err != nil || len(rates) != 2 {
		t.Fatalf("ListRates = %+v, %v", rates, err)
	}
	// Manual rate breaks same-day tie ahead of entry-derived rate.
	if rates[0].Source != db.PriceSourceManual || rates[0].Num != 11 || rates[0].Den != 2 ||
		rates[1].Source != db.PriceSourceEntry {
		t.Fatalf("rates order/values = %+v", rates)
	}

	if err := bookkeeping.DeleteRate(ctx, conn, id); err != nil {
		t.Fatalf("DeleteRate: %v", err)
	}
	if err := bookkeeping.DeleteRate(ctx, conn, id); !errors.Is(err, bookkeeping.ErrRateNotFound) {
		t.Fatalf("DeleteRate missing err = %v, want ErrRateNotFound", err)
	}
	rates, err = bookkeeping.ListRates(ctx, conn)
	if err != nil || len(rates) != 1 || rates[0].Source != db.PriceSourceEntry {
		t.Fatalf("after delete ListRates = %+v, %v", rates, err)
	}
	assertCleanIntegrity(t, ctx, conn)
}

func TestHomeAndAccountsCurrencyTotals(t *testing.T) {
	conn, ctx := openBRLTestLedger(t)
	brlAcc, err := bookkeeping.CreateAccount(ctx, conn, bookkeeping.NewAccount{
		Name: "Itau", Kind: bookkeeping.KindChecking, GroupName: "Bancos",
		OpeningBalance: bookkeeping.Amt(100000), OpeningDate: "2026-01-01",
		OpeningDescription: "Saldo", OpeningAccountName: "Saldos iniciais",
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = brlAcc
	// Foreign account with NO rate yet.
	if _, err := bookkeeping.CreateAccount(ctx, conn, bookkeeping.NewAccount{
		Name: "Wise EUR", Kind: bookkeeping.KindChecking, GroupName: "Bancos", Currency: "EUR",
	}); err != nil {
		t.Fatal(err)
	}
	// Seed EUR balance without creating an entry-derived rate by using a direct USD account with rate vs EUR without.
	wiseUSD, err := bookkeeping.CreateAccount(ctx, conn, bookkeeping.NewAccount{
		Name: "Wise USD", Kind: bookkeeping.KindChecking, GroupName: "Bancos", Currency: "USD",
		OpeningBalance: bookkeeping.Amt(10000), OpeningMainAmount: bookkeeping.Amt(50000), OpeningDate: "2026-01-01",
		OpeningDescription: "Saldo", OpeningAccountName: "Saldos iniciais",
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = wiseUSD
	// Add manual USD rate on 2026-02-01 (1 USD = 5.50 BRL).
	if _, err := db.InsertPrice(ctx, conn, "2026-02-01", "USD", 11, 2); err != nil {
		t.Fatal(err)
	}

	home, err := bookkeeping.Home(ctx, conn, "2026-02-15")
	if err != nil {
		t.Fatal(err)
	}
	// 100000 BRL + (10000 * 5.50 = 55000) = 155000.
	if home.AssetsTotal != 155000 || home.NetWorth != 155000 {
		t.Fatalf("Home totals = %d / %d, want 155000", home.AssetsTotal, home.NetWorth)
	}
	// Delete the USD rate? Actually Home checks LatestRateOnOrBefore (10000*5.50). Let's test ListAccounts too.
	nodes, err := bookkeeping.ListAccounts(ctx, conn)
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]bookkeeping.AccountNode{}
	for _, n := range nodes {
		byName[n.Name] = n
	}
	if byName["Bancos"].Total != 155000 {
		t.Fatalf("Bancos Total = %d, want 155000", byName["Bancos"].Total)
	}
	if byName["Wise USD"].MainBalance == nil || *byName["Wise USD"].MainBalance != 55000 {
		t.Fatalf("Wise USD MainBalance = %v, want 55000", byName["Wise USD"].MainBalance)
	}
	assertCleanIntegrity(t, ctx, conn)
}
