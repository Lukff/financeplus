package mercadopago

import (
	"regexp"
	"strconv"
	"strings"
	"time"

	"financeplus/internal/errs"
	"financeplus/internal/importers"
)

// CardSourceID is the ID of the Mercado Pago credit card invoice importer (PDF).
const CardSourceID = "mercadopago-card"

// Integrity checks named in ErrCardIntegrity's "check" parameter.
const (
	// CheckCardTotal: the lines of a card section (debits minus credits) differ from its "Total".
	CheckCardTotal = "card_total"
	// CheckCredits: the credit lines differ from "Pagamentos e créditos devolvidos".
	CheckCredits = "credits"
	// CheckDebits: the debit lines differ from "Consumos" plus the summary charges that appear as
	// lines (no combination of the charges explains the difference).
	CheckDebits = "debits"
	// CheckSummary: previous total - payments and credits + purchases + charges differs from the
	// summary's "Total".
	CheckSummary = "summary"
)

// Domain errors of the card invoice importer. Rows are the rebuilt text rows of a page (1-based,
// top to bottom); amounts are centavos.
var (
	// ErrCardUnreadable: the file is not a PDF, is password-protected or its structure cannot be
	// read (params: reason = not_pdf | encrypted | corrupt).
	ErrCardUnreadable = errs.New("mercadopago_card_unreadable")
	// ErrCardNoText: the PDF has no text layer (a scanned image, say); no OCR is attempted.
	ErrCardNoText = errs.New("mercadopago_card_no_text")
	// ErrCardLayout: the PDF is readable but is not a Mercado Pago card invoice in the known layout
	// (params: missing = markers | closing_date | total).
	ErrCardLayout = errs.New("mercadopago_card_layout")
	// ErrCardInvalidDate: a date could not be read (params: page, row, value).
	ErrCardInvalidDate = errs.New("mercadopago_card_invalid_date")
	// ErrCardInvalidAmount: a movement amount could not be read (params: page, row, value).
	ErrCardInvalidAmount = errs.New("mercadopago_card_invalid_amount")
	// ErrCardIntegrity: the lines do not add up to the invoice's printed figures (params: check,
	// expected, found; card for card_total).
	ErrCardIntegrity = errs.New("mercadopago_card_integrity")
)

func init() { importers.Register(CardImporter{}) }

// CardImporter implements importers.Importer for the Mercado Pago credit card invoice PDF.
//
// The invoice text carries no signs and no years, so Parse infers both (see creditPatterns and
// inferDate) and then proves the result against the invoice's own figures: the per-card totals,
// "Pagamentos e créditos devolvidos", "Consumos" plus charges, and the summary's total. Any
// mismatch blocks the import with ErrCardIntegrity; nothing is imported on a guess.
type CardImporter struct{}

func (CardImporter) ID() string          { return CardSourceID }
func (CardImporter) DisplayName() string { return "Mercado Pago" }

// AccountKinds: the invoice describes a credit card.
func (CardImporter) AccountKinds() []importers.AccountKind {
	return []importers.AccountKind{importers.KindCreditCard}
}

// Extensions: the invoice is a PDF with a text layer.
func (CardImporter) Extensions() []string { return []string{"pdf"} }

// Markers of the layout, checked by Detect and Parse.
const (
	markerSummary   = "Resumo da fatura"
	markerMovements = "Movimentações na fatura"
)

// Detect: 0 for anything that is not a PDF; 95 for a PDF with both layout markers and a card
// header; 60 with both markers only; 10 for any other PDF (also an unreadable or encrypted one),
// so that Parse, the only PDF reader, reports why it cannot read it instead of "unknown format".
func (CardImporter) Detect(data []byte) importers.Confidence {
	if !isPDF(data) {
		return 0
	}
	rows, err := pdfRows(data)
	if err != nil {
		return 10
	}
	summary, movements, card := false, false, false
	for _, r := range rows {
		summary = summary || strings.Contains(r.Text, markerSummary)
		movements = movements || strings.Contains(r.Text, markerMovements)
		card = card || cardHeader.MatchString(r.Text)
	}
	switch {
	case summary && movements && card:
		return 95
	case summary && movements:
		return 60
	}
	return 10
}

var (
	// Card section header: "Cartão Visa [************1234]" (any brand word).
	cardHeader = regexp.MustCompile(`Cart[ãa]o \S+(?: \S+)? \[\*+(\d{4})\]`)
	// Column header of a movements table.
	columnHeader = regexp.MustCompile(`^Data Movimenta[çc][õo]es Valor em R\$$`)
	// A row that looks like a movement: day/month, description, optional minus, R$, value. The
	// value is checked strictly afterwards, so a malformed one is an error, not a skipped row.
	movementRow = regexp.MustCompile(`^(\d{1,2})/(\d{1,2}) (.+?) (-)? ?R\$ ?(-)?(\S+)$`)
	// A total row: "Total R$ 1.234,56" (also "Total: R$", with an optional minus).
	totalRow = regexp.MustCompile(`^Total:? (-)? ?R\$ ?(-)?((?:\d{1,3}(?:\.\d{3})+|\d+),\d{2})$`)
	// A printed amount: digits in dot-separated groups of three or plain, and two decimals.
	strictAmount = regexp.MustCompile(`^(?:\d{1,3}(?:\.\d{3})+|\d+),\d{2}$`)
)

const amountRe = `R\$ ?((?:\d{1,3}(?:\.\d{3})+|\d+),\d{2})`
const dateRe = `(\d{2}/\d{2}/\d{4})`

// Labelled fields of the header and the summary. A row may hold two labels (the summary has two
// columns), so every pattern is tried on every row that is not a movement; the first match wins.
var (
	fieldClosing     = regexp.MustCompile(`Fechamento da fatura:? ` + dateRe)
	fieldNextClosing = regexp.MustCompile(`Pr[óo]ximo fechamento:? ` + dateRe)
	fieldDue         = regexp.MustCompile(`Vencimento:? ` + dateRe)
	fieldPurchases   = regexp.MustCompile(`Consumos de (\d{2})/(\d{2}) a \d{2}/\d{2}:? ` + amountRe)
	fieldFees        = regexp.MustCompile(`Tarifas e encargos:? ` + amountRe)
	fieldInterest    = regexp.MustCompile(`Juros do m[êe]s anterior:? ` + amountRe)
	fieldLateFees    = regexp.MustCompile(`Multas por atraso:? ` + amountRe)
	fieldPayments    = regexp.MustCompile(`Pagamentos e cr[ée]ditos devolvidos:? ` + amountRe)
	fieldPrevious    = regexp.MustCompile(`Total da fatura de \p{L}+:? ` + amountRe)
	fieldLimitTotal  = regexp.MustCompile(`Limite total:? ` + amountRe)
	fieldLimitUsed   = regexp.MustCompile(`Limite utilizado:? ` + amountRe)
	fieldLimitAvail  = regexp.MustCompile(`Limite dispon[íi]vel:? ` + amountRe)
)

// creditPatterns decide the direction of a movement, since the invoice prints amounts without a
// sign: a description matching any of them is a credit (it lowers the card's debt), anything else
// is a debit (purchases, installments, IOF, juros, multa, tarifas, anuidade). Matched
// case-insensitively against the description with whitespace collapsed; accents are optional. A
// minus printed next to the amount also makes the line a credit. The integrity checks catch a
// wrong guess: credits must add up to "Pagamentos e créditos devolvidos".
var creditPatterns = []*regexp.Regexp{
	// The invoice payment ("Pagamento da fatura de <mês>/<ano>") and any payment received.
	regexp.MustCompile(`(?i)^pagamento\b`),
	// Reversals and refunds anywhere in the text ("Estorno ...", "... estornado", "Devolução ...").
	regexp.MustCompile(`(?i)\bestorn(?:o|ad[oa])\b`),
	regexp.MustCompile(`(?i)\bdevolu[çc][ãa]o\b`),
	regexp.MustCompile(`(?i)\breembolso\b`),
	// Credits granted by the issuer ("Crédito de ...", "Crédito por ajuste") and cancellations.
	regexp.MustCompile(`(?i)^cr[ée]dito\b`),
	regexp.MustCompile(`(?i)^cancelamento\b`),
}

// IsCredit says whether a movement description is a credit on the card (see creditPatterns).
func IsCredit(description string) bool {
	text := strings.Join(strings.Fields(description), " ")
	for _, p := range creditPatterns {
		if p.MatchString(text) {
			return true
		}
	}
	return false
}

type cardSection struct {
	last4  string
	total  *int64
	net    int64 // debits - credits of its lines
	lines  int
	closed bool
}

type rawMovement struct {
	page, row  int
	day, month int
	dateText   string
	desc       string
	amount     int64 // positive, as printed
	credit     bool
}

// Parse reads a whole invoice.
func (CardImporter) Parse(data []byte) (importers.Statement, error) {
	rows, err := pdfRows(data)
	if err != nil {
		return importers.Statement{}, err
	}
	hasSummary, hasMovements := false, false
	for _, r := range rows {
		hasSummary = hasSummary || strings.Contains(r.Text, markerSummary)
		hasMovements = hasMovements || strings.Contains(r.Text, markerMovements)
	}
	if !hasSummary || !hasMovements {
		return importers.Statement{}, ErrCardLayout.With("missing", "markers")
	}

	inv := importers.CardInvoice{}
	var (
		closingText, nextText, dueText string
		purchasesFrom                  [2]int // day, month of "Consumos de DD/MM"
		haveTotal                      bool
		inSummary, inMovements         bool
		current                        *cardSection
		sections                       []*cardSection
		byLast4                        = map[string]*cardSection{}
		moves                          []rawMovement
	)
	for _, r := range rows {
		text := r.Text
		// State: the summary block runs from its title to its "Total"; a movement table runs from a
		// card header or column header to the card's "Total". Anything else is header text, labelled
		// fields or explanatory text, never a movement.
		if strings.Contains(text, markerSummary) {
			inSummary, inMovements, current = true, false, nil
			continue
		}
		if inSummary && !inMovements {
			if m := totalRow.FindStringSubmatch(text); m != nil {
				inv.Total = mustAmount(m[3])
				haveTotal, inSummary = true, false
				continue
			}
		}
		if m := cardHeader.FindStringSubmatch(text); m != nil {
			s := byLast4[m[1]]
			if s == nil {
				s = &cardSection{last4: m[1]}
				byLast4[m[1]] = s
				sections = append(sections, s)
			}
			current, inMovements, inSummary = s, true, false
			continue
		}
		if columnHeader.MatchString(text) || strings.Contains(text, markerMovements) {
			inMovements, inSummary = true, false
			continue
		}
		if inMovements {
			if m := movementRow.FindStringSubmatch(text); m != nil {
				mv, err := readMovement(r, m)
				if err != nil {
					return importers.Statement{}, err
				}
				moves = append(moves, mv)
				if current != nil {
					current.lines++
					if mv.credit {
						current.net -= mv.amount
					} else {
						current.net += mv.amount
					}
				}
				continue
			}
			if m := totalRow.FindStringSubmatch(text); m != nil && current != nil {
				t := mustAmount(m[3])
				if m[1] != "" || m[2] != "" {
					t = -t
				}
				current.total, current.closed = &t, true
				current, inMovements = nil, false
				continue
			}
		}
		// Labelled header and summary fields; the first occurrence of each wins.
		setDate(&closingText, fieldClosing, text)
		setDate(&nextText, fieldNextClosing, text)
		setDate(&dueText, fieldDue, text)
		if m := fieldPurchases.FindStringSubmatch(text); m != nil && purchasesFrom[1] == 0 {
			purchasesFrom[0], _ = strconv.Atoi(m[1])
			purchasesFrom[1], _ = strconv.Atoi(m[2])
			inv.Purchases = mustAmount(m[3])
		}
		setAmount(&inv.Fees, fieldFees, text)
		setAmount(&inv.Interest, fieldInterest, text)
		setAmount(&inv.LateFees, fieldLateFees, text)
		setAmount(&inv.PaymentsAndCredits, fieldPayments, text)
		setAmount(&inv.PreviousTotal, fieldPrevious, text)
		setOptional(&inv.LimitTotal, fieldLimitTotal, text)
		setOptional(&inv.LimitUsed, fieldLimitUsed, text)
		setOptional(&inv.LimitAvailable, fieldLimitAvail, text)
	}

	if closingText == "" {
		return importers.Statement{}, ErrCardLayout.With("missing", "closing_date")
	}
	if !haveTotal {
		return importers.Statement{}, ErrCardLayout.With("missing", "total")
	}
	closing, ok := fullDate(closingText)
	if !ok {
		return importers.Statement{}, ErrCardInvalidDate.With("field", "closing_date", "value", closingText)
	}
	inv.ClosingDate = closing.Format(dateLayout)
	for _, f := range []struct {
		text, name string
		dst        *string
	}{{nextText, "next_closing_date", &inv.NextClosingDate}, {dueText, "due_date", &inv.DueDate}} {
		if f.text == "" {
			continue
		}
		d, ok := fullDate(f.text)
		if !ok {
			return importers.Statement{}, ErrCardInvalidDate.With("field", f.name, "value", f.text)
		}
		*f.dst = d.Format(dateLayout)
	}
	if inv.LimitTotal == nil && inv.LimitUsed != nil && inv.LimitAvailable != nil {
		t := *inv.LimitUsed + *inv.LimitAvailable
		inv.LimitTotal = &t
	}

	// Dates: the year comes from the closing date.
	lines := make([]importers.StatementLine, 0, len(moves))
	var debits, credits int64
	maxDate := inv.ClosingDate
	for _, mv := range moves {
		d, ok := inferDate(mv.day, mv.month, closing)
		if !ok {
			return importers.Statement{}, ErrCardInvalidDate.With("page", mv.page, "row", mv.row, "value", mv.dateText)
		}
		date := d.Format(dateLayout)
		if date > maxDate {
			maxDate = date
		}
		amount := -mv.amount // a purchase raises the debt: negative from the card's perspective
		if mv.credit {
			amount = mv.amount
			credits += mv.amount
		} else {
			debits += mv.amount
		}
		lines = append(lines, importers.StatementLine{Date: date, Amount: amount, Description: mv.desc})
	}

	// Integrity, from the most local check to the summary.
	for _, s := range sections {
		if s.total != nil && *s.total != s.net {
			return importers.Statement{}, ErrCardIntegrity.With("check", CheckCardTotal, "card", s.last4, "expected", *s.total, "found", s.net)
		}
		inv.Cards = append(inv.Cards, importers.InvoiceCard{Last4: s.last4, Total: s.total, LineCount: s.lines})
	}
	if credits != inv.PaymentsAndCredits {
		return importers.Statement{}, ErrCardIntegrity.With("check", CheckCredits, "expected", inv.PaymentsAndCredits, "found", credits)
	}
	summaryOnly, ok := chargesAsLines(debits-inv.Purchases, inv)
	if !ok {
		return importers.Statement{}, ErrCardIntegrity.With("check", CheckDebits,
			"expected", inv.Purchases+inv.Fees+inv.Interest+inv.LateFees, "found", debits)
	}
	inv.SummaryOnlyCharges = summaryOnly
	if want := inv.PreviousTotal - inv.PaymentsAndCredits + inv.Purchases + inv.Fees + inv.Interest + inv.LateFees; want != inv.Total {
		return importers.Statement{}, ErrCardIntegrity.With("check", CheckSummary, "expected", inv.Total, "found", want)
	}
	if len(lines) == 0 {
		return importers.Statement{}, importers.ErrNoLines
	}

	start := ""
	if purchasesFrom[1] != 0 {
		if d, ok := inferDate(purchasesFrom[0], purchasesFrom[1], closing); ok {
			start = d.Format(dateLayout)
		}
	}
	for _, l := range lines {
		if start == "" || l.Date < start {
			start = l.Date
		}
	}
	balance := -inv.Total
	info := importers.StatementInfo{
		SourceID:    CardSourceID,
		AccountKind: importers.KindCreditCard,
		Currency:    "BRL",
		PeriodStart: start,
		PeriodEnd:   maxDate,
		Balance:     &balance,
		BalanceDate: inv.ClosingDate,
		CardInvoice: &inv,
	}
	if len(sections) > 0 {
		info.ExternalAccountID = sections[0].last4
	}
	return importers.Statement{Info: info, Lines: lines}, nil
}

const dateLayout = "2006-01-02"

func readMovement(r textRow, m []string) (rawMovement, error) {
	dateText := m[1] + "/" + m[2]
	day, _ := strconv.Atoi(m[1])
	month, _ := strconv.Atoi(m[2])
	if day < 1 || day > 31 || month < 1 || month > 12 {
		return rawMovement{}, ErrCardInvalidDate.With("page", r.Page, "row", r.Row, "value", dateText)
	}
	value := m[6]
	if !strictAmount.MatchString(value) {
		return rawMovement{}, ErrCardInvalidAmount.With("page", r.Page, "row", r.Row, "value", value)
	}
	desc := strings.TrimSpace(m[3])
	return rawMovement{
		page: r.Page, row: r.Row, day: day, month: month, dateText: dateText, desc: desc,
		amount: mustAmount(value),
		credit: m[4] != "" || m[5] != "" || IsCredit(desc),
	}, nil
}

// inferDate gives a day/month of the invoice its year: the closing date's year, or the year
// before for a month after the closing month (a December purchase on a January invoice). It
// fails for a day the month does not have.
func inferDate(day, month int, closing time.Time) (time.Time, bool) {
	year := closing.Year()
	if time.Month(month) > closing.Month() {
		year--
	}
	d := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
	if d.Day() != day || d.Month() != time.Month(month) {
		return time.Time{}, false
	}
	return d, true
}

// chargesAsLines finds which summary charges are lines: the debit lines beyond "Consumos" must be
// the sum of some of the charges (tarifas e encargos, juros, multas). The others are summary-only
// and returned (non-zero ones only). Combinations are tried from none to all, so with several
// that fit, the one with fewer charges as lines wins.
func chargesAsLines(extra int64, inv importers.CardInvoice) ([]importers.InvoiceCharge, bool) {
	charges := []importers.InvoiceCharge{
		{Kind: importers.ChargeFees, Amount: inv.Fees},
		{Kind: importers.ChargeInterest, Amount: inv.Interest},
		{Kind: importers.ChargeLateFees, Amount: inv.LateFees},
	}
	order := []int{0b000, 0b001, 0b010, 0b100, 0b011, 0b101, 0b110, 0b111}
	for _, mask := range order {
		var sum int64
		for i, c := range charges {
			if mask&(1<<i) != 0 {
				sum += c.Amount
			}
		}
		if sum != extra {
			continue
		}
		var out []importers.InvoiceCharge
		for i, c := range charges {
			if mask&(1<<i) == 0 && c.Amount != 0 {
				out = append(out, c)
			}
		}
		return out, true
	}
	return nil, false
}

func fullDate(s string) (time.Time, bool) {
	t, err := time.Parse("02/01/2006", s)
	return t, err == nil
}

// mustAmount converts an amount the patterns already validated.
func mustAmount(s string) int64 {
	n, _ := parseAmount(s)
	return n
}

func setDate(dst *string, re *regexp.Regexp, text string) {
	if *dst != "" {
		return
	}
	if m := re.FindStringSubmatch(text); m != nil {
		*dst = m[1]
	}
}

func setAmount(dst *int64, re *regexp.Regexp, text string) {
	if m := re.FindStringSubmatch(text); m != nil && *dst == 0 {
		*dst = mustAmount(m[1])
	}
}

func setOptional(dst **int64, re *regexp.Regexp, text string) {
	if *dst != nil {
		return
	}
	if m := re.FindStringSubmatch(text); m != nil {
		v := mustAmount(m[1])
		*dst = &v
	}
}
