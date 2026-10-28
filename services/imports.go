package services

import (
	"context"
	"crypto/sha256"
	"encoding/hex"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/categorize"
	"financeplus/internal/db"
	"financeplus/internal/errs"
	"financeplus/internal/importers"
	"financeplus/internal/ledgers"

	// Sources register themselves in importers.Default from init.
	_ "financeplus/internal/importers/mercadopago"
	_ "financeplus/internal/importers/ofx"
)

// ErrUnknownFormat: no registered importer recognizes the file.
var ErrUnknownFormat = errs.New("import_unknown_format")

// ImportService reads statement files, plans an import (what is new, duplicated, possibly
// duplicated or a transfer pair) and commits it. It is stateless: the file is sent as bytes with
// each call and parsed again, and Commit plans again inside its write transaction.
type ImportService struct {
	session  *ledgers.Session
	registry *importers.Registry
}

// NewImportService returns the service over a session, reading files with the registered sources.
func NewImportService(session *ledgers.Session) *ImportService {
	return &ImportService{session: session, registry: importers.Default}
}

// StatementInfo describes a parsed statement. Dates are YYYY-MM-DD or empty.
type StatementInfo struct {
	Source     string `json:"source"`
	SourceName string `json:"sourceName"`
	// AccountKind is "bank" or "credit_card".
	AccountKind string `json:"accountKind"`
	Currency    string `json:"currency"`
	PeriodStart string `json:"periodStart"`
	PeriodEnd   string `json:"periodEnd"`
	// Balance is the statement balance in raw centavos (a card's debt is negative); null when absent.
	Balance           *int64 `json:"balance"`
	BalanceDate       string `json:"balanceDate"`
	ExternalAccountID string `json:"externalAccountId"`
	LineCount         int    `json:"lineCount"`
	// CardInvoice is the invoice summary of a card invoice file (Mercado Pago PDF); null otherwise.
	CardInvoice *ImportCardInvoice `json:"cardInvoice"`
}

// ImportCardInvoice is the summary block of a card invoice, already validated against its lines,
// shown in the review as information. Amounts are positive raw centavos as printed; dates are
// YYYY-MM-DD or empty.
type ImportCardInvoice struct {
	ClosingDate        string `json:"closingDate"`
	NextClosingDate    string `json:"nextClosingDate"`
	DueDate            string `json:"dueDate"`
	Total              int64  `json:"total"`
	PreviousTotal      int64  `json:"previousTotal"`
	PaymentsAndCredits int64  `json:"paymentsAndCredits"`
	Purchases          int64  `json:"purchases"`
	Fees               int64  `json:"fees"`
	Interest           int64  `json:"interest"`
	LateFees           int64  `json:"lateFees"`
	// Limits are null when the invoice does not print them.
	LimitTotal     *int64              `json:"limitTotal"`
	LimitUsed      *int64              `json:"limitUsed"`
	LimitAvailable *int64              `json:"limitAvailable"`
	Cards          []ImportInvoiceCard `json:"cards"`
	// SummaryOnlyCharges are the summary charges with no line in the file: validated, not imported.
	SummaryOnlyCharges []ImportInvoiceCharge `json:"summaryOnlyCharges"`
}

// ImportInvoiceCard is one card section of an invoice.
type ImportInvoiceCard struct {
	Last4 string `json:"last4"`
	// Total is the section's printed total; null when absent.
	Total     *int64 `json:"total"`
	LineCount int    `json:"lineCount"`
}

// ImportInvoiceCharge is a charge of the invoice summary. Kind is "fees" (Tarifas e encargos),
// "interest" (Juros do mês anterior) or "late_fees" (Multas por atraso).
type ImportInvoiceCharge struct {
	Kind   string `json:"kind"`
	Amount int64  `json:"amount"`
}

// ImportFile is what Read finds in a file.
type ImportFile struct {
	FileName   string        `json:"fileName"`
	FileSHA256 string        `json:"fileSha256"`
	Statement  StatementInfo `json:"statement"`
	// SuggestedAccountID is the account remembered for the file's external account identifier, or 0.
	SuggestedAccountID int64 `json:"suggestedAccountId"`
}

// ImportRequest names a file and the account it goes into.
type ImportRequest struct {
	// Data is the file contents (base64 in JSON).
	Data      []byte `json:"data"`
	FileName  string `json:"fileName"`
	AccountID int64  `json:"accountId"`
	// ConfirmKind accepts a target account of another kind than the statement's.
	ConfirmKind bool `json:"confirmKind"`
}

// ImportLineDecision overrides the default action of one line.
type ImportLineDecision struct {
	// Index is the line's position in the file, from 0 (ImportPlanLine.index).
	Index int `json:"index"`
	// Action is "create", "skip" or "link".
	Action string `json:"action"`
}

// ImportLinePayee is the payee the user settled on for one line that is created. A payeeId names an
// existing payee; otherwise a payeeName reuses the payee with that name or creates it. Lines
// without an entry get no payee.
type ImportLinePayee struct {
	// Index is the line's position in the file, from 0.
	Index     int    `json:"index"`
	PayeeID   int64  `json:"payeeId"`
	PayeeName string `json:"payeeName"`
	// Remember saves an alias for the line's cleaned name, so the next imports propose this payee.
	Remember bool `json:"remember"`
}

// ImportLineTags are the tags (any number, at most one per tree, else "tag_same_tree") the user
// settled on for one line that is created. Lines without an entry get no tags.
type ImportLineTags struct {
	// Index is the line's position in the file, from 0.
	Index  int     `json:"index"`
	TagIDs []int64 `json:"tagIds"`
}

// ImportLineCounterpart turns one line that is created into a transfer between the target account
// and another of the user's own real accounts (a Pix between two of their banks, say): money came
// from that account when the amount is positive, went to it when negative. The line then gets no
// payee and no tags; sending either for the same line is refused ("import_counterpart_with_payee_or_tags").
type ImportLineCounterpart struct {
	// Index is the line's position in the file, from 0.
	Index     int   `json:"index"`
	AccountID int64 `json:"accountId"`
}

// ImportCommitRequest is an ImportRequest plus the user's decisions.
type ImportCommitRequest struct {
	ImportRequest
	Decisions    []ImportLineDecision    `json:"decisions"`
	Payees       []ImportLinePayee       `json:"payees"`
	Tags         []ImportLineTags        `json:"tags"`
	Counterparts []ImportLineCounterpart `json:"counterparts"`
	// Forecasts say which lines replace a forecast (a scheduled occurrence or an installment still to
	// come) instead of creating a transaction.
	Forecasts []ImportLineForecast `json:"forecasts"`
	// NewPlans are the lines that also start an installment plan from their marker ("Parcela 3/10"):
	// only lines that offer it (ImportPlanLine.installmentOffer).
	NewPlans []int `json:"newPlans"`
	// Discounts make credit lines the discount of an installment plan, one of those proposed for them.
	Discounts []ImportLineDiscount `json:"discounts"`
}

// ImportLineDiscount makes one line that is created the anticipation discount of an installment plan.
type ImportLineDiscount struct {
	// Index is the line's position in the file, from 0.
	Index  int   `json:"index"`
	PlanID int64 `json:"planId"`
}

// ImportLineForecast makes one line that is created replace a forecast transaction: the forecast
// becomes the real transaction. It must be the best match of the line or one of its alternatives.
type ImportLineForecast struct {
	// Index is the line's position in the file, from 0.
	Index         int   `json:"index"`
	TransactionID int64 `json:"transactionId"`
}

// ImportRuleRef names a rule that matched a line.
type ImportRuleRef struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// ImportRuleProposal is what the categorization rules propose for a line.
type ImportRuleProposal struct {
	// TagIDs are the proposed tags in the order the rules gave them (at most one per tree); empty
	// when no rule gives tags.
	TagIDs []int64 `json:"tagIds"`
	// TagRuleIDs[i] is the rule that proposed TagIDs[i].
	TagRuleIDs []int64 `json:"tagRuleIds"`
	// Rules are the rules that matched, in evaluation order.
	Rules []ImportRuleRef `json:"rules"`
}

// ImportPayeeProposal is the payee proposed for a line.
type ImportPayeeProposal struct {
	// Source is "rule" (a categorization rule sets it), "alias" (a saved alias matched), "existing"
	// (a payee already has the cleaned name), "new" (a payee is created when the import is
	// confirmed) or "" (nothing to propose).
	Source string `json:"source"`
	// PayeeID is the existing payee, 0 for a new one or none.
	PayeeID int64 `json:"payeeId"`
	// Name is the existing payee's name, or the name the new payee would get.
	Name string `json:"name"`
	// AliasID is the alias that matched, 0 otherwise.
	AliasID int64 `json:"aliasId"`
	// RuleID and RuleName name the rule that set the payee ("rule"), empty otherwise.
	RuleID   int64  `json:"ruleId"`
	RuleName string `json:"ruleName"`
	// Remembering this line saves an "equals" alias with this pattern; empty when there is none.
	AliasPattern string `json:"aliasPattern"`
	// MaskedDocument and Bank come from a Pix memo; the document is only ever the masked one.
	MaskedDocument string `json:"maskedDocument"`
	Bank           string `json:"bank"`
}

// ImportPlanLine is one statement line with its classification.
type ImportPlanLine struct {
	Index int    `json:"index"`
	Date  string `json:"date"`
	// Time is HH:MM or empty.
	Time string `json:"time"`
	// Amount is signed centavos from the account's perspective.
	Amount      int64  `json:"amount"`
	Description string `json:"description"`
	ExternalID  string `json:"externalId"`
	// Status is "new", "duplicate", "possible_duplicate" or "transfer_pair".
	Status string `json:"status"`
	// DefaultAction is "create" or "skip"; empty for duplicates, which are never created.
	DefaultAction string `json:"defaultAction"`
	// AllowedActions are the actions a decision may pick for the line.
	AllowedActions []string `json:"allowedActions"`
	// MatchTransactionID is the matching transaction (earlier import, manual entry, or the other
	// account's transaction of a transfer pair), 0 when none.
	MatchTransactionID int64 `json:"matchTransactionId"`
	// MatchAccountID is the other account of a transfer pair, 0 otherwise.
	MatchAccountID int64 `json:"matchAccountId"`
	// Payee is the payee proposed for the line.
	Payee ImportPayeeProposal `json:"payee"`
	// Rules is what the categorization rules propose for the line.
	Rules ImportRuleProposal `json:"rules"`
	// Suggestion is the single most likely tag for the line (rules first, then the history).
	Suggestion ImportSuggestion `json:"suggestion"`
	// CleanedName is the merchant or counterparty name read from the description ("" when none):
	// what a rule made from a correction matches.
	CleanedName string `json:"cleanedName"`
	// Forecast is the forecast the line seems to be, null when none: the review offers "use the
	// forecast" or "create a new one"; nothing is merged unless the user chooses.
	Forecast *ImportForecastMatch `json:"forecast"`
	// InstallmentOffer is set for a card purchase with an installment marker that is no forecast: the
	// review may create the plan from it.
	InstallmentOffer *ImportInstallmentOffer `json:"installmentOffer"`
	// Discount is set for a "Desconto Antecipação" credit with the plans it could belong to.
	Discount *ImportDiscountMatch `json:"discount"`
}

// ImportInstallmentOffer is the plan a line's marker would create.
type ImportInstallmentOffer struct {
	No    int `json:"no"`
	Count int `json:"count"`
	// Base is the plan's name: the description without the marker.
	Base string `json:"base"`
}

// ImportDiscountPlan is a plan an imported discount could belong to.
type ImportDiscountPlan struct {
	PlanID      int64  `json:"planId"`
	Description string `json:"description"`
	Payee       string `json:"payee"`
	Count       int    `json:"count"`
}

// ImportDiscountMatch lists the plans a discount line could belong to; with several the user chooses.
type ImportDiscountMatch struct {
	Plans []ImportDiscountPlan `json:"plans"`
}

func offerDTO(o *importers.InstallmentOffer) *ImportInstallmentOffer {
	if o == nil {
		return nil
	}
	return &ImportInstallmentOffer{No: o.No, Count: o.Count, Base: o.Base}
}

func discountDTO(m *importers.DiscountMatch) *ImportDiscountMatch {
	if m == nil {
		return nil
	}
	out := &ImportDiscountMatch{Plans: make([]ImportDiscountPlan, len(m.Plans))}
	for i, p := range m.Plans {
		out.Plans[i] = ImportDiscountPlan{PlanID: p.PlanID, Description: p.Description, Payee: p.PayeeName, Count: p.Count}
	}
	return out
}

// ImportForecastCandidate is a forecast an imported line could replace.
type ImportForecastCandidate struct {
	TransactionID int64  `json:"transactionId"`
	Date          string `json:"date"`
	Description   string `json:"description"`
	Payee         string `json:"payee"`
	// Amount is absolute, in centavos; null while it is not defined yet. Estimated says it is a guess.
	Amount    *int64 `json:"amount"`
	Estimated bool   `json:"estimated"`
	// ScheduleID is set for a scheduled occurrence; InstallmentNo and InstallmentCount for an installment.
	ScheduleID       int64 `json:"scheduleId"`
	InstallmentNo    int   `json:"installmentNo"`
	InstallmentCount int   `json:"installmentCount"`
}

// ImportForecastMatch is the forecast proposed for a line, with the others that fit as well.
type ImportForecastMatch struct {
	Best         ImportForecastCandidate   `json:"best"`
	Alternatives []ImportForecastCandidate `json:"alternatives"`
	// Confidence is "high" or "low"; the review picks "use the forecast" by default only for high.
	Confidence string `json:"confidence"`
	// Anticipated says an installment arrived well before its forecast date.
	Anticipated bool `json:"anticipated"`
}

func forecastCandidateDTO(c importers.ForecastCandidate) ImportForecastCandidate {
	out := ImportForecastCandidate{
		TransactionID: c.TransactionID, Date: c.Date, Description: c.Description, Payee: c.PayeeName, Estimated: c.Estimated,
		ScheduleID: c.ScheduleID, InstallmentNo: c.InstallmentNo, InstallmentCount: c.InstallmentCount,
	}
	if c.Amount != nil {
		v := *c.Amount
		if v < 0 {
			v = -v
		}
		out.Amount = &v
	}
	return out
}

func forecastMatchDTO(m *importers.ForecastMatch) *ImportForecastMatch {
	if m == nil {
		return nil
	}
	out := &ImportForecastMatch{
		Best: forecastCandidateDTO(m.Best), Alternatives: []ImportForecastCandidate{}, Confidence: m.Confidence, Anticipated: m.Anticipated,
	}
	for _, a := range m.Alternatives {
		out.Alternatives = append(out.Alternatives, forecastCandidateDTO(a))
	}
	return out
}

// ImportSuggestion is the tag suggested for a line (M2-S8): the single most likely one.
type ImportSuggestion struct {
	// TagID is the suggested tag, 0 for none.
	TagID int64 `json:"tagId"`
	// Source is "rule" (the first tag the rules give), "payee" (the tag the payee's transactions
	// carry most often), "history" (similar descriptions) or "" (none).
	Source string `json:"source"`
	// Confidence is "high" (pre-filled in the review), "low" (offered, left out unless accepted) or "".
	Confidence string `json:"confidence"`
	// RuleID and RuleName name the rule of a "rule" suggestion.
	RuleID   int64  `json:"ruleId"`
	RuleName string `json:"ruleName"`
	// Support is the number of past transactions carrying the suggested tag; Total the
	// number of past transactions considered.
	Support int `json:"support"`
	Total   int `json:"total"`
}

// ImportSuggestRequest is one line of the review with the payee the user chose for it.
type ImportSuggestRequest struct {
	AccountID   int64  `json:"accountId"`
	Description string `json:"description"`
	Amount      int64  `json:"amount"`
	// PayeeID is the chosen payee, 0 for none or a payee that does not exist yet.
	PayeeID int64 `json:"payeeId"`
}

// ImportLineProposals is what the rules and the history give one line.
type ImportLineProposals struct {
	Rules      ImportRuleProposal `json:"rules"`
	Suggestion ImportSuggestion   `json:"suggestion"`
}

// ImportSuggestLine is one line of the review sent to SuggestLines with the payee the review holds.
type ImportSuggestLine struct {
	// Index is the line's index in the plan, echoed back in the answer.
	Index       int    `json:"index"`
	Description string `json:"description"`
	Amount      int64  `json:"amount"`
	// PayeeID is the payee the line has in the review, 0 for none or a payee that does not exist yet.
	PayeeID int64 `json:"payeeId"`
}

// ImportSuggestLinesRequest asks for the rules and the history of several lines of one review.
type ImportSuggestLinesRequest struct {
	AccountID int64               `json:"accountId"`
	Lines     []ImportSuggestLine `json:"lines"`
}

// ImportLineAnswer is what the rules and the history give one line of a SuggestLines call.
type ImportLineAnswer struct {
	Index      int                `json:"index"`
	Rules      ImportRuleProposal `json:"rules"`
	Suggestion ImportSuggestion   `json:"suggestion"`
	// Payee is the payee a rule sets for the line (Source "rule", the rule's id and name); its
	// Source is "" when no rule sets one.
	Payee ImportPayeeProposal `json:"payee"`
}

// ImportCounts is the number of lines per status.
type ImportCounts struct {
	New               int `json:"new"`
	Duplicate         int `json:"duplicate"`
	PossibleDuplicate int `json:"possibleDuplicate"`
	TransferPair      int `json:"transferPair"`
}

// ImportBalanceCheck compares the statement balance with the ledger on its date (raw centavos).
type ImportBalanceCheck struct {
	Date             string `json:"date"`
	StatementBalance int64  `json:"statementBalance"`
	LedgerBalance    int64  `json:"ledgerBalance"`
	Difference       int64  `json:"difference"`
}

// ImportPlan is the review of an import before it is committed.
type ImportPlan struct {
	FileName     string           `json:"fileName"`
	FileSHA256   string           `json:"fileSha256"`
	AccountID    int64            `json:"accountId"`
	Statement    StatementInfo    `json:"statement"`
	KindMismatch bool             `json:"kindMismatch"`
	PeriodStart  string           `json:"periodStart"`
	PeriodEnd    string           `json:"periodEnd"`
	Lines        []ImportPlanLine `json:"lines"`
	Counts       ImportCounts     `json:"counts"`
	// Balance is projected with the default actions; null when the statement has no balance.
	Balance *ImportBalanceCheck `json:"balance"`
	// SameFileBatchID is the newest batch that already imported this very file into the account, or 0.
	SameFileBatchID int64 `json:"sameFileBatchId"`
	// OverdueForecasts are planned occurrences before the statement's period that nothing in the file
	// seems to be: they stay overdue; the import never deletes them.
	OverdueForecasts []ImportForecastCandidate `json:"overdueForecasts"`
}

// ImportResult reports a committed import.
type ImportResult struct {
	BatchID int64 `json:"batchId"`
	// Created includes Linked.
	Created        int     `json:"created"`
	Linked         int     `json:"linked"`
	Duplicate      int     `json:"duplicate"`
	Skipped        int     `json:"skipped"`
	TransactionIDs []int64 `json:"transactionIds"`
	// Balance is measured after the import; null when the statement has no balance.
	Balance *ImportBalanceCheck `json:"balance"`
}

// ImportSource describes a supported statement source for the import screen.
type ImportSource struct {
	// ID is the stable source identifier (the same as StatementInfo.Source).
	ID string `json:"id"`
	// Name is the source's neutral name (a proper noun); the UI adds its own texts by ID.
	Name string `json:"name"`
	// Extensions are lower case, without the dot (for example "ofx").
	Extensions []string `json:"extensions"`
	// AccountKinds are "bank" and/or "credit_card".
	AccountKinds []string `json:"accountKinds"`
}

// Sources lists every registered statement source, ordered by ID. The import screen builds its
// accepted-formats line, the file picker filter and the list of supported formats from it, so a
// new importer shows up without touching the UI's own lists.
func (s *ImportService) Sources() []ImportSource {
	infos := s.registry.Sources()
	out := make([]ImportSource, 0, len(infos))
	for _, info := range infos {
		kinds := make([]string, 0, len(info.AccountKinds))
		for _, k := range info.AccountKinds {
			kinds = append(kinds, string(k))
		}
		out = append(out, ImportSource{ID: info.ID, Name: info.DisplayName, Extensions: info.Extensions, AccountKinds: kinds})
	}
	return out
}

// Read detects the file's source, parses it and suggests the target account. Nothing is written.
// It fails with "import_unknown_format" when no source recognizes the file, or with the source's
// own error codes (for example "ofx_invalid_amount" with tag, line and value).
func (s *ImportService) Read(data []byte, fileName string) (ImportFile, error) {
	conn, err := s.session.DB()
	if err != nil {
		return ImportFile{}, err
	}
	imp, st, err := s.parse(data)
	if err != nil {
		return ImportFile{}, err
	}
	suggested, err := importers.SuggestAccount(context.Background(), conn, st.Info)
	if err != nil {
		return ImportFile{}, err
	}
	return ImportFile{
		FileName: fileName, FileSHA256: fileHash(data),
		Statement: statementInfo(imp, st), SuggestedAccountID: suggested,
	}, nil
}

// Plan classifies every line of the file for the target account. Nothing is written. Besides the
// parse errors of Read, it fails with "import_account_not_found", "import_account_not_real",
// "import_account_placeholder", "import_account_closed", "import_account_kind_mismatch" (unless
// confirmKind), "import_unsupported_currency", "import_no_lines" or "import_invalid_line".
func (s *ImportService) Plan(req ImportRequest) (ImportPlan, error) {
	conn, err := s.session.DB()
	if err != nil {
		return ImportPlan{}, err
	}
	imp, st, err := s.parse(req.Data)
	if err != nil {
		return ImportPlan{}, err
	}
	ctx := context.Background()
	p, err := importers.Plan(ctx, conn, planInput(req, st))
	if err != nil {
		return ImportPlan{}, err
	}
	names, err := listRuleNames(ctx, conn)
	if err != nil {
		return ImportPlan{}, err
	}
	return planDTO(imp, st, p, names), nil
}

// Commit plans the file again and writes the batch with the decisions (lines without one take
// their default action), all in one step. Besides Plan's errors, it fails with
// "import_invalid_decision" (params line, status, action), "import_plan_stale" (param line)
// when the ledger changed in a way that changes the plan, and, for a line turned into a transfer,
// "import_counterpart_same_account", "import_counterpart_not_found", "import_counterpart_not_real",
// "import_counterpart_placeholder", "import_counterpart_closed" or
// "import_counterpart_with_payee_or_tags" (params line, account_id).
func (s *ImportService) Commit(req ImportCommitRequest) (ImportResult, error) {
	conn, err := s.session.DB()
	if err != nil {
		return ImportResult{}, err
	}
	_, st, err := s.parse(req.Data)
	if err != nil {
		return ImportResult{}, err
	}
	ctx := context.Background()
	p, err := importers.Plan(ctx, conn, planInput(req.ImportRequest, st))
	if err != nil {
		return ImportResult{}, err
	}
	d := importers.Decisions{}
	for _, x := range req.Decisions {
		d[x.Index] = importers.Action(x.Action)
	}
	choices := importers.PayeeChoices{}
	for _, x := range req.Payees {
		choices[x.Index] = importers.PayeeChoice{PayeeID: x.PayeeID, Name: x.PayeeName, Remember: x.Remember}
	}
	tags := importers.TagChoices{}
	for _, x := range req.Tags {
		tags[x.Index] = x.TagIDs
	}
	counterparts := importers.CounterpartChoices{}
	for _, x := range req.Counterparts {
		counterparts[x.Index] = x.AccountID
	}
	forecasts := map[int]int64{}
	for _, x := range req.Forecasts {
		forecasts[x.Index] = x.TransactionID
	}
	newPlans := map[int]bool{}
	for _, i := range req.NewPlans {
		newPlans[i] = true
	}
	discounts := map[int]int64{}
	for _, x := range req.Discounts {
		discounts[x.Index] = x.PlanID
	}
	r, err := importers.Commit(ctx, conn, p, d, importers.WithPayees(choices), importers.WithTags(tags),
		importers.WithCounterparts(counterparts), importers.WithForecasts(forecasts),
		importers.WithNewPlans(newPlans), importers.WithDiscounts(discounts))
	if err != nil {
		return ImportResult{}, err
	}
	out := ImportResult{
		BatchID: r.BatchID, Created: r.Created, Linked: r.Linked, Duplicate: r.Duplicate,
		Skipped: r.Skipped, TransactionIDs: r.TransactionIDs, Balance: balanceDTO(r.Balance),
	}
	if out.TransactionIDs == nil {
		out.TransactionIDs = []int64{}
	}
	return out, nil
}

// SuggestLine runs the rules and the history suggestions for one line of the review with the payee
// the user chose, as Plan does with the proposed one. The review calls it when a line's payee
// changes, so rules with a payee condition and the payee's history follow the change (a rule's own
// payee is not applied: the user's choice stands). Nothing is written.
func (s *ImportService) SuggestLine(req ImportSuggestRequest) (ImportLineProposals, error) {
	conn, err := s.session.DB()
	if err != nil {
		return ImportLineProposals{}, err
	}
	ctx := context.Background()
	c, err := importers.CategorizeLine(ctx, conn, req.AccountID,
		importers.StatementLine{Description: req.Description, Amount: req.Amount}, req.PayeeID)
	if err != nil {
		return ImportLineProposals{}, err
	}
	names, err := listRuleNames(ctx, conn)
	if err != nil {
		return ImportLineProposals{}, err
	}
	return ImportLineProposals{
		Rules:      ruleProposal(c.Rules, names),
		Suggestion: suggestionDTO(c.Suggestion, names),
	}, nil
}

// SuggestLines is SuggestLine for several lines of one review at once, with the rules and the
// history loaded once. The review calls it after a rule is created from it, with the lines it may
// still change, so the new rule reaches the lines it matches. Unlike SuggestLine it also reports
// the payee a rule sets, which the review applies only to a line whose payee the user left alone.
// The answers come in the order of the request. Nothing is written.
func (s *ImportService) SuggestLines(req ImportSuggestLinesRequest) ([]ImportLineAnswer, error) {
	conn, err := s.session.DB()
	if err != nil {
		return nil, err
	}
	ctx := context.Background()
	in := make([]importers.LineToCategorize, len(req.Lines))
	for i, l := range req.Lines {
		in[i] = importers.LineToCategorize{Line: importers.StatementLine{Description: l.Description, Amount: l.Amount}, PayeeID: l.PayeeID}
	}
	res, err := importers.CategorizeLines(ctx, conn, req.AccountID, in)
	if err != nil {
		return nil, err
	}
	names, err := listRuleNames(ctx, conn)
	if err != nil {
		return nil, err
	}
	payees, err := db.ListPayees(ctx, conn)
	if err != nil {
		return nil, err
	}
	payeeNames := make(map[int64]string, len(payees))
	for _, p := range payees {
		payeeNames[p.ID] = p.Name
	}
	out := make([]ImportLineAnswer, len(res))
	for i, c := range res {
		a := ImportLineAnswer{Index: req.Lines[i].Index, Rules: ruleProposal(c.Rules, names), Suggestion: suggestionDTO(c.Suggestion, names)}
		if name, ok := payeeNames[c.Rules.PayeeID]; ok && c.Rules.PayeeID != 0 {
			a.Payee = ImportPayeeProposal{Source: "rule", PayeeID: c.Rules.PayeeID, Name: name, RuleID: c.Rules.PayeeRuleID, RuleName: names[c.Rules.PayeeRuleID]}
		}
		out[i] = a
	}
	return out, nil
}

// parse picks the most confident source and reads the file with it.
func (s *ImportService) parse(data []byte) (importers.Importer, importers.Statement, error) {
	matches := s.registry.Detect(data)
	if len(matches) == 0 {
		return nil, importers.Statement{}, ErrUnknownFormat
	}
	imp := matches[0].Importer
	st, err := imp.Parse(data)
	if err != nil {
		return nil, importers.Statement{}, err
	}
	if st.Info.SourceID == "" {
		st.Info.SourceID = imp.ID()
	}
	return imp, st, nil
}

func planInput(req ImportRequest, st importers.Statement) importers.PlanInput {
	return importers.PlanInput{
		AccountID: req.AccountID, Statement: st, FileName: req.FileName,
		FileSHA256: fileHash(req.Data), ConfirmKind: req.ConfirmKind,
	}
}

func fileHash(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func statementInfo(imp importers.Importer, st importers.Statement) StatementInfo {
	i := st.Info
	return StatementInfo{
		Source: i.SourceID, SourceName: imp.DisplayName(), AccountKind: string(i.AccountKind),
		Currency: i.Currency, PeriodStart: i.PeriodStart, PeriodEnd: i.PeriodEnd,
		Balance: i.Balance, BalanceDate: i.BalanceDate, ExternalAccountID: i.ExternalAccountID,
		LineCount: len(st.Lines), CardInvoice: cardInvoiceDTO(i.CardInvoice),
	}
}

func cardInvoiceDTO(c *importers.CardInvoice) *ImportCardInvoice {
	if c == nil {
		return nil
	}
	out := &ImportCardInvoice{
		ClosingDate: c.ClosingDate, NextClosingDate: c.NextClosingDate, DueDate: c.DueDate,
		Total: c.Total, PreviousTotal: c.PreviousTotal, PaymentsAndCredits: c.PaymentsAndCredits,
		Purchases: c.Purchases, Fees: c.Fees, Interest: c.Interest, LateFees: c.LateFees,
		LimitTotal: c.LimitTotal, LimitUsed: c.LimitUsed, LimitAvailable: c.LimitAvailable,
		Cards: []ImportInvoiceCard{}, SummaryOnlyCharges: []ImportInvoiceCharge{},
	}
	for _, card := range c.Cards {
		out.Cards = append(out.Cards, ImportInvoiceCard{Last4: card.Last4, Total: card.Total, LineCount: card.LineCount})
	}
	for _, ch := range c.SummaryOnlyCharges {
		out.SummaryOnlyCharges = append(out.SummaryOnlyCharges, ImportInvoiceCharge{Kind: ch.Kind, Amount: ch.Amount})
	}
	return out
}

func balanceDTO(b *importers.BalanceCheck) *ImportBalanceCheck {
	if b == nil {
		return nil
	}
	return &ImportBalanceCheck{Date: b.Date, StatementBalance: b.StatementBalance,
		LedgerBalance: b.LedgerBalance, Difference: b.Difference}
}

func planDTO(imp importers.Importer, st importers.Statement, p importers.ImportPlan, ruleNames map[int64]string) ImportPlan {
	out := ImportPlan{
		FileName: p.Input.FileName, FileSHA256: p.Input.FileSHA256, AccountID: p.Input.AccountID,
		Statement: statementInfo(imp, st), KindMismatch: p.KindMismatch,
		PeriodStart: p.PeriodStart, PeriodEnd: p.PeriodEnd,
		Lines: make([]ImportPlanLine, 0, len(p.Lines)),
		Counts: ImportCounts{New: p.Counts.New, Duplicate: p.Counts.Duplicate,
			PossibleDuplicate: p.Counts.PossibleDuplicate, TransferPair: p.Counts.TransferPair},
		Balance: balanceDTO(p.Balance), SameFileBatchID: p.SameFileBatchID,
		OverdueForecasts: overdueDTOs(p.Overdue),
	}
	for _, l := range p.Lines {
		acts := []string{}
		for _, a := range importers.AllowedActions(l.Status) {
			acts = append(acts, string(a))
		}
		out.Lines = append(out.Lines, ImportPlanLine{
			Index: l.Index, Date: l.Line.Date, Time: l.Line.Time, Amount: l.Line.Amount,
			Description: l.Line.Description, ExternalID: l.Line.ExternalID, Status: string(l.Status),
			DefaultAction: string(l.Default), AllowedActions: acts,
			MatchTransactionID: l.MatchTransactionID, MatchAccountID: l.MatchAccountID,
			Payee: ImportPayeeProposal{
				Source: string(l.Payee.Source), PayeeID: l.Payee.PayeeID, Name: l.Payee.Name,
				AliasID: l.Payee.AliasID, RuleID: l.Payee.RuleID, RuleName: ruleNames[l.Payee.RuleID],
				AliasPattern:   l.Payee.AliasPattern,
				MaskedDocument: l.Payee.Cleaned.MaskedDocument, Bank: l.Payee.Cleaned.Bank,
			},
			Rules:            ruleProposal(l.Rules, ruleNames),
			Suggestion:       suggestionDTO(l.Suggestion, ruleNames),
			CleanedName:      l.Payee.Cleaned.Name,
			Forecast:         forecastMatchDTO(l.Forecast),
			InstallmentOffer: offerDTO(l.PlanOffer),
			Discount:         discountDTO(l.Discount),
		})
	}
	return out
}

func listRuleNames(ctx context.Context, conn db.Querier) (map[int64]string, error) {
	rules, err := bookkeeping.ListRules(ctx, conn)
	if err != nil {
		return nil, err
	}
	names := make(map[int64]string, len(rules))
	for _, r := range rules {
		names[r.ID] = r.Name
	}
	return names, nil
}

func suggestionDTO(s categorize.Suggestion, names map[int64]string) ImportSuggestion {
	return ImportSuggestion{
		TagID: s.TagID, Source: string(s.Source), Confidence: string(s.Confidence),
		RuleID: s.RuleID, RuleName: names[s.RuleID], Support: s.Support, Total: s.Total,
	}
}

func ruleProposal(r categorize.Result, names map[int64]string) ImportRuleProposal {
	out := ImportRuleProposal{TagIDs: []int64{}, TagRuleIDs: []int64{}, Rules: []ImportRuleRef{}}
	out.TagIDs = append(out.TagIDs, r.TagIDs...)
	out.TagRuleIDs = append(out.TagRuleIDs, r.TagRuleIDs...)
	for _, id := range r.RuleIDs {
		out.Rules = append(out.Rules, ImportRuleRef{ID: id, Name: names[id]})
	}
	return out
}

func overdueDTOs(in []importers.ForecastCandidate) []ImportForecastCandidate {
	out := make([]ImportForecastCandidate, len(in))
	for i, c := range in {
		out[i] = forecastCandidateDTO(c)
	}
	return out
}
