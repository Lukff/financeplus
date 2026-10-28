package importers

import (
	"context"
	"database/sql"
	"errors"
	"sort"
	"strings"
	"time"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/categorize"
	"financeplus/internal/db"
	"financeplus/internal/errs"
)

// Domain errors of the import pipeline.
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
	// ErrUnsupportedCurrency: the statement is not in the ledger's currency (params currency, expected).
	ErrUnsupportedCurrency = errs.New("import_unsupported_currency")
	// ErrNoLines: the statement has no lines.
	ErrNoLines = errs.New("import_no_lines")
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

// LineStatus is how Plan classified a statement line.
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
	// StatusTransferPair: the same FITID with the opposite amount was imported into another account
	// (the card payment in both the account and the card file), or, for files without a common
	// FITID, an own-money line (cleaning kind internal) with the opposite amount was imported into
	// another account within PossibleDuplicateDays. Created as usual by default; the user may link
	// it as a transfer instead.
	StatusTransferPair LineStatus = "transfer_pair"
)

// Action is what Commit does with a line.
type Action string

const (
	// ActionCreate creates a posted transaction for the line.
	ActionCreate Action = "create"
	// ActionSkip records the line without touching the ledger.
	ActionSkip Action = "skip"
	// ActionLink turns the matched transaction of another account into a transfer (transfer pairs only).
	ActionLink Action = "link"
)

// allowed lists the actions each status accepts; the first is the default.
var allowed = map[LineStatus][]Action{
	StatusNew:               {ActionCreate, ActionSkip},
	StatusDuplicate:         {ActionSkip},
	StatusPossibleDuplicate: {ActionSkip, ActionCreate},
	StatusTransferPair:      {ActionCreate, ActionLink, ActionSkip},
}

// AllowedActions returns the actions a decision may pick for a line of the given status.
func AllowedActions(s LineStatus) []Action {
	return append([]Action(nil), allowed[s]...)
}

// PlanInput is a parsed statement and where it goes.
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
	Status      LineStatus
	// MatchTransactionID is the transaction the line matches: the one an earlier import created
	// (duplicate; 0 when it was deleted since), the manual entry (possible duplicate) or the
	// other account's transaction (transfer pair).
	MatchTransactionID int64
	// MatchAccountID is the other account of a transfer pair, else 0.
	MatchAccountID int64
	// Default is the action Commit takes without a decision.
	Default Action
	// Payee is the payee proposed for the line: a rule, else an alias, else the cleaned name, else
	// none.
	Payee PayeeProposal
	// Rules is what the categorization rules give the line (tags proposed, the rules that set
	// them). Like the payee, the tags are proposals: Commit writes only the tags it is given.
	Rules categorize.Result
	// Suggestion is the tag suggested for the line: the rules' first tag, else the history's
	// (M2-S8), computed with the proposed payee. A proposal too; Commit records it on the line.
	Suggestion categorize.Suggestion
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

// PayeeChoice is what the user decided for the payee of a line that is created. A PayeeID names an
// existing payee; without one a Name reuses the payee with that name (ignoring case and accents)
// or creates it; with neither the transaction has no payee.
type PayeeChoice struct {
	PayeeID int64
	Name    string
	// Remember saves an alias (equals, on the line's cleaned name) pointing at the payee, so the next
	// imports propose it. Without it only this line gets the payee.
	Remember bool
}

// PayeeChoices are the payee decisions by PlannedLine.Index. A created line without a choice gets
// no payee: the proposals are suggestions the caller confirms, never applied on their own.
type PayeeChoices map[int]PayeeChoice

// CommitOption adjusts Commit.
type CommitOption func(*commitOptions)

type commitOptions struct {
	forecasts    map[int]int64
	newPlans     map[int]bool
	discounts    map[int]int64
	payees       PayeeChoices
	tags         TagChoices
	counterparts CounterpartChoices
}

// WithPayees sets the payee decisions of a commit.
func WithPayees(c PayeeChoices) CommitOption {
	return func(o *commitOptions) { o.payees = c }
}

// TagChoices are the tags (at most one per tree) the user settled on for the lines that are
// created, by PlannedLine.Index. A created line without an entry gets no tags: the rules' tags are
// proposals the caller confirms, never applied on their own.
type TagChoices map[int][]int64

// WithTags sets the tag decisions of a commit. The tags go on the counterpart (Income/Expenses)
// split and are recorded on the import line, so the undo does not count them as a later edit.
func WithTags(c TagChoices) CommitOption {
	return func(o *commitOptions) { o.tags = c }
}

// CounterpartChoices are the lines the user turned into a transfer between the target account and
// another of their own real accounts, by PlannedLine.Index: the value is that other account. Such a
// line, when created, gets a two-split transfer (money came from the account for a positive amount,
// went to it for a negative one) with no payee, no tags and no recorded suggestion; a payee or tags
// for the same line are refused (bookkeeping.ErrCounterpartWithPayeeOrTags). Lines that are not
// created ignore their entry, like payees and tags.
type CounterpartChoices map[int]int64

// WithCounterparts sets the transfer decisions of a commit. The account is recorded on the import
// line (assigned_counterpart_account_id), so the undo does not count the transfer as a later edit.
func WithCounterparts(c CounterpartChoices) CommitOption {
	return func(o *commitOptions) { o.counterparts = c }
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

// Decisions overrides the default action of lines, by PlannedLine.Index.
type Decisions map[int]Action

// CommitResult reports a committed import.
type CommitResult struct {
	BatchID int64
	// Created counts the lines recorded as created, including Linked.
	Created   int
	Linked    int
	Duplicate int
	Skipped   int
	// TransactionIDs are the transactions created, in file order (linked ones are not new).
	TransactionIDs []int64
	// Balance is measured after the import. Nil when the statement has no balance.
	Balance *BalanceCheck
}

// Plan classifies each line of a statement for the target account without writing anything:
// new, duplicate (already imported into this account), possible duplicate of a manual entry, or
// transfer pair, with the matching transaction when there is one.
//
// Exact duplicates are found against the account's earlier import lines whose outcome was
// created: with a FITID the key is (FITID, date, amount), counted by occurrence within the file;
// without one, the fingerprint (which carries the occurrence index). FITID alone is never the key.
func Plan(ctx context.Context, q db.Querier, in PlanInput) (ImportPlan, error) {
	mismatch, err := checkTarget(ctx, q, in)
	if err != nil {
		return ImportPlan{}, err
	}
	lines := in.Statement.Lines
	if len(lines) == 0 {
		return ImportPlan{}, ErrNoLines
	}
	if c := in.Statement.Info.Currency; c != "" && c != bookkeeping.Currency {
		return ImportPlan{}, ErrUnsupportedCurrency.With("currency", c, "expected", bookkeeping.Currency)
	}
	minD, maxD, err := checkLines(lines)
	if err != nil {
		return ImportPlan{}, err
	}

	p := ImportPlan{Input: in, KindMismatch: mismatch, Lines: make([]PlannedLine, len(lines))}
	if err := classify(ctx, q, in.AccountID, lines, minD, maxD, p.Lines); err != nil {
		return ImportPlan{}, err
	}
	book, err := loadPayeeBook(ctx, q)
	if err != nil {
		return ImportPlan{}, err
	}
	if p.cat, err = bookkeeping.LoadCategorizer(ctx, q, RuleTexts); err != nil {
		return ImportPlan{}, err
	}
	for i := range p.Lines {
		l := &p.Lines[i]
		l.Payee = book.propose(l.Line.Description)
		l.Rules = p.cat.Rules.Evaluate(ruleLine(in.AccountID, l.Line, l.Payee.PayeeID))
		if l.Rules.PayeeID != 0 {
			if payee, ok := book.byID[l.Rules.PayeeID]; ok {
				l.Payee.Source, l.Payee.PayeeID, l.Payee.Name = PayeeFromRule, payee.ID, payee.Name
				l.Payee.AliasID, l.Payee.RuleID = 0, l.Rules.PayeeRuleID
			}
		}
		// The history sees the payee the line ends up with (a rule's payee included).
		l.Suggestion = p.cat.Suggester.Suggest(l.Rules, ruleLine(in.AccountID, l.Line, l.Payee.PayeeID))
	}
	if err := matchForecasts(ctx, q, in.AccountID, p.Lines); err != nil {
		return ImportPlan{}, err
	}
	if err := offerInstallments(ctx, q, in.AccountID, p.Lines); err != nil {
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

// Commit writes the batch of a plan in one database transaction: the batch with its counts,
// every line with its outcome (created, duplicate, skipped), a posted transaction for each line
// created, the transfer links confirmed, and the remembered external account identifier. The plan
// is computed again inside the transaction; if any line's classification changed meanwhile,
// nothing is written and ErrPlanStale is returned. Any failure leaves the ledger untouched.
func Commit(ctx context.Context, conn bookkeeping.TxBeginner, plan ImportPlan, d Decisions, opts ...CommitOption) (CommitResult, error) {
	actions, err := resolve(plan, d)
	if err != nil {
		return CommitResult{}, err
	}
	var o commitOptions
	for _, opt := range opts {
		opt(&o)
	}
	for idx := range o.payees {
		if idx < 0 || idx >= len(plan.Lines) {
			return CommitResult{}, ErrInvalidDecision.With("line", idx+1, "status", "", "action", "payee")
		}
	}
	for idx := range o.tags {
		if idx < 0 || idx >= len(plan.Lines) {
			return CommitResult{}, ErrInvalidDecision.With("line", idx+1, "status", "", "action", "tags")
		}
	}
	for idx := range o.counterparts {
		if idx < 0 || idx >= len(plan.Lines) {
			return CommitResult{}, ErrInvalidDecision.With("line", idx+1, "status", "", "action", "counterpart")
		}
	}
	usedForecast := map[int64]int{}
	for idx, fid := range o.forecasts {
		if idx < 0 || idx >= len(plan.Lines) {
			return CommitResult{}, ErrInvalidDecision.With("line", idx+1, "status", "", "action", "forecast")
		}
		if other, dup := usedForecast[fid]; dup {
			return CommitResult{}, ErrForecastNotAMatch.With("line", idx+1, "other_line", other+1, "transaction_id", fid)
		}
		usedForecast[fid] = idx
	}
	for idx := range o.newPlans {
		if idx < 0 || idx >= len(plan.Lines) {
			return CommitResult{}, ErrInvalidDecision.With("line", idx+1, "status", "", "action", "plan")
		}
	}
	for idx := range o.discounts {
		if idx < 0 || idx >= len(plan.Lines) {
			return CommitResult{}, ErrInvalidDecision.With("line", idx+1, "status", "", "action", "discount")
		}
	}
	in := plan.Input
	var res CommitResult
	err = bookkeeping.WriteImport(ctx, conn, func(w *bookkeeping.ImportWriter) error {
		tx := w.Tx()
		fresh, err := Plan(ctx, tx, in)
		if err != nil {
			return err
		}
		if len(fresh.Lines) != len(plan.Lines) {
			return ErrPlanStale.With("line", 0)
		}
		for i, l := range fresh.Lines {
			old := plan.Lines[i]
			if l.Status != old.Status || l.MatchTransactionID != old.MatchTransactionID || l.Fingerprint != old.Fingerprint {
				return ErrPlanStale.With("line", i+1)
			}
		}

		res = CommitResult{}
		for i, l := range fresh.Lines {
			switch {
			case l.Status == StatusDuplicate:
				res.Duplicate++
			case actions[i] == ActionSkip:
				res.Skipped++
			case actions[i] == ActionLink:
				res.Linked++
				res.Created++
			default:
				res.Created++
			}
		}
		if err := recordInvoiceDates(ctx, tx, in); err != nil {
			return err
		}
		res.BatchID, err = db.InsertImportBatch(ctx, tx, db.ImportBatch{
			Source: in.Statement.Info.SourceID, FileName: in.FileName, FileSHA256: in.FileSHA256,
			AccountID: in.AccountID, PeriodStart: fresh.PeriodStart, PeriodEnd: fresh.PeriodEnd,
			CreatedCount: res.Created, DuplicateCount: res.Duplicate, SkippedCount: res.Skipped,
		})
		if err != nil {
			return err
		}

		for i, l := range fresh.Lines {
			row := db.ImportLine{
				BatchID: res.BatchID, LineNo: i + 1, Date: l.Line.Date, Time: l.Line.Time,
				Amount: l.Line.Amount, Description: l.Line.Description, ExternalID: l.Line.ExternalID,
				Balance: l.Line.Balance, Fingerprint: l.Fingerprint,
			}
			switch {
			case l.Status == StatusDuplicate:
				row.Outcome, row.TransactionID = db.ImportDuplicate, l.MatchTransactionID
			case actions[i] == ActionSkip:
				row.Outcome = db.ImportSkipped
				if l.Status == StatusPossibleDuplicate {
					row.TransactionID = l.MatchTransactionID // the manual entry it looked like
				}
			case actions[i] == ActionLink:
				link, err := w.LinkTransfer(l.MatchTransactionID, in.AccountID, l.Line.Amount)
				if err != nil {
					return err
				}
				row.Outcome, row.TransactionID = db.ImportCreated, l.MatchTransactionID
				if link.LineID, err = db.InsertImportLine(ctx, tx, row); err != nil {
					return err
				}
				if err := db.InsertImportLineLink(ctx, tx, link); err != nil {
					return err
				}
				continue
			case o.counterparts[i] != 0:
				// A transfer between the user's own accounts: no payee, no tags, no suggestion.
				cp := o.counterparts[i]
				if c, ok := o.payees[i]; (ok && (c.PayeeID != 0 || strings.TrimSpace(c.Name) != "")) || len(o.tags[i]) > 0 {
					return bookkeeping.ErrCounterpartWithPayeeOrTags.With("line", i+1, "account_id", cp)
				}
				if err := bookkeeping.CheckCounterpart(ctx, tx, in.AccountID, cp); err != nil {
					if e, ok := errs.As(err); ok {
						return e.With("line", i+1)
					}
					return err
				}
				id, err := w.PostImported(res.BatchID, bookkeeping.ImportedLine{
					AccountID: in.AccountID, Date: l.Line.Date, Time: l.Line.Time,
					Amount: l.Line.Amount, Description: l.Line.Description, CounterpartAccountID: cp,
				})
				if err != nil {
					return err
				}
				res.TransactionIDs = append(res.TransactionIDs, id)
				row.Outcome, row.TransactionID, row.AssignedCounterpartAccountID = db.ImportCreated, id, cp
			case o.discounts[i] != 0:
				pid := o.discounts[i]
				if !proposesPlan(fresh.Lines[i].Discount, pid) {
					return ErrDiscountNotAMatch.With("line", i+1, "plan_id", pid)
				}
				d, err := w.PostDiscount(res.BatchID, in.AccountID, pid, l.Line.Date, l.Line.Time, l.Line.Amount, l.Line.Description)
				if err != nil {
					return err
				}
				res.TransactionIDs = append(res.TransactionIDs, d.TransactionID)
				row.Outcome, row.TransactionID, row.AssignedPayeeID = db.ImportCreated, d.TransactionID, d.PayeeID
				lineID, err := db.InsertImportLine(ctx, tx, row)
				if err != nil {
					return err
				}
				if err := db.InsertImportLineTags(ctx, tx, lineID, d.TagIDs); err != nil {
					return err
				}
				continue
			case o.forecasts[i] != 0:
				fid := o.forecasts[i]
				if !proposes(fresh.Lines[i].Forecast, fid) {
					return ErrForecastNotAMatch.With("line", i+1, "transaction_id", fid)
				}
				var payeeID *int64
				if c, ok := o.payees[i]; ok {
					if payeeID, err = w.ResolvePayee(bookkeeping.PayeeRef{ID: c.PayeeID, Name: c.Name}); err != nil {
						return err
					}
					if payeeID != nil && c.Remember {
						if err := w.RememberAlias(res.BatchID, l.Payee.AliasPattern, bookkeeping.MatchEquals, *payeeID); err != nil {
							return err
						}
					}
				}
				if err := w.PromoteForecast(res.BatchID, bookkeeping.PromoteInput{
					TransactionID: fid, AccountID: in.AccountID, Date: l.Line.Date, Time: l.Line.Time, Amount: l.Line.Amount,
					Description: l.Line.Description, PayeeID: payeeID, TagIDs: o.tags[i],
				}); err != nil {
					return err
				}
				res.TransactionIDs = append(res.TransactionIDs, fid)
				row.Outcome, row.TransactionID = db.ImportCreated, fid
				if payeeID != nil {
					row.AssignedPayeeID = *payeeID
				}
				lineID, err := db.InsertImportLine(ctx, tx, row)
				if err != nil {
					return err
				}
				if err := db.InsertImportLineTags(ctx, tx, lineID, o.tags[i]); err != nil {
					return err
				}
				continue
			default:
				var payeeID *int64
				if c, ok := o.payees[i]; ok {
					if payeeID, err = w.ResolvePayee(bookkeeping.PayeeRef{ID: c.PayeeID, Name: c.Name}); err != nil {
						return err
					}
					if payeeID != nil && c.Remember {
						if err := w.RememberAlias(res.BatchID, l.Payee.AliasPattern, bookkeeping.MatchEquals, *payeeID); err != nil {
							return err
						}
					}
				}
				tagIDs := o.tags[i]
				// The suggestion recorded is the one for the payee the line really gets: the user may
				// have changed it in the review, which runs the rules and the history again
				// (CategorizeLine) with the same result as here.
				var final int64
				if payeeID != nil {
					final = *payeeID
				}
				_, sugg := fresh.cat.Categorize(ruleLine(in.AccountID, l.Line, final))
				row.SuggestedTagID = sugg.TagID
				row.SuggestionSource, row.SuggestionConfidence = string(sugg.Source), string(sugg.Confidence)
				id, err := w.PostImported(res.BatchID, bookkeeping.ImportedLine{
					AccountID: in.AccountID, Date: l.Line.Date, Time: l.Line.Time,
					Amount: l.Line.Amount, Description: l.Line.Description, PayeeID: payeeID,
					TagIDs: tagIDs,
				})
				if err != nil {
					return err
				}
				if o.newPlans[i] {
					if fresh.Lines[i].PlanOffer == nil {
						return ErrPlanNotOffered.With("line", i+1)
					}
					if _, err := w.PlanFromImportedLine(res.BatchID, id); err != nil {
						if e, ok := errs.As(err); ok {
							return e.With("line", i+1)
						}
						return err
					}
				}
				res.TransactionIDs = append(res.TransactionIDs, id)
				row.Outcome, row.TransactionID = db.ImportCreated, id
				if payeeID != nil {
					row.AssignedPayeeID = *payeeID
				}
				lineID, err := db.InsertImportLine(ctx, tx, row)
				if err != nil {
					return err
				}
				if err := db.InsertImportLineTags(ctx, tx, lineID, tagIDs); err != nil {
					return err
				}
				continue
			}
			if _, err := db.InsertImportLine(ctx, tx, row); err != nil {
				return err
			}
		}

		info := in.Statement.Info
		if info.ExternalAccountID != "" {
			if err := db.RememberImportAccount(ctx, tx, info.SourceID, in.AccountID, info.ExternalAccountID); err != nil {
				return err
			}
		}
		if info.Balance != nil {
			date := orDefault(info.BalanceDate, fresh.PeriodEnd)
			ledger, err := db.AccountBalanceOn(ctx, tx, in.AccountID, date)
			if err != nil {
				return err
			}
			res.Balance = balanceCheck(date, *info.Balance, ledger)
		}
		return nil
	})
	if err != nil {
		return CommitResult{}, err
	}
	return res, nil
}

// ruleLine is what the rules and the history see of a statement line: the raw description and its
// cleaned name, the payee (an existing one only, 0 for none), the amount and the target account.
func ruleLine(accountID int64, l StatementLine, payeeID int64) categorize.Line {
	return categorize.Line{
		Description: l.Description, Texts: RuleTexts(l.Description), PayeeID: payeeID, Amount: l.Amount, AccountID: accountID,
	}
}

// LineProposals is what the rules and the history give one line.
type LineProposals struct {
	Rules      categorize.Result
	Suggestion categorize.Suggestion
}

// CategorizeLine runs the rules and the history suggestions over one statement line with a given
// payee (0 for none or a payee that does not exist yet), the way Plan does. The review calls it when
// the user changes a line's payee, so the rules with a payee condition and the payee's history
// follow the payee the line will really have. Nothing is written.
func CategorizeLine(ctx context.Context, q db.Querier, accountID int64, l StatementLine, payeeID int64) (LineProposals, error) {
	cat, err := bookkeeping.LoadCategorizer(ctx, q, RuleTexts)
	if err != nil {
		return LineProposals{}, err
	}
	res, sugg := cat.Categorize(ruleLine(accountID, l, payeeID))
	return LineProposals{Rules: res, Suggestion: sugg}, nil
}

// LineToCategorize is one statement line of a CategorizeLines call with the payee the review holds
// for it (0 for none or a payee that does not exist yet).
type LineToCategorize struct {
	Line    StatementLine
	PayeeID int64
}

// CategorizeLines is CategorizeLine for several lines of one review, loading the rules and the
// history once. The review calls it after a rule is created from it, to re-evaluate the lines the
// user has not decided. The result is in the order of the input. Nothing is written.
func CategorizeLines(ctx context.Context, q db.Querier, accountID int64, lines []LineToCategorize) ([]LineProposals, error) {
	cat, err := bookkeeping.LoadCategorizer(ctx, q, RuleTexts)
	if err != nil {
		return nil, err
	}
	out := make([]LineProposals, len(lines))
	for i, l := range lines {
		res, sugg := cat.Categorize(ruleLine(accountID, l.Line, l.PayeeID))
		out[i] = LineProposals{Rules: res, Suggestion: sugg}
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

// resolve turns the decisions into one action per line, refusing what a status does not allow.
func resolve(plan ImportPlan, d Decisions) ([]Action, error) {
	out := make([]Action, len(plan.Lines))
	for i, l := range plan.Lines {
		out[i] = l.Default
	}
	idxs := make([]int, 0, len(d))
	for idx := range d {
		idxs = append(idxs, idx)
	}
	sort.Ints(idxs) // the first bad decision in file order is the one reported
	for _, idx := range idxs {
		a := d[idx]
		if idx < 0 || idx >= len(plan.Lines) {
			return nil, ErrInvalidDecision.With("line", idx+1, "status", "", "action", string(a))
		}
		l := plan.Lines[idx]
		ok := false
		for _, x := range allowed[l.Status] {
			ok = ok || x == a
		}
		if !ok {
			return nil, ErrInvalidDecision.With("line", idx+1, "status", string(l.Status), "action", string(a))
		}
		out[idx] = a
	}
	return out, nil
}

// checkTarget refuses a target account that cannot take an import and reports a kind mismatch.
func checkTarget(ctx context.Context, q db.Querier, in PlanInput) (mismatch bool, err error) {
	a, err := db.GetAccount(ctx, q, in.AccountID)
	if errors.Is(err, sql.ErrNoRows) {
		return false, ErrAccountNotFound.With("account_id", in.AccountID)
	}
	if err != nil {
		return false, err
	}
	if a.Type != bookkeeping.TypeAsset && a.Type != bookkeeping.TypeLiability {
		return false, ErrAccountNotReal.With("account_id", a.ID, "type", a.Type)
	}
	if a.Placeholder {
		return false, ErrAccountPlaceholder.With("account_id", a.ID)
	}
	if a.Closed {
		return false, ErrAccountClosed.With("account_id", a.ID)
	}
	kind := in.Statement.Info.AccountKind
	if kind == "" || kindMatches(kind, a) {
		return false, nil
	}
	if !in.ConfirmKind {
		return false, ErrKindMismatch.With("account_id", a.ID, "statement_kind", string(kind),
			"account_type", a.Type, "account_subtype", a.Subtype)
	}
	return true, nil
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

// classify fills out with the status of each line, in this order: exact duplicate, transfer
// pair, possible duplicate of a manual entry, new. A matched transaction is claimed by one line
// only, so two lookalike lines never point to the same transaction.
func classify(ctx context.Context, q db.Querier, accountID int64, lines []StatementLine, minD, maxD string, out []PlannedLine) error {
	fps := Fingerprints(accountID, lines)
	created, err := db.ListCreatedImportLines(ctx, q, accountID, minD, maxD)
	if err != nil {
		return err
	}
	byFP := map[string][]db.ImportLine{}
	byFIT := map[fitKey][]db.ImportLine{}
	for _, c := range created {
		byFP[c.Fingerprint] = append(byFP[c.Fingerprint], c)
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
		if l.ExternalID != "" {
			k := fitKey{l.ExternalID, l.Date, l.Amount}
			occ := seenFIT[k]
			seenFIT[k]++
			if prev := byFIT[k]; occ < len(prev) {
				out[i].Status, out[i].MatchTransactionID = StatusDuplicate, prev[occ].TransactionID
			}
		} else if prev := byFP[fps[i]]; len(prev) > 0 {
			out[i].Status, out[i].MatchTransactionID = StatusDuplicate, prev[0].TransactionID
		}
	}

	// Transfer pairs: same FITID, opposite amount, imported into another account, and still a plain
	// two-split transaction against Income or Expenses.
	claimed := map[int64]bool{}
	for i, l := range lines {
		if out[i].Status != StatusNew || l.ExternalID == "" || l.Amount == 0 {
			continue
		}
		cands, err := db.FindCreatedImportLinesElsewhere(ctx, q, accountID, l.ExternalID, -l.Amount)
		if err != nil {
			return err
		}
		for _, c := range cands {
			txID := c.Line.TransactionID
			if claimed[txID] {
				continue
			}
			_, ok, err := bookkeeping.TransferCounterpart(ctx, q, txID, accountID, l.Amount)
			if err != nil {
				return err
			}
			if ok {
				claimed[txID] = true
				out[i].Status, out[i].MatchTransactionID, out[i].MatchAccountID = StatusTransferPair, txID, c.AccountID
				break
			}
		}
	}

	// Transfer pairs without a common FITID (a card invoice has none): an own-money line (cleaning
	// kind internal, such as the card statement payment) whose opposite amount was imported into
	// another account within PossibleDuplicateDays, also as an own-money line. The closest date
	// wins, then the oldest line.
	for i, l := range lines {
		if out[i].Status != StatusNew || l.Amount == 0 || CleanDescription(l.Description).Kind != KindInternal {
			continue
		}
		cands, err := db.FindCreatedImportLinesElsewhereByDate(ctx, q, accountID, -l.Amount,
			shiftDate(l.Date, -PossibleDuplicateDays), shiftDate(l.Date, PossibleDuplicateDays))
		if err != nil {
			return err
		}
		sort.SliceStable(cands, func(a, b int) bool {
			return daysBetween(l.Date, cands[a].Line.Date) < daysBetween(l.Date, cands[b].Line.Date)
		})
		for _, c := range cands {
			txID := c.Line.TransactionID
			if claimed[txID] || CleanDescription(c.Line.Description).Kind != KindInternal {
				continue
			}
			_, ok, err := bookkeeping.TransferCounterpart(ctx, q, txID, accountID, l.Amount)
			if err != nil {
				return err
			}
			if ok {
				claimed[txID] = true
				out[i].Status, out[i].MatchTransactionID, out[i].MatchAccountID = StatusTransferPair, txID, c.AccountID
				break
			}
		}
	}

	// Possible duplicates of entries that did not come from an import into this account: same
	// amount, date within PossibleDuplicateDays; the closest date wins, then the oldest entry.
	from, to := shiftDate(minD, -PossibleDuplicateDays), shiftDate(maxD, PossibleDuplicateDays)
	manual, err := db.ListManualCandidates(ctx, q, accountID, from, to)
	if err != nil {
		return err
	}
	for i, l := range lines {
		if out[i].Status != StatusNew {
			continue
		}
		best, bestDiff := int64(0), PossibleDuplicateDays+1
		for _, m := range manual {
			if m.Amount != l.Amount || claimed[m.TransactionID] {
				continue
			}
			diff := daysBetween(l.Date, m.Date)
			if diff <= PossibleDuplicateDays && (diff < bestDiff || (diff == bestDiff && m.TransactionID < best)) {
				best, bestDiff = m.TransactionID, diff
			}
		}
		if best != 0 {
			claimed[best] = true
			out[i].Status, out[i].MatchTransactionID = StatusPossibleDuplicate, best
		}
	}

	for i := range out {
		if acts := allowed[out[i].Status]; out[i].Status != StatusDuplicate {
			out[i].Default = acts[0]
		}
	}
	return nil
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

// daysBetween is the absolute number of days between two valid dates.
func daysBetween(a, b string) int {
	ta, _ := time.Parse(dateLayout, a)
	tb, _ := time.Parse(dateLayout, b)
	d := int(ta.Sub(tb).Hours() / 24)
	if d < 0 {
		d = -d
	}
	return d
}

// recordInvoiceDates stores the closing and due dates a card invoice states, so the card's
// statement uses them instead of the dates its closing day computes (M4-S1). It only applies to a
// credit card account and to a file that has an invoice summary.
func recordInvoiceDates(ctx context.Context, q db.DBTX, in PlanInput) error {
	inv := in.Statement.Info.CardInvoice
	if inv == nil || inv.ClosingDate == "" {
		return nil
	}
	acc, err := db.GetAccount(ctx, q, in.AccountID)
	if err != nil || acc.Subtype != "credit_card" {
		return err
	}
	return db.UpsertCardStatement(ctx, q, db.CardStatementRow{
		AccountID: in.AccountID, ClosingMonth: inv.ClosingDate[:7], ClosingDate: inv.ClosingDate, DueDate: inv.DueDate,
	})
}

// proposes reports whether a forecast is the best match of a line or one of its alternatives.
func proposes(m *ForecastMatch, transactionID int64) bool {
	if m == nil {
		return false
	}
	if m.Best.TransactionID == transactionID {
		return true
	}
	for _, a := range m.Alternatives {
		if a.TransactionID == transactionID {
			return true
		}
	}
	return false
}
