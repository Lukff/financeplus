package mercadopago

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// This file generates the synthetic card invoice PDFs of testdata/importers/mercadopago/ with the
// layout of the real Mercado Pago invoice (header, summary in two columns, movements per card with
// Data | Movimentações | Valor em R$ columns drawn as separate blocks, per-card totals, limits and
// explanatory text with rates). Every name, merchant, card digit and amount is invented.
//
// Regenerate the committed files with:
//
//	go test ./internal/importers/mercadopago -run TestCardFixturesAreUpToDate -update
//
// The writer is a minimal PDF 1.4 writer (one standard Courier font, WinAnsiEncoding, explicit
// widths, no compression, no dates or IDs), so the output is byte-for-byte deterministic.

var update = flag.Bool("update", false, "rewrite the generated card invoice fixtures")

// ---- minimal PDF writer ----

type pdfText struct {
	x, y, size float64
	s          string
}

const courierWidth = 600 // Courier glyph width, 1/1000 of the font size

func textWidth(s string, size float64) float64 {
	return float64(len([]rune(s))) * courierWidth * size / 1000
}

// winAnsi encodes a string for a WinAnsiEncoding literal string: Latin-1 runes as their byte,
// with the PDF escapes for parentheses and backslash.
func winAnsi(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '(' || r == ')' || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r >= 32 && r < 127:
			b.WriteRune(r)
		case r >= 0xA0 && r <= 0xFF:
			fmt.Fprintf(&b, "\\%03o", r)
		default:
			b.WriteByte('?')
		}
	}
	return b.String()
}

func writePDF(pages [][]pdfText) []byte {
	var buf bytes.Buffer
	var offsets []int
	obj := func(body string) {
		offsets = append(offsets, buf.Len())
		fmt.Fprintf(&buf, "%d 0 obj\n%s\nendobj\n", len(offsets), body)
	}
	buf.WriteString("%PDF-1.4\n%\xe2\xe3\xcf\xd3\n")

	n := len(pages)
	kids := make([]string, n)
	for i := range pages {
		kids[i] = fmt.Sprintf("%d 0 R", 4+2*i)
	}
	widths := strings.TrimSpace(strings.Repeat(fmt.Sprintf("%d ", courierWidth), 256-32))
	obj("<< /Type /Catalog /Pages 2 0 R >>")
	obj(fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.Join(kids, " "), n))
	obj("<< /Type /Font /Subtype /Type1 /BaseFont /Courier /Encoding /WinAnsiEncoding " +
		"/FirstChar 32 /LastChar 255 /Widths [" + widths + "] >>")
	for i, page := range pages {
		var c strings.Builder
		for _, t := range page {
			fmt.Fprintf(&c, "BT /F1 %.1f Tf %.2f %.2f Td (%s) Tj ET\n", t.size, t.x, t.y, winAnsi(t.s))
		}
		obj(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] "+
			"/Resources << /Font << /F1 3 0 R >> >> /Contents %d 0 R >>", 5+2*i))
		obj(fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", c.Len(), c.String()))
	}
	xref := buf.Len()
	fmt.Fprintf(&buf, "xref\n0 %d\n0000000000 65535 f \n", len(offsets)+1)
	for _, o := range offsets {
		fmt.Fprintf(&buf, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&buf, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offsets)+1, xref)
	return buf.Bytes()
}

// ---- invoice layout ----

type fixtureMove struct{ date, desc, value string }

type fixtureSection struct {
	card  string // last four digits; empty for the payments block that comes before the cards
	moves []fixtureMove
	total string // the section's "Total R$"; empty for none
}

type fixtureInvoice struct {
	month                                 string // month of this invoice ("março")
	closing, nextClosing, due             string // DD/MM/YYYY
	total                                 string
	previousMonth, previousTotal          string
	payments, purchases, from, to         string
	fees, interest, lateFees              string
	limitTotal, limitUsed, limitAvailable string
	sections                              []fixtureSection
	rowsPerPage                           int  // movement rows per page before a page break
	rowOrder                              bool // draw each movement row together instead of in column blocks
}

const (
	pageTop    = 800.0
	lineHeight = 14.0
	colDate    = 40.0
	colDesc    = 90.0
	colRight   = 555.0
	bodySize   = 9.0
)

// layout lays the invoice out in pages of text. Movement rows are drawn in three column blocks
// (all dates, then all descriptions, then all values of the page), like the real file's content
// order that makes default extraction split the columns, unless rowOrder is set.
func (f fixtureInvoice) layout() [][]pdfText {
	var pages [][]pdfText
	var page, dates, descs, values []pdfText
	y := pageTop
	text := func(x float64, s string) { page = append(page, pdfText{x, y, bodySize, s}) }
	right := func(s string) pdfText { return pdfText{colRight - textWidth(s, bodySize), y, bodySize, s} }
	next := func() { y -= lineHeight }
	flush := func() {
		page = append(page, dates...)
		page = append(page, descs...)
		page = append(page, values...)
		pages = append(pages, page)
		page, dates, descs, values = nil, nil, nil, nil
		y = pageTop
	}
	pageHeader := func() {
		text(colDate, "Fatura do cartão de crédito")
		next()
		text(colDate, "Vencimento: "+f.due)
		next()
		next()
	}

	// Page 1: header, amount due, how to pay, rates and the summary.
	page = append(page, pdfText{colDate, y, 14, "Fatura do cartão de crédito"})
	next()
	text(colDate, "Emitida em: "+f.closing)
	next()
	text(colDate, "Olá, Titular Exemplo")
	next()
	text(colDate, "Esta é a sua fatura de "+f.month)
	next()
	text(colDate, "Total a pagar")
	text(200, "Vence em")
	text(330, "Limite total")
	text(450, "Limite disponível")
	next()
	text(200, f.due)
	text(330, "R$ "+f.limitTotal)
	text(450, "R$ "+f.limitAvailable)
	next()
	page = append(page, pdfText{colDate, y, 16, "R$ " + f.total})
	next()
	next()
	for _, s := range []string{
		"Pague o valor total da fatura e evite juros. Se não puder, veja outras opções de pagamento:",
		"Parcelamento de fatura Pagamento mínimo",
		"Até 12 vezes, com juros informados antes da contratação.",
		"Juros do parcelamento 9,90% a.m. (210,89% a.a.), IOF 0,38% + 0,0082% a.d.",
		"Juros do rotativo 14,99% a.m. (433,12% a.a.), IOF 0,38% + 0,0082% a.d.",
		"02/04 é a data sugerida para pagar o mínimo de R$ 150,00",
	} {
		text(colDate, s)
		next()
	}
	next()
	text(colDate, "Resumo da fatura")
	next()
	text(colDate, "Consumos de "+f.from+" a "+f.to+" R$ "+f.purchases)
	text(310, "Juros do mês anterior R$ "+f.interest)
	next()
	text(colDate, "Tarifas e encargos R$ "+f.fees)
	text(310, "Pagamentos e créditos devolvidos R$ "+f.payments)
	next()
	text(colDate, "Multas por atraso R$ "+f.lateFees)
	next()
	text(colDate, "Total da fatura de "+f.previousMonth+" R$ "+f.previousTotal)
	next()
	text(colDate, "Total R$ "+f.total)
	next()
	text(colDate, "Pague com saldo em conta ou com Pix pelo código da fatura.")
	flush()

	// Movement pages.
	pageHeader()
	text(colDate, "Detalhes de consumo")
	next()
	text(colDate, "Movimentações na fatura")
	next()
	rows := 0
	columns := func() {
		text(colDate, "Data")
		text(colDesc, "Movimentações")
		page = append(page, right("Valor em R$"))
		next()
	}
	for _, s := range f.sections {
		header := func() {
			if s.card != "" {
				text(colDate, "Cartão Visa [************"+s.card+"]")
				next()
			}
			columns()
		}
		header()
		for _, m := range s.moves {
			if f.rowsPerPage > 0 && rows == f.rowsPerPage {
				flush()
				pageHeader()
				header()
				rows = 0
			}
			d := pdfText{colDate, y, bodySize, m.date}
			e := pdfText{colDesc, y, bodySize, m.desc}
			v := right("R$ " + m.value)
			if f.rowOrder {
				page = append(page, d, e, v)
			} else {
				dates, descs, values = append(dates, d), append(descs, e), append(values, v)
			}
			next()
			rows++
		}
		if s.total != "" {
			text(colDate, "Total")
			page = append(page, right("R$ "+s.total))
			next()
		}
		next()
	}
	flush()

	// Last page: closing dates, limits and the fixed explanatory text.
	pageHeader()
	for _, s := range []string{
		"Limite do cartão de crédito",
		"Fechamento da fatura " + f.closing,
		"Próximo fechamento " + f.nextClosing,
		"Limite utilizado R$ " + f.limitUsed,
		"Limite disponível R$ " + f.limitAvailable,
		"",
		"Encargos financeiros",
		"Se você não pagar o total até a data de vencimento, haverá cobrança de multa e juros por atraso.",
		"Multa por atraso de 2,00% e juros de mora de 1,00% a.m. sobre o saldo em atraso.",
		"IOF de 0,38% sobre o valor financiado mais 0,0082% ao dia.",
		"Juros do rotativo 14,99% a.m. (433,12% a.a.) e CET do rotativo 451,20% a.a.",
		"Custo efetivo total do parcelamento",
		"Total R$ 12,34",
		"10/04 é o último dia para contestar compras de R$ 99,90",
		"Central de atendimento 0800 000 0000 (ligação gratuita).",
	} {
		if s != "" {
			text(colDate, s)
		}
		next()
	}
	flush()
	return pages
}

func (f fixtureInvoice) pdf() []byte { return writePDF(f.layout()) }

// cardInvoice is the main synthetic invoice: two cards (physical 4821 and virtual 7305) on one
// invoice, the payment of the previous invoice, a refund and a "Devolução", an installment, an IOF
// line (the summary's "Tarifas e encargos", so the fees are a line), interest of the previous
// month printed only in the summary, two identical purchases on one day, an amount of 1,000 or
// more and a card section that continues on the next page.
//
// Purchases 1.906,85 + fees 1,40 + interest 3,25 + late fees 0,00 - payments and credits 734,00 +
// previous 650,00 = total 1.827,50.
func cardInvoice() fixtureInvoice {
	return fixtureInvoice{
		month: "março", closing: "27/03/2026", nextClosing: "27/04/2026", due: "06/04/2026",
		total: "1.827,50", previousMonth: "fevereiro", previousTotal: "650,00",
		payments: "734,00", purchases: "1.906,85", from: "28/02", to: "27/03",
		fees: "1,40", interest: "3,25", lateFees: "0,00",
		limitTotal: "5.000,00", limitUsed: "1.827,50", limitAvailable: "3.172,50",
		rowsPerPage: 8,
		sections: []fixtureSection{
			{moves: []fixtureMove{
				{"15/03", "Pagamento da fatura de fevereiro/2026", "650,00"},
			}},
			{card: "4821", total: "520,50", moves: []fixtureMove{
				{"28/02", "Mercado Exemplo Ltda", "152,30"},
				{"02/03", "Posto Ficticio Avenida", "200,00"},
				{"05/03", "Loja Teste Eletro Parcela 2 de 6", "89,90"},
				{"09/03", "Cafeteria Modelo", "18,50"},
				{"09/03", "Cafeteria Modelo", "18,50"},
				{"12/03", "Livraria Inventada", "74,00"},
				{"14/03", "Estorno Livraria Inventada", "74,00"},
				{"20/03", "Streaming Exemplo", "39,90"},
				{"21/03", "IOF de compra internacional", "1,40"},
			}},
			{card: "7305", total: "1.303,75", moves: []fixtureMove{
				{"03/03", "Assinatura Nuvem Fictícia", "1.250,00"},
				{"18/03", "Farmácia Exemplo", "63,75"},
				{"22/03", "Devolução Farmácia Exemplo", "10,00"},
			}},
		},
	}
}

// yearBoundaryInvoice closes in January: December purchases belong to the previous year.
func yearBoundaryInvoice() fixtureInvoice {
	return fixtureInvoice{
		month: "janeiro", closing: "08/01/2027", nextClosing: "08/02/2027", due: "15/01/2027",
		total: "266,00", previousMonth: "dezembro", previousTotal: "300,00",
		payments: "300,00", purchases: "266,00", from: "09/12", to: "08/01",
		fees: "0,00", interest: "0,00", lateFees: "0,00",
		limitTotal: "2.000,00", limitUsed: "266,00", limitAvailable: "1.734,00",
		sections: []fixtureSection{
			{moves: []fixtureMove{
				{"05/01", "Pagamento da fatura de dezembro/2026", "300,00"},
			}},
			{card: "1593", total: "266,00", moves: []fixtureMove{
				{"10/12", "Mercado Exemplo Ltda", "45,00"},
				{"24/12", "Loja Natal Ficticia Parcela 1 de 3", "120,00"},
				{"31/12", "Restaurante Modelo", "88,60"},
				{"03/01", "Padaria Exemplo", "12,40"},
			}},
		},
	}
}

var cardFixtures = map[string]func() fixtureInvoice{
	"card-invoice.pdf":               cardInvoice,
	"card-invoice-year-boundary.pdf": yearBoundaryInvoice,
}

func cardFixturePath(name string) string {
	return filepath.Join("..", "..", "..", "testdata", "importers", "mercadopago", name)
}

func cardFixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(cardFixturePath(name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// The committed PDFs are exactly what the generator writes (run with -update to rewrite them).
func TestCardFixturesAreUpToDate(t *testing.T) {
	for name, gen := range cardFixtures {
		want := gen().pdf()
		if *update {
			if err := os.WriteFile(cardFixturePath(name), want, 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if got := cardFixture(t, name); !bytes.Equal(got, want) {
			t.Errorf("%s differs from the generator; run with -update", name)
		}
	}
}
