package importers

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"slices"
	"time"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/categorize"
	"financeplus/internal/currency"
	"financeplus/internal/db"
	"financeplus/internal/errs"
)

var (
	// ErrAccountNotFound: the target account does not exist (param account_id).
	ErrAccountNotFound = errs.New("import_account_not_found")
	// ErrAccountNotReal: the target is not a real account (asset or liability) (params account_id, type).
	ErrAccountNotReal = errs.New("import_account_not_real")
	// ErrAccountPlaceholder: the target account is a placeholder (param account_id).
	ErrAccountPlaceholder = errs.New("import_account_placeholder")
	// ErrAccountClosed: the target account is closed (param account_id).
	ErrAccountClosed = errs.New("import_account_closed")
	// ErrKindMismatch: the statement kind does not match the target account (params account_id,
	// statement_kind, account_type, account_subtype). The caller may confirm and go ahead.
	ErrKindMismatch = errs.New("import_account_kind_mismatch")
	// ErrUnsupportedCurrency: the statement is not in the target account's currency (params currency, expected).
	ErrUnsupportedCurrency = errs.New("import_unsupported_currency")
	// ErrMissingMainAmount: a foreign-currency line has no main-currency amount (param line).
	ErrMissingMainAmount = errs.New("import_missing_main_amount")
	// ErrMissingCounterpartAmount: a cross-currency transfer line has no counterpart amount (param line).
	ErrMissingCounterpartAmount = errs.New("import_missing_counterpart_amount")
	ErrNoLines                  = errs.New("import_no_lines")
	// ErrInvalidLine: a line has an invalid date, time or amount (params line, field, value).
	ErrInvalidLine = errs.New("import_invalid_line")
	// ErrInvalidDecision: a decision names a line that does not exist or an action the line's
	// status does not allow (params line, status, action).
	ErrInvalidDecision = errs.New("import_invalid_decision")
	// ErrPlanStale: the ledger changed between Plan and Commit in a way that changes the plan
	// (param line, the first line whose classification changed). Plan again.
	ErrPlanStale = errs.New("import_plan_stale")
)

// PossibleDuplicateDays is how far apart (in days, either way) a manual entry and a statement line
// with the same amount may be dated for the line to be a possible duplicate.
const PossibleDuplicateDays = 3

type LineStatus string

const (
	// StatusNew: nothing like it in the account; created by default.
	StatusNew LineStatus = "new"
	// StatusDuplicate: already imported into this account; never created again.
	StatusDuplicate LineStatus = "duplicate"
	// StatusPossibleDuplicate: no exact match, but a posted transaction of the account that did not
	// come from an import into it has the same amount within PossibleDuplicateDays; skipped by
	// default, the user may force it in.
	StatusPossibleDuplicate LineStatus = "possible_duplicate"
	// StatusTransferPair: the opposite amount was imported into another account as an income or
	// expense, either with the same FITID (the card payment in both the account and the card file)
	// or within PossibleDuplicateDays with both descriptions reading as a money movement. Created as
	// usual by default; the user may link it as a transfer instead.
	StatusTransferPair LineStatus = "transfer_pair"
)

type Action string

const (
	ActionCreate Action = "create"
	ActionSkip   Action = "skip"
	// ActionLink turns a transaction of another account into a transfer (lines with TransferSides).
	ActionLink Action = "link"
	// ActionMatch records a possible duplicate as the entry it repeats (MatchTransactionID),
	// changing nothing on it.
	ActionMatch Action = "match"
)

// allowed lists the actions each status accepts; the first is the default. A line with a transfer
// side also accepts ActionLink.
var allowed = map[LineStatus][]Action{
	StatusNew:               {ActionCreate, ActionSkip},
	StatusDuplicate:         {ActionSkip},
	StatusPossibleDuplicate: {ActionSkip, ActionCreate, ActionMatch},
	StatusTransferPair:      {ActionCreate, ActionLink, ActionSkip},
}

// AllowedActions are the actions a decision may pick for the line.
func (l PlannedLine) AllowedActions() []Action {
	out := append([]Action(nil), allowed[l.Status]...)
	if len(l.TransferSides) > 0 && !slices.Contains(out, ActionLink) {
		out = append(out, ActionLink)
	}
	return out
}

// TransferSide is a transaction of another account that a line can be linked to, instead of
// recording the same movement twice.
type TransferSide struct {
	TransactionID int64
	AccountID     int64
	Date          string
	Description   string
}

// side returns the line's transfer side with that transaction.
func (l PlannedLine) side(transactionID int64) (TransferSide, bool) {
	for _, s := range l.TransferSides {
		if s.TransactionID == transactionID {
			return s, true
		}
	}
	return TransferSide{}, false
}

type PlanInput struct {
	AccountID  int64
	Statement  Statement
	FileName   string
	FileSHA256 string // lowercase hex of the file contents
	// ConfirmKind accepts a target account whose kind does not match the statement (a card file
	// into a bank account, say). Without it the mismatch is refused with ErrKindMismatch.
	ConfirmKind bool
}

// PlannedLine is one statement line with its classification.
type PlannedLine struct {
	Index       int // position in the file, from 0
	Line        StatementLine
	Fingerprint string
	// MainAmount is the line's signed amount in the ledger's main currency, converted using the
	// newest rate on or before Line.Date, or nil when the account is in a foreign currency and no
	// rate exists on or before that date.
	MainAmount *int64
	// RateDate is the date of the exchange rate used for MainAmount (empty when same currency or nil).
	RateDate string
	Status   LineStatus
	// MatchTransactionID is the transaction the line matches: the one an earlier import created
	// (duplicate; 0 when it was deleted since), the manual entry (possible duplicate) or the
	// other account's transaction (transfer pair).
	MatchTransactionID int64
	// MatchDate and MatchDescription are the date and description of the manual entry a possible
	// duplicate looks like, for the review to show it; empty for any other status.
	MatchDate, MatchDescription string
	// MatchAccountID is the other account of a transfer pair, else 0.
	MatchAccountID int64
	// TransferSides are the transactions the line can be linked to, at most one per account: a
	// transfer pair's match first, then what the user may pick by choosing the other account,
	// whatever the description. A transaction is offered to one line only.
	TransferSides []TransferSide
	// Default is the action Commit takes without a decision.
	Default Action
	// Payee is the payee proposed for the line: a rule, else an alias, else the cleaned name, else
	// none.
	Payee PayeeProposal
	// Rules is what the categorization rules give the line (tags proposed, the rules that set
	// them). Like the payee, the tags are proposals: Commit writes only the tags it is given.
	Rules categorize.Result
	// Suggestion is the tag suggested for the line: the rules' first tag, else the history's,
	// computed with the proposed payee. A proposal too; Commit records it on the line.
	Suggestion categorize.Suggestion
	// Transfer is the other account proposed for a new line that matches no forecast, nil when none.
	// A proposal too: the line becomes a transfer only with WithCounterparts. Rules, Payee and
	// Suggestion are what the line gets as an ordinary entry.
	Transfer *TransferProposal
	// Forecast is the forecast of the account this line seems to be (a scheduled occurrence or an
	// installment still to come); nil when none. Committing replaces the forecast only when the caller
	// says so (WithForecasts): nothing merges silently.
	Forecast *ForecastMatch
	// PlanOffer is set for a card purchase that carries an installment marker and matches no forecast:
	// the review may create the installment plan from it (WithNewPlans).
	PlanOffer *InstallmentOffer
	// Discount is set for a credit "Desconto Antecipação <loja>" that could belong to installment plans
	// of the card (WithDiscounts); nil when none fits and the line stays an ordinary credit.
	Discount *DiscountMatch
}

// Counts is the number of lines per status.
type Counts struct {
	New               int
	Duplicate         int
	PossibleDuplicate int
	TransferPair      int
}

// BalanceCheck compares the statement balance (LEDGERBAL) with the account's balance on the
// statement balance date. It is information only and never blocks an import. Amounts are raw
// (debits positive), which is the statement's own sign for both bank accounts and cards.
type BalanceCheck struct {
	Date             string
	StatementBalance int64
	LedgerBalance    int64
	Difference       int64 // StatementBalance - LedgerBalance
}

// ImportPlan is the classification of every line of a statement for one target account.
type ImportPlan struct {
	Input PlanInput
	// KindMismatch is true when the target account's kind does not match the statement (only
	// possible with Input.ConfirmKind).
	KindMismatch bool
	// AccountCurrency is the target account's ISO 4217 currency code.
	AccountCurrency string
	// MainCurrency is the ledger's main ISO 4217 currency code.
	MainCurrency string
	// PeriodStart and PeriodEnd come from the statement, or from its line dates when absent.
	PeriodStart, PeriodEnd string
	Lines                  []PlannedLine
	Counts                 Counts
	// Balance is projected: the ledger as it would be after committing with the default actions.
	// Nil when the statement has no balance.
	Balance *BalanceCheck
	// SameFileBatchID is the newest batch that imported the very same file into the account, or 0.
	SameFileBatchID int64
	// Overdue are the forecasts of the account that fall before the statement's period (by more than the
	// matching window) and that no line of the file seems to be: planned, never realized. Nothing is
	// done with them; the review only points them out.
	Overdue []ForecastCandidate

	cat bookkeeping.Categorizer // the rules and history the plan used (Commit suggests with them)
}

// Plan classifies each line of a statement for the target account without writing anything:
// new, duplicate (already imported into this account), possible duplicate of a manual entry, or
// transfer pair, with the matching transaction when there is one.
//
// Exact duplicates are found against the account's earlier import lines whose outcome was
// created: with a FITID the key is (FITID, date, amount), counted by occurrence within the file;
// without one, the fingerprint (which carries the occurrence index). FITID alone is never the key.
func Plan(ctx context.Context, q db.Querier, in PlanInput) (ImportPlan, error) {
	acc, mismatch, err := checkTarget(ctx, q, in)
	if err != nil {
		return ImportPlan{}, err
	}
	lines := in.Statement.Lines
	if len(lines) == 0 {
		return ImportPlan{}, ErrNoLines
	}
	if err := checkStatementCurrency(in.Statement.Info.Currency, acc.Currency); err != nil {
		return ImportPlan{}, err
	}
	mainCur, err := db.LedgerCurrency(ctx, q)
	if err != nil {
		return ImportPlan{}, err
	}
	minD, maxD, err := checkLines(lines)
	if err != nil {
		return ImportPlan{}, err
	}

	p := ImportPlan{
		Input: in, KindMismatch: mismatch, AccountCurrency: acc.Currency, MainCurrency: mainCur,
		Lines: make([]PlannedLine, len(lines)),
	}
	sourceKey := db.SourceKey(in.Statement.Info.SourceID, in.Statement.Info.ProfileID)
	if err := classify(ctx, q, in.AccountID, sourceKey, lines, minD, maxD, p.Lines); err != nil {
		return ImportPlan{}, err
	}
	if err := planProposals(ctx, q, in.AccountID, acc.Currency, mainCur, &p); err != nil {
		return ImportPlan{}, err
	}
	if err := matchForecasts(ctx, q, in.AccountID, p.Lines); err != nil {
		return ImportPlan{}, err
	}
	if err := offerInstallments(ctx, q, in.AccountID, p.Lines); err != nil {
		return ImportPlan{}, err
	}
	if err := proposeTransfers(ctx, q, in.AccountID, &p); err != nil {
		return ImportPlan{}, err
	}
	for _, l := range p.Lines {
		switch l.Status {
		case StatusNew:
			p.Counts.New++
		case StatusDuplicate:
			p.Counts.Duplicate++
		case StatusPossibleDuplicate:
			p.Counts.PossibleDuplicate++
		case StatusTransferPair:
			p.Counts.TransferPair++
		}
	}

	info := in.Statement.Info
	p.PeriodStart, p.PeriodEnd = orDefault(info.PeriodStart, minD), orDefault(info.PeriodEnd, maxD)
	if p.Overdue, err = overdueForecasts(ctx, q, in.AccountID, p.Lines, p.PeriodEnd); err != nil {
		return ImportPlan{}, err
	}
	if info.Balance != nil {
		date := orDefault(info.BalanceDate, p.PeriodEnd)
		ledger, err := db.AccountBalanceOn(ctx, q, in.AccountID, date)
		if err != nil {
			return ImportPlan{}, err
		}
		for _, l := range p.Lines {
			if (l.Default == ActionCreate || l.Default == ActionLink) && l.Line.Date <= date {
				ledger += l.Line.Amount
			}
		}
		p.Balance = balanceCheck(date, *info.Balance, ledger)
	}
	if in.FileSHA256 != "" {
		if p.SameFileBatchID, err = db.FindImportBatchByFile(ctx, q, in.AccountID, in.FileSHA256); err != nil {
			return ImportPlan{}, err
		}
	}
	return p, nil
}

func planProposals(ctx context.Context, q db.Querier, accountID int64, accCur, mainCur string, p *ImportPlan) error {
	book, err := loadPayeeBook(ctx, q)
	if err != nil {
		return err
	}
	if p.cat, err = bookkeeping.LoadCategorizer(ctx, q, RuleTexts); err != nil {
		return err
	}
	for i := range p.Lines {
		l := &p.Lines[i]
		l.MainAmount, l.RateDate, err = resolvePlannedMainAmount(ctx, q, mainCur, accCur, l.Line.Date, l.Line.Amount)
		if err != nil {
			return err
		}
		l.Payee = book.propose(l.Line.Description)
		l.Rules = p.cat.Rules.Evaluate(ruleLine(accountID, l.Line, l.Payee.PayeeID, l.MainAmount))
		if l.Rules.PayeeID != 0 {
			if payee, ok := book.byID[l.Rules.PayeeID]; ok {
				l.Payee.Source, l.Payee.PayeeID, l.Payee.Name = PayeeFromRule, payee.ID, payee.Name
				l.Payee.AliasID, l.Payee.RuleID = 0, l.Rules.PayeeRuleID
			}
		}
		l.Suggestion = p.cat.Suggester.Suggest(l.Rules, ruleLine(accountID, l.Line, l.Payee.PayeeID, l.MainAmount))
	}
	return nil
}

func resolvePlannedMainAmount(ctx context.Context, q db.Querier, mainCur, accCur, date string, qty int64) (*int64, string, error) {
	if accCur == mainCur {
		v := qty
		return &v, "", nil
	}
	r, ok, err := db.LatestRateOnOrBefore(ctx, q, mainCur, accCur, date)
	if err != nil {
		return nil, "", err
	}
	if !ok {
		return nil, "", nil
	}
	conv, err := currency.Convert(qty, currency.Ratio{Num: r.Num, Den: r.Den})
	if err != nil {
		return nil, "", nil
	}
	return &conv, r.Date, nil
}

// ruleLine is what the rules and the history see of a statement line: the raw description and its
// cleaned name, the payee (an existing one only, 0 for none), the main-currency amount (when
// known), the account quantity and the target account.
func ruleLine(accountID int64, l StatementLine, payeeID int64, mainAmt *int64) categorize.Line {
	qty := l.Amount
	out := categorize.Line{
		Description: l.Description, Texts: RuleTexts(l.Description), PayeeID: payeeID,
		Quantity: &qty, AccountID: accountID,
	}
	if mainAmt != nil {
		out.Amount = *mainAmt
	} else {
		out.MainAmountUnknown = true
	}
	return out
}

// LineProposals is what the rules and the history give one line.
type LineProposals struct {
	Rules      categorize.Result
	Suggestion categorize.Suggestion
	// Transfer is the other account proposed for the line (CategorizeLines only).
	Transfer *TransferProposal
}

// CategorizeLine runs the rules and the history suggestions over one statement line with a given
// payee (0 for none or a payee that does not exist yet), the way Plan does. The review calls it when
// the user changes a line's payee, so the rules with a payee condition and the payee's history
// follow the payee the line will really have. Nothing is written.
func CategorizeLine(ctx context.Context, q db.Querier, accountID int64, l StatementLine, payeeID int64, mainAmount *int64) (LineProposals, error) {
	cat, err := bookkeeping.LoadCategorizer(ctx, q, RuleTexts)
	if err != nil {
		return LineProposals{}, err
	}
	res, sugg := cat.Categorize(ruleLine(accountID, l, payeeID, mainAmount))
	return LineProposals{Rules: res, Suggestion: sugg}, nil
}

// LineToCategorize is one statement line of a CategorizeLines call with the payee the review holds
// for it (0 for none or a payee that does not exist yet).
type LineToCategorize struct {
	Line       StatementLine
	PayeeID    int64
	MainAmount *int64
}

// CategorizeLines is CategorizeLine for several lines of one review, loading the rules and the
// history once, and also proposing the other account of a transfer. The review calls it after a
// rule is created from it, to re-evaluate the lines the user has not decided; the review knows
// which of them may take a transfer (new lines that match no forecast). The result is in the order
// of the input. Nothing is written.
func CategorizeLines(ctx context.Context, q db.Querier, accountID int64, lines []LineToCategorize) ([]LineProposals, error) {
	cat, err := bookkeeping.LoadCategorizer(ctx, q, RuleTexts)
	if err != nil {
		return nil, err
	}
	transfers, err := loadTransferProposer(ctx, q, accountID, cat.Rules)
	if err != nil {
		return nil, err
	}
	out := make([]LineProposals, len(lines))
	for i, l := range lines {
		line := ruleLine(accountID, l.Line, l.PayeeID, l.MainAmount)
		res, sugg := cat.Categorize(line)
		transfer, err := transfers.propose(line)
		if err != nil {
			return nil, err
		}
		out[i] = LineProposals{Rules: res, Suggestion: sugg, Transfer: transfer}
	}
	return out, nil
}

// RuleTexts gives the cleaned name of a raw description, for evaluating rules on existing
// transactions the same way as on statement lines (bookkeeping.Texts).
func RuleTexts(description string) []string {
	if name := CleanDescription(description).Name; name != "" {
		return []string{name}
	}
	return nil
}

// SuggestAccount returns the account remembered for the statement's external account identifier
// from the same source, or 0 when there is none (or it no longer accepts imports).
func SuggestAccount(ctx context.Context, q db.Querier, info StatementInfo) (int64, error) {
	if info.ExternalAccountID == "" || info.SourceID == "" {
		return 0, nil
	}
	id, err := db.FindImportAccount(ctx, q, info.SourceID, info.ExternalAccountID)
	if err != nil || id == 0 {
		return 0, err
	}
	a, err := db.GetAccount(ctx, q, id)
	if err != nil {
		return 0, err
	}
	if a.Closed || a.Placeholder {
		return 0, nil
	}
	return id, nil
}

// checkTarget refuses a target account that cannot take an import and reports a kind mismatch.
func checkTarget(ctx context.Context, q db.Querier, in PlanInput) (acc db.Account, mismatch bool, err error) {
	a, err := db.GetAccount(ctx, q, in.AccountID)
	if errors.Is(err, sql.ErrNoRows) {
		return db.Account{}, false, ErrAccountNotFound.With("account_id", in.AccountID)
	}
	if err != nil {
		return db.Account{}, false, err
	}
	if a.Type != bookkeeping.TypeAsset && a.Type != bookkeeping.TypeLiability {
		return db.Account{}, false, ErrAccountNotReal.With("account_id", a.ID, "type", a.Type)
	}
	if a.Placeholder {
		return db.Account{}, false, ErrAccountPlaceholder.With("account_id", a.ID)
	}
	if a.Closed {
		return db.Account{}, false, ErrAccountClosed.With("account_id", a.ID)
	}
	kind := in.Statement.Info.AccountKind
	if kind == "" || kindMatches(kind, a) {
		return a, false, nil
	}
	if !in.ConfirmKind {
		return db.Account{}, false, ErrKindMismatch.With("account_id", a.ID, "statement_kind", string(kind),
			"account_type", a.Type, "account_subtype", a.Subtype)
	}
	return a, true, nil
}

// kindMatches says whether an account is of the kind a statement describes: bank statements go
// into bank or savings accounts (assets), card statements into credit card accounts (liabilities).
func kindMatches(kind AccountKind, a db.Account) bool {
	switch kind {
	case KindBank:
		return a.Type == bookkeeping.TypeAsset && (a.Subtype == "bank" || a.Subtype == "savings")
	case KindCreditCard:
		return a.Type == bookkeeping.TypeLiability && a.Subtype == "credit_card"
	}
	return false
}

const dateLayout = "2006-01-02"

// checkLines validates the normalized fields and returns the first and last line dates.
func checkLines(lines []StatementLine) (minD, maxD string, err error) {
	for i, l := range lines {
		if t, err := time.Parse(dateLayout, l.Date); err != nil || t.Format(dateLayout) != l.Date {
			return "", "", ErrInvalidLine.With("line", i+1, "field", "date", "value", l.Date)
		}
		if l.Time != "" {
			if t, err := time.Parse("15:04", l.Time); err != nil || t.Format("15:04") != l.Time {
				return "", "", ErrInvalidLine.With("line", i+1, "field", "time", "value", l.Time)
			}
		}
		if l.Amount > bookkeeping.MaxAmount || l.Amount < -bookkeeping.MaxAmount {
			return "", "", ErrInvalidLine.With("line", i+1, "field", "amount", "value", l.Amount)
		}
		if minD == "" || l.Date < minD {
			minD = l.Date
		}
		if l.Date > maxD {
			maxD = l.Date
		}
	}
	return minD, maxD, nil
}

type fitKey struct {
	id     string
	date   string
	amount int64
}

// markExactDuplicates fills out with every line of the statement and marks the exact duplicates of
// lines imported before (the account's created lines).
func markExactDuplicates(lines []StatementLine, fps []string, created []db.ImportLine, out []PlannedLine) {
	byFP := map[string][]db.ImportLine{}
	byFIT := map[fitKey][]db.ImportLine{}
	// byFPNoID are the earlier lines that carried no identifier (a CSV without an ID column): a line
	// that has one and matches no identifier is still a duplicate when the text, date and amount agree.
	byFPNoID := map[string][]db.ImportLine{}
	for _, c := range created {
		byFP[c.Fingerprint] = append(byFP[c.Fingerprint], c)
		if c.ExternalID == "" {
			byFPNoID[c.Fingerprint] = append(byFPNoID[c.Fingerprint], c)
		}
		if c.ExternalID != "" {
			k := fitKey{c.ExternalID, c.Date, c.Amount}
			byFIT[k] = append(byFIT[k], c)
		}
	}

	// Exact duplicates. Lines sharing a (FITID, date, amount) key are matched by occurrence: the
	// n-th such line of the file is a duplicate only if the account already has n+1 of them.
	seenFIT := map[fitKey]int{}
	for i, l := range lines {
		out[i] = PlannedLine{Index: i, Line: l, Fingerprint: fps[i], Status: StatusNew}
		var prev []db.ImportLine
		switch {
		case l.ExternalID == "":
			prev = byFP[fps[i]]
		default:
			k := fitKey{l.ExternalID, l.Date, l.Amount}
			occ := seenFIT[k]
			seenFIT[k]++
			if byFIT[k] != nil && occ < len(byFIT[k]) {
				prev = byFIT[k][occ : occ+1]
			} else {
				prev = byFPNoID[fps[i]]
			}
		}
		if len(prev) > 0 {
			out[i].Status, out[i].MatchTransactionID = StatusDuplicate, prev[0].TransactionID
		}
	}
}

// classify fills out with the status of each line, in this order: exact duplicate, transfer
// pair by FITID, possible duplicate of a manual entry, transfer pair by date and description, new;
// then the transfer sides. A matched transaction is claimed by one line only, so two lookalike
// lines never point to the same transaction.
func classify(ctx context.Context, q db.Querier, accountID int64, sourceKey string, lines []StatementLine, minD, maxD string, out []PlannedLine) error {
	fps := Fingerprints(accountID, lines)
	created, err := db.ListCreatedImportLines(ctx, q, accountID, minD, maxD)
	if err != nil {
		return err
	}
	markExactDuplicates(lines, fps, created, out)

	elsewhere, err := db.ListCreatedImportLinesElsewhere(ctx, q, accountID,
		shiftDate(minD, -PossibleDuplicateDays), shiftDate(maxD, PossibleDuplicateDays))
	if err != nil {
		return err
	}
	byAmount := map[int64][]db.ImportedElsewhere{}
	for _, c := range elsewhere {
		byAmount[c.Line.Amount] = append(byAmount[c.Line.Amount], c)
	}
	t := transfers{ctx: ctx, q: q, accountID: accountID, lines: lines, out: out, claimed: map[int64]bool{}}

	// Transfer pairs with a common FITID come first, whatever the dates and descriptions.
	var sameFIT []lineMatch
	for i, l := range lines {
		if out[i].Status != StatusNew || l.ExternalID == "" || l.Amount == 0 {
			continue
		}
		cands, err := db.FindCreatedImportLinesElsewhere(ctx, q, accountID, l.ExternalID, -l.Amount)
		if err != nil {
			return err
		}
		for _, c := range cands {
			sameFIT = append(sameFIT, lineMatch{i, daysBetween(l.Date, c.Line.Date), c})
		}
	}
	if err := t.pair(sameFIT); err != nil {
		return err
	}

	// Possible duplicates of entries that did not come from an import of this source (and, for a
	// CSV, this profile) into this account: same amount, date within PossibleDuplicateDays; the
	// closest date wins, then the oldest entry. That includes what another source or profile
	// imported, so one period in two formats does not count twice. They come before the pairs by
	// date, whose default would create a second record of such an entry.
	from, to := shiftDate(minD, -PossibleDuplicateDays), shiftDate(maxD, PossibleDuplicateDays)
	manual, err := db.ListManualCandidates(ctx, q, accountID, from, to, sourceKey)
	if err != nil {
		return err
	}
	for i, l := range lines {
		if out[i].Status != StatusNew {
			continue
		}
		var best db.ManualCandidate
		bestDiff := PossibleDuplicateDays + 1
		for _, m := range manual {
			if m.Amount != l.Amount || t.claimed[m.TransactionID] {
				continue
			}
			diff := daysBetween(l.Date, m.Date)
			if diff <= PossibleDuplicateDays && (diff < bestDiff || (diff == bestDiff && m.TransactionID < best.TransactionID)) {
				best, bestDiff = m, diff
			}
		}
		if best.TransactionID != 0 {
			t.claimed[best.TransactionID] = true
			out[i].Status, out[i].MatchTransactionID = StatusPossibleDuplicate, best.TransactionID
			out[i].MatchDate, out[i].MatchDescription = best.Date, best.Description
		}
	}

	// Candidates within PossibleDuplicateDays: the pairs without a common FITID (both descriptions
	// read as a movement), then what the user may pick by account, whatever the descriptions.
	var movements, offers []lineMatch
	for i, l := range lines {
		if out[i].Status == StatusDuplicate || l.Amount == 0 {
			continue
		}
		moves := readsAsMovement(l.Description, l.Amount)
		for _, c := range byAmount[-l.Amount] {
			m := lineMatch{i, daysBetween(l.Date, c.Line.Date), c}
			if m.days > PossibleDuplicateDays {
				continue
			}
			offers = append(offers, m)
			if moves && readsAsMovement(c.Line.Description, c.Line.Amount) {
				movements = append(movements, m)
			}
		}
	}
	if err := t.pair(movements); err != nil {
		return err
	}
	if err := t.offer(offers); err != nil {
		return err
	}

	for i := range out {
		if acts := allowed[out[i].Status]; out[i].Status != StatusDuplicate {
			out[i].Default = acts[0]
		}
	}
	return nil
}

// lineMatch is a statement line (by index) and a line of another account it could be paired with.
type lineMatch struct {
	line, days int
	other      db.ImportedElsewhere
}

// rank orders matches by preference: the closest date, then the oldest imported line, then file
// order.
func rank(matches []lineMatch) {
	slices.SortFunc(matches, func(a, b lineMatch) int {
		return cmp.Or(cmp.Compare(a.days, b.days), cmp.Compare(a.other.Line.ID, b.other.Line.ID),
			cmp.Compare(a.line, b.line))
	})
}

// transfers assigns the transactions of other accounts to the lines of one statement.
type transfers struct {
	ctx       context.Context
	q         db.Querier
	accountID int64
	lines     []StatementLine
	out       []PlannedLine
	claimed   map[int64]bool // transactions already assigned to a line
}

// pair marks the still new lines of the matches as transfer pairs.
func (t *transfers) pair(matches []lineMatch) error {
	rank(matches)
	for _, m := range matches {
		l := &t.out[m.line]
		if l.Status != StatusNew {
			continue
		}
		side, ok, err := t.side(m)
		if err != nil {
			return err
		}
		if ok {
			t.claimed[side.TransactionID] = true
			l.Status, l.MatchTransactionID, l.MatchAccountID = StatusTransferPair, side.TransactionID, side.AccountID
			l.TransferSides = []TransferSide{side}
		}
	}
	return nil
}

// offer adds to each line, for every account that has none yet, a side it could be linked to.
func (t *transfers) offer(matches []lineMatch) error {
	rank(matches)
	for _, m := range matches {
		l := &t.out[m.line]
		if slices.ContainsFunc(l.TransferSides, func(s TransferSide) bool { return s.AccountID == m.other.AccountID }) {
			continue
		}
		side, ok, err := t.side(m)
		if err != nil {
			return err
		}
		if ok {
			t.claimed[side.TransactionID] = true
			l.TransferSides = append(l.TransferSides, side)
		}
	}
	return nil
}

// side reports whether the other line's transaction is unclaimed and still an income or expense of
// the account it was imported into.
func (t *transfers) side(m lineMatch) (TransferSide, bool, error) {
	id := m.other.Line.TransactionID
	if t.claimed[id] {
		return TransferSide{}, false, nil
	}
	c, ok, err := bookkeeping.TransferCounterpart(t.ctx, t.q, id, t.accountID, t.lines[m.line].Amount)
	if err != nil || !ok || c.AccountID != m.other.AccountID {
		return TransferSide{}, false, err
	}
	tx, err := db.GetTransaction(t.ctx, t.q, id)
	if err != nil {
		return TransferSide{}, false, err
	}
	return TransferSide{TransactionID: id, AccountID: c.AccountID, Date: tx.Date, Description: tx.Description}, true, nil
}

func balanceCheck(date string, statement, ledger int64) *BalanceCheck {
	return &BalanceCheck{Date: date, StatementBalance: statement, LedgerBalance: ledger, Difference: statement - ledger}
}

func orDefault(s, def string) string {
	if s == "" {
		return def
	}
	return s
}

func shiftDate(d string, days int) string {
	t, _ := time.Parse(dateLayout, d) // validated by checkLines
	return t.AddDate(0, 0, days).Format(dateLayout)
}

func daysBetween(a, b string) int {
	ta, _ := time.Parse(dateLayout, a)
	tb, _ := time.Parse(dateLayout, b)
	d := int(ta.Sub(tb).Hours() / 24)
	if d < 0 {
		d = -d
	}
	return d
}

func checkStatementCurrency(cur, targetCur string) error {
	if cur != "" && cur != targetCur {
		return ErrUnsupportedCurrency.With("currency", cur, "expected", targetCur)
	}
	return nil
}
