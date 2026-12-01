package csvmap

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"financeplus/internal/errs"
	"financeplus/internal/importers"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "testdata", "importers", "csv", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func codeOf(t *testing.T, err error) string {
	t.Helper()
	var e *errs.Error
	if !errors.As(err, &e) {
		t.Fatalf("not a domain error: %v", err)
	}
	return e.Code
}

func TestSniffNubankAccount(t *testing.T) {
	s, ok := Sniff(fixture(t, "nubank-account.csv"))
	if !ok {
		t.Fatal("not a table")
	}
	if s.Delimiter != "," || s.Encoding != EncodingUTF8 || !s.HasHeader || s.DateFormat != "DD/MM/YYYY" ||
		s.DateColumn != 0 || s.AmountColumn != 1 || s.IDColumn != 2 || s.Decimal != "." || s.Thousands != "" ||
		len(s.DescriptionColumns) != 1 || s.DescriptionColumns[0] != 3 {
		t.Fatalf("guess = %+v", s)
	}
	st, err := Parse(fixture(t, "nubank-account.csv"), s)
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Lines) != 22 || st.Info.AccountKind != importers.KindBank || st.Info.PeriodStart != "2026-03-02" {
		t.Fatalf("lines %d info %+v", len(st.Lines), st.Info)
	}
	if l := st.Lines[2]; l.Amount != -485000 || l.ExternalID != "edd0ae27-6142-56d3-9d8e-bce52f2fab79" {
		t.Fatalf("line 3 = %+v", l)
	}
}

func TestSniffNubankCardAndInvert(t *testing.T) {
	data := fixture(t, "nubank-card.csv")
	s, ok := Sniff(data)
	if !ok {
		t.Fatal("not a table")
	}
	if s.DateFormat != "YYYY-MM-DD" || s.DateColumn != 0 || s.AmountColumn != 2 || s.Decimal != "," ||
		s.DescriptionColumns[0] != 1 || s.IDColumn != -1 {
		t.Fatalf("guess = %+v", s)
	}
	s.Kind, s.Invert = "credit_card", true
	st, err := Parse(data, s)
	if err != nil {
		t.Fatal(err)
	}
	if st.Info.AccountKind != importers.KindCreditCard || len(st.Lines) != 43 {
		t.Fatalf("info %+v lines %d", st.Info, len(st.Lines))
	}
	// A purchase is written positive and becomes an outflow; a credit written "- 9,99" is positive.
	var out, in int
	for _, l := range st.Lines {
		if l.Amount < 0 {
			out++
		} else {
			in++
		}
	}
	if out == 0 || in == 0 || st.Lines[0].Amount != -3999 {
		t.Fatalf("out %d in %d first %d", out, in, st.Lines[0].Amount)
	}
}

func TestSemicolonWindows1252SplitColumns(t *testing.T) {
	data := fixture(t, "semicolon-1252.csv")
	s, ok := Sniff(data)
	if !ok || s.Delimiter != ";" || s.Encoding != EncodingWindows1252 {
		t.Fatalf("sniff = %+v ok %v", s, ok)
	}
	s = Settings{
		Kind: "bank", Delimiter: ";", Encoding: EncodingWindows1252, SkipStart: 2, SkipEnd: 1, HasHeader: true,
		DateColumn: 0, DateFormat: "DD/MM/YY", TimeColumn: -1, Decimal: ",", Thousands: ".",
		DescriptionColumns: []int{1}, AmountMode: AmountSplit, AmountColumn: -1, InColumn: 2, OutColumn: 3,
		IDColumn: -1, BalanceColumn: 4,
	}
	st, err := Parse(data, s)
	if err != nil {
		t.Fatal(err)
	}
	want := []struct {
		date, desc string
		amount     int64
	}{{"2026-03-02", "Salário exemplo", 450000}, {"2026-03-03", "Pagamento aluguel", -120050}, {"2026-03-05", "Compra mercado", -8990}}
	if len(st.Lines) != len(want) {
		t.Fatalf("lines = %+v", st.Lines)
	}
	for i, w := range want {
		if l := st.Lines[i]; l.Date != w.date || l.Description != w.desc || l.Amount != w.amount {
			t.Fatalf("line %d = %+v want %+v", i, l, w)
		}
	}
	if st.Info.Balance == nil || *st.Info.Balance != 370960 || st.Info.BalanceDate != "2026-03-05" {
		t.Fatalf("balance = %v %s", st.Info.Balance, st.Info.BalanceDate)
	}
}

// Without a header, a column whose values are all times is the time, and the description is the
// text column, not the time.
func TestSniffTimeColumnWithoutHeader(t *testing.T) {
	s, ok := Sniff(fixture(t, "tab-no-header.csv"))
	if !ok {
		t.Fatal("not sniffed")
	}
	if s.TimeColumn != 1 || len(s.DescriptionColumns) != 1 || s.DescriptionColumns[0] != 3 || s.AmountColumn != 4 {
		t.Fatalf("time %d description %v amount %d", s.TimeColumn, s.DescriptionColumns, s.AmountColumn)
	}
}

func TestTabNoHeaderWithTime(t *testing.T) {
	data := fixture(t, "tab-no-header.csv")
	s, ok := Sniff(data)
	if !ok || s.Delimiter != "\t" || s.HasHeader {
		t.Fatalf("sniff = %+v ok %v", s, ok)
	}
	s = Settings{
		Kind: "bank", Delimiter: "\t", Encoding: EncodingUTF8, DateColumn: 0, DateFormat: "YYYY-MM-DD", TimeColumn: 1,
		Decimal: ".", DescriptionColumns: []int{3, 2}, AmountMode: AmountSigned, AmountColumn: 4, IDColumn: 2,
		InColumn: -1, OutColumn: -1, BalanceColumn: -1,
	}
	st, err := Parse(data, s)
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Lines) != 3 || st.Lines[0].Time != "08:15" || st.Lines[1].Time != "19:40" || st.Lines[2].Time != "" ||
		st.Lines[0].Description != "Café da manhã - A001" || st.Lines[0].Amount != -1250 || st.Lines[2].Amount != -150000 {
		t.Fatalf("lines = %+v", st.Lines)
	}
}

func TestRefusals(t *testing.T) {
	base := Settings{
		Kind: "bank", Delimiter: ",", Encoding: EncodingUTF8, HasHeader: true, DateColumn: 0, DateFormat: "DD/MM/YYYY",
		TimeColumn: -1, Decimal: ".", DescriptionColumns: []int{2}, AmountMode: AmountSigned, AmountColumn: 1,
		InColumn: -1, OutColumn: -1, IDColumn: -1, BalanceColumn: -1,
	}
	tests := []struct {
		name string
		data string
		mod  func(*Settings)
		code string
		line int
	}{
		{"bad date", "d,v,x\n01/02/2026,1.00,a\n31/02/2026,2.00,b\n", nil, "csv_invalid_date", 3},
		{"date in the wrong format", "d,v,x\n2026-02-01,1.00,a\n", nil, "csv_invalid_date", 2},
		{"amount with the other decimal", "d,v,x\n01/02/2026,\"1,00\",a\n", nil, "csv_invalid_amount", 2},
		{"amount with letters", "d,v,x\n01/02/2026,abc,a\n", nil, "csv_invalid_amount", 2},
		{"empty amount", "d,v,x\n01/02/2026,,a\n", nil, "csv_invalid_amount", 2},
		{"too many decimals", "d,v,x\n01/02/2026,1.005,a\n", nil, "csv_invalid_amount", 2},
		{"short row", "d,v,x\n01/02/2026,1.00,a\n01/02/2026,1.00\n", nil, "csv_invalid_line", 3},
		{"bad time", "d,v,x,t\n01/02/2026,1.00,a,25:00\n", func(s *Settings) { s.TimeColumn = 3 }, "csv_invalid_time", 2},
		{"bad balance", "d,v,x,b\n01/02/2026,1.00,a,zz\n", func(s *Settings) { s.BalanceColumn = 3 }, "csv_invalid_balance", 2},
		{"in and out both filled", "d,i,o\n01/02/2026,1.00,2.00\n", func(s *Settings) {
			s.AmountMode, s.InColumn, s.OutColumn, s.DescriptionColumns = AmountSplit, 1, 2, []int{0}
		}, "csv_invalid_amount", 2},
		{"only a header", "d,v,x\n", nil, "import_no_lines", 0},
		{"no description column", "d,v,x\n01/02/2026,1.00,a\n", func(s *Settings) { s.DescriptionColumns = nil }, "csv_invalid_settings", 0},
		{"same decimal and thousands", "d,v,x\n", func(s *Settings) { s.Thousands = "." }, "csv_invalid_settings", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := base
			if tt.mod != nil {
				tt.mod(&s)
			}
			_, err := Parse([]byte(tt.data), s)
			if err == nil {
				t.Fatal("no error")
			}
			if got := codeOf(t, err); got != tt.code {
				t.Fatalf("code = %s (%v), want %s", got, err, tt.code)
			}
			var e *errs.Error
			if errors.As(err, &e) && tt.line > 0 && e.Params["line"] != tt.line {
				t.Fatalf("line = %v, want %d", e.Params["line"], tt.line)
			}
		})
	}
}

func TestAmounts(t *testing.T) {
	br := numberFormat{decimal: ",", thousands: ".", decimals: 2}
	us := numberFormat{decimal: ".", thousands: ",", decimals: 2}
	spaced := numberFormat{decimal: ",", thousands: " ", decimals: 2}
	plain := numberFormat{decimal: ".", decimals: 2}
	jpy := numberFormat{decimal: ".", decimals: 0}
	tests := []struct {
		f    numberFormat
		in   string
		want int64
		ok   bool
	}{
		{br, "1.234,56", 123456, true}, {br, "- 9,99", -999, true}, {br, "R$ 10", 1000, true}, {br, "(1.000,00)", -100000, true},
		{br, "5,5", 550, true}, {br, "12,00-", -1200, true}, {br, "+3,10", 310, true}, {br, "1,2,3", 0, false},
		{us, "1,234.56", 123456, true}, {us, "-0.05", -5, true}, {spaced, "1 234,56", 123456, true},
		{spaced, "1 234,56", 123456, true}, {plain, "1.234,56", 0, false}, {plain, "1234.5", 123450, true},
		{plain, "0.001", 0, false}, {plain, "1.500", 150, true}, {plain, "", 0, false}, {plain, "-", 0, false},
		{plain, "92233720368547758.08", 0, false}, {jpy, "1500", 1500, true}, {jpy, "1500.5", 0, false},
	}
	for _, tt := range tests {
		got, ok := tt.f.parse(tt.in)
		if ok != tt.ok || (ok && got != tt.want) {
			t.Errorf("parse(%q) = %d, %v; want %d, %v", tt.in, got, ok, tt.want, tt.ok)
		}
	}
}

func TestDetectIsLowAndAsksForMapping(t *testing.T) {
	imp := Importer{}
	if c := imp.Detect(fixture(t, "nubank-account.csv")); c != 10 {
		t.Fatalf("confidence = %d", c)
	}
	for _, bad := range []string{"", "just one line", "OFXHEADER:100\nDATA:OFXSGML\n"} {
		if c := imp.Detect([]byte(bad)); c != 0 {
			t.Errorf("Detect(%q) = %d", bad, c)
		}
	}
	if _, err := imp.Parse(nil); codeOf(t, err) != "csv_needs_mapping" {
		t.Fatalf("err = %v", err)
	}
}

func TestLayoutKeyIgnoresCaseAndSpacing(t *testing.T) {
	s, _ := Sniff(fixture(t, "nubank-account.csv"))
	a := LayoutKey(fixture(t, "nubank-account.csv"), s)
	b := LayoutKey([]byte("DATA ,  valor,Identificador,Descrição\n01/01/2026,1.00,x,y\n"), s)
	if a == "" || a != b {
		t.Fatalf("keys differ: %q vs %q", a, b)
	}
	if a == LayoutKey(fixture(t, "nubank-card.csv"), s) {
		t.Fatal("two layouts share a key")
	}
}
