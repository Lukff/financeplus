package importers

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"financeplus/internal/bookkeeping"
)

// Kinds of description CleanDescription recognizes (Cleaned.Kind). "merchant" is the fallback: the
// description is taken as the name of a merchant or a person as it is.
const (
	KindPixOut        = "pix_out"
	KindPixIn         = "pix_in"
	KindDebitPurchase = "debit_purchase"
	KindBoleto        = "boleto"
	KindIOF           = "iof"
	KindIOFRefund     = "iof_refund"
	KindRefund        = "refund"
	KindInternal      = "internal"
	KindYield         = "yield"
	KindCharge        = "charge" // a card's own charge (juros, multa, encargos, tarifa, anuidade)
	KindMerchant      = "merchant"
)

// Cleaned is a statement description read for display and for suggesting a payee. The raw
// description is never changed or replaced: the transaction keeps it as it came.
type Cleaned struct {
	// Kind is the id of the rule that matched.
	Kind string
	// Name is the counterparty or merchant, ready to be a payee name; empty when the line is not with
	// a merchant or person (fees, investments, the card statement payment).
	Name string
	// MaskedDocument is the counterparty's document when the file masks it (•••.111.111-••). A
	// document that comes in full is dropped: only the masked form is kept.
	MaskedDocument string
	// Bank is the counterparty's bank as written in a Pix memo, for example "BANCO EXEMPLO S.A. (0999)".
	Bank string
}

// cleaningRule is one entry of the data table below. Pattern is matched, case-insensitively, against
// the description with whitespace collapsed; the named groups are name, doc and bank.
type cleaningRule struct {
	Kind    string
	Pattern *regexp.Regexp
	// NoPayee marks descriptions that name no merchant or person; they get no payee proposal.
	NoPayee bool
}

func rule(kind, pattern string, noPayee bool) cleaningRule {
	return cleaningRule{Kind: kind, Pattern: regexp.MustCompile(`(?i)^` + pattern + `$`), NoPayee: noPayee}
}

// A masked or full document as it appears in a Pix memo: digits, dots, dashes, slashes and the
// mask characters.
const docPattern = `[\d.\-/•*]+`

// cleaningRules is read in order; the first match wins. Adding support for another statement's
// wording is adding a line here. Accents are optional so a file that lost them still matches.
var cleaningRules = []cleaningRule{
	// Pix memo: direction, counterparty name, document, bank (with its code) and the branch/account.
	rule(KindPixOut, `Transfer[êe]ncia enviada pelo Pix - (?P<name>.+?) - (?P<doc>`+docPattern+`) - (?P<bank>.+?)(?: Ag[êe]ncia:.*)?`, false),
	rule(KindPixIn, `Transfer[êe]ncia recebida pelo Pix - (?P<name>.+?) - (?P<doc>`+docPattern+`) - (?P<bank>.+?)(?: Ag[êe]ncia:.*)?`, false),
	// A Pix memo in another shape: everything after the prefix is the name.
	rule(KindPixOut, `Transfer[êe]ncia enviada pelo Pix - (?P<name>.+)`, false),
	rule(KindPixIn, `Transfer[êe]ncia recebida pelo Pix - (?P<name>.+)`, false),
	rule(KindDebitPurchase, `Compra no d[ée]bito - (?P<name>.+)`, false),
	rule(KindBoleto, `Pagamento de boleto efetuado - (?P<name>.+)`, false),
	// The IOF charged on a card purchase stays with the merchant it came from.
	rule(KindIOFRefund, `IOF de volta de (?P<name>.+)`, false),
	rule(KindIOF, `IOF de "(?P<name>.+)"`, false),
	rule(KindRefund, `Estorno de "(?P<name>.+?)"(?: \(.*\))?`, false),
	// Mercado Pago account statement: the counterparty follows the movement type. A refund of a Pix
	// comes first because its text contains the Pix wording.
	rule(KindRefund, `(?:Estorno|Devolu[çc][ãa]o) (?:de )?Pix (?:enviado|recebido) (?P<name>.+)`, false),
	rule(KindPixOut, `Pix enviado (?P<name>.+)`, false),
	rule(KindPixIn, `Pix recebido (?P<name>.+)`, false),
	// Yield on the balance is the user's own income: no payee.
	rule(KindYield, `Rendimentos`, true),
	// Movements of the user's own money and the card statement payment: no payee.
	rule(KindInternal, `(?:Cr[ée]dito em conta|Resgate RDB|Aplica[çc][ãa]o RDB|Pagamento de fatura|Pagamento recebido)`, true),
	// The card statement payment as the Mercado Pago account statement and card invoice word it
	// ("Pagamento de fatura do cartao", "Pagamento da fatura de <mês>/<ano>").
	rule(KindInternal, `Pagamento d[ae] fatura.*`, true),
	// Mercado Pago card invoice (PDF): reversals and refunds name the merchant after the word; an IOF
	// line with no quoted merchant and the card's own charges (juros, multa, encargos, tarifa,
	// anuidade) name no merchant.
	rule(KindRefund, `(?:Estorno|Devolu[çc][ãa]o|Reembolso) (?:de |da |do )?(?P<name>.+)`, false),
	rule(KindIOF, `IOF(?: .*)?`, true),
	rule(KindCharge, `(?:Juros|Multa|Encargos?|Tarifa|Anuidade)(?: .*)?`, true),
}

var merchantRule = cleaningRule{Kind: KindMerchant}

// CleanDescription reads a raw description: it strips known prefixes ("Compra no débito - "), reads
// a Pix memo into counterparty, masked document and bank, removes an installment suffix and
// presents an all-caps name in title case. Descriptions no rule knows are taken as the merchant name.
func CleanDescription(raw string) Cleaned {
	text := strings.Join(strings.Fields(raw), " ")
	r := merchantRule
	var match []string
	for _, candidate := range cleaningRules {
		if m := candidate.Pattern.FindStringSubmatch(text); m != nil {
			r, match = candidate, m
			break
		}
	}
	out := Cleaned{Kind: r.Kind}
	if r.NoPayee {
		return out
	}
	name := text
	if match != nil {
		name = group(r.Pattern, match, "name")
		out.MaskedDocument = maskedOnly(group(r.Pattern, match, "doc"))
		out.Bank = group(r.Pattern, match, "bank")
	}
	out.Name = presentName(name)
	return out
}

// readsAsMovement says whether a line's description can be one side of a transfer between the
// user's own accounts: an own-money movement, or a Pix in the direction of the signed amount.
// Refunds, purchases and boletos never do. A TED reads as one only for a bank whose wording is in
// cleaningRules.
func readsAsMovement(description string, amount int64) bool {
	switch CleanDescription(description).Kind {
	case KindInternal:
		return true
	case KindPixOut:
		return amount < 0
	case KindPixIn:
		return amount > 0
	}
	return false
}

func group(re *regexp.Regexp, match []string, name string) string {
	if i := re.SubexpIndex(name); i >= 0 && i < len(match) {
		return strings.TrimSpace(match[i])
	}
	return ""
}

// maskedOnly keeps a document only when the file masks part of it; a full document is dropped.
func maskedOnly(doc string) string {
	if strings.ContainsAny(doc, "•*") {
		return doc
	}
	return ""
}

// smallWords stay lowercase inside a title-cased name.
var smallWords = map[string]bool{"da": true, "das": true, "de": true, "do": true, "dos": true, "e": true}

// presentName tidies a name for use as a payee: whitespace collapsed, installment suffix removed,
// all-caps text turned into title case (a name that already mixes cases is left alone), and cut to
// the longest payee name.
func presentName(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	s = strings.TrimSpace(installmentSuffix.ReplaceAllString(s, ""))
	if s != "" && s == strings.ToUpper(s) && s != strings.ToLower(s) {
		s = titleCase(s)
	}
	if utf8.RuneCountInString(s) > bookkeeping.MaxPayeeNameLength {
		s = strings.TrimSpace(string([]rune(s)[:bookkeeping.MaxPayeeNameLength]))
	}
	return s
}

// installmentSuffix: " - Parcela 2/5" (Nubank) or " Parcela 2 de 6" (Mercado Pago card invoice).
var installmentSuffix = regexp.MustCompile(`(?i)\s*(?:-\s*parcela\s+\d+\s*/\s*\d+|-?\s*parcela\s+\d+\s+de\s+\d+)\s*$`)

// titleCase capitalizes the first letter of every run of letters and lowercases the rest, keeping
// small connecting words ("da", "de") lowercase except at the start.
func titleCase(s string) string {
	var b strings.Builder
	var word []rune
	flush := func(first bool) {
		if len(word) == 0 {
			return
		}
		w := strings.ToLower(string(word))
		if first || !smallWords[w] {
			r, size := utf8.DecodeRuneInString(w)
			w = string(unicode.ToUpper(r)) + w[size:]
		}
		b.WriteString(w)
		word = word[:0]
	}
	first := true
	for _, r := range s {
		if unicode.IsLetter(r) {
			word = append(word, r)
			continue
		}
		flush(first)
		if b.Len() > 0 {
			first = false
		}
		b.WriteRune(r)
	}
	flush(first)
	return b.String()
}
