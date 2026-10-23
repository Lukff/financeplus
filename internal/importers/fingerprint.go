package importers

import (
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"
)

// NormalizeDescription prepares a description for comparison: trimmed, runs of whitespace
// collapsed into one space, and case-folded. Accents are kept on purpose: the fingerprint is
// stored, so its definition must stay stable.
func NormalizeDescription(s string) string {
	return strings.ToLower(strings.Join(strings.Fields(s), " "))
}

// Fingerprint identifies a statement line: sha256 over the account, date, amount, occurrence
// index and normalized description, as lowercase hex. The occurrence index tells apart
// identical legitimate lines of one file (see Fingerprints). Fields are NUL-separated and the
// free text comes last, so different inputs never produce the same byte string.
func Fingerprint(accountID int64, date string, amount int64, description string, occurrence int) string {
	var b strings.Builder
	b.WriteString("fp1\x00")
	b.WriteString(strconv.FormatInt(accountID, 10))
	b.WriteByte(0)
	b.WriteString(date)
	b.WriteByte(0)
	b.WriteString(strconv.FormatInt(amount, 10))
	b.WriteByte(0)
	b.WriteString(strconv.Itoa(occurrence))
	b.WriteByte(0)
	b.WriteString(NormalizeDescription(description))
	sum := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(sum[:])
}

// Fingerprints returns the fingerprint of each line, in order. The occurrence index of a line
// counts the lines before it in the file with the same date, amount and normalized description
// (0 for the first), so two identical charges on one day get different fingerprints, and the
// result depends only on the file contents and order.
func Fingerprints(accountID int64, lines []StatementLine) []string {
	type key struct {
		date   string
		amount int64
		desc   string
	}
	seen := map[key]int{}
	out := make([]string, len(lines))
	for i, l := range lines {
		k := key{l.Date, l.Amount, NormalizeDescription(l.Description)}
		out[i] = Fingerprint(accountID, l.Date, l.Amount, l.Description, seen[k])
		seen[k]++
	}
	return out
}
