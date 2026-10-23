package mercadopago

import (
	"bytes"
	"reflect"
	"strings"
	"testing"
	"time"

	"financeplus/internal/importers"
	"financeplus/internal/importers/ofx"
)

// pdfWithout lays the invoice out without the texts that start with any of the prefixes.
func (f fixtureInvoice) pdfWithout(prefixes ...string) []byte {
	pages := f.layout()
	for i, page := range pages {
		var kept []pdfText
		for _, t := range page {
			drop := false
			for _, p := range prefixes {
				drop = drop || strings.HasPrefix(t.s, p)
			}
			if !drop {
				kept = append(kept, t)
			}
		}
		pages[i] = kept
	}
	return writePDF(pages)
}

func parseCard(t *testing.T, data []byte) importers.Statement {
	t.Helper()
	st, err := CardImporter{}.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func TestCardRegistered(t *testing.T) {
	imp, err := importers.Default.Get(CardSourceID)
	if err != nil {
		t.Fatal(err)
	}
	if imp.DisplayName() == "" || len(imp.AccountKinds()) != 1 || imp.AccountKinds()[0] != importers.KindCreditCard {
		t.Fatalf("metadata: %q %v", imp.DisplayName(), imp.AccountKinds())
	}
}

func TestCardParseFixture(t *testing.T) {
	st := parseCard(t, cardFixture(t, "card-invoice.pdf"))
	type line struct {
		date   string
		amount int64
		desc   string
	}
	want := []line{
		{"2026-03-15", 65000, "Pagamento da fatura de fevereiro/2026"},
		{"2026-02-28", -15230, "Mercado Exemplo Ltda"},
		{"2026-03-02", -20000, "Posto Ficticio Avenida"},
		{"2026-03-05", -8990, "Loja Teste Eletro Parcela 2 de 6"}, // installment text kept raw
		{"2026-03-09", -1850, "Cafeteria Modelo"},
		{"2026-03-09", -1850, "Cafeteria Modelo"},
		{"2026-03-12", -7400, "Livraria Inventada"},
		{"2026-03-14", 7400, "Estorno Livraria Inventada"},
		{"2026-03-20", -3990, "Streaming Exemplo"}, // continued on the next page
		{"2026-03-21", -140, "IOF de compra internacional"},
		{"2026-03-03", -125000, "Assinatura Nuvem Fictícia"}, // second card, same statement
		{"2026-03-18", -6375, "Farmácia Exemplo"},
		{"2026-03-22", 1000, "Devolução Farmácia Exemplo"},
	}
	if len(st.Lines) != len(want) {
		t.Fatalf("%d lines: %+v", len(st.Lines), st.Lines)
	}
	for i, w := range want {
		g := st.Lines[i]
		if g.Date != w.date || g.Amount != w.amount || g.Description != w.desc || g.ExternalID != "" || g.Balance != nil {
			t.Errorf("line %d: %+v, want %+v", i, g, w)
		}
	}

	info := st.Info
	if info.SourceID != CardSourceID || info.AccountKind != importers.KindCreditCard || info.Currency != "BRL" ||
		info.PeriodStart != "2026-02-28" || info.PeriodEnd != "2026-03-27" || info.BalanceDate != "2026-03-27" ||
		info.Balance == nil || *info.Balance != -182750 || info.ExternalAccountID != "4821" {
		t.Errorf("info: %+v", info)
	}
	inv := info.CardInvoice
	if inv == nil {
		t.Fatal("no invoice summary")
	}
	if inv.ClosingDate != "2026-03-27" || inv.NextClosingDate != "2026-04-27" || inv.DueDate != "2026-04-06" ||
		inv.Total != 182750 || inv.PreviousTotal != 65000 || inv.PaymentsAndCredits != 73400 || inv.Purchases != 190685 ||
		inv.Fees != 140 || inv.Interest != 325 || inv.LateFees != 0 {
		t.Errorf("summary: %+v", *inv)
	}
	if inv.LimitUsed == nil || *inv.LimitUsed != 182750 || inv.LimitAvailable == nil || *inv.LimitAvailable != 317250 ||
		inv.LimitTotal == nil || *inv.LimitTotal != 500000 {
		t.Errorf("limits: %v %v %v", inv.LimitTotal, inv.LimitUsed, inv.LimitAvailable)
	}
	if len(inv.Cards) != 2 || inv.Cards[0].Last4 != "4821" || inv.Cards[0].LineCount != 9 || *inv.Cards[0].Total != 52050 ||
		inv.Cards[1].Last4 != "7305" || inv.Cards[1].LineCount != 3 || *inv.Cards[1].Total != 130375 {
		t.Errorf("cards: %+v", inv.Cards)
	}
	// The IOF line is the summary's fees; the interest of the previous month has no line.
	if !reflect.DeepEqual(inv.SummaryOnlyCharges, []importers.InvoiceCharge{{Kind: importers.ChargeInterest, Amount: 325}}) {
		t.Errorf("summary-only charges: %+v", inv.SummaryOnlyCharges)
	}

	// Identical purchases on one day keep distinct fingerprints through the occurrence index.
	fps := importers.Fingerprints(1, st.Lines)
	if fps[4] == fps[5] {
		t.Error("identical purchases collapse")
	}
}

// The rows are rebuilt by position: drawing each movement row together instead of in column
// blocks gives the same statement.
func TestCardBlockOrderDoesNotMatter(t *testing.T) {
	f := cardInvoice()
	f.rowOrder = true
	byRows := f.pdf()
	if bytes.Equal(byRows, cardFixture(t, "card-invoice.pdf")) {
		t.Fatal("the row-order variant is the same file")
	}
	if got, want := parseCard(t, byRows), parseCard(t, cardFixture(t, "card-invoice.pdf")); !reflect.DeepEqual(got, want) {
		t.Errorf("row order:\n%+v\nblock order:\n%+v", got, want)
	}
}

func TestCardYearBoundary(t *testing.T) {
	st := parseCard(t, cardFixture(t, "card-invoice-year-boundary.pdf"))
	var dates []string
	for _, l := range st.Lines {
		dates = append(dates, l.Date)
	}
	want := []string{"2027-01-05", "2026-12-10", "2026-12-24", "2026-12-31", "2027-01-03"}
	if !reflect.DeepEqual(dates, want) {
		t.Errorf("dates %v, want %v", dates, want)
	}
	if st.Info.PeriodStart != "2026-12-09" || st.Info.PeriodEnd != "2027-01-08" || st.Info.ExternalAccountID != "1593" ||
		st.Info.CardInvoice.SummaryOnlyCharges != nil {
		t.Errorf("info: %+v %+v", st.Info, st.Info.CardInvoice)
	}
}

func TestInferDate(t *testing.T) {
	closing := func(s string) time.Time {
		d, _ := time.Parse("2006-01-02", s)
		return d
	}
	for _, tc := range []struct {
		day, month int
		closing    string
		want       string // empty: invalid
	}{
		{10, 12, "2027-01-08", "2026-12-10"}, // December on a January invoice
		{31, 12, "2027-01-08", "2026-12-31"},
		{3, 1, "2027-01-08", "2027-01-03"},
		{9, 1, "2027-01-08", "2027-01-09"}, // after the closing day, same month: same year
		{28, 2, "2026-03-27", "2026-02-28"},
		{15, 3, "2026-03-27", "2026-03-15"},
		{15, 11, "2026-12-05", "2026-11-15"},
		{15, 12, "2026-12-05", "2026-12-15"},
		{29, 2, "2024-03-10", "2024-02-29"}, // leap year
		{29, 2, "2026-03-10", ""},
		{31, 4, "2026-05-10", ""},
		{29, 2, "2025-01-10", "2024-02-29"}, // a month after the closing month: the previous (leap) year
	} {
		d, ok := inferDate(tc.day, tc.month, closing(tc.closing))
		got := ""
		if ok {
			got = d.Format("2006-01-02")
		}
		if got != tc.want {
			t.Errorf("%02d/%02d closing %s: got %q, want %q", tc.day, tc.month, tc.closing, got, tc.want)
		}
	}
}

// Direction rules: amounts carry no sign, so the description decides.
func TestIsCredit(t *testing.T) {
	for _, tc := range []struct {
		desc string
		want bool
	}{
		{"Pagamento da fatura de fevereiro/2026", true},
		{"Pagamento da fatura de dezembro/2026", true},
		{"PAGAMENTO RECEBIDO", true},
		{"Estorno Livraria Inventada", true},
		{"Compra estornada Loja Exemplo", true},
		{"Devolução Farmácia Exemplo", true},
		{"devolucao loja exemplo", true},
		{"Reembolso Viagem Exemplo", true},
		{"Crédito de IOF", true},
		{"Credito por ajuste", true},
		{"Cancelamento de compra Loja Exemplo", true},
		{"Mercado Exemplo Ltda", false},
		{"Loja Teste Eletro Parcela 2 de 6", false},
		{"IOF de compra internacional", false},
		{"Juros do rotativo", false},
		{"Multa por atraso", false},
		{"Anuidade 3 de 12", false},
		{"Tarifa de saque", false},
		{"Loja Pagamentos Exemplo", false}, // "pagamento" not at the start
		{"Estornos Comercio Ltda", false},  // not the word itself
		{"Banco de Crédito Exemplo", false},
	} {
		if got := IsCredit(tc.desc); got != tc.want {
			t.Errorf("IsCredit(%q) = %v, want %v", tc.desc, got, tc.want)
		}
	}
}

func TestCardIntegrity(t *testing.T) {
	for _, tc := range []struct {
		name            string
		edit            func(f *fixtureInvoice)
		check           string
		card            string
		expected, found int64
	}{
		{"a movement differs from its card total", func(f *fixtureInvoice) { f.sections[2].moves[1].value = "63,76" },
			CheckCardTotal, "7305", 130375, 130376},
		{"a card total differs", func(f *fixtureInvoice) { f.sections[1].total = "520,00" },
			CheckCardTotal, "4821", 52000, 52050},
		{"a credit read as a debit", func(f *fixtureInvoice) { f.sections[0].moves[0].desc = "Ajuste da fatura de fevereiro/2026" },
			CheckCredits, "", 73400, 8400},
		{"payments and credits differ", func(f *fixtureInvoice) { f.payments = "735,00" },
			CheckCredits, "", 73500, 73400},
		{"purchases differ", func(f *fixtureInvoice) { f.purchases = "1.906,00" },
			CheckDebits, "", 190600 + 140 + 325, 190825},
		{"the total differs", func(f *fixtureInvoice) { f.total = "1.827,60" },
			CheckSummary, "", 182760, 182750},
		{"the previous total differs", func(f *fixtureInvoice) { f.previousTotal = "600,00" },
			CheckSummary, "", 182750, 177750},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := cardInvoice()
			tc.edit(&f)
			_, err := CardImporter{}.Parse(f.pdf())
			c, p := code(err)
			if c != "mercadopago_card_integrity" || p["check"] != tc.check || p["expected"] != tc.expected || p["found"] != tc.found {
				t.Fatalf("got %v %v", c, p)
			}
			if tc.card != "" && p["card"] != tc.card {
				t.Errorf("card %v", p["card"])
			}
		})
	}
}

// Summary charges are lines when the debit lines account for them, else summary-only information.
func TestCardChargesAsLinesOrSummaryOnly(t *testing.T) {
	t.Run("interest as a line too", func(t *testing.T) {
		f := cardInvoice()
		s := &f.sections[1]
		s.moves = append(s.moves, fixtureMove{"25/03", "Juros do rotativo", "3,25"})
		s.total = "523,75"
		st := parseCard(t, f.pdf())
		if st.Info.CardInvoice.SummaryOnlyCharges != nil || len(st.Lines) != 14 || st.Lines[10].Amount != -325 {
			t.Errorf("%+v", st.Info.CardInvoice.SummaryOnlyCharges)
		}
	})
	t.Run("no charge as a line", func(t *testing.T) {
		f := cardInvoice()
		s := &f.sections[1]
		s.moves = s.moves[:len(s.moves)-1] // drop the IOF line
		s.total = "519,10"
		st := parseCard(t, f.pdf())
		want := []importers.InvoiceCharge{{Kind: importers.ChargeFees, Amount: 140}, {Kind: importers.ChargeInterest, Amount: 325}}
		if !reflect.DeepEqual(st.Info.CardInvoice.SummaryOnlyCharges, want) {
			t.Errorf("%+v", st.Info.CardInvoice.SummaryOnlyCharges)
		}
	})
}

func TestCardErrors(t *testing.T) {
	encrypted := bytes.Replace(cardInvoice().pdf(), []byte("/Root 1 0 R >>"),
		[]byte("/Root 1 0 R /Encrypt << /Filter /Standard /V 1 /R 2 /O (0123456789abcdef0123456789abcdef) /U (0123456789abcdef0123456789abcdef) /P -4 >> >>"), 1)
	noLines := fixtureInvoice{
		month: "abril", closing: "27/04/2026", nextClosing: "27/05/2026", due: "06/05/2026",
		total: "0,00", previousMonth: "março", previousTotal: "0,00", payments: "0,00", purchases: "0,00",
		from: "28/03", to: "27/04", fees: "0,00", interest: "0,00", lateFees: "0,00",
		limitTotal: "5.000,00", limitUsed: "0,00", limitAvailable: "5.000,00",
		sections: []fixtureSection{{card: "4821", total: "0,00"}},
	}
	badDate := cardInvoice()
	badDate.sections[2].moves[0].date = "31/02"
	badDay := cardInvoice()
	badDay.sections[2].moves[0].date = "45/03"
	badAmount := cardInvoice()
	badAmount.sections[2].moves[1].value = "63.75"
	badClosing := cardInvoice()
	badClosing.closing = "31/02/2026"

	for _, tc := range []struct {
		name   string
		data   []byte
		code   string
		params map[string]any
	}{
		{"not a pdf", fixture(t), "mercadopago_card_unreadable", map[string]any{"reason": ReasonNotPDF}},
		{"empty", nil, "mercadopago_card_unreadable", map[string]any{"reason": ReasonNotPDF}},
		{"corrupt", []byte("%PDF-1.4\nthis is not a pdf body\n%%EOF\n"), "mercadopago_card_unreadable", map[string]any{"reason": ReasonCorrupt}},
		{"truncated", cardInvoice().pdf()[:2000], "mercadopago_card_unreadable", map[string]any{"reason": ReasonCorrupt}},
		{"encrypted", encrypted, "mercadopago_card_unreadable", map[string]any{"reason": ReasonEncrypted}},
		{"no text layer", writePDF([][]pdfText{{}, {}}), "mercadopago_card_no_text", nil},
		{"another pdf", writePDF([][]pdfText{{{40, 800, 9, "Extrato de outro banco"}}}), "mercadopago_card_layout", map[string]any{"missing": "markers"}},
		{"no closing date", cardInvoice().pdfWithout("Fechamento da fatura"), "mercadopago_card_layout", map[string]any{"missing": "closing_date"}},
		{"no summary total", cardInvoice().pdfWithout("Total R$ 1.827,50"), "mercadopago_card_layout", map[string]any{"missing": "total"}},
		{"impossible date", badDate.pdf(), "mercadopago_card_invalid_date", map[string]any{"page": 3, "row": 10, "value": "31/02"}},
		{"day out of range", badDay.pdf(), "mercadopago_card_invalid_date", map[string]any{"page": 3, "row": 10, "value": "45/03"}},
		{"malformed amount", badAmount.pdf(), "mercadopago_card_invalid_amount", map[string]any{"page": 3, "row": 11, "value": "63.75"}},
		{"impossible closing date", badClosing.pdf(), "mercadopago_card_invalid_date", map[string]any{"field": "closing_date", "value": "31/02/2026"}},
		{"no movements", noLines.pdf(), "import_no_lines", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := CardImporter{}.Parse(tc.data)
			c, p := code(err)
			if c != tc.code {
				t.Fatalf("got %v, want %s", err, tc.code)
			}
			for k, v := range tc.params {
				if p[k] != v {
					t.Errorf("param %s = %v, want %v (%v)", k, p[k], v, p)
				}
			}
		})
	}
}

// Rates, a dated hint with an amount and a stray "Total R$" in the explanatory text are not lines,
// summary fields or card totals: only movement tables are read.
func TestCardBoilerplateIgnored(t *testing.T) {
	rows, err := pdfRows(cardFixture(t, "card-invoice.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	decoys := 0
	for _, r := range rows {
		if movementRow.MatchString(r.Text) && (strings.Contains(r.Text, "data sugerida") || strings.Contains(r.Text, "contestar")) {
			decoys++
		}
	}
	if decoys != 2 {
		t.Fatalf("the fixture should hold two movement-like decoys, found %d", decoys)
	}
	st := parseCard(t, cardFixture(t, "card-invoice.pdf"))
	for _, l := range st.Lines {
		if strings.Contains(l.Description, "data sugerida") || strings.Contains(l.Description, "contestar") {
			t.Errorf("boilerplate read as a line: %+v", l)
		}
	}
}

func TestBuildRows(t *testing.T) {
	run := func(x, y float64, s string) textRun {
		return textRun{X: x, Y: y, W: textWidth(s, 9), Size: 9, S: s}
	}
	got := buildRows([]textRun{
		run(500, 699.8, "R$ 10,00"), // value block first, slightly off the baseline
		run(40, 700, "05/03"),
		run(90, 700.1, "Loja"),
		run(90+textWidth("Loja", 9), 700.1, "�Exemplo"), // the unmapped space glyph
		run(40, 800, "Cartão Visa [************1234]"),
		run(40, 686, "06/03"),
		run(90, 686, "Outra"),
		run(90+textWidth("Outra", 9), 686, "Loja"), // touching runs: no space added
	})
	want := []string{"Cartão Visa [************1234]", "05/03 Loja Exemplo R$ 10,00", "06/03 OutraLoja"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("rows %q, want %q", got, want)
	}
}

func TestCardDetect(t *testing.T) {
	ofxData := []byte("OFXHEADER:100\nDATA:OFXSGML\n<OFX>\n</OFX>\n")
	markersOnly := writePDF([][]pdfText{{{40, 800, 9, "Resumo da fatura"}, {40, 780, 9, "Movimentações na fatura"}}})
	for _, tc := range []struct {
		name string
		data []byte
		want importers.Confidence
	}{
		{"invoice", cardFixture(t, "card-invoice.pdf"), 95},
		{"year boundary invoice", cardFixture(t, "card-invoice-year-boundary.pdf"), 95},
		{"markers without a card section", markersOnly, 60},
		{"another pdf", writePDF([][]pdfText{{{40, 800, 9, "Extrato"}}}), 10},
		{"corrupt pdf", []byte("%PDF-1.4\ngarbage\n"), 10},
		{"account statement csv", fixture(t), 0},
		{"ofx", ofxData, 0},
		{"empty", nil, 0},
	} {
		if got := (CardImporter{}).Detect(tc.data); got != tc.want {
			t.Errorf("%s: Detect = %d, want %d", tc.name, got, tc.want)
		}
	}
	// The other importers do not claim the PDF.
	pdfData := cardFixture(t, "card-invoice.pdf")
	if (Importer{}).Detect(pdfData) != 0 || (ofx.Importer{}).Detect(pdfData) != 0 {
		t.Error("another importer claims the invoice PDF")
	}
	for _, m := range importers.Default.Detect(pdfData) {
		if m.Importer.ID() != CardSourceID {
			t.Errorf("%s also claims the PDF", m.Importer.ID())
		}
	}
}
