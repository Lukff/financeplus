// Package currency defines known ISO 4217 currencies, minor-unit parsing, and exact
// integer-ratio exchange conversion using math/big.
package currency

import (
	"math"
	"math/big"
	"strings"

	"financeplus/internal/errs"
)

// Default is the main currency assumed for ledgers created before multi-currency support.
const Default = "BRL"

var (
	// ErrUnknownCurrency: param currency.
	ErrUnknownCurrency = errs.New("unknown_currency")
	// ErrInvalidRate: params num, den (or rate).
	ErrInvalidRate = errs.New("invalid_rate")
)

// Info describes a currency known to the application.
type Info struct {
	Code     string
	Decimals int
}

var table = map[string]Info{
	"BRL": {Code: "BRL", Decimals: 2},
	"USD": {Code: "USD", Decimals: 2},
	"EUR": {Code: "EUR", Decimals: 2},
	"GBP": {Code: "GBP", Decimals: 2},
	"CAD": {Code: "CAD", Decimals: 2},
	"AUD": {Code: "AUD", Decimals: 2},
	"CHF": {Code: "CHF", Decimals: 2},
	"ARS": {Code: "ARS", Decimals: 2},
	"MXN": {Code: "MXN", Decimals: 2},
	"JPY": {Code: "JPY", Decimals: 0},
	"CLP": {Code: "CLP", Decimals: 0},
	"KRW": {Code: "KRW", Decimals: 0},
	"BHD": {Code: "BHD", Decimals: 3},
	"KWD": {Code: "KWD", Decimals: 3},
	"OMR": {Code: "OMR", Decimals: 3},
}

// Known reports whether code is a known uppercase ISO 4217 currency code.
func Known(code string) bool {
	_, ok := table[code]
	return ok
}

// Lookup returns the currency info for an exact uppercase ISO 4217 code.
func Lookup(code string) (Info, bool) {
	info, ok := table[code]
	return info, ok
}

// Decimals returns the number of minor-unit decimal places for code.
func Decimals(code string) (int, bool) {
	info, ok := table[code]
	return info.Decimals, ok
}

// Ratio is a positive exchange rate in minor-unit terms:
// main_minor = round(foreign_minor * Num / Den).
type Ratio struct {
	Num int64
	Den int64
}

// NewRatio constructs a reduced positive minor-unit ratio.
func NewRatio(num, den int64) (Ratio, error) {
	if num <= 0 || den <= 0 {
		return Ratio{}, ErrInvalidRate.With("num", num, "den", den)
	}
	g := gcd64(num, den)
	return Ratio{Num: num / g, Den: den / g}, nil
}

// Convert converts foreignMinor to the main currency using r with half-away-from-zero rounding.
func Convert(foreignMinor int64, r Ratio) (int64, error) {
	if r.Num <= 0 || r.Den <= 0 {
		return 0, ErrInvalidRate.With("num", r.Num, "den", r.Den)
	}
	if foreignMinor == 0 {
		return 0, nil
	}
	neg := foreignMinor < 0
	var absForeign uint64
	if neg {
		absForeign = uint64(-(foreignMinor + 1)) + 1
	} else {
		absForeign = uint64(foreignMinor)
	}

	prod := new(big.Int).SetUint64(absForeign)
	prod.Mul(prod, big.NewInt(r.Num))
	den := big.NewInt(r.Den)

	quot, rem := new(big.Int).QuoRem(prod, den, new(big.Int))
	// Half away from zero: increment when 2*rem >= den.
	twiceRem := new(big.Int).Lsh(rem, 1)
	if twiceRem.Cmp(den) >= 0 {
		quot.Add(quot, big.NewInt(1))
	}

	if neg {
		quot.Neg(quot)
	}
	if !quot.IsInt64() {
		return 0, ErrInvalidRate.With("num", r.Num, "den", r.Den)
	}
	return quot.Int64(), nil
}

// MinorRatioFromDecimal parses a positive decimal major-unit rate (how many major units of
// mainCode equal 1 major unit of foreignCode) and returns the reduced minor-unit Ratio.
func MinorRatioFromDecimal(majorRate, mainCode, foreignCode string) (Ratio, error) {
	mainInfo, ok := Lookup(mainCode)
	if !ok {
		return Ratio{}, ErrUnknownCurrency.With("currency", mainCode)
	}
	foreignInfo, ok := Lookup(foreignCode)
	if !ok {
		return Ratio{}, ErrUnknownCurrency.With("currency", foreignCode)
	}

	s := strings.TrimSpace(majorRate)
	if s == "" || s[0] == '-' {
		return Ratio{}, ErrInvalidRate.With("rate", majorRate)
	}
	if s[0] == '+' {
		s = s[1:]
	}
	intPart, fracPart := s, ""
	if i := strings.IndexAny(s, ".,"); i >= 0 {
		intPart, fracPart = s[:i], s[i+1:]
	}
	if (intPart == "" && fracPart == "") || (intPart != "" && !allDigits(intPart)) || (fracPart != "" && !allDigits(fracPart)) {
		return Ratio{}, ErrInvalidRate.With("rate", majorRate)
	}
	fracPart = strings.TrimRight(fracPart, "0")

	digits := strings.TrimLeft(intPart+fracPart, "0")
	if digits == "" {
		return Ratio{}, ErrInvalidRate.With("rate", majorRate)
	}

	num := new(big.Int)
	if _, ok := num.SetString(digits, 10); !ok {
		return Ratio{}, ErrInvalidRate.With("rate", majorRate)
	}
	den := big.NewInt(1)

	// major_rate = num_digits / 10^len(fracPart)
	// minor_ratio = major_rate * 10^(mainDec - foreignDec)
	exp10 := mainInfo.Decimals - foreignInfo.Decimals - len(fracPart)
	if exp10 > 0 {
		num.Mul(num, pow10Big(exp10))
	} else if exp10 < 0 {
		den.Mul(den, pow10Big(-exp10))
	}

	g := new(big.Int).GCD(nil, nil, num, den)
	num.Div(num, g)
	den.Div(den, g)

	if !num.IsInt64() || !den.IsInt64() {
		return Ratio{}, ErrInvalidRate.With("rate", majorRate)
	}
	return Ratio{Num: num.Int64(), Den: den.Int64()}, nil
}

// ParseMinor parses a decimal string into minor units for the given number of decimal places
// without floats. Both "." and "," are accepted as decimal separator; extra digits beyond decimals
// are accepted only when they are zeros.
func ParseMinor(s string, decimals int) (int64, bool) {
	if decimals < 0 || decimals > 12 {
		return 0, false
	}
	intPart, frac, neg, ok := splitDecimal(s, decimals)
	if !ok {
		return 0, false
	}
	scale := int64(1)
	for range decimals {
		scale *= 10
	}
	return accumulateMinor(intPart, frac, uint64(scale), neg)
}

func splitDecimal(s string, decimals int) (intPart, frac string, neg, ok bool) {
	s = strings.TrimSpace(s)
	if s != "" && (s[0] == '-' || s[0] == '+') {
		neg = s[0] == '-'
		s = s[1:]
	}
	intPart = s
	if i := strings.IndexAny(s, ".,"); i >= 0 {
		intPart, frac = s[:i], s[i+1:]
	}
	if (intPart == "" && frac == "") || (intPart != "" && !allDigits(intPart)) || (frac != "" && !allDigits(frac)) {
		return "", "", false, false
	}
	for len(frac) > decimals {
		if frac[len(frac)-1] != '0' {
			return "", "", false, false
		}
		frac = frac[:len(frac)-1]
	}
	for len(frac) < decimals {
		frac += "0"
	}
	return intPart, frac, neg, true
}

func accumulateMinor(intPart, frac string, uScale uint64, neg bool) (int64, bool) {
	maxAbs := uint64(math.MaxInt64)
	if neg {
		maxAbs++
	}
	var n uint64
	for i := 0; i < len(intPart); i++ {
		d := uint64(intPart[i] - '0')
		if n > (maxAbs-d)/10 {
			return 0, false
		}
		n = n*10 + d
	}
	var fracVal uint64
	for i := 0; i < len(frac); i++ {
		fracVal = fracVal*10 + uint64(frac[i]-'0')
	}
	if n > (maxAbs-fracVal)/uScale {
		return 0, false
	}
	n = n*uScale + fracVal
	if neg {
		if n == uint64(math.MaxInt64)+1 {
			return math.MinInt64, true
		}
		return -int64(n), true
	}
	return int64(n), true
}

func gcd64(a, b int64) int64 {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

func pow10Big(exp int) *big.Int {
	return new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(exp)), nil)
}

func allDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
