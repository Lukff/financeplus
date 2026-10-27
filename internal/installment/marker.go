// Package installment recognizes the installment marker of a card statement line ("Parcela 3/10",
// "Parcela 3 de 10", "PARC 03/10") in one place, so the importers, the matching and the grouping of
// installments read it the same way.
package installment

import (
	"regexp"
	"strconv"
	"strings"
)

// MaxCount is the most installments a plan can have.
const MaxCount = 48

// Marker is an installment marker found in a description.
type Marker struct {
	No    int // the installment number, 1-based
	Count int // how many installments the purchase has
	// Base is the description without the marker and the separators around it.
	Base string
}

// "- Parcela 2/5", " Parcela 2 de 6", "PARC 03/10", "parcela 3/12", "(3/10)" is not accepted: too
// ambiguous without the word.
var marker = regexp.MustCompile(`(?i)(?:\s*-\s*|\s+)(?:parcela|parc\.?)\s*(\d{1,2})\s*(?:/|\s+de\s+)\s*(\d{1,2})\s*$`)

// Parse finds an installment marker at the end of a description. ok is false when there is none or
// when the numbers make no sense (zero, the number above the count, a count above MaxCount, a
// single installment).
func Parse(description string) (Marker, bool) {
	m := marker.FindStringSubmatchIndex(description)
	if m == nil {
		return Marker{}, false
	}
	no, _ := strconv.Atoi(description[m[2]:m[3]])
	count, _ := strconv.Atoi(description[m[4]:m[5]])
	if no < 1 || count < 2 || no > count || count > MaxCount {
		return Marker{}, false
	}
	return Marker{No: no, Count: count, Base: strings.TrimSpace(description[:m[0]])}, true
}
