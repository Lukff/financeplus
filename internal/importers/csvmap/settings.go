// Package csvmap is the generic CSV importer: the user says which column is which (the mapping,
// Settings) and the file is read into a statement. It registers itself as the "csv" source with a
// low Detect confidence, so a dedicated importer always wins a file it recognizes. A mapping may be
// saved as a profile (internal/db import_profiles); the package knows nothing about profiles
// beyond the header key that suggests one.
package csvmap

import (
	"strconv"
	"strings"

	"financeplus/internal/errs"
	"financeplus/internal/importers"
)

// SourceID is the importer ID stored in import_batches.source.
const SourceID = "csv"

var (
	// ErrNeedsMapping: the file is a CSV no dedicated importer reads and no mapping was given.
	ErrNeedsMapping = errs.New("csv_needs_mapping")
	// ErrInvalidSettings: the mapping is incomplete or inconsistent (params: field).
	ErrInvalidSettings = errs.New("csv_invalid_settings")
	// ErrInvalidLine: a line is not in the expected shape (params: line).
	ErrInvalidLine = errs.New("csv_invalid_line")
	// ErrInvalidDate: a date does not follow the date format (params: line, value).
	ErrInvalidDate = errs.New("csv_invalid_date")
	// ErrInvalidTime: a time is not HH:MM or HH:MM:SS (params: line, value).
	ErrInvalidTime = errs.New("csv_invalid_time")
	// ErrInvalidAmount: an amount could not be read (params: line, field, value).
	ErrInvalidAmount = errs.New("csv_invalid_amount")
	// ErrInvalidBalance: a balance could not be read (params: line, value).
	ErrInvalidBalance = errs.New("csv_invalid_balance")
)

// Encodings a file may be read as.
const (
	EncodingUTF8        = "utf-8"
	EncodingWindows1252 = "windows-1252"
)

// Amount modes.
const (
	// AmountSigned: one column with the sign; Invert flips it (a card statement writes purchases as
	// positive numbers).
	AmountSigned = "signed"
	// AmountSplit: one column for money in and another for money out.
	AmountSplit = "split"
)

// Date formats, as the user sees them (day, month and year in any order).
var dateLayouts = map[string]string{
	"DD/MM/YYYY": "02/01/2006",
	"DD-MM-YYYY": "02-01-2006",
	"DD.MM.YYYY": "02.01.2006",
	"DD/MM/YY":   "02/01/06",
	"YYYY-MM-DD": "2006-01-02",
	"YYYY/MM/DD": "2006/01/02",
	"MM/DD/YYYY": "01/02/2006",
}

// DateFormats lists the accepted date formats in display order.
var DateFormats = []string{"DD/MM/YYYY", "DD-MM-YYYY", "DD.MM.YYYY", "DD/MM/YY", "YYYY-MM-DD", "YYYY/MM/DD", "MM/DD/YYYY"}

// Delimiters lists the accepted field delimiters; "\t" is the tab.
var Delimiters = []string{",", ";", "\t", "|"}

// Settings is a column mapping. Columns are 0-based; -1 means "none". Every field is sent whole by
// the caller: a zero value is a real choice (column 0, the first row).
type Settings struct {
	// Kind is the statement the file holds: "bank" or "credit_card".
	Kind string `json:"kind"`
	// Delimiter is one of Delimiters.
	Delimiter string `json:"delimiter"`
	// Encoding is "utf-8" or "windows-1252".
	Encoding string `json:"encoding"`
	// SkipStart rows are ignored before the header (or the first line); SkipEnd rows at the end of
	// the file (totals, notes).
	SkipStart int `json:"skipStart"`
	SkipEnd   int `json:"skipEnd"`
	// HasHeader says the first row after SkipStart names the columns.
	HasHeader bool `json:"hasHeader"`

	DateColumn int    `json:"dateColumn"`
	DateFormat string `json:"dateFormat"`
	// TimeColumn is optional (-1); its values are HH:MM or HH:MM:SS.
	TimeColumn int `json:"timeColumn"`

	// Decimal is the decimal separator ("," or "."); Thousands the grouping one ("", ".", "," or " ").
	Decimal   string `json:"decimal"`
	Thousands string `json:"thousands"`

	// DescriptionColumns are one or two columns, joined with " - " when both have text.
	DescriptionColumns []int `json:"descriptionColumns"`

	AmountMode string `json:"amountMode"`
	// AmountColumn holds the signed amount (AmountSigned).
	AmountColumn int  `json:"amountColumn"`
	Invert       bool `json:"invert"`
	// InColumn and OutColumn hold money in and money out (AmountSplit).
	InColumn  int `json:"inColumn"`
	OutColumn int `json:"outColumn"`

	// IDColumn is an optional identifier (-1), kept as the line's external ID.
	IDColumn int `json:"idColumn"`
	// BalanceColumn is an optional running balance (-1).
	BalanceColumn int `json:"balanceColumn"`

	// Currency is the ISO 4217 code whose minor units amounts are read in; the service sets it from
	// the target account. Empty reads two decimals.
	Currency string `json:"currency"`
}

// Validate checks that the mapping can be applied; the error names the field.
func (s Settings) Validate() error {
	if err := s.validateFile(); err != nil {
		return err
	}
	if err := s.validateColumns(); err != nil {
		return err
	}
	return s.validateAmount()
}

func bad(field string) error { return ErrInvalidSettings.With("field", field) }

// validateFile checks what says how the file is read.
func (s Settings) validateFile() error {
	if s.Kind != "bank" && s.Kind != "credit_card" {
		return bad("kind")
	}
	if !contains(Delimiters, s.Delimiter) {
		return bad("delimiter")
	}
	if s.Encoding != EncodingUTF8 && s.Encoding != EncodingWindows1252 {
		return bad("encoding")
	}
	if s.SkipStart < 0 || s.SkipEnd < 0 || s.SkipStart > 1000 || s.SkipEnd > 1000 {
		return bad("skip")
	}
	return nil
}

// validateColumns checks the date, description and optional columns and the number format.
func (s Settings) validateColumns() error {
	if s.DateColumn < 0 {
		return bad("dateColumn")
	}
	if _, ok := dateLayouts[s.DateFormat]; !ok {
		return bad("dateFormat")
	}
	if s.TimeColumn < -1 || s.IDColumn < -1 || s.BalanceColumn < -1 {
		return bad("column")
	}
	if (s.Decimal != "," && s.Decimal != ".") || !contains([]string{"", ".", ",", " "}, s.Thousands) || s.Thousands == s.Decimal {
		return bad("numberFormat")
	}
	if n := len(s.DescriptionColumns); n < 1 || n > 2 {
		return bad("descriptionColumns")
	}
	for _, c := range s.DescriptionColumns {
		if c < 0 {
			return bad("descriptionColumns")
		}
	}
	return nil
}

// validateAmount checks how the amount is read.
func (s Settings) validateAmount() error {
	switch s.AmountMode {
	case AmountSigned:
		if s.AmountColumn < 0 {
			return bad("amountColumn")
		}
	case AmountSplit:
		if s.InColumn < 0 || s.OutColumn < 0 || s.InColumn == s.OutColumn {
			return bad("inOutColumns")
		}
	default:
		return bad("amountMode")
	}
	return nil
}

// kind returns the importers account kind of the mapping.
func (s Settings) kind() importers.AccountKind {
	if s.Kind == "credit_card" {
		return importers.KindCreditCard
	}
	return importers.KindBank
}

// maxColumn is the highest column index the mapping reads.
func (s Settings) maxColumn() int {
	m := max(s.DateColumn, s.TimeColumn, s.AmountColumn, s.InColumn, s.OutColumn, s.IDColumn, s.BalanceColumn)
	if s.AmountMode == AmountSplit {
		m = max(s.DateColumn, s.TimeColumn, s.InColumn, s.OutColumn, s.IDColumn, s.BalanceColumn)
	}
	for _, c := range s.DescriptionColumns {
		m = max(m, c)
	}
	return m
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// HeaderKey identifies a layout: the header cells, trimmed and lower-cased, joined by a unit
// separator. A file without a header is identified by its column count.
func HeaderKey(cells []string, hasHeader bool) string {
	if !hasHeader {
		return "#" + strconv.Itoa(len(cells))
	}
	out := make([]string, len(cells))
	for i, c := range cells {
		out[i] = strings.ToLower(strings.Join(strings.Fields(c), " "))
	}
	return strings.Join(out, "\x1f")
}
