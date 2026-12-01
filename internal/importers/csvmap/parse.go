package csvmap

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"time"
	"unicode/utf8"

	"financeplus/internal/currency"
	"financeplus/internal/importers"
)

// Row is one record of the file and the line it starts on (1-based).
type Row struct {
	Line  int
	Cells []string
}

// cp1252High maps bytes 0x80-0x9F of Windows-1252 to runes (the undefined ones keep the C1 control).
var cp1252High = [32]rune{
	0x20AC, 0x81, 0x201A, 0x0192, 0x201E, 0x2026, 0x2020, 0x2021,
	0x02C6, 0x2030, 0x0160, 0x2039, 0x0152, 0x8D, 0x017D, 0x8F,
	0x90, 0x2018, 0x2019, 0x201C, 0x201D, 0x2022, 0x2013, 0x2014,
	0x02DC, 0x2122, 0x0161, 0x203A, 0x0153, 0x9D, 0x017E, 0x0178,
}

// Decode turns the file bytes into text, dropping a byte-order mark. Windows-1252 maps every byte;
// UTF-8 replaces an invalid sequence with U+FFFD, which the preview shows so the user can switch.
func Decode(data []byte, encoding string) string {
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	if encoding != EncodingWindows1252 {
		return strings.ToValidUTF8(string(data), "�")
	}
	var sb strings.Builder
	sb.Grow(len(data))
	for _, c := range data {
		if c >= 0x80 && c < 0xA0 {
			sb.WriteRune(cp1252High[c-0x80])
		} else {
			sb.WriteRune(rune(c))
		}
	}
	return sb.String()
}

// ReadRows splits the text into records with the delimiter. Quoted fields may hold the delimiter
// and doubled quotes; a stray quote is kept as text. Empty rows are left out. A record spanning
// several lines is read as one (the importer does not support multi-line transactions, but the
// reader must not lose its place).
func ReadRows(text, delimiter string) ([]Row, error) {
	r := csv.NewReader(strings.NewReader(text))
	r.Comma = []rune(delimiter)[0]
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	var rows []Row
	for {
		cells, err := r.Read()
		if errors.Is(err, io.EOF) {
			return rows, nil
		}
		if err != nil {
			var pe *csv.ParseError
			line := 0
			if errors.As(err, &pe) {
				line = pe.StartLine
			}
			return nil, ErrInvalidLine.With("line", line)
		}
		line, _ := r.FieldPos(0)
		if blank(cells) {
			continue
		}
		rows = append(rows, Row{Line: line, Cells: cells})
	}
}

func blank(cells []string) bool {
	for _, c := range cells {
		if strings.TrimSpace(c) != "" {
			return false
		}
	}
	return true
}

// Table is a file read with a mapping's delimiter, encoding and skips, before the columns apply.
type Table struct {
	// Header holds the column names, empty when the mapping has no header.
	Header []string
	// Rows are the data rows (the footer already left out).
	Rows []Row
}

// ReadTable applies the delimiter, the encoding and the rows to skip.
func ReadTable(data []byte, s Settings) (Table, error) {
	rows, err := ReadRows(Decode(data, s.Encoding), s.Delimiter)
	if err != nil {
		return Table{}, err
	}
	if s.SkipStart > len(rows) {
		rows = nil
	} else {
		rows = rows[s.SkipStart:]
	}
	var t Table
	if s.HasHeader && len(rows) > 0 {
		t.Header, rows = rows[0].Cells, rows[1:]
	}
	if s.SkipEnd > len(rows) {
		rows = nil
	} else {
		rows = rows[:len(rows)-s.SkipEnd]
	}
	t.Rows = rows
	return t, nil
}

// LayoutKey reads the file with the mapping's delimiter, encoding and skips and returns its layout
// key, or "" when the file cannot be read that way or is empty.
func LayoutKey(data []byte, s Settings) string {
	t, err := ReadTable(data, s)
	if err != nil {
		return ""
	}
	if s.HasHeader {
		if len(t.Header) == 0 {
			return ""
		}
		return HeaderKey(t.Header, true)
	}
	if len(t.Rows) == 0 {
		return ""
	}
	return HeaderKey(t.Rows[0].Cells, false)
}

// Importer is the generic CSV source. Its Parse always asks for a mapping: use ParseWith.
type Importer struct{}

func init() { importers.Register(Importer{}) }

func (Importer) ID() string          { return SourceID }
func (Importer) DisplayName() string { return "CSV" }

func (Importer) AccountKinds() []importers.AccountKind {
	return []importers.AccountKind{importers.KindBank, importers.KindCreditCard}
}

func (Importer) Extensions() []string { return []string{"csv"} }

// Detect answers 10 for text that reads as a delimited table (at least two rows with the same
// number of columns, two or more), so any dedicated importer, which answers 60 or more, wins.
func (Importer) Detect(data []byte) importers.Confidence {
	if !utf8.Valid(data) && bytes.IndexByte(data, 0) >= 0 {
		return 0
	}
	if _, ok := Sniff(data); ok {
		return 10
	}
	return 0
}

// Parse needs a mapping.
func (Importer) Parse([]byte) (importers.Statement, error) {
	return importers.Statement{}, ErrNeedsMapping
}

// ParseWith reads the file with the mapping given as the JSON of Settings.
func (Importer) ParseWith(data []byte, raw []byte) (importers.Statement, error) {
	var s Settings
	if err := json.Unmarshal(raw, &s); err != nil {
		return importers.Statement{}, ErrInvalidSettings.With("field", "json")
	}
	return Parse(data, s)
}

// Sniff proposes the mapping of the file as JSON, nil when it does not read as a table.
func (Importer) Sniff(data []byte) []byte {
	s, ok := Sniff(data)
	if !ok {
		return nil
	}
	raw, _ := json.Marshal(s)
	return raw
}

// Parse reads every line of the file with the mapping. The first line that cannot be read stops
// the import with an error naming it.
func Parse(data []byte, s Settings) (importers.Statement, error) {
	if err := s.Validate(); err != nil {
		return importers.Statement{}, err
	}
	t, err := ReadTable(data, s)
	if err != nil {
		return importers.Statement{}, err
	}
	decimals := 2
	if d, ok := currency.Decimals(s.Currency); ok {
		decimals = d
	}
	num := numberFormat{decimal: s.Decimal, thousands: s.Thousands, decimals: decimals}
	need := s.maxColumn()
	lines := make([]importers.StatementLine, 0, len(t.Rows))
	minD, maxD := "", ""
	for _, row := range t.Rows {
		if len(row.Cells) <= need {
			return importers.Statement{}, ErrInvalidLine.With("line", row.Line)
		}
		l, err := readLine(row, s, num)
		if err != nil {
			return importers.Statement{}, err
		}
		if minD == "" || l.Date < minD {
			minD = l.Date
		}
		if l.Date > maxD {
			maxD = l.Date
		}
		lines = append(lines, l)
	}
	if len(lines) == 0 {
		return importers.Statement{}, importers.ErrNoLines
	}
	info := importers.StatementInfo{
		SourceID: SourceID, AccountKind: s.kind(), Currency: s.Currency, PeriodStart: minD, PeriodEnd: maxD,
	}
	if s.BalanceColumn >= 0 {
		info.Balance, info.BalanceDate = statementBalance(lines)
	}
	return importers.Statement{Info: info, Lines: lines}, nil
}

// statementBalance is the balance after the chronologically last line: the last one of the file
// when dates ascend, the first when they descend; nil when the order is mixed.
func statementBalance(lines []importers.StatementLine) (*int64, string) {
	asc, desc := true, true
	for i := 1; i < len(lines); i++ {
		asc = asc && lines[i].Date >= lines[i-1].Date
		desc = desc && lines[i].Date <= lines[i-1].Date
	}
	var l importers.StatementLine
	switch {
	case asc:
		l = lines[len(lines)-1]
	case desc:
		l = lines[0]
	default:
		return nil, ""
	}
	return l.Balance, l.Date
}

func readLine(row Row, s Settings, num numberFormat) (importers.StatementLine, error) {
	cell := func(i int) string { return strings.TrimSpace(row.Cells[i]) }
	var l importers.StatementLine

	dateText := cell(s.DateColumn)
	t, err := time.Parse(dateLayouts[s.DateFormat], dateText)
	if err != nil {
		return l, ErrInvalidDate.With("line", row.Line, "value", dateText)
	}
	l.Date = t.Format("2006-01-02")

	if s.TimeColumn >= 0 {
		if text := cell(s.TimeColumn); text != "" {
			hm, ok := parseTime(text)
			if !ok {
				return l, ErrInvalidTime.With("line", row.Line, "value", text)
			}
			l.Time = hm
		}
	}

	amount, err := readAmount(row, s, num)
	if err != nil {
		return l, err
	}
	l.Amount = amount

	parts := make([]string, 0, 2)
	for _, c := range s.DescriptionColumns {
		if text := strings.Join(strings.Fields(row.Cells[c]), " "); text != "" {
			parts = append(parts, text)
		}
	}
	l.Description = strings.Join(parts, " - ")

	if s.IDColumn >= 0 {
		l.ExternalID = cell(s.IDColumn)
	}
	if s.BalanceColumn >= 0 {
		if text := cell(s.BalanceColumn); text != "" {
			b, ok := num.parse(text)
			if !ok {
				return l, ErrInvalidBalance.With("line", row.Line, "value", text)
			}
			l.Balance = &b
		}
	}
	return l, nil
}

// readAmount reads the line's signed amount: one column, or money in minus money out.
func readAmount(row Row, s Settings, num numberFormat) (int64, error) {
	cell := func(i int) string { return strings.TrimSpace(row.Cells[i]) }
	var amount int64
	if s.AmountMode == AmountSigned {
		text := cell(s.AmountColumn)
		v, ok := num.parse(text)
		if !ok {
			return 0, ErrInvalidAmount.With("line", row.Line, "field", "amount", "value", text)
		}
		amount = v
	} else {
		in, out := cell(s.InColumn), cell(s.OutColumn)
		var inV, outV int64
		var ok bool
		if in != "" {
			if inV, ok = num.parse(in); !ok {
				return 0, ErrInvalidAmount.With("line", row.Line, "field", "in", "value", in)
			}
		}
		if out != "" {
			if outV, ok = num.parse(out); !ok {
				return 0, ErrInvalidAmount.With("line", row.Line, "field", "out", "value", out)
			}
		}
		if in == "" && out == "" {
			return 0, ErrInvalidAmount.With("line", row.Line, "field", "in", "value", "")
		}
		if inV != 0 && outV != 0 {
			return 0, ErrInvalidAmount.With("line", row.Line, "field", "in_out", "value", in+" / "+out)
		}
		amount = abs(inV) - abs(outV)
	}
	if s.Invert {
		amount = -amount
	}
	return amount, nil
}

func abs(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

// parseTime accepts H:MM, HH:MM and HH:MM:SS and returns HH:MM.
func parseTime(s string) (string, bool) {
	for _, layout := range []string{"15:04:05", "15:04"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.Format("15:04"), true
		}
	}
	return "", false
}
