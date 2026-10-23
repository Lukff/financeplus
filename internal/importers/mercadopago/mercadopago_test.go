package mercadopago

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"financeplus/internal/errs"
	"financeplus/internal/importers"
)

func fixture(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "testdata", "importers", "mercadopago", "account-statement.csv"))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// csv builds an inline statement: summary values, then one movement per row.
func csv(summary string, rows ...string) []byte {
	return []byte(summaryHeader + "\n" + summary + "\n\n" + movementsHeader + "\n" + strings.Join(rows, "\n") + "\n")
}

func code(err error) (string, map[string]any) {
	if e, ok := errs.As(err); ok {
		return e.Code, e.Params
	}
	return "", nil
}

func TestRegistered(t *testing.T) {
	imp, err := importers.Default.Get(SourceID)
	if err != nil {
		t.Fatal(err)
	}
	if imp.DisplayName() == "" || len(imp.AccountKinds()) != 1 || imp.AccountKinds()[0] != importers.KindBank {
		t.Fatalf("metadata: %q %v", imp.DisplayName(), imp.AccountKinds())
	}
}

func TestParseFixture(t *testing.T) {
	st, err := Importer{}.Parse(fixture(t))
	if err != nil {
		t.Fatal(err)
	}
	in := st.Info
	if in.SourceID != SourceID || in.AccountKind != importers.KindBank || in.Currency != "BRL" {
		t.Fatalf("info: %+v", in)
	}
	if in.PeriodStart != "2026-03-02" || in.PeriodEnd != "2026-03-21" {
		t.Errorf("period %s..%s", in.PeriodStart, in.PeriodEnd)
	}
	if in.Balance == nil || *in.Balance != 100493 || in.BalanceDate != "2026-03-21" || in.ExternalAccountID != "" {
		t.Errorf("balance/identifier: %+v", in)
	}
	want := []struct {
		date   string
		amount int64
		desc   string
		id     string
		bal    int64
	}{
		{"2026-03-02", 45, "Rendimentos ", "1230000000001", 150045},
		{"2026-03-03", -4250, "Pix enviado Padaria Exemplo Ltda ", "1230000000002", 145795},
		{"2026-03-05", 35000, "Pix recebido Maria Teste da Silva ", "1230000000003", 180795},
		{"2026-03-08", 4250, "Estorno Pix enviado Padaria Exemplo Ltda ", "1230000000004", 185045},
		{"2026-03-10", -12000, "Pix enviado Joao Exemplo Pereira ", "1230000000005", 173045},
		{"2026-03-15", -65000, "Pagamento de fatura do cartao ", "1230000000006", 108045},
		{"2026-03-20", 38, "Rendimentos ", "1230000000007", 108083},
		{"2026-03-21", -7590, "Pix enviado Ana Exemplo Souza ", "1230000000008", 100493},
	}
	if len(st.Lines) != len(want) {
		t.Fatalf("lines = %d", len(st.Lines))
	}
	for i, w := range want {
		g := st.Lines[i]
		if g.Date != w.date || g.Amount != w.amount || g.Description != w.desc || g.ExternalID != w.id ||
			g.Balance == nil || *g.Balance != w.bal || g.Time != "" {
			t.Errorf("line %d: %+v", i+1, g)
		}
	}
}

func TestParseCleaningOfFixtureDescriptions(t *testing.T) {
	st, err := Importer{}.Parse(fixture(t))
	if err != nil {
		t.Fatal(err)
	}
	for i, w := range []struct {
		kind, name string
	}{
		{importers.KindYield, ""},
		{importers.KindPixOut, "Padaria Exemplo Ltda"},
		{importers.KindPixIn, "Maria Teste da Silva"},
		{importers.KindRefund, "Padaria Exemplo Ltda"},
		{importers.KindPixOut, "Joao Exemplo Pereira"},
		{importers.KindInternal, ""},
		{importers.KindYield, ""},
		{importers.KindPixOut, "Ana Exemplo Souza"},
	} {
		c := importers.CleanDescription(st.Lines[i].Description)
		if c.Kind != w.kind || c.Name != w.name {
			t.Errorf("line %d: %+v, want %s %q", i+1, c, w.kind, w.name)
		}
	}
}

func TestCRLFAndBOM(t *testing.T) {
	crlf := strings.ReplaceAll(string(fixture(t)), "\n", "\r\n")
	a, err := Importer{}.Parse(fixture(t))
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{"crlf": []byte(crlf), "bom": append([]byte("\xef\xbb\xbf"), fixture(t)...)} {
		b, err := Importer{}.Parse(data)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(a.Lines) != len(b.Lines) || *a.Info.Balance != *b.Info.Balance {
			t.Errorf("%s: differs", name)
		}
		for i := range a.Lines {
			if a.Lines[i].Description != b.Lines[i].Description || a.Lines[i].Amount != b.Lines[i].Amount {
				t.Errorf("%s: line %d differs", name, i+1)
			}
		}
	}
}

func TestParseAmount(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want int64
		ok   bool
	}{
		{"0,45", 45, true},
		{"-0,45", -45, true},
		{"1234,56", 123456, true},
		{"1.234,56", 123456, true},
		{"-1.234,56", -123456, true},
		{"12.345.678,90", 1234567890, true},
		{"1.234", 123400, true},
		{"1000,00", 100000, true},
		{"5,5", 550, true},
		{"7", 700, true},
		{" 3,00 ", 300, true},
		{"", 0, false},
		{"abc", 0, false},
		{"1,234", 0, false},
		{"1.23,45", 0, false},
		{"1.2345,00", 0, false},
		{"12,3,4", 0, false},
		{"1e3", 0, false},
		{"9999999999999999999,00", 0, false},
	} {
		got, ok := parseAmount(tc.in)
		if ok != tc.ok || got != tc.want {
			t.Errorf("parseAmount(%q) = %d, %v; want %d, %v", tc.in, got, ok, tc.want, tc.ok)
		}
	}
}

func TestThousandsFormats(t *testing.T) {
	for name, data := range map[string][]byte{
		"without separator": csv("0,00;2500,50;-1234,56;1265,94", "05-04-2026;Pix recebido Fulano ;1;2500,50;2500,50", "06-04-2026;Pix enviado Ciclano ;2;-1234,56;1265,94"),
		"with separator":    csv("0,00;2.500,50;-1.234,56;1.265,94", "05-04-2026;Pix recebido Fulano ;1;2.500,50;2.500,50", "06-04-2026;Pix enviado Ciclano ;2;-1.234,56;1.265,94"),
	} {
		st, err := Importer{}.Parse(data)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if st.Lines[0].Amount != 250050 || st.Lines[1].Amount != -123456 || *st.Info.Balance != 126594 {
			t.Errorf("%s: %+v %d", name, st.Lines, *st.Info.Balance)
		}
	}
}

func TestDescriptionWithSemicolon(t *testing.T) {
	st, err := Importer{}.Parse(csv("0,00;1,00;0,00;1,00", "05-04-2026;Pix recebido A; B ;1;1,00;1,00"))
	if err != nil {
		t.Fatal(err)
	}
	if st.Lines[0].Description != "Pix recebido A; B " || st.Lines[0].ExternalID != "1" {
		t.Errorf("%+v", st.Lines[0])
	}
}

func TestIntegrityChecks(t *testing.T) {
	for _, tc := range []struct {
		name  string
		data  []byte
		check string
		line  int
	}{
		{"chain: wrong partial balance", csv("0,00;3,00;0,00;3,00", "01-04-2026;A ;1;1,00;1,00", "02-04-2026;B ;2;2,00;4,00"), CheckBalanceChain, 6},
		{"chain: first line off the initial balance", csv("10,00;1,00;0,00;11,00", "01-04-2026;A ;1;1,00;2,00"), CheckBalanceChain, 5},
		{"initial + movements != final", csv("0,00;3,00;0,00;4,00", "01-04-2026;A ;1;1,00;1,00", "02-04-2026;B ;2;2,00;3,00"), CheckInitialFinal, 2},
		{"credits + debits != movements", csv("0,00;5,00;0,00;3,00", "01-04-2026;A ;1;1,00;1,00", "02-04-2026;B ;2;2,00;3,00"), CheckCreditsDebits, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Importer{}.Parse(tc.data)
			c, p := code(err)
			if c != "mercadopago_integrity" || p["check"] != tc.check || p["line"] != tc.line {
				t.Fatalf("got %v", err)
			}
		})
	}

	// A tampered copy of the real fixture shape: one amount changed.
	tampered := strings.Replace(string(fixture(t)), ";-120,00;", ";-121,00;", 1)
	if _, err := (Importer{}).Parse([]byte(tampered)); !errors.Is(err, ErrIntegrity) {
		t.Errorf("tampered fixture: %v", err)
	}
}

func TestEmptyPeriod(t *testing.T) {
	_, err := Importer{}.Parse(csv("10,00;0,00;0,00;10,00"))
	if !errors.Is(err, importers.ErrNoLines) {
		t.Fatalf("got %v", err)
	}
	// Summary only but inconsistent: the integrity error comes first.
	if _, err := (Importer{}).Parse(csv("10,00;0,00;0,00;11,00")); !errors.Is(err, ErrIntegrity) {
		t.Fatalf("got %v", err)
	}
}

func TestMalformedInput(t *testing.T) {
	good := fixture(t)
	repl := func(old, new string) []byte { return []byte(strings.Replace(string(good), old, new, 1)) }
	for _, tc := range []struct {
		name string
		data []byte
		code string
		line int
	}{
		{"empty file", nil, "mercadopago_invalid_header", 1},
		{"wrong summary header", repl("INITIAL_BALANCE", "START_BALANCE"), "mercadopago_invalid_header", 1},
		{"wrong movements header", repl("RELEASE_DATE", "DATE"), "mercadopago_invalid_header", 4},
		{"summary with a missing value", repl("1500,00;393,33;", "1500,00;"), "mercadopago_invalid_line", 2},
		{"summary amount", repl("393,33", "abc"), "mercadopago_invalid_amount", 2},
		{"line 3 not empty", repl("\n\nRELEASE", "\nX\nRELEASE"), "mercadopago_invalid_line", 3},
		{"movement with too few columns", repl("1230000000003;350,00;1807,95", "350,00"), "mercadopago_invalid_line", 7},
		{"movement date", repl("05-03-2026", "2026-03-05"), "mercadopago_invalid_date", 7},
		{"impossible date", repl("05-03-2026", "31-02-2026"), "mercadopago_invalid_date", 7},
		{"movement amount", repl(";350,00;", ";3x0,00;"), "mercadopago_invalid_amount", 7},
		{"movement balance", repl(";1807,95", ";18,07,95"), "mercadopago_invalid_amount", 7},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Importer{}.Parse(tc.data)
			c, p := code(err)
			if c != tc.code || p["line"] != tc.line {
				t.Fatalf("got %v, want %s line %d", err, tc.code, tc.line)
			}
		})
	}
}

func TestDetect(t *testing.T) {
	ofx := []byte("OFXHEADER:100\nDATA:OFXSGML\n<OFX>\n</OFX>\n")
	for _, tc := range []struct {
		name string
		data []byte
		want importers.Confidence
	}{
		{"statement", fixture(t), 95},
		{"statement with CRLF", []byte(strings.ReplaceAll(string(fixture(t)), "\n", "\r\n")), 95},
		{"summary header only", []byte(summaryHeader + "\n1,00;0,00;0,00;1,00\n"), 80},
		{"ofx", ofx, 0},
		{"movements header without summary", []byte(movementsHeader + "\n"), 0},
		{"another csv", []byte("Data;Valor;Descricao\n01/01/2026;1,00;X\n"), 0},
		{"empty", nil, 0},
		{"text", []byte("not a statement"), 0},
	} {
		if got := (Importer{}).Detect(tc.data); got != tc.want {
			t.Errorf("%s: Detect = %d, want %d", tc.name, got, tc.want)
		}
	}
	if (Importer{}).Detect(ofx) != 0 {
		t.Error("claims OFX")
	}
	// And the other direction: the OFX importer does not claim the CSV (registry level).
	for _, m := range importers.Default.Detect(fixture(t)) {
		if m.Importer.ID() != SourceID {
			t.Errorf("%s also claims the CSV", m.Importer.ID())
		}
	}
}
