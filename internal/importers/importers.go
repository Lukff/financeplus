// Package importers defines the common model of statement imports: the Importer interface that
// every source implements, the registry sources register themselves in, the normalized
// StatementLine and StatementInfo they produce, the fingerprint used to deduplicate lines, and the
// import pipeline (Plan classifies a statement's lines without writing; Commit writes the batch
// through internal/bookkeeping in one database transaction).
package importers

import (
	"fmt"
	"sort"
	"strings"
	"sync"

	"financeplus/internal/errs"
)

var (
	ErrInvalidImporter = errs.New("importer_invalid")
	// ErrDuplicateImporter is returned when an importer ID is already registered (Params: id).
	ErrDuplicateImporter = errs.New("importer_duplicate_id")
	// ErrUnknownImporter is returned when no importer is registered for an ID (Params: id).
	ErrUnknownImporter = errs.New("importer_unknown")
)

type AccountKind string

const (
	KindBank       AccountKind = "bank"
	KindCreditCard AccountKind = "credit_card"
)

// Confidence is how sure Detect is that it can read a file: 0 means no, 100 means certain.
type Confidence int

// StatementLine is one line of a statement, normalized but not interpreted.
type StatementLine struct {
	Date        string // YYYY-MM-DD, the calendar date in the statement's own offset
	Time        string // HH:MM, empty when the file has none
	Amount      int64  // signed centavos from the account's perspective (card purchases negative)
	Description string // exactly as in the file
	ExternalID  string // FITID or equivalent; empty when absent. Not guaranteed unique
	Balance     *int64 // running balance after the line, when the file has one
}

// StatementInfo describes the statement as a whole.
type StatementInfo struct {
	SourceID          string
	AccountKind       AccountKind
	Currency          string // ISO 4217, for example BRL
	PeriodStart       string // YYYY-MM-DD, empty when unknown
	PeriodEnd         string
	Balance           *int64 // statement balance in centavos
	BalanceDate       string // YYYY-MM-DD
	ExternalAccountID string // account identifier as in the file
	BankID            string // bank code as in the file, empty when absent
	BranchID          string // branch code as in the file, empty when absent
	AccountType       string // account type as in the file (for example CHECKING), empty when absent
	// ProfileID is the saved mapping profile a generic CSV was read with, 0 for a mapping that was
	// not saved and for every other source. A batch records it, so two profiles of the same source
	// count as different sources when looking for a possible duplicate.
	ProfileID int64
	// CardInvoice is the summary of a card invoice whose file has one (the Mercado Pago invoice
	// PDF); nil for every other statement. It is information for the review, already validated
	// against the lines by the importer.
	CardInvoice *CardInvoice
}

// Charge kinds of a card invoice summary (CardInvoice.SummaryOnlyCharges).
const (
	ChargeFees     = "fees"      // Tarifas e encargos
	ChargeInterest = "interest"  // Juros do mês anterior
	ChargeLateFees = "late_fees" // Multas por atraso
)

// CardInvoice is the summary block of a card invoice. Amounts are centavos as printed (positive;
// the invoice prints no signs).
type CardInvoice struct {
	ClosingDate     string // YYYY-MM-DD, Fechamento da fatura
	NextClosingDate string // YYYY-MM-DD, Próximo fechamento; empty when absent
	DueDate         string // YYYY-MM-DD, Vencimento; empty when absent
	// Total is the amount of this invoice (the summary's Total).
	Total int64
	// PreviousTotal is the total of the previous invoice (Total da fatura de <previous month>).
	PreviousTotal      int64
	PaymentsAndCredits int64 // Pagamentos e créditos devolvidos
	Purchases          int64 // Consumos de DD/MM a DD/MM
	Fees               int64 // Tarifas e encargos
	Interest           int64 // Juros do mês anterior
	LateFees           int64 // Multas por atraso
	// Limits are nil when the invoice does not print them.
	LimitTotal     *int64
	LimitUsed      *int64
	LimitAvailable *int64
	// Cards are the card sections in file order (physical and virtual cards share an invoice).
	Cards []InvoiceCard
	// SummaryOnlyCharges are the non-zero charges of the summary that have no line in the file:
	// they take part in the total validation but are not imported (never invented as lines).
	SummaryOnlyCharges []InvoiceCharge
}

// InvoiceCard is one card section of an invoice.
type InvoiceCard struct {
	Last4 string // the last four digits of the card, from "[************NNNN]"
	// Total is the section's printed total (debits minus credits of its lines); nil when absent.
	Total     *int64
	LineCount int
}

// InvoiceCharge is a charge of the invoice summary.
type InvoiceCharge struct {
	Kind   string // ChargeFees, ChargeInterest or ChargeLateFees
	Amount int64  // centavos, positive
}

// Statement is the result of parsing one file. Lines keep file order.
type Statement struct {
	Info  StatementInfo
	Lines []StatementLine
}

// Importer reads one statement source.
type Importer interface {
	// ID is the stable identifier stored in import_batches.source.
	ID() string
	// DisplayName is a neutral name of the source (a proper noun, not UI prose).
	DisplayName() string
	AccountKinds() []AccountKind
	// Extensions lists the file extensions the source reads, lower case and without the dot (for
	// example "ofx"). They feed the file picker filter and the list of supported formats.
	Extensions() []string
	Detect(data []byte) Confidence
	Parse(data []byte) (Statement, error)
}

// Configurable is an Importer that cannot read a file without settings from the user (the generic
// CSV importer's column mapping). Its Parse answers with the error that says a mapping is needed;
// callers with settings use ParseWith. Settings are the source's own JSON document.
type Configurable interface {
	Importer
	// ParseWith reads the file with settings (the JSON the source defines).
	ParseWith(data []byte, settings []byte) (Statement, error)
	// Sniff proposes settings for the file as JSON, or nil when it cannot tell.
	Sniff(data []byte) []byte
}

// Registry holds importers by ID. The zero value is not usable; use NewRegistry.
type Registry struct {
	mu   sync.RWMutex
	byID map[string]Importer
}

func NewRegistry() *Registry {
	return &Registry{byID: map[string]Importer{}}
}

func (r *Registry) Register(imp Importer) error {
	id := imp.ID()
	if id == "" {
		return ErrInvalidImporter
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.byID[id]; ok {
		return ErrDuplicateImporter.With("id", id)
	}
	r.byID[id] = imp
	return nil
}

func (r *Registry) Get(id string) (Importer, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	imp, ok := r.byID[id]
	if !ok {
		return nil, ErrUnknownImporter.With("id", id)
	}
	return imp, nil
}

// List returns every importer ordered by ID, so the order never depends on registration order.
func (r *Registry) List() []Importer {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]Importer, 0, len(r.byID))
	for _, imp := range r.byID {
		out = append(out, imp)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID() < out[j].ID() })
	return out
}

// SourceInfo describes a registered source for the UI: what it reads and where it imports.
type SourceInfo struct {
	ID          string
	DisplayName string
	// Extensions are lower case, without the dot, without repeats, in the importer's own order.
	Extensions   []string
	AccountKinds []AccountKind
}

// Sources describes every registered importer, ordered by ID like List, so the UI never keeps its
// own copy of what is supported.
func (r *Registry) Sources() []SourceInfo {
	imps := r.List()
	out := make([]SourceInfo, 0, len(imps))
	for _, imp := range imps {
		out = append(out, SourceInfo{
			ID:           imp.ID(),
			DisplayName:  imp.DisplayName(),
			Extensions:   normalizeExtensions(imp.Extensions()),
			AccountKinds: append([]AccountKind(nil), imp.AccountKinds()...),
		})
	}
	return out
}

// normalizeExtensions lower-cases, strips a leading dot and drops empty and repeated entries.
func normalizeExtensions(exts []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(exts))
	for _, e := range exts {
		e = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(e), "."))
		if e == "" || seen[e] {
			continue
		}
		seen[e] = true
		out = append(out, e)
	}
	return out
}

type Match struct {
	Importer   Importer
	Confidence Confidence
}

// Detect asks every importer about the file and returns those with a confidence above zero,
// best first (ties broken by ID).
func (r *Registry) Detect(data []byte) []Match {
	var out []Match
	for _, imp := range r.List() {
		if c := imp.Detect(data); c > 0 {
			out = append(out, Match{Importer: imp, Confidence: c})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Confidence > out[j].Confidence })
	return out
}

// Default is the registry sources add themselves to from init.
var Default = NewRegistry()

// Register adds an importer to Default and panics on a programming error (empty or duplicate
// ID), which is what init-time registration wants.
func Register(imp Importer) {
	if err := Default.Register(imp); err != nil {
		panic(fmt.Sprintf("importers: %v", err))
	}
}
