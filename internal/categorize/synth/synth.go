// Package synth generates a synthetic, deterministic categorized history and statement lines for
// the suggestion tests and benchmarks (M2-S8). Every name is invented from syllables; nothing comes
// from a real statement. It imports nothing from the app, so any test package can use it.
package synth

import (
	"fmt"
	"math/rand/v2"
	"strings"
)

// Categories is the number of distinct categories the entries use (Category 0 to Categories-1).
const Categories = 4

// Merchants is the number of recurring merchants behind the history.
const Merchants = 2000

// Entry is a past transaction (or a statement line): its raw description, its payee (1 to
// Merchants, 0 for none) and its category (0 to Categories-1). For a line, Category is the category
// its merchant usually has, or -1 for a merchant the history never saw.
type Entry struct {
	Description string
	Payee       int
	Category    int
}

var syllables = []string{
	"ba", "be", "bi", "bo", "ca", "co", "da", "de", "fa", "fe", "ga", "go", "la", "le", "li", "lo", "ma",
	"me", "mi", "mo", "na", "ne", "no", "pa", "pe", "pi", "po", "ra", "re", "ri", "ro", "sa", "se", "si",
	"so", "ta", "te", "ti", "to", "va", "ve", "vi", "vo", "za", "zo", "tri", "pra", "bra", "cla", "flo",
}

// word makes a pronounceable word of 2 or 3 syllables.
func word(r *rand.Rand) string {
	n := 2 + r.IntN(2)
	var b strings.Builder
	for i := 0; i < n; i++ {
		b.WriteString(syllables[r.IntN(len(syllables))])
	}
	return b.String()
}

func merchantName(r *rand.Rand) string {
	words := 1 + r.IntN(3)
	parts := make([]string, words)
	for i := range parts {
		parts[i] = strings.ToUpper(word(r))
	}
	return strings.Join(parts, " ")
}

type merchant struct {
	name     string
	category int
	style    int
}

func merchants() []merchant {
	r := rand.New(rand.NewPCG(7, 7))
	out := make([]merchant, Merchants)
	for i := range out {
		out[i] = merchant{name: merchantName(r), category: r.IntN(Categories), style: r.IntN(4)}
	}
	return out
}

// describe writes a raw description the way the Nubank export does (synthetic wording).
func describe(r *rand.Rand, name string, style int) string {
	switch style {
	case 0:
		return "Compra no débito - " + name
	case 1:
		return fmt.Sprintf("Transferência enviada pelo Pix - %s - •••.%03d.%03d-•• - BANCO EXEMPLO (0%03d) Agência: 1 Conta: %d-%d",
			name, r.IntN(1000), r.IntN(1000), r.IntN(1000), r.IntN(99999), r.IntN(10))
	case 2:
		return fmt.Sprintf("%s - Parcela %d/%d", name, 1+r.IntN(6), 6)
	default:
		return name
	}
}

// pick chooses a merchant with a skewed distribution: a few are very frequent, most are rare.
func pick(r *rand.Rand) int {
	x := r.Float64()
	return int(x * x * x * Merchants)
}

// History returns n past categorized transactions. About 80% come from recurring merchants (85% of
// those with the merchant's own category, the rest with another one, so the history has conflicts),
// and 60% of those carry the merchant as payee; the rest are one-off descriptions.
func History(n int, seed uint64) []Entry {
	ms := merchantList
	r := rand.New(rand.NewPCG(seed, 11))
	out := make([]Entry, n)
	for i := range out {
		if r.IntN(100) < 20 {
			out[i] = Entry{Description: describe(r, merchantName(r), r.IntN(4)), Category: r.IntN(Categories)}
			continue
		}
		mi := pick(r)
		m := ms[mi]
		cat := m.category
		if r.IntN(100) < 15 {
			cat = r.IntN(Categories)
		}
		e := Entry{Description: describe(r, m.name, m.style), Category: cat}
		if r.IntN(100) < 60 {
			e.Payee = mi + 1
		}
		out[i] = e
	}
	return out
}

// Lines returns n statement lines: 80% from the recurring merchants (with the payee an alias would
// propose half of the time), 20% from merchants the history never saw (Category -1).
func Lines(n int, seed uint64) []Entry {
	ms := merchantList
	r := rand.New(rand.NewPCG(seed, 13))
	out := make([]Entry, n)
	for i := range out {
		if r.IntN(100) < 20 {
			out[i] = Entry{Description: describe(r, merchantName(r), r.IntN(4)), Category: -1}
			continue
		}
		mi := pick(r)
		m := ms[mi]
		e := Entry{Description: describe(r, m.name, m.style), Category: m.category}
		if r.IntN(2) == 0 {
			e.Payee = mi + 1
		}
		out[i] = e
	}
	return out
}

// MerchantName is the name of the merchant behind a payee number (1 to Merchants) as a payee would
// be called: the title-case form the description cleaning gives an all-caps name.
func MerchantName(payee int) string {
	words := strings.Fields(strings.ToLower(merchantList[payee-1].name))
	for i, w := range words {
		words[i] = strings.ToUpper(w[:1]) + w[1:]
	}
	return strings.Join(words, " ")
}

var merchantList = merchants()
