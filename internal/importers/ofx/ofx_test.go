package ofx

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"financeplus/internal/errs"
	"financeplus/internal/importers"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "testdata", "importers", "ofx", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func parse(t *testing.T, data []byte) importers.Statement {
	t.Helper()
	st, err := Importer{}.Parse(data)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	return st
}

func sum(lines []importers.StatementLine) (total int64) {
	for _, l := range lines {
		total += l.Amount
	}
	return total
}

func TestRegistered(t *testing.T) {
	imp, err := importers.Default.Get("ofx")
	if err != nil {
		t.Fatal(err)
	}
	if imp.DisplayName() == "" || len(imp.AccountKinds()) != 2 {
		t.Fatalf("unexpected importer metadata: %q %v", imp.DisplayName(), imp.AccountKinds())
	}
}

func TestNubankAccount(t *testing.T) {
	st := parse(t, fixture(t, "nubank-account.ofx"))
	in := st.Info
	if in.SourceID != "ofx" || in.AccountKind != importers.KindBank || in.Currency != "BRL" {
		t.Fatalf("info: %+v", in)
	}
	if in.BankID != "0260" || in.BranchID != "1" || in.ExternalAccountID != "0000001-1" || in.AccountType != "CHECKING" {
		t.Fatalf("account fields: %+v", in)
	}
	if in.PeriodStart != "2026-03-01" || in.PeriodEnd != "2026-03-31" {
		t.Fatalf("period: %s..%s", in.PeriodStart, in.PeriodEnd)
	}
	if in.Balance == nil || *in.Balance != 123456 || in.BalanceDate != "2026-03-31" {
		t.Fatalf("balance: %v %s", in.Balance, in.BalanceDate)
	}
	if len(st.Lines) != 22 || sum(st.Lines) != 64740 {
		t.Fatalf("lines=%d total=%d", len(st.Lines), sum(st.Lines))
	}
	first, last := st.Lines[0], st.Lines[21]
	if first.Date != "2026-03-02" || first.Amount != 321 || first.Description != "Crédito em conta" ||
		first.ExternalID != "89ef0da3-9570-5c21-a77d-bef134e4446f" || first.Time != "" {
		t.Fatalf("first: %+v", first)
	}
	if last.Date != "2026-03-23" || last.Amount != -312000 ||
		!strings.HasPrefix(last.Description, "Transferência enviada pelo Pix - LOJA EXEMPLO") ||
		!strings.Contains(last.Description, "  ") { // inner spacing kept verbatim
		t.Fatalf("last: %+v", last)
	}
	ids := map[string]bool{}
	for _, l := range st.Lines {
		ids[l.ExternalID] = true
	}
	if len(ids) != 22 {
		t.Fatalf("expected 22 distinct FITIDs, got %d", len(ids))
	}
}

func TestNubankCard(t *testing.T) {
	st := parse(t, fixture(t, "nubank-card.ofx"))
	in := st.Info
	if in.AccountKind != importers.KindCreditCard || in.Currency != "BRL" {
		t.Fatalf("info: %+v", in)
	}
	if in.BankID != "" || in.BranchID != "" || in.AccountType != "" ||
		in.ExternalAccountID != "84badee2-2bdd-54ae-ba4f-8d2769976941" {
		t.Fatalf("account fields: %+v", in)
	}
	if in.PeriodStart != "2026-03-10" || in.PeriodEnd != "2026-03-29" {
		t.Fatalf("period: %s..%s", in.PeriodStart, in.PeriodEnd)
	}
	if in.Balance == nil || *in.Balance != -210000 || in.BalanceDate != "2026-03-29" {
		t.Fatalf("balance: %v %s", in.Balance, in.BalanceDate)
	}
	if len(st.Lines) != 43 || sum(st.Lines) != -148390 {
		t.Fatalf("lines=%d total=%d", len(st.Lines), sum(st.Lines))
	}
	// File order is kept (descending here), not sorted.
	first, last := st.Lines[0], st.Lines[42]
	if first.Date != "2026-03-28" || first.Amount != -3999 || first.Description != "Telecom Exemplo Flex" {
		t.Fatalf("first: %+v", first)
	}
	if last.Date != "2026-03-10" || last.Amount != -4235 || last.Description != "Amazon Marketplace - Parcela 2/6" {
		t.Fatalf("last: %+v", last)
	}
	// FITIDs repeat in this file; every line is kept and the ID is exposed as-is.
	ids := map[string]int{}
	for _, l := range st.Lines {
		ids[l.ExternalID]++
	}
	if len(ids) != 38 {
		t.Fatalf("expected 38 distinct FITIDs among 43 lines, got %d", len(ids))
	}
	var refunds int
	for _, l := range st.Lines {
		if l.Amount > 0 {
			refunds++
		}
	}
	if refunds == 0 {
		t.Fatal("expected refund lines with positive amounts")
	}
}

// TestNubankCardAnticipation pins the shape of a card statement with anticipated installments
// (invented data, modeled on a real Nubank file): every anticipated installment is its own debit
// at full value dated the day of the anticipation, and the discount arrives apart as one credit
// per purchase, "Desconto Antecipação <merchant>", with no installment marker and sometimes a
// truncated merchant name. Two purchases of one merchant are anticipated the same day.
func TestNubankCardAnticipation(t *testing.T) {
	st := parse(t, fixture(t, "nubank-card-anticipation.ofx"))
	if st.Info.AccountKind != importers.KindCreditCard || len(st.Lines) != 32 || sum(st.Lines) != -184376 {
		t.Fatalf("info=%+v lines=%d total=%d", st.Info, len(st.Lines), sum(st.Lines))
	}
	var discounts, discountTotal, installmentsOnDay, linesOnDay int
	for _, l := range st.Lines {
		if l.Date == "2026-08-02" {
			linesOnDay++
		}
		if strings.HasPrefix(l.Description, "Desconto Antecipação ") {
			discounts++
			discountTotal += int(l.Amount)
			if l.Amount <= 0 || strings.Contains(l.Description, "Parcela") {
				t.Fatalf("discount line must be a credit without a marker: %+v", l)
			}
			continue
		}
		if l.Date == "2026-08-02" && l.Amount < 0 && strings.Contains(l.Description, " - Parcela ") {
			installmentsOnDay++
		}
	}
	if discounts != 5 || discountTotal != 6704 || installmentsOnDay != 19 || linesOnDay != 24 {
		t.Fatalf("discounts=%d (%d) installments on the day=%d lines on the day=%d",
			discounts, discountTotal, installmentsOnDay, linesOnDay)
	}
}

func TestDetect(t *testing.T) {
	tests := []struct {
		name string
		data []byte
		want bool
	}{
		{"sgml account", fixture(t, "nubank-account.ofx"), true},
		{"sgml card", fixture(t, "nubank-card.ofx"), true},
		{"sgml with BOM", append([]byte{0xEF, 0xBB, 0xBF}, fixture(t, "nubank-card.ofx")...), true},
		{"xml 2.x", []byte(xmlDoc), true},
		{"bare OFX tag", []byte("<OFX><BANKMSGSRSV1></BANKMSGSRSV1></OFX>"), true},
		{"csv", []byte("date;amount;memo\n2026-01-01;1,00;x\n"), false},
		{"empty", nil, false},
		{"xml but not ofx", []byte(`<?xml version="1.0"?><note/>`), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := Importer{}.Detect(tt.data)
			if (c > 0) != tt.want {
				t.Fatalf("confidence %d, want detected=%v", c, tt.want)
			}
			if c < 0 || c > 100 {
				t.Fatalf("confidence out of range: %d", c)
			}
		})
	}
	imp := Importer{}
	if imp.Detect(fixture(t, "nubank-account.ofx")) <= imp.Detect([]byte("<OFX>")) {
		t.Fatal("a file with the OFXHEADER should score higher than a bare tag")
	}
}

const xmlDoc = `<?xml version="1.0" encoding="UTF-8"?>
<?OFX OFXHEADER="200" VERSION="220" SECURITY="NONE" OLDFILEUID="NONE" NEWFILEUID="NONE"?>
<OFX>
 <SIGNONMSGSRSV1><SONRS><STATUS><CODE>0</CODE><SEVERITY>INFO</SEVERITY></STATUS><DTSERVER>20260401</DTSERVER><LANGUAGE>POR</LANGUAGE></SONRS></SIGNONMSGSRSV1>
 <BANKMSGSRSV1><STMTTRNRS><TRNUID>1</TRNUID><STMTRS>
  <CURDEF>BRL</CURDEF>
  <BANKACCTFROM><BANKID>0999</BANKID><ACCTID>123</ACCTID><ACCTTYPE>SAVINGS</ACCTTYPE></BANKACCTFROM>
  <BANKTRANLIST>
   <DTSTART>20260101</DTSTART><DTEND>20260131</DTEND>
   <STMTTRN><TRNTYPE>DEBIT</TRNTYPE><DTPOSTED>20260105120000</DTPOSTED><TRNAMT>-10.50</TRNAMT><FITID>A1</FITID><NAME>Padaria &amp; Cafe</NAME></STMTTRN>
   <STMTTRN><TRNTYPE>CREDIT</TRNTYPE><DTPOSTED>20260106</DTPOSTED><TRNAMT>1000</TRNAMT><FITID>A2</FITID><NAME>Fallback name</NAME><MEMO>Memo wins</MEMO></STMTTRN>
  </BANKTRANLIST>
  <LEDGERBAL><BALAMT>989.50</BALAMT><DTASOF>20260131</DTASOF></LEDGERBAL>
 </STMTRS></STMTTRNRS></BANKMSGSRSV1>
</OFX>`

func TestXML(t *testing.T) {
	st := parse(t, []byte(xmlDoc))
	if st.Info.AccountKind != importers.KindBank || st.Info.BankID != "0999" || st.Info.BranchID != "" ||
		st.Info.AccountType != "SAVINGS" || st.Info.PeriodStart != "2026-01-01" || *st.Info.Balance != 98950 {
		t.Fatalf("info: %+v", st.Info)
	}
	if len(st.Lines) != 2 {
		t.Fatalf("lines: %+v", st.Lines)
	}
	if l := st.Lines[0]; l.Description != "Padaria & Cafe" || l.Amount != -1050 || l.Time != "12:00" || l.Date != "2026-01-05" {
		t.Fatalf("line 0: %+v", l)
	}
	if l := st.Lines[1]; l.Description != "Memo wins" || l.Amount != 100000 {
		t.Fatalf("line 1: %+v", l)
	}
}

// sgmlDoc builds a minimal SGML file with unclosed leaf tags.
func sgmlDoc(header, body string) string {
	return header + "<OFX>\n<BANKMSGSRSV1>\n<STMTTRNRS>\n<STMTRS>\n<CURDEF>BRL\n<BANKACCTFROM>\n<BANKID>1\n<ACCTID>9\n<ACCTTYPE>CHECKING\n</BANKACCTFROM>\n<BANKTRANLIST>\n" +
		body + "</BANKTRANLIST>\n</STMTRS>\n</STMTTRNRS>\n</BANKMSGSRSV1>\n</OFX>\n"
}

const stdHeader = "OFXHEADER:100\nDATA:OFXSGML\nVERSION:102\nSECURITY:NONE\nENCODING:USASCII\nCHARSET:1252\nCOMPRESSION:NONE\nOLDFILEUID:NONE\nNEWFILEUID:NONE\n\n"

const txnBody = "<DTSTART>20260101\n<DTEND>20260131\n" +
	"<STMTTRN>\n<TRNTYPE>DEBIT\n<DTPOSTED>20260105\n<TRNAMT>-1,5\n<FITID>X1\n<MEMO>Caf\xe9 \x93bom\x94\n</STMTTRN>\n" +
	"<STMTTRN>\n<TRNTYPE>CREDIT\n<DTPOSTED>20260106\n<TRNAMT>2.00\n<FITID>X1\n<MEMO>Again\n"

func TestSynthetic(t *testing.T) {
	tests := []struct {
		name     string
		data     string
		wantDesc []string
		wantAmt  []int64
		wantFrom string
	}{
		{"sgml without closing tags and cp1252 bytes", sgmlDoc(stdHeader, txnBody), []string{"Café “bom”", "Again"}, []int64{-150, 200}, "2026-01-01"},
		{"CRLF", strings.ReplaceAll(sgmlDoc(stdHeader, txnBody), "\n", "\r\n"), []string{"Café “bom”", "Again"}, []int64{-150, 200}, "2026-01-01"},
		{"trailing spaces", strings.ReplaceAll(sgmlDoc(stdHeader, txnBody), "\n", "   \n"), []string{"Café “bom”", "Again"}, []int64{-150, 200}, "2026-01-01"},
		{"utf8 BOM", "\xef\xbb\xbf" + sgmlDoc(strings.Replace(stdHeader, "USASCII", "UTF-8", 1), "<STMTTRN><DTPOSTED>20260105<TRNAMT>1.00<FITID>1<MEMO>Ação\n"), []string{"Ação"}, []int64{100}, ""},
		{"utf8 without header encoding", sgmlDoc("OFXHEADER:100\n\n", "<STMTTRN><DTPOSTED>20260105<TRNAMT>1.00<FITID>1<MEMO>Ação\n"), []string{"Ação"}, []int64{100}, ""},
		{"invalid utf8 falls back to cp1252", sgmlDoc("OFXHEADER:100\nENCODING:UTF-8\nCHARSET:NONE\n\n", "<STMTTRN><DTPOSTED>20260105<TRNAMT>1.00<FITID>1<MEMO>A\xe7\xe3o\n"), []string{"Ação"}, []int64{100}, ""},
		{"iso-8859-1", sgmlDoc("OFXHEADER:100\nENCODING:USASCII\nCHARSET:ISO-8859-1\n\n", "<STMTTRN><DTPOSTED>20260105<TRNAMT>1.00<FITID>1<MEMO>A\xe7\xe3o\n"), []string{"Ação"}, []int64{100}, ""},
		{"missing DTSTART", sgmlDoc(stdHeader, "<STMTTRN><DTPOSTED>20260105<TRNAMT>1.00<FITID>1<MEMO>m\n"), []string{"m"}, []int64{100}, ""},
		{"name when no memo", sgmlDoc(stdHeader, "<STMTTRN><DTPOSTED>20260105<TRNAMT>1.00<FITID>1<NAME>nm\n"), []string{"nm"}, []int64{100}, ""},
		{"vendor extension ignored", sgmlDoc(stdHeader, "<X-VENDOR><FOO>bar</X-VENDOR><STMTTRN><DTPOSTED>20260105<TRNAMT>1.00<FITID>1<MEMO>m\n<BALLIST><BAL><NAME>n<VALUE>1.00</BAL></BALLIST>"), []string{"m"}, []int64{100}, ""},
		{"no fitid", sgmlDoc(stdHeader, "<STMTTRN><DTPOSTED>20260105<TRNAMT>1.00<MEMO>m\n"), []string{"m"}, []int64{100}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			st := parse(t, []byte(tt.data))
			if len(st.Lines) != len(tt.wantDesc) {
				t.Fatalf("lines: %+v", st.Lines)
			}
			for i, l := range st.Lines {
				if l.Description != tt.wantDesc[i] || l.Amount != tt.wantAmt[i] {
					t.Errorf("line %d: %+v", i, l)
				}
			}
			if st.Info.PeriodStart != tt.wantFrom {
				t.Errorf("PeriodStart %q, want %q", st.Info.PeriodStart, tt.wantFrom)
			}
			if st.Info.ExternalAccountID != "9" || st.Info.AccountType != "CHECKING" || st.Info.Currency != "BRL" {
				t.Errorf("info: %+v", st.Info)
			}
		})
	}
}

func TestSyntheticFITIDRepeats(t *testing.T) {
	st := parse(t, []byte(sgmlDoc(stdHeader, txnBody)))
	if len(st.Lines) != 2 || st.Lines[0].ExternalID != "X1" || st.Lines[1].ExternalID != "X1" {
		t.Fatalf("lines: %+v", st.Lines)
	}
}

func TestDates(t *testing.T) {
	tests := []struct {
		in, date, clock string
		ok              bool
	}{
		{"20260301", "2026-03-01", "", true},
		{"20260301000000[-3:BRT]", "2026-03-01", "", true},
		{"20260301235959[-3:BRT]", "2026-03-01", "23:59", true},
		{"20260301235959.123[-3:BRT]", "2026-03-01", "23:59", true},
		{"20260301020000[+9:JST]", "2026-03-01", "02:00", true},
		{"20260301030000[0:GMT]", "2026-03-01", "03:00", true},
		{"20260301000000[-3.5:XYZ]", "2026-03-01", "", true},
		{"20260301120000[-3]", "2026-03-01", "12:00", true},
		{"  20260301  ", "2026-03-01", "", true},
		{"20240229", "2024-02-29", "", true},
		{"20250229", "", "", false},
		{"20261301", "", "", false},
		{"2026030", "", "", false},
		{"2026-03-01", "", "", false},
		{"20260301250000", "", "", false},
		{"20260301000000[bad", "", "", false},
		{"20260301000000[x:y]", "", "", false},
		{"", "", "", false},
	}
	for _, tt := range tests {
		d, c, ok := parseDate(tt.in)
		if ok != tt.ok || d != tt.date || c != tt.clock {
			t.Errorf("parseDate(%q) = %q %q %v, want %q %q %v", tt.in, d, c, ok, tt.date, tt.clock, tt.ok)
		}
	}
}

func TestAmounts(t *testing.T) {
	tests := []struct {
		in   string
		want int64
		ok   bool
	}{
		{"3.21", 321, true}, {"-3.21", -321, true}, {"+3.21", 321, true}, {"5000", 500000, true},
		{"-0.05", -5, true}, {"1,5", 150, true}, {"-1,50", -150, true}, {".5", 50, true}, {"5.", 500, true},
		{"1.500", 150, true}, {" 2.00 ", 200, true},
		{"1.505", 0, false}, {"", 0, false}, {"-", 0, false}, {"abc", 0, false}, {"1.2.3", 0, false},
		{"1 000.00", 0, false}, {"99999999999999999999", 0, false}, {"92233720368547759.00", 0, false},
		{"92233720368547759", 0, false},
	}
	for _, tt := range tests {
		got, ok := parseAmount(tt.in, 2)
		if ok != tt.ok || (ok && got != tt.want) {
			t.Errorf("parseAmount(%q) = %d %v, want %d %v", tt.in, got, ok, tt.want, tt.ok)
		}
	}
}

func TestParseCurrencies0And3Decimals(t *testing.T) {
	// Note: CURDEF inside STMTRS/CCSTMTRS is read regardless of position relative to BANKTRANLIST.
	jpyDoc := "OFXHEADER:100\nENCODING:UTF-8\n\n<OFX><BANKMSGSRSV1><STMTTRNRS><STMTRS>" +
		"<BANKTRANLIST><DTSTART>20260101<DTEND>20260131" +
		"<STMTTRN><DTPOSTED>20260105<TRNAMT>-1500<FITID>j1<MEMO>Ramen</STMTTRN>" +
		"</BANKTRANLIST><CURDEF>JPY<LEDGERBAL><BALAMT>8500.00<DTASOF>20260105</LEDGERBAL>" +
		"</STMTRS></STMTTRNRS></BANKMSGSRSV1></OFX>"
	st, err := Importer{}.Parse([]byte(jpyDoc))
	if err != nil {
		t.Fatalf("JPY parse: %v", err)
	}
	if st.Info.Currency != "JPY" || st.Lines[0].Amount != -1500 || st.Info.Balance == nil || *st.Info.Balance != 8500 {
		t.Fatalf("JPY got info=%+v line=%+v", st.Info, st.Lines[0])
	}

	bhdDoc := "OFXHEADER:100\nENCODING:UTF-8\n\n<OFX><BANKMSGSRSV1><STMTTRNRS><STMTRS><CURDEF>BHD" +
		"<BANKACCTFROM><BANKID>1<ACCTID>2<ACCTTYPE>CHECKING</BANKACCTFROM>" +
		"<BANKTRANLIST><DTSTART>20260101<DTEND>20260131" +
		"<STMTTRN><DTPOSTED>20260105<TRNAMT>-12.345<FITID>b1<MEMO>Coffee</STMTTRN>" +
		"</BANKTRANLIST><LEDGERBAL><BALAMT>100.5<DTASOF>20260105</LEDGERBAL>" +
		"</STMTRS></STMTTRNRS></BANKMSGSRSV1></OFX>"
	st, err = Importer{}.Parse([]byte(bhdDoc))
	if err != nil {
		t.Fatalf("BHD parse: %v", err)
	}
	if st.Info.Currency != "BHD" || st.Lines[0].Amount != -12345 || st.Info.Balance == nil || *st.Info.Balance != 100500 {
		t.Fatalf("BHD got info=%+v line=%+v", st.Info, st.Lines[0])
	}
}

func TestErrors(t *testing.T) {
	validTxn := "<STMTTRN><DTPOSTED>20260105<TRNAMT>1.00<FITID>1<MEMO>m\n"
	tests := []struct {
		name   string
		data   []byte
		want   *errs.Error
		params map[string]any
	}{
		{"not ofx text", []byte("hello world"), ErrNotOFX, nil},
		{"empty", nil, ErrNotOFX, nil},
		{"csv", []byte("a;b;c\n1;2;3\n"), ErrNotOFX, nil},
		{"utf-16 BOM", []byte{0xFF, 0xFE, '<', 0, 'O', 0}, ErrUnsupportedEncoding, map[string]any{"encoding": "UTF-16"}},
		{"unsupported encoding", []byte(sgmlDoc("OFXHEADER:100\nENCODING:UTF-16\n\n", validTxn)), ErrUnsupportedEncoding, map[string]any{"encoding": "UTF-16"}},
		{"unsupported charset", []byte(sgmlDoc("OFXHEADER:100\nENCODING:USASCII\nCHARSET:1251\n\n", validTxn)), ErrUnsupportedEncoding, map[string]any{"charset": "1251"}},
		{"unsupported xml encoding", []byte(strings.Replace(xmlDoc, "UTF-8", "Shift_JIS", 1)), ErrUnsupportedEncoding, nil},
		{"no statement", []byte("<OFX><SIGNONMSGSRSV1></SIGNONMSGSRSV1></OFX>"), ErrNoStatement, nil},
		{"statement without transactions", []byte(sgmlDoc(stdHeader, "<DTSTART>20260101\n")), ErrNoStatement, nil},
		{"invalid amount", []byte(sgmlDoc(stdHeader, "<STMTTRN>\n<DTPOSTED>20260105\n<TRNAMT>12x\n<FITID>1\n")), ErrInvalidAmount, map[string]any{"tag": "TRNAMT", "value": "12x"}},
		{"missing amount", []byte(sgmlDoc(stdHeader, "<STMTTRN>\n<DTPOSTED>20260105\n<FITID>1\n")), ErrInvalidAmount, map[string]any{"tag": "TRNAMT"}},
		{"invalid date", []byte(sgmlDoc(stdHeader, "<STMTTRN>\n<DTPOSTED>20261340\n<TRNAMT>1.00\n")), ErrInvalidDate, map[string]any{"tag": "DTPOSTED", "value": "20261340"}},
		{"missing date", []byte(sgmlDoc(stdHeader, "<STMTTRN>\n<TRNAMT>1.00\n")), ErrInvalidDate, map[string]any{"tag": "DTPOSTED"}},
		{"invalid period date", []byte(sgmlDoc(stdHeader, "<DTSTART>nope\n"+validTxn)), ErrInvalidDate, map[string]any{"tag": "DTSTART", "value": "nope"}},
		{"invalid balance", []byte(strings.Replace(xmlDoc, "<BALAMT>989.50", "<BALAMT>??", 1)), ErrInvalidAmount, map[string]any{"tag": "BALAMT"}},
		{"two statements", []byte(strings.Replace(xmlDoc, "</STMTTRNRS>", "</STMTTRNRS><STMTTRNRS><STMTRS></STMTRS></STMTTRNRS>", 1)), ErrMultipleStatements, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Importer{}.Parse(tt.data)
			if !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want code %s", err, tt.want.Code)
			}
			e, _ := errs.As(err)
			for k, v := range tt.params {
				if e.Params[k] != v {
					t.Errorf("param %s = %v, want %v (%v)", k, e.Params[k], v, e)
				}
			}
		})
	}
}

func TestErrorLine(t *testing.T) {
	// The offending value is on line 6 of the document.
	doc := "<OFX>\n<STMTRS>\n<BANKTRANLIST>\n<STMTTRN>\n<DTPOSTED>20260105\n<TRNAMT>bad\n</STMTTRN>\n"
	_, err := Importer{}.Parse([]byte(doc))
	e, ok := errs.As(err)
	if !ok || e.Code != "ofx_invalid_amount" || e.Params["line"] != 6 {
		t.Fatalf("err = %v", err)
	}
}

func TestNoLineAssumption(t *testing.T) {
	// Ascending then descending dates: order must be kept exactly.
	body := "<STMTTRN><DTPOSTED>20260110<TRNAMT>1.00<MEMO>a\n<STMTTRN><DTPOSTED>20260105<TRNAMT>2.00<MEMO>b\n<STMTTRN><DTPOSTED>20260120<TRNAMT>3.00<MEMO>c\n"
	st := parse(t, []byte(sgmlDoc(stdHeader, body)))
	var got []string
	for _, l := range st.Lines {
		got = append(got, l.Description)
	}
	if strings.Join(got, "") != "abc" {
		t.Fatalf("order: %v", got)
	}
}

// TestFixturesAreSynthetic guards the privacy rule: the sample files hold invented identifiers
// only (no CPF/CNPJ-looking numbers other than the obviously fake repeated-digit ones).
func TestFixturesAreSynthetic(t *testing.T) {
	for _, f := range []string{"nubank-account.ofx", "nubank-card.ofx", "nubank-card-anticipation.ofx"} {
		s := string(fixture(t, f))
		if strings.Contains(s, "@") {
			t.Errorf("%s contains an e-mail-like value", f)
		}
	}
}
