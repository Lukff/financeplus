// Package mercadopago holds the importers of the files Mercado Pago generates, which offers no
// OFX: the account statement CSV (Saldos e extratos > Gerar extrato da conta), registered as
// "mercadopago" and stdlib-only, and the credit card invoice PDF (card.go), registered as
// "mercadopago-card", which reads the PDF text with github.com/ledongthuc/pdf (cardtext.go). The
// formats are described in docs/technical-decisions.md (Mercado Pago sources).
//
// Before returning anything, Parse proves the file is consistent (the partial balance chain,
// initial + movements = final, credits + debits = movements). A mismatch means the file was
// mis-read, so it blocks the import with a typed error instead of becoming a warning.
package mercadopago

import (
	"bytes"
	"regexp"
	"strings"
	"time"

	"financeplus/internal/errs"
	"financeplus/internal/importers"
)

// SourceID is the importer ID stored in import_batches.source.
const SourceID = "mercadopago"

const (
	summaryHeader   = "INITIAL_BALANCE;CREDITS;DEBITS;FINAL_BALANCE"
	movementsHeader = "RELEASE_DATE;TRANSACTION_TYPE;REFERENCE_ID;TRANSACTION_NET_AMOUNT;PARTIAL_BALANCE"
)

// Integrity checks named in ErrIntegrity's "check" parameter.
const (
	CheckBalanceChain  = "balance_chain"  // PARTIAL_BALANCE of a line differs from the previous balance plus its amount
	CheckInitialFinal  = "initial_final"  // INITIAL_BALANCE plus the movements differs from FINAL_BALANCE
	CheckCreditsDebits = "credits_debits" // CREDITS plus DEBITS differs from the sum of the movements
)

// Domain errors of the Mercado Pago importer. Params carry the line (1-based, in the file) and the
// value involved; the frontend writes the message.
var (
	// ErrInvalidHeader: the summary or movements header is missing or different (params: line).
	ErrInvalidHeader = errs.New("mercadopago_invalid_header")
	// ErrInvalidLine: a line is not in the expected shape (params: line).
	ErrInvalidLine = errs.New("mercadopago_invalid_line")
	// ErrInvalidDate: a date is not DD-MM-YYYY (params: line, value).
	ErrInvalidDate = errs.New("mercadopago_invalid_date")
	// ErrInvalidAmount: an amount could not be read (params: line, field, value).
	ErrInvalidAmount = errs.New("mercadopago_invalid_amount")
	// ErrIntegrity: a consistency check failed (params: check, line, expected, found; amounts in
	// centavos; for the summary checks the line is the one of the summary values).
	ErrIntegrity = errs.New("mercadopago_integrity")
)

func init() { importers.Register(Importer{}) }

// Importer implements importers.Importer for the Mercado Pago account statement CSV.
type Importer struct{}

func (Importer) ID() string          { return SourceID }
func (Importer) DisplayName() string { return "Mercado Pago" }

// AccountKinds: the statement describes a payment account, which the ledger keeps as a bank-kind
// account (the importers package has no separate wallet kind).
func (Importer) AccountKinds() []importers.AccountKind {
	return []importers.AccountKind{importers.KindBank}
}

// Extensions: the statement is exported as CSV (the XLSX and PDF copies are not read).
func (Importer) Extensions() []string { return []string{"csv"} }

// Detect looks at the first lines only, regardless of the extension: the summary header on line 1
// (80), plus the movements header on line 4 (95).
func (Importer) Detect(data []byte) importers.Confidence {
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	if len(data) > 512 {
		data = data[:512]
	}
	lines := strings.Split(string(data), "\n")
	if strings.TrimSpace(lines[0]) != summaryHeader {
		return 0
	}
	if len(lines) > 3 && strings.TrimSpace(lines[3]) == movementsHeader {
		return 95
	}
	return 80
}

// Parse reads a whole statement.
func (Importer) Parse(data []byte) (importers.Statement, error) {
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	rows := strings.Split(string(data), "\n")
	for i := range rows {
		rows[i] = strings.TrimRight(rows[i], "\r")
	}
	row := func(i int) string {
		if i < len(rows) {
			return rows[i]
		}
		return ""
	}

	if strings.TrimSpace(row(0)) != summaryHeader {
		return importers.Statement{}, ErrInvalidHeader.With("line", 1)
	}
	summary := strings.Split(row(1), ";")
	if len(summary) != 4 {
		return importers.Statement{}, ErrInvalidLine.With("line", 2)
	}
	var sv [4]int64
	for i, name := range []string{"INITIAL_BALANCE", "CREDITS", "DEBITS", "FINAL_BALANCE"} {
		v, ok := parseAmount(summary[i])
		if !ok {
			return importers.Statement{}, ErrInvalidAmount.With("line", 2, "field", name, "value", summary[i])
		}
		sv[i] = v
	}
	initial, credits, debits, final := sv[0], sv[1], sv[2], sv[3]
	if strings.TrimSpace(row(2)) != "" {
		return importers.Statement{}, ErrInvalidLine.With("line", 3)
	}
	if strings.TrimSpace(row(3)) != movementsHeader {
		return importers.Statement{}, ErrInvalidHeader.With("line", 4)
	}

	var lines []importers.StatementLine
	var total int64
	balance := initial
	minD, maxD := "", ""
	for i := 4; i < len(rows); i++ {
		raw := rows[i]
		if strings.TrimSpace(raw) == "" {
			continue
		}
		lineNo := i + 1
		fields := strings.Split(raw, ";")
		if len(fields) < 5 {
			return importers.Statement{}, ErrInvalidLine.With("line", lineNo)
		}
		// The description is free text: anything between the date and the last three columns.
		n := len(fields)
		dateText, desc := fields[0], strings.Join(fields[1:n-3], ";")
		refID, amountText, balanceText := strings.TrimSpace(fields[n-3]), fields[n-2], fields[n-1]

		t, err := time.Parse("02-01-2006", strings.TrimSpace(dateText))
		if err != nil {
			return importers.Statement{}, ErrInvalidDate.With("line", lineNo, "value", dateText)
		}
		date := t.Format("2006-01-02")
		amount, ok := parseAmount(amountText)
		if !ok {
			return importers.Statement{}, ErrInvalidAmount.With("line", lineNo, "field", "TRANSACTION_NET_AMOUNT", "value", amountText)
		}
		partial, ok := parseAmount(balanceText)
		if !ok {
			return importers.Statement{}, ErrInvalidAmount.With("line", lineNo, "field", "PARTIAL_BALANCE", "value", balanceText)
		}
		if want := balance + amount; partial != want {
			return importers.Statement{}, ErrIntegrity.With("check", CheckBalanceChain, "line", lineNo, "expected", want, "found", partial)
		}
		balance = partial
		total += amount
		if minD == "" || date < minD {
			minD = date
		}
		if date > maxD {
			maxD = date
		}
		b := partial
		lines = append(lines, importers.StatementLine{
			Date: date, Amount: amount, Description: desc, ExternalID: refID, Balance: &b,
		})
	}

	if initial+total != final {
		return importers.Statement{}, ErrIntegrity.With("check", CheckInitialFinal, "line", 2, "expected", final, "found", initial+total)
	}
	if credits+debits != total {
		return importers.Statement{}, ErrIntegrity.With("check", CheckCreditsDebits, "line", 2, "expected", total, "found", credits+debits)
	}
	if len(lines) == 0 {
		return importers.Statement{}, importers.ErrNoLines
	}

	last := lines[len(lines)-1]
	return importers.Statement{
		Info: importers.StatementInfo{
			SourceID:    SourceID,
			AccountKind: importers.KindBank,
			Currency:    "BRL",
			PeriodStart: minD,
			PeriodEnd:   maxD,
			Balance:     &final,
			BalanceDate: last.Date,
		},
		Lines: lines,
	}, nil
}

// amountPattern: optional sign, digits either plain or in dot-separated groups of three, and an
// optional decimal comma with one or two digits ("1234,56", "1.234,56", "-0,45").
var amountPattern = regexp.MustCompile(`^([+-]?)(\d{1,3}(?:\.\d{3})+|\d+)(?:,(\d{1,2}))?$`)

// maxDigits keeps the integer part well inside int64 centavos.
const maxDigits = 15

// parseAmount converts a Brazilian decimal string to signed centavos without floats.
func parseAmount(s string) (int64, bool) {
	m := amountPattern.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return 0, false
	}
	intPart := strings.ReplaceAll(m[2], ".", "")
	if len(intPart) > maxDigits {
		return 0, false
	}
	frac := m[3]
	for len(frac) < 2 {
		frac += "0"
	}
	var n int64
	for _, c := range intPart + frac {
		n = n*10 + int64(c-'0')
	}
	if m[1] == "-" {
		n = -n
	}
	return n, true
}
