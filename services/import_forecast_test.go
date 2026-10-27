package services

import (
	"context"
	"testing"
	"time"

	"financeplus/internal/ledgers"
	"financeplus/internal/schedule"
)

const forecastOFX = `OFXHEADER:100
DATA:OFXSGML
VERSION:102
SECURITY:NONE
ENCODING:USASCII
CHARSET:1252
COMPRESSION:NONE
OLDFILEUID:NONE
NEWFILEUID:NONE
<OFX>
<BANKMSGSRSV1>
<STMTTRNRS>
<STMTRS>
<CURDEF>BRL</CURDEF>
<BANKACCTFROM>
<BANKID>0260</BANKID>
<ACCTID>11111111-1</ACCTID>
<ACCTTYPE>CHECKING</ACCTTYPE>
</BANKACCTFROM>
<BANKTRANLIST>
<DTSTART>20260401000000[-3:BRT]</DTSTART>
<DTEND>20260410000000[-3:BRT]</DTEND>
<STMTTRN>
<TRNTYPE>DEBIT</TRNTYPE>
<DTPOSTED>20260407000000[-3:BRT]</DTPOSTED>
<TRNAMT>-1500.00</TRNAMT>
<FITID>fx-1</FITID>
<MEMO>TED IMOBILIARIA EXEMPLO</MEMO>
</STMTTRN>
</BANKTRANLIST>
</STMTRS>
</STMTTRNRS>
</BANKMSGSRSV1>
</OFX>`

func TestImportServiceReplacesAForecastOnlyWhenAsked(t *testing.T) {
	ctx := context.Background()
	session := ledgers.NewSession(ledgers.NewManager(t.TempDir()))
	t.Cleanup(func() { session.Close() })
	entry, _ := session.Manager().Create(ctx, "Ana")
	if _, err := session.Open(ctx, entry.ID, ""); err != nil {
		t.Fatal(err)
	}
	accounts, imports := NewAccountService(session), NewImportService(session)
	schedules := NewScheduleService(session)
	schedules.now = func() time.Time { return time.Date(2026, 4, 1, 9, 0, 0, 0, time.UTC) }
	bank, _ := accounts.Create(NewAccountInput{Name: "Banco", Kind: "checking", GroupName: "Bancos"})
	rule, _ := schedule.ParseRule("5 *")
	if _, err := schedules.Create(ScheduleInput{Name: "Aluguel", Kind: "expense", FromID: bank, AmountState: "fixed", Amount: 150000, Rule: rule, Adjust: "none"}); err != nil {
		t.Fatal(err)
	}

	req := ImportRequest{Data: []byte(forecastOFX), FileName: "conta.ofx", AccountID: bank}
	plan, err := imports.Plan(req)
	if err != nil {
		t.Fatal(err)
	}
	m := plan.Lines[0].Forecast
	if m == nil || m.Best.Amount == nil || *m.Best.Amount != 150000 || m.Best.ScheduleID == 0 || m.Confidence != "low" {
		t.Fatalf("forecast: %+v", m)
	}

	// Asking for it replaces the forecast: no new transaction, and the undo turns it back.
	res, err := imports.Commit(ImportCommitRequest{ImportRequest: req, Forecasts: []ImportLineForecast{{Index: 0, TransactionID: m.Best.TransactionID}}})
	if err != nil || res.Created != 1 {
		t.Fatalf("%+v %v", res, err)
	}
	due, _ := schedules.Due(60)
	for _, d := range due {
		if d.TransactionID == m.Best.TransactionID {
			t.Fatal("the promoted forecast is still due")
		}
	}
	prev, err := imports.UndoPreview(res.BatchID)
	if err != nil || prev.Demote != 1 || prev.Delete != 0 {
		t.Fatalf("preview: %+v %v", prev, err)
	}
	undone, err := imports.Undo(ImportUndoRequest{BatchID: res.BatchID})
	if err != nil || undone.Demoted != 1 {
		t.Fatalf("undo: %+v %v", undone, err)
	}
	due, _ = schedules.Due(60)
	back := false
	for _, d := range due {
		back = back || d.TransactionID == m.Best.TransactionID
	}
	if !back {
		t.Fatal("the undo did not bring the forecast back")
	}

	// A forecast the plan did not propose is refused.
	if _, err := imports.Commit(ImportCommitRequest{ImportRequest: req, Forecasts: []ImportLineForecast{{Index: 0, TransactionID: 999999}}}); ToPayload(err).Code != "import_forecast_not_a_match" {
		t.Fatalf("a stranger forecast: %v", err)
	}
}
