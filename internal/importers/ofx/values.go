package ofx

import (
	"regexp"
	"strings"
	"time"

	"financeplus/internal/currency"
)

// zoneBracket is the optional "[offset:TZ]" suffix of an OFX date, for example [-3:BRT] or [0:GMT].
var zoneBracket = regexp.MustCompile(`^\[[+-]?\d+(\.\d+)?(:[A-Za-z0-9_+-]*)?\]$`)

// parseDate reads YYYYMMDD[HHMMSS[.XXX]][[offset:TZ]]. The calendar date (and time) are the ones
// written in the file, in the statement's own offset: the offset is validated but never applied,
// so no timezone conversion can move a transaction to another day. The time is returned as HH:MM
// only when the file has one other than midnight (midnight is the usual placeholder of a
// date-only value).
func parseDate(s string) (date, clock string, ok bool) {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '['); i >= 0 {
		if !zoneBracket.MatchString(s[i:]) {
			return "", "", false
		}
		s = s[:i]
	}
	if i := strings.IndexByte(s, '.'); i >= 0 {
		frac := s[i+1:]
		if frac == "" || !allDigits(frac) {
			return "", "", false
		}
		s = s[:i]
	}
	if !allDigits(s) {
		return "", "", false
	}
	switch len(s) {
	case 8, 12, 14:
	default:
		return "", "", false
	}
	y, m, d := atoi(s[0:4]), atoi(s[4:6]), atoi(s[6:8])
	t := time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.UTC)
	if y < 1 || t.Year() != y || int(t.Month()) != m || t.Day() != d {
		return "", "", false
	}
	date = t.Format("2006-01-02")
	if len(s) >= 12 {
		hh, mm := atoi(s[8:10]), atoi(s[10:12])
		ss := 0
		if len(s) == 14 {
			ss = atoi(s[12:14])
		}
		if hh > 23 || mm > 59 || ss > 60 {
			return "", "", false
		}
		if hh != 0 || mm != 0 || ss != 0 {
			clock = s[8:10] + ":" + s[10:12]
		}
	}
	return date, clock, true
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

func atoi(s string) int {
	n := 0
	for i := 0; i < len(s); i++ {
		n = n*10 + int(s[i]-'0')
	}
	return n
}

// parseAmount converts a decimal string to minor units for the given number of decimal places.
func parseAmount(s string, decimals int) (int64, bool) {
	return currency.ParseMinor(s, decimals)
}
