// Package textfold normalizes text for case- and accent-insensitive matching ("ALMOÇO" equals
// "almoco"). SQLite's NOCASE and LIKE only fold ASCII, so the comparison happens in Go. It uses
// only the standard library: Latin letters with diacritics are mapped through a table.
package textfold

import (
	"strings"
	"unicode"
)

var plain = func() map[rune]rune {
	m := map[rune]rune{}
	add := func(base rune, accented string) {
		for _, r := range accented {
			m[r] = base
		}
	}
	add('a', "àáâãäåāăąǎ")
	add('c', "çćĉċč")
	add('d', "ďđ")
	add('e', "èéêëēĕėęě")
	add('g', "ĝğġģ")
	add('h', "ĥħ")
	add('i', "ìíîïĩīĭįıǐ")
	add('j', "ĵ")
	add('k', "ķ")
	add('l', "ĺļľŀł")
	add('n', "ñńņňŉ")
	add('o', "òóôõöøōŏőǒ")
	add('r', "ŕŗř")
	add('s', "śŝşš")
	add('t', "ţťŧ")
	add('u', "ùúûüũūŭůűųǔ")
	add('w', "ŵ")
	add('y', "ýÿŷ")
	add('z', "źżž")
	return m
}()

// Fold lowercases s, strips Latin diacritics and combining marks, and collapses runs of
// whitespace into one space, trimming the ends.
func Fold(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	space := false
	for _, r := range s {
		if unicode.Is(unicode.Mn, r) {
			continue // combining accent of a decomposed letter
		}
		if unicode.IsSpace(r) {
			space = b.Len() > 0
			continue
		}
		r = unicode.ToLower(r)
		if p, ok := plain[r]; ok {
			r = p
		}
		if space {
			b.WriteByte(' ')
			space = false
		}
		b.WriteRune(r)
	}
	return b.String()
}

// Contains reports whether the folded haystack contains the folded needle.
func Contains(haystack, needle string) bool {
	return strings.Contains(Fold(haystack), Fold(needle))
}
