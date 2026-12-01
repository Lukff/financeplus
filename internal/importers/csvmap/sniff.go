package csvmap

import (
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"financeplus/internal/textfold"
)

// sniffRows is how many rows the guesses read.
const sniffRows = 40

var valueLike = regexp.MustCompile(`^[-+(]?\s*(?:R\$|US\$|\$)?\s*[\d.,\s]+\)?-?$`)
var timeLike = regexp.MustCompile(`^(?:[01]?\d|2[0-3]):[0-5]\d(?::[0-5]\d)?$`)
var dateLike = regexp.MustCompile(`^\d{1,4}[/.-]\d{1,2}[/.-]\d{1,4}$`)

// Sniff guesses the mapping of a delimited file: encoding, delimiter, header, the column of each
// role and the date and number formats. It only proposes: the user confirms every choice. ok is
// false when the file does not read as a table of at least two columns.
func Sniff(data []byte) (Settings, bool) {
	s := Settings{
		Kind: "bank", Encoding: EncodingUTF8, Delimiter: ",", DateFormat: "DD/MM/YYYY", Decimal: ",",
		DateColumn: -1, TimeColumn: -1, AmountMode: AmountSigned, AmountColumn: -1, InColumn: -1, OutColumn: -1,
		IDColumn: -1, BalanceColumn: -1, DescriptionColumns: []int{},
	}
	if !utf8.Valid(bytesWithoutBOM(data)) {
		s.Encoding = EncodingWindows1252
	}
	text := Decode(data, s.Encoding)
	rows, delim, modal, ok := bestDelimiter(text)
	if !ok {
		return s, false
	}
	s.Delimiter = delim
	// A title or note above the table is skipped: the table starts at the first row with the usual
	// number of columns.
	for len(rows) > 0 && len(rows[0].Cells) != modal {
		rows, s.SkipStart = rows[1:], s.SkipStart+1
	}
	s.HasHeader = looksLikeHeader(rows[0].Cells)
	body := rows
	var header []string
	if s.HasHeader {
		header, body = rows[0].Cells, rows[1:]
	}
	cols := len(rows[0].Cells)
	if s.HasHeader {
		guessByHeader(&s, header)
	}
	guessByValues(&s, body, cols)
	return s, true
}

func bytesWithoutBOM(b []byte) []byte {
	if len(b) >= 3 && b[0] == 0xEF && b[1] == 0xBB && b[2] == 0xBF {
		return b[3:]
	}
	return b
}

// bestDelimiter picks the delimiter that splits most rows into the same number (two or more) of
// columns.
func bestDelimiter(text string) (best []Row, bestDelim string, bestModal int, ok bool) {
	bestScore := 0.0
	for _, d := range Delimiters {
		rows, err := ReadRows(text, d)
		if err != nil || len(rows) < 2 {
			continue
		}
		sample := rows[:min(len(rows), sniffRows)]
		count := map[int]int{}
		for _, r := range sample {
			count[len(r.Cells)]++
		}
		modal, n := 0, 0
		for c, k := range count {
			if k > n || (k == n && c > modal) {
				modal, n = c, k
			}
		}
		frac := float64(n) / float64(len(sample))
		if modal < 2 || frac < 0.6 {
			continue
		}
		if score := frac + float64(modal)/100; score > bestScore {
			best, bestDelim, bestModal, bestScore = rows, d, modal, score
		}
	}
	return best, bestDelim, bestModal, best != nil
}

func looksLikeHeader(cells []string) bool {
	for _, c := range cells {
		c = strings.TrimSpace(c)
		if c != "" && (valueLike.MatchString(c) || dateLike.MatchString(c)) {
			return false
		}
	}
	return true
}

func fold(s string) string { return textfold.Fold(s) }

// roleWords are the header words of each role, folded (lower case, no accents).
var roleWords = map[string][]string{
	"date":    {"data", "date", "dt "},
	"time":    {"hora", "time"},
	"amount":  {"valor", "amount", "value", "montante"},
	"in":      {"credito", "credit", "entrada", "receita"},
	"out":     {"debito", "debit", "saida", "despesa"},
	"desc":    {"descri", "title", "historico", "memo", "name", "nome", "estabelecimento", "lancamento", "detalhe", "details"},
	"id":      {"identificador", "id", "documento", "codigo", "referencia", "reference", "nsu"},
	"balance": {"saldo", "balance"},
}

func guessByHeader(s *Settings, header []string) {
	find := func(role string, taken ...int) int {
		for i, h := range header {
			h = fold(h)
			if containsInt(taken, i) {
				continue
			}
			for _, w := range roleWords[role] {
				if (role == "id" && (h == w || strings.HasPrefix(h, w+" ") || strings.HasSuffix(h, " "+w))) ||
					(role != "id" && strings.Contains(h+" ", w)) {
					return i
				}
			}
		}
		return -1
	}
	s.DateColumn = find("date")
	s.TimeColumn = find("time", s.DateColumn)
	s.BalanceColumn = find("balance")
	s.IDColumn = find("id", s.DateColumn, s.BalanceColumn)
	in, out := find("in", s.BalanceColumn), find("out", s.BalanceColumn)
	if in >= 0 && out >= 0 && in != out {
		s.AmountMode, s.InColumn, s.OutColumn = AmountSplit, in, out
	} else {
		s.AmountColumn = find("amount", s.BalanceColumn)
	}
	if d := find("desc", s.DateColumn, s.IDColumn, s.BalanceColumn, s.AmountColumn, s.InColumn, s.OutColumn); d >= 0 {
		s.DescriptionColumns = []int{d}
	}
}

func containsInt(list []int, v int) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// guessByValues fills what the header did not name, and the formats, from the data rows.
func guessByValues(s *Settings, body []Row, cols int) {
	column := func(c int) []string {
		var out []string
		for _, r := range body {
			if c < len(r.Cells) {
				if v := strings.TrimSpace(r.Cells[c]); v != "" {
					out = append(out, v)
				}
			}
		}
		return out
	}
	if s.DateColumn < 0 {
		for c := 0; c < cols; c++ {
			if f := dateFormatOf(column(c)); f != "" {
				s.DateColumn = c
				break
			}
		}
	}
	if s.DateColumn >= 0 {
		if f := dateFormatOf(column(s.DateColumn)); f != "" {
			s.DateFormat = f
		}
	}
	if s.TimeColumn < 0 {
		s.TimeColumn = timeColumnOf(s.DateColumn, cols, column)
	}
	used := []int{s.DateColumn, s.TimeColumn, s.IDColumn, s.BalanceColumn, s.InColumn, s.OutColumn}
	if s.AmountMode == AmountSigned && s.AmountColumn < 0 {
		for c := 0; c < cols; c++ {
			if containsInt(used, c) {
				continue
			}
			if vals := column(c); len(vals) > 0 && allMatch(vals, valueLike) {
				s.AmountColumn = c
				break
			}
		}
	}
	var amounts []string
	switch s.AmountMode {
	case AmountSigned:
		if s.AmountColumn >= 0 {
			amounts = column(s.AmountColumn)
		}
	default:
		amounts = append(column(s.InColumn), column(s.OutColumn)...)
	}
	s.Decimal, s.Thousands = numberFormatOf(amounts)
	if len(s.DescriptionColumns) == 0 {
		used = append(used, s.AmountColumn)
		if c := textColumnOf(used, cols, column); c >= 0 {
			s.DescriptionColumns = []int{c}
		}
	}
}

// timeColumnOf is the first column other than the date whose values are all times of day, or -1.
func timeColumnOf(dateColumn, cols int, column func(int) []string) int {
	for c := 0; c < cols; c++ {
		if vals := column(c); c != dateColumn && len(vals) > 0 && allMatch(vals, timeLike) {
			return c
		}
	}
	return -1
}

// textColumnOf is the column not in used with the longest values on average: codes and references
// are short. -1 when every column is used.
func textColumnOf(used []int, cols int, column func(int) []string) int {
	best, bestLen := -1, 0
	for c := 0; c < cols; c++ {
		if containsInt(used, c) {
			continue
		}
		total := 0
		vals := column(c)
		for _, v := range vals {
			total += len([]rune(v))
		}
		if avg := total * 100 / max(len(vals), 1); best < 0 || avg > bestLen {
			best, bestLen = c, avg
		}
	}
	return best
}

func allMatch(vals []string, re *regexp.Regexp) bool {
	for _, v := range vals {
		if !re.MatchString(v) {
			return false
		}
	}
	return true
}

// dateFormatOf returns the first format every value follows, "" when none (or no values).
func dateFormatOf(vals []string) string {
	if len(vals) == 0 {
		return ""
	}
	for _, f := range DateFormats {
		ok := true
		for _, v := range vals {
			if _, err := time.Parse(dateLayouts[f], v); err != nil {
				ok = false
				break
			}
		}
		if ok {
			return f
		}
	}
	return ""
}

// numberFormatOf infers the separators from amount samples: the last of "," and "." is the
// decimal one when both appear; a lone "," is decimal; a lone "." is decimal when one or two digits
// follow it everywhere, else it groups thousands. Brazilian format is the default.
func numberFormatOf(vals []string) (decimal, thousands string) {
	comma, dot := false, false
	dotDecimalOnly := true
	for _, v := range vals {
		v = strings.TrimSpace(symbols.Replace(v))
		ci, di := strings.LastIndex(v, ","), strings.LastIndex(v, ".")
		comma = comma || ci >= 0
		dot = dot || di >= 0
		if di >= 0 && ci < 0 {
			if n := len(v) - di - 1; n < 1 || n > 2 {
				dotDecimalOnly = false
			}
		}
		if ci >= 0 && di >= 0 {
			if di > ci {
				return ".", ","
			}
			return ",", "."
		}
	}
	switch {
	case comma && !dot:
		return ",", ""
	case dot && !comma && dotDecimalOnly:
		return ".", ""
	case dot && !comma:
		return ",", "."
	}
	return ",", ""
}
