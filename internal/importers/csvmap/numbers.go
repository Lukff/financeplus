package csvmap

import (
	"strings"

	"financeplus/internal/currency"
)

// numberFormat reads amounts written with one decimal separator and an optional grouping one.
type numberFormat struct {
	decimal, thousands string
	decimals           int
}

// symbols are the currency marks dropped from an amount ("R$ 1.234,56").
var symbols = strings.NewReplacer("R$", "", "US$", "", "$", "", "€", "", "£", "", " ", " ")

// parse converts text to signed minor units without floats. It accepts a leading or trailing sign,
// a sign followed by spaces ("- 9,99"), parentheses for a negative, and the grouping separator
// anywhere in the integer part. Any other character, a second decimal separator or more fraction
// digits than the currency has (unless zeros) is refused.
func (n numberFormat) parse(text string) (int64, bool) {
	s := strings.TrimSpace(symbols.Replace(text))
	neg := false
	switch {
	case strings.HasPrefix(s, "(") && strings.HasSuffix(s, ")"):
		neg, s = true, strings.TrimSpace(s[1:len(s)-1])
	case strings.HasPrefix(s, "-"):
		neg, s = true, strings.TrimSpace(s[1:])
	case strings.HasPrefix(s, "+"):
		s = strings.TrimSpace(s[1:])
	case strings.HasSuffix(s, "-"):
		neg, s = true, strings.TrimSpace(s[:len(s)-1])
	}
	if s == "" {
		return 0, false
	}
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case string(r) == n.decimal:
			b.WriteByte('.')
		case n.thousands != "" && string(r) == n.thousands:
		default:
			return 0, false
		}
	}
	v, ok := currency.ParseMinor(b.String(), n.decimals)
	if !ok {
		return 0, false
	}
	if neg {
		v = -v
	}
	return v, true
}
