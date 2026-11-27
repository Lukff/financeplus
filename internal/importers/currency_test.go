package importers_test

import (
	"errors"
	"strings"
	"testing"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/categorize"
	"financeplus/internal/db"
	"financeplus/internal/importers"
	"financeplus/internal/importers/ofx"
)

func testSHA(ch string) string { return strings.Repeat(ch, 64) }

func (l *ledger) usdAccount(name string) int64 {
	l.t.Helper()
	id, err := bookkeeping.CreateAccount(l.ctx, l.conn, bookkeeping.NewAccount{
		Name: name, Kind: bookkeeping.KindChecking, GroupName: "Grupo " + name, Currency: "USD",
	})
	if err != nil {
		l.t.Fatal(err)
	}
	return id
}

func (l *ledger) setRate(date, rate string) {
	l.t.Helper()
	if _, err := bookkeeping.AddRate(l.ctx, l.conn, date, "USD", rate); err != nil {
		l.t.Fatal(err)
	}
}

func ofxStatement(cur string, fitid string, date string, amount string, memo string, bal string) importers.Statement {
	raw := "OFXHEADER:100\nDATA:OFXSGML\nVERSION:102\nSECURITY:NONE\nENCODING:USASCII\nCHARSET:1252\nCOMPRESSION:NONE\nOLDFILEUID:NONE\nNEWFILEUID:NONE\n" +
		"<OFX><SIGNONMSGSRSV1><SONRS><STATUS><CODE>0<SEVERITY>INFO</STATUS><DTSERVER>20260320000000<LANGUAGE>ENG</SONRS></SIGNONMSGSRSV1>" +
		"<BANKMSGSRSV1><STMTTRNRS><TRNUID>1<STATUS><CODE>0<SEVERITY>INFO</STATUS><STMTRS>" +
		"<CURDEF>" + cur + "</CURDEF>" +
		"<BANKACCTFROM><BANKID>001<ACCTID>USD-1<ACCTTYPE>CHECKING</BANKACCTFROM>" +
		"<BANKTRANLIST><DTSTART>20260301000000<DTEND>20260331000000" +
		"<STMTTRN><TRNTYPE>DEBIT<DTPOSTED>" + date + "120000<TRNAMT>" + amount + "<FITID>" + fitid + "<MEMO>" + memo + "</STMTTRN>" +
		"</BANKTRANLIST><LEDGERBAL><BALAMT>" + bal + "<DTASOF>20260320000000</LEDGERBAL></STMTRS></STMTTRNRS></BANKMSGSRSV1></OFX>"
	st, err := ofx.Importer{}.Parse([]byte(raw))
	if err != nil {
		panic(err)
	}
	return st
}

func TestForeignCurrencyImportWithAndWithoutRate(t *testing.T) {
	l := newLedger(t)
	usd := l.usdAccount("Dólar")
	l.setRate("2026-03-01", "5.50") // 1 USD = 5.50 BRL

	// Statement in EUR into USD account is refused with ErrUnsupportedCurrency (expected=USD).
	eurSt := ofxStatement("EUR", "fit-eur", "20260310", "-10.00", "Coffee", "-10.00")
	if _, err := importers.Plan(l.ctx, l.conn, importers.PlanInput{AccountID: usd, Statement: eurSt}); !errors.Is(err, importers.ErrUnsupportedCurrency) {
		t.Fatalf("expected ErrUnsupportedCurrency, got %v", err)
	}

	// Statement in USD on 2026-03-10 uses the 2026-03-01 rate: -$10.00 -> -R$55.00.
	usdSt := ofxStatement("USD", "fit-1", "20260310", "-10.00", "Coffee", "-10.00")
	plan, err := importers.Plan(l.ctx, l.conn, importers.PlanInput{AccountID: usd, Statement: usdSt, FileName: "usd1.ofx", FileSHA256: testSHA("a")})
	if err != nil {
		t.Fatal(err)
	}
	if plan.AccountCurrency != "USD" || plan.MainCurrency != "BRL" {
		t.Fatalf("currencies = %s/%s", plan.AccountCurrency, plan.MainCurrency)
	}
	if plan.Lines[0].MainAmount == nil || *plan.Lines[0].MainAmount != -5500 || plan.Lines[0].RateDate != "2026-03-01" {
		t.Fatalf("line 0 main = %v (%s)", plan.Lines[0].MainAmount, plan.Lines[0].RateDate)
	}
	if plan.Balance == nil || plan.Balance.Difference != 0 {
		t.Fatalf("balance check = %+v", plan.Balance)
	}

	res, err := importers.Commit(l.ctx, l.conn, plan, nil)
	if err != nil {
		t.Fatal(err)
	}
	splits, err := db.ListSplitDetails(l.ctx, l.conn, res.TransactionIDs[0])
	if err != nil {
		t.Fatal(err)
	}
	if *splits[0].Amount != -5500 || *splits[0].Quantity != -1000 || *splits[1].Amount != 5500 {
		t.Fatalf("unexpected splits: %+v", splits)
	}

	// Re-importing the same file detects exact duplicate via quantity.
	dupPlan, err := importers.Plan(l.ctx, l.conn, importers.PlanInput{AccountID: usd, Statement: usdSt})
	if err != nil || dupPlan.Lines[0].Status != importers.StatusDuplicate {
		t.Fatalf("duplicate check failed: %+v %v", dupPlan.Lines, err)
	}

	// Statement dated before any rate (2026-02-15) leaves MainAmount nil; Commit requires override.
	noRateSt := ofxStatement("USD", "fit-2", "20260215", "-20.00", "Book", "-30.00")
	noRatePlan, err := importers.Plan(l.ctx, l.conn, importers.PlanInput{AccountID: usd, Statement: noRateSt, FileName: "usd2.ofx", FileSHA256: testSHA("b")})
	if err != nil {
		t.Fatal(err)
	}
	if noRatePlan.Lines[0].MainAmount != nil {
		t.Fatalf("expected nil MainAmount, got %v", *noRatePlan.Lines[0].MainAmount)
	}
	if _, err := importers.Commit(l.ctx, l.conn, noRatePlan, nil); !errors.Is(err, importers.ErrMissingMainAmount) {
		t.Fatalf("expected ErrMissingMainAmount, got %v", err)
	}
	res2, err := importers.Commit(l.ctx, l.conn, noRatePlan, nil, importers.WithMainAmounts(map[int]int64{0: -10400}))
	if err != nil {
		t.Fatal(err)
	}
	splits2, _ := db.ListSplitDetails(l.ctx, l.conn, res2.TransactionIDs[0])
	if *splits2[0].Amount != -10400 || *splits2[0].Quantity != -2000 {
		t.Fatalf("override splits = %+v", splits2)
	}
}

func TestForeignCurrencyQuantityMatchesAndUndo(t *testing.T) {
	l := newLedger(t)
	usd := l.usdAccount("Dólar")
	l.setRate("2026-03-01", "5.00") // 1 USD = 5.00 BRL

	// Manual USD entry (-$15.00 = -R$75.00) -> StatusPossibleDuplicate matches quantity -1500.
	_, err := bookkeeping.PostTransaction(l.ctx, l.conn, bookkeeping.TransactionInput{
		Date: "2026-03-10", Description: "Lunch", Status: bookkeeping.StatusPosted,
		Splits: []bookkeeping.SplitInput{
			{AccountID: l.expenses, Amount: bookkeeping.Amt(7500), Quantity: bookkeeping.Amt(7500)},
			{AccountID: usd, Amount: bookkeeping.Amt(-7500), Quantity: bookkeeping.Amt(-1500)},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Forecast USD entry (-$30.00 = -R$150.00) -> matchForecasts matches quantity -3000.
	fTx, err := bookkeeping.PostTransaction(l.ctx, l.conn, bookkeeping.TransactionInput{
		Date: "2026-03-12", Description: "Cloud", Status: bookkeeping.StatusForecast,
		Splits: []bookkeeping.SplitInput{
			{AccountID: l.expenses, Amount: bookkeeping.Amt(15000), Quantity: bookkeeping.Amt(15000)},
			{AccountID: usd, Amount: bookkeeping.Amt(-15000), Quantity: bookkeeping.Amt(-3000)},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	st := importers.Statement{
		Info: importers.StatementInfo{SourceID: "ofx", AccountKind: importers.KindBank, Currency: "USD"},
		Lines: []importers.StatementLine{
			{Date: "2026-03-11", Amount: -1500, Description: "Lunch", ExternalID: "f1"},
			{Date: "2026-03-12", Amount: -3000, Description: "Cloud", ExternalID: "f2"},
		},
	}
	plan, err := importers.Plan(l.ctx, l.conn, importers.PlanInput{AccountID: usd, Statement: st, FileName: "qty.ofx", FileSHA256: testSHA("c")})
	if err != nil {
		t.Fatal(err)
	}
	if plan.Lines[0].Status != importers.StatusPossibleDuplicate {
		t.Fatalf("line 0 status = %s, want possible_duplicate", plan.Lines[0].Status)
	}
	if plan.Lines[1].Forecast == nil || plan.Lines[1].Forecast.Best.TransactionID != fTx {
		t.Fatalf("line 1 forecast = %+v", plan.Lines[1].Forecast)
	}

	// Commit promoting the forecast, then check PreviewUndo reports 0 Edited and UndoImport succeeds.
	res, err := importers.Commit(l.ctx, l.conn, plan, nil, importers.WithForecasts(map[int]int64{1: fTx}))
	if err != nil {
		t.Fatal(err)
	}
	prev, err := bookkeeping.PreviewUndo(l.ctx, l.conn, res.BatchID)
	if err != nil {
		t.Fatal(err)
	}
	if prev.Edited != 0 || prev.Demote != 1 {
		t.Fatalf("unexpected undo preview: %+v", prev)
	}
	if _, err := bookkeeping.UndoImport(l.ctx, l.conn, res.BatchID, false); err != nil {
		t.Fatal(err)
	}
}

func TestForeignCurrencyTransferPairsAndCrossCurrencyCounterparts(t *testing.T) {
	l := newLedger(t)
	usd1 := l.usdAccount("USD A")
	usd2 := l.usdAccount("USD B")
	l.setRate("2026-03-01", "5.00")

	// Import -1000 into checking (BRL) with FITID "pair-1".
	brlSt := importers.Statement{
		Info:  importers.StatementInfo{SourceID: "ofx", AccountKind: importers.KindBank, Currency: "BRL"},
		Lines: []importers.StatementLine{{Date: "2026-03-10", Amount: -1000, Description: "Out", ExternalID: "pair-1"}},
	}
	brlPlan, err := importers.Plan(l.ctx, l.conn, importers.PlanInput{AccountID: l.checking, Statement: brlSt, FileName: "brl.ofx", FileSHA256: testSHA("d")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := importers.Commit(l.ctx, l.conn, brlPlan, nil); err != nil {
		t.Fatal(err)
	}

	// Importing +1000 with same FITID "pair-1" into USD account must NOT be StatusTransferPair (different currency).
	usdSt := importers.Statement{
		Info:  importers.StatementInfo{SourceID: "ofx", AccountKind: importers.KindBank, Currency: "USD"},
		Lines: []importers.StatementLine{{Date: "2026-03-10", Amount: 1000, Description: "In", ExternalID: "pair-1"}},
	}
	usdPlan, err := importers.Plan(l.ctx, l.conn, importers.PlanInput{AccountID: usd1, Statement: usdSt, FileName: "usd3.ofx", FileSHA256: testSHA("e")})
	if err != nil {
		t.Fatal(err)
	}
	if usdPlan.Lines[0].Status == importers.StatusTransferPair {
		t.Fatalf("cross-currency FITID should not be StatusTransferPair")
	}

	// Cross-currency own-account counterpart (USD -> BRL): requires counterpart amount or main amount.
	if _, err := importers.Commit(l.ctx, l.conn, usdPlan, nil,
		importers.WithCounterparts(importers.CounterpartChoices{0: l.checking}),
		importers.WithCounterpartAmounts(map[int]int64{0: -5200}),
	); err != nil {
		t.Fatal(err)
	}

	// Same-currency transfer pair between usd1 and usd2: StatusTransferPair -> LinkTransfer -> UndoImport.
	usdOut := importers.Statement{
		Info:  importers.StatementInfo{SourceID: "ofx", AccountKind: importers.KindBank, Currency: "USD"},
		Lines: []importers.StatementLine{{Date: "2026-03-12", Amount: -2500, Description: "To B", ExternalID: "usd-pair"}},
	}
	p1, err := importers.Plan(l.ctx, l.conn, importers.PlanInput{AccountID: usd1, Statement: usdOut, FileName: "usd4.ofx", FileSHA256: testSHA("f")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := importers.Commit(l.ctx, l.conn, p1, nil); err != nil {
		t.Fatal(err)
	}
	usdIn := importers.Statement{
		Info:  importers.StatementInfo{SourceID: "ofx", AccountKind: importers.KindBank, Currency: "USD"},
		Lines: []importers.StatementLine{{Date: "2026-03-12", Amount: 2500, Description: "From A", ExternalID: "usd-pair"}},
	}
	p2, err := importers.Plan(l.ctx, l.conn, importers.PlanInput{AccountID: usd2, Statement: usdIn, FileName: "usd5.ofx", FileSHA256: testSHA("1")})
	if err != nil {
		t.Fatal(err)
	}
	if p2.Lines[0].Status != importers.StatusTransferPair {
		t.Fatalf("same-currency USD pair status = %s, want transfer_pair", p2.Lines[0].Status)
	}
	res2, err := importers.Commit(l.ctx, l.conn, p2, importers.Decisions{0: importers.ActionLink})
	if err != nil {
		t.Fatal(err)
	}
	prev2, err := bookkeeping.PreviewUndo(l.ctx, l.conn, res2.BatchID)
	if err != nil || prev2.Unlink != 1 || prev2.LinkChanged != 0 {
		t.Fatalf("link undo preview = %+v %v", prev2, err)
	}
	if _, err := bookkeeping.UndoImport(l.ctx, l.conn, res2.BatchID, false); err != nil {
		t.Fatal(err)
	}
}

func TestForeignCurrencyRuleAmountBounds(t *testing.T) {
	l := newLedger(t)
	usd := l.usdAccount("Dólar")
	l.setRate("2026-03-01", "5.00") // -$20.00 = -R$100.00
	tagMain := l.tag("Alto BRL")
	tagAcct := l.tag("Faixa USD")

	minMain := int64(9000) // R$90.00 (matches R$100.00, not $20.00)
	l.rule(bookkeeping.RuleInput{
		Name:       "Unscoped BRL",
		Conditions: categorize.Conditions{AmountMin: &minMain},
		Actions:    categorize.Actions{TagIDs: []int64{tagMain}},
	})
	minAcct, maxAcct := int64(1500), int64(2500) // $15..$25 (matches $20.00, not R$100.00)
	l.rule(bookkeeping.RuleInput{
		Name: "Scoped USD", Continue: true,
		Conditions: categorize.Conditions{AccountID: usd, AmountMin: &minAcct, AmountMax: &maxAcct},
		Actions:    categorize.Actions{TagIDs: []int64{tagAcct}},
	})

	st := ofxStatement("USD", "fit-rule", "20260310", "-20.00", "Software", "-20.00")
	plan, err := importers.Plan(l.ctx, l.conn, importers.PlanInput{AccountID: usd, Statement: st, FileName: "qty.ofx", FileSHA256: testSHA("c")})
	if err != nil {
		t.Fatal(err)
	}
	got := plan.Lines[0].Rules.TagIDs
	if len(got) != 1 || got[0] != tagMain {
		// Unscoped rule (Priority 1, Continue=false) matched main amount and stopped; verify scoped also matches directly.
		t.Fatalf("expected unscoped rule to match main amount [%d], got %v", tagMain, got)
	}
	// When no rate exists, unscoped rule must NOT match, while account-scoped rule MUST match quantity.
	stNoRate := ofxStatement("USD", "fit-rule-2", "20260210", "-20.00", "Software", "-20.00")
	plan2, err := importers.Plan(l.ctx, l.conn, importers.PlanInput{AccountID: usd, Statement: stNoRate})
	if err != nil {
		t.Fatal(err)
	}
	got2 := plan2.Lines[0].Rules.TagIDs
	if len(got2) != 1 || got2[0] != tagAcct {
		t.Fatalf("expected account-scoped rule to match quantity [%d], got %v", tagAcct, got2)
	}
}
