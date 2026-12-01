package importers

import (
	"context"
	"slices"
	"sort"
	"strings"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/db"
	"financeplus/internal/errs"
)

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
	forecasts          map[int]int64
	newPlans           map[int]bool
	discounts          map[int]int64
	payees             PayeeChoices
	tags               TagChoices
	counterparts       CounterpartChoices
	mainAmounts        map[int]int64
	counterpartAmounts map[int]int64
	links              map[int]int64
}

// check refuses a decision for a line the plan does not have, and one forecast taken by two lines.
func (o commitOptions) check(lines int) error {
	for _, c := range []struct {
		action string
		lines  []int
	}{
		{"payee", keys(o.payees)}, {"tags", keys(o.tags)}, {"counterpart", keys(o.counterparts)},
		{"forecast", keys(o.forecasts)}, {"plan", keys(o.newPlans)}, {"discount", keys(o.discounts)},
		{"main_amount", keys(o.mainAmounts)}, {"counterpart_amount", keys(o.counterpartAmounts)},
		{"link", keys(o.links)},
	} {
		for _, idx := range c.lines {
			if idx < 0 || idx >= lines {
				return ErrInvalidDecision.With("line", idx+1, "status", "", "action", c.action)
			}
		}
	}
	usedForecast := map[int64]int{}
	for _, idx := range keys(o.forecasts) {
		fid := o.forecasts[idx]
		if other, dup := usedForecast[fid]; dup {
			return ErrForecastNotAMatch.With("line", idx+1, "other_line", other+1, "transaction_id", fid)
		}
		usedForecast[fid] = idx
	}
	return nil
}

// keys lists a decision map's line indexes in order, so the first bad line is the one reported.
func keys[V any](m map[int]V) []int {
	out := make([]int, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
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

// WithMainAmounts overrides or provides the main-currency amount (signed from the account's
// perspective) for foreign-currency lines by PlannedLine.Index.
func WithMainAmounts(c map[int]int64) CommitOption {
	return func(o *commitOptions) { o.mainAmounts = c }
}

// WithCounterpartAmounts provides the signed amount in the counterpart account's currency for
// cross-currency own-account transfers by PlannedLine.Index.
func WithCounterpartAmounts(c map[int]int64) CommitOption {
	return func(o *commitOptions) { o.counterpartAmounts = c }
}

// WithLinks names, by PlannedLine.Index, the transaction a linked line turns into a transfer: one
// of its TransferSides. A transfer pair linked without an entry takes its match. Lines that are not
// linked ignore their entry.
func WithLinks(c map[int]int64) CommitOption {
	return func(o *commitOptions) { o.links = c }
}

// linkTarget is the transaction a linked line turns into a transfer.
func (o commitOptions) linkTarget(i int, l PlannedLine) (int64, error) {
	id := o.links[i]
	if id == 0 {
		id = l.MatchTransactionID
		if l.Status != StatusTransferPair {
			return 0, ErrInvalidDecision.With("line", i+1, "status", string(l.Status), "action", string(ActionLink))
		}
	}
	if _, ok := l.side(id); !ok {
		return 0, bookkeeping.ErrTransferNotEligible.With("line", i+1, "transaction_id", id)
	}
	return id, nil
}

// Decisions overrides the default action of lines, by PlannedLine.Index.
type Decisions map[int]Action

// CommitResult reports a committed import.
type CommitResult struct {
	BatchID int64
	// Created counts the lines recorded as a new entry (or a confirmed forecast); Linked the ones
	// that turned an earlier transaction into a transfer.
	Created int
	Linked  int
	// Matched counts the possible duplicates recorded as the entry they repeat.
	Matched   int
	Duplicate int
	Skipped   int
	// TransactionIDs are the transactions created, in file order (linked ones are not new).
	TransactionIDs []int64
	// Balance is measured after the import. Nil when the statement has no balance.
	Balance *BalanceCheck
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
	if err := o.check(len(plan.Lines)); err != nil {
		return CommitResult{}, err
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
			case actions[i] == ActionMatch:
				res.Matched++
			default:
				res.Created++
			}
		}
		if err := recordInvoiceDates(ctx, tx, in); err != nil {
			return err
		}
		res.BatchID, err = db.InsertImportBatch(ctx, tx, db.ImportBatch{
			Source: in.Statement.Info.SourceID, FileName: in.FileName, FileSHA256: in.FileSHA256,
			AccountID: in.AccountID, PeriodStart: fresh.PeriodStart, PeriodEnd: fresh.PeriodEnd, ProfileID: in.Statement.Info.ProfileID,
			CreatedCount: res.Created + res.Linked, DuplicateCount: res.Duplicate, SkippedCount: res.Skipped, MatchedCount: res.Matched,
		})
		if err != nil {
			return err
		}

		isForeign := fresh.AccountCurrency != fresh.MainCurrency
		for i, l := range fresh.Lines {
			qty := l.Line.Amount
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
			case actions[i] == ActionMatch:
				// The entry itself is not touched: only the line records which one it repeats.
				row.Outcome, row.TransactionID = db.ImportMatched, l.MatchTransactionID
			case actions[i] == ActionLink:
				target, err := o.linkTarget(i, l)
				if err != nil {
					return err
				}
				link, err := w.LinkTransfer(target, in.AccountID, l.Line.Amount)
				if err != nil {
					return err
				}
				row.Outcome, row.TransactionID = db.ImportCreated, target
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
				cpAcc, err := db.GetAccount(ctx, tx, cp)
				if err != nil {
					return err
				}
				mainAmt, cpQty, err := resolveTransferAmounts(i, l, fresh.AccountCurrency, cpAcc.Currency, fresh.MainCurrency, o)
				if err != nil {
					return err
				}
				id, err := w.PostImported(res.BatchID, bookkeeping.ImportedLine{
					AccountID: in.AccountID, Date: l.Line.Date, Time: l.Line.Time,
					Amount: mainAmt, Quantity: &qty, Description: l.Line.Description,
					CounterpartAccountID: cp, CounterpartQuantity: &cpQty,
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
				mainAmt, err := resolveLineMainAmount(i, l, isForeign, o)
				if err != nil {
					return err
				}
				d, err := w.PostDiscount(res.BatchID, in.AccountID, pid, l.Line.Date, l.Line.Time, mainAmt, qty, l.Line.Description)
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
				mainAmt, err := resolveLineMainAmount(i, l, isForeign, o)
				if err != nil {
					return err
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
					TransactionID: fid, AccountID: in.AccountID, Date: l.Line.Date, Time: l.Line.Time,
					Amount: mainAmt, Quantity: &qty, Description: l.Line.Description, PayeeID: payeeID, TagIDs: o.tags[i],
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
				if err := commitDefaultLine(ctx, tx, w, in.AccountID, res.BatchID, i, l, fresh, isForeign, o, &row, &res); err != nil {
					return err
				}
				continue
			}
			if _, err := db.InsertImportLine(ctx, tx, row); err != nil {
				return err
			}
		}

		info := in.Statement.Info
		if info.ProfileID != 0 {
			if err := db.SetImportProfileAccount(ctx, tx, info.ProfileID, in.AccountID); err != nil {
				return err
			}
		}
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
		for _, x := range l.AllowedActions() {
			ok = ok || x == a
		}
		if !ok {
			return nil, ErrInvalidDecision.With("line", idx+1, "status", string(l.Status), "action", string(a))
		}
		out[idx] = a
	}
	return out, nil
}

// recordInvoiceDates stores the closing and due dates a card invoice states, so the card's
// statement uses them instead of the dates its closing day computes. It only applies to a credit
// card account and to a file that has an invoice summary.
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

func resolveLineMainAmount(i int, l PlannedLine, isForeign bool, o commitOptions) (int64, error) {
	if !isForeign {
		return l.Line.Amount, nil
	}
	if v, ok := o.mainAmounts[i]; ok {
		if (l.Line.Amount != 0 && v == 0) || (l.Line.Amount > 0 && v < 0) || (l.Line.Amount < 0 && v > 0) {
			return 0, ErrMissingMainAmount.With("line", i+1)
		}
		return v, nil
	}
	if l.MainAmount != nil {
		return *l.MainAmount, nil
	}
	return 0, ErrMissingMainAmount.With("line", i+1)
}

func resolveTransferAmounts(i int, l PlannedLine, accCur, cpCur, mainCur string, o commitOptions) (mainAmt, cpQty int64, err error) {
	isForeign := accCur != mainCur
	if cpCur == accCur {
		mainAmt, err = resolveLineMainAmount(i, l, isForeign, o)
		return mainAmt, -l.Line.Amount, err
	}
	if isForeign && cpCur == mainCur {
		if v, ok := o.counterpartAmounts[i]; ok {
			if (l.Line.Amount != 0 && v == 0) || (l.Line.Amount > 0 && v > 0) || (l.Line.Amount < 0 && v < 0) {
				return 0, 0, ErrMissingCounterpartAmount.With("line", i+1)
			}
			return -v, v, nil
		}
		mainAmt, err = resolveLineMainAmount(i, l, true, o)
		return mainAmt, -mainAmt, err
	}
	mainAmt, err = resolveLineMainAmount(i, l, isForeign, o)
	if err != nil {
		return 0, 0, err
	}
	v, ok := o.counterpartAmounts[i]
	if !ok || (l.Line.Amount != 0 && v == 0) || (l.Line.Amount > 0 && v > 0) || (l.Line.Amount < 0 && v < 0) {
		return 0, 0, ErrMissingCounterpartAmount.With("line", i+1)
	}
	return mainAmt, v, nil
}

func commitDefaultLine(
	ctx context.Context, tx db.Tx, w *bookkeeping.ImportWriter,
	accountID, batchID int64, i int, l PlannedLine, fresh ImportPlan, isForeign bool,
	o commitOptions, row *db.ImportLine, res *CommitResult,
) error {
	mainAmt, err := resolveLineMainAmount(i, l, isForeign, o)
	if err != nil {
		return err
	}
	var payeeID *int64
	if c, ok := o.payees[i]; ok {
		if payeeID, err = w.ResolvePayee(bookkeeping.PayeeRef{ID: c.PayeeID, Name: c.Name}); err != nil {
			return err
		}
		if payeeID != nil && c.Remember {
			if err := w.RememberAlias(batchID, l.Payee.AliasPattern, bookkeeping.MatchEquals, *payeeID); err != nil {
				return err
			}
		}
	}
	var final int64
	if payeeID != nil {
		final = *payeeID
	}
	_, sugg := fresh.cat.Categorize(ruleLine(accountID, l.Line, final, &mainAmt))
	row.SuggestedTagID = sugg.TagID
	row.SuggestionSource, row.SuggestionConfidence = string(sugg.Source), string(sugg.Confidence)
	qty := l.Line.Amount
	id, err := w.PostImported(batchID, bookkeeping.ImportedLine{
		AccountID: accountID, Date: l.Line.Date, Time: l.Line.Time,
		Amount: mainAmt, Quantity: &qty, Description: l.Line.Description, PayeeID: payeeID,
		TagIDs: o.tags[i],
	})
	if err != nil {
		return err
	}
	if o.newPlans[i] {
		if fresh.Lines[i].PlanOffer == nil {
			return ErrPlanNotOffered.With("line", i+1)
		}
		if _, err := w.PlanFromImportedLine(batchID, id); err != nil {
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
	lineID, err := db.InsertImportLine(ctx, tx, *row)
	if err != nil {
		return err
	}
	return db.InsertImportLineTags(ctx, tx, lineID, o.tags[i])
}
