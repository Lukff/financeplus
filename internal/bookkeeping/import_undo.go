package bookkeeping

import (
	"context"
	"database/sql"
	"errors"
	"sort"

	"financeplus/internal/db"
	"financeplus/internal/errs"
)

var (
	ErrImportBatchNotFound = errs.New("import_batch_not_found")
	// ErrImportBatchUndone: a batch is undone once only.
	ErrImportBatchUndone = errs.New("import_batch_already_undone")
	// ErrUndoReconciled (param count): some of the batch's transactions, or a transfer it linked,
	// were reconciled since; undo is refused.
	ErrUndoReconciled = errs.New("import_undo_reconciled")
	// ErrUndoLinkedLater (params batch_id, count): a later import linked one of this batch's
	// transactions as a transfer; that import must be undone first.
	ErrUndoLinkedLater = errs.New("import_undo_linked_later")
	// ErrUndoNeedsConfirmation (params edited, retagged, transferred, link_changed): some
	// transactions changed after the import; the caller must confirm.
	ErrUndoNeedsConfirmation = errs.New("import_undo_needs_confirmation")
	// ErrUndoIntegrity (params issue, id): the undo would leave the ledger inconsistent; nothing
	// was written.
	ErrUndoIntegrity = errs.New("import_undo_integrity")
)

// UndoPreview says what undoing a batch would do. Counts are of transactions.
type UndoPreview struct {
	BatchID int64
	// Delete is the number of transactions the batch created, which the undo deletes.
	Delete int
	// Demote is the number of forecasts the batch promoted to real transactions, which the undo turns
	// back into the forecasts they were.
	Demote int
	// PlansRemoved is the number of installment plans the import created from a line's marker that the
	// undo removes with their forecasts (the ones that kept a real installment elsewhere stay).
	PlansRemoved int
	// Unlink is the number of earlier transactions the batch linked as a transfer, which the undo
	// returns to their previous form.
	Unlink int
	// Matched is the number of lines the batch matched to an entry that still exists; the undo only
	// drops those links, and the entries stay.
	Matched int
	// Reconciled transactions block the undo.
	Reconciled int
	// Edited (date, time, description, payee, notes, amount or parts changed), Retagged (tags
	// other than those the import gave) and Transferred (the other side moved to a real account) need confirmation; a
	// transaction may count in more than one.
	Edited      int
	Retagged    int
	Transferred int
	// LinkChanged counts linked transfers changed since the link; the undo leaves them as they are.
	LinkChanged int
	// LaterBatchIDs are active imports that linked one of this batch's transactions; they block it.
	LaterBatchIDs []int64
}

// NeedsConfirmation reports whether the undo changes things the user touched after the import.
func (p UndoPreview) NeedsConfirmation() bool {
	return p.Edited+p.Retagged+p.Transferred+p.LinkChanged > 0
}

// check returns the refusal for the preview, or nil when the undo may go ahead.
func (p UndoPreview) check(confirm bool) error {
	if len(p.LaterBatchIDs) > 0 {
		return ErrUndoLinkedLater.With("batch_id", p.LaterBatchIDs[0], "count", len(p.LaterBatchIDs))
	}
	if p.Reconciled > 0 {
		return ErrUndoReconciled.With("count", p.Reconciled)
	}
	if p.NeedsConfirmation() && !confirm {
		return ErrUndoNeedsConfirmation.With("edited", p.Edited, "retagged", p.Retagged,
			"transferred", p.Transferred, "link_changed", p.LinkChanged)
	}
	return nil
}

// UndoResult reports a completed undo.
type UndoResult struct {
	Deleted int
	// Demoted is how many promoted forecasts went back to being forecasts.
	Demoted  int
	Unlinked int
	// PlansRemoved is how many plans the import created that went away with it.
	PlansRemoved int
	// LeftAsIs is the number of linked transfers changed since the link, left untouched.
	LeftAsIs int
}

// undoPlan is the preview plus what the write needs.
type undoPlan struct {
	UndoPreview
	batch   db.ImportBatch
	created []int64
	revert  []linkRevert
	lines   []db.ImportLine // linked and matched lines whose transaction link is dropped
	// promoted are the forecasts the batch replaced, by transaction id: the undo demotes them.
	promoted map[int64]db.Promotion
}

type linkRevert struct {
	lineID  int64
	splitID int64
	amount  int64 // the split's amount, unchanged by link and revert
	account int64 // where it goes back to
	tags    []int64
	txID    int64
	payee   int64 // restored only while the transaction has none
}

// PreviewUndo says what undoing the batch would do, without writing anything. It fails with
// ErrImportBatchNotFound or ErrImportBatchUndone; refusals (reconciled, linked later) are reported
// in the preview, not as errors.
func PreviewUndo(ctx context.Context, q db.Querier, batchID int64) (UndoPreview, error) {
	p, err := planUndo(ctx, q, batchID)
	if err != nil {
		return UndoPreview{}, err
	}
	return p.UndoPreview, nil
}

// CheckUndo returns the error UndoImport would refuse with (nil when it would go ahead), without
// writing anything. Callers use it to avoid a backup for an undo that cannot happen.
func CheckUndo(ctx context.Context, q db.Querier, batchID int64, confirm bool) error {
	p, err := planUndo(ctx, q, batchID)
	if err != nil {
		return err
	}
	return p.check(confirm)
}

// UndoImport undoes a whole import batch in one database transaction: it deletes the
// transactions the batch created, returns the transactions it linked as transfers to their
// previous form (account and tags of the moved split, and the payee), drops those lines' links, marks the batch
// undone (its lines and outcomes stay, and deduplication ignores them from now on) and bumps
// meta.change_counter once. Payees and tags are never removed. The integrity check runs before
// committing; any failure, or a new integrity issue, leaves the ledger untouched.
//
// It is refused when the batch is missing or already undone, when a later import linked one of
// its transactions (undo that one first), when any affected transaction was reconciled, and,
// unless confirm, when some were edited, retagged or turned into a transfer after the import.
// The caller makes the backup snapshot before calling it.
func UndoImport(ctx context.Context, conn TxBeginner, batchID int64, confirm bool) (UndoResult, error) {
	var res UndoResult
	err := inTx(ctx, conn, func(tx *sql.Tx) error {
		p, err := planUndo(ctx, tx, batchID)
		if err != nil {
			return err
		}
		if err := p.check(confirm); err != nil {
			return err
		}
		before, err := CheckIntegrity(ctx, tx)
		if err != nil {
			return err
		}

		for _, id := range p.created {
			if promo, ok := p.promoted[id]; ok {
				if err := demote(ctx, tx, promo); err != nil {
					return err
				}
				continue
			}
			if _, err := db.DeleteTransaction(ctx, tx, id); err != nil {
				return err
			}
		}
		if err := removeCreatedPlans(ctx, tx, batchID); err != nil {
			return err
		}
		for _, r := range p.revert {
			if err := revertLink(ctx, tx, r); err != nil {
				return err
			}
		}
		for _, l := range p.lines {
			if err := db.ClearImportLineTransaction(ctx, tx, l.ID); err != nil {
				return err
			}
		}
		if err := db.MarkImportBatchUndone(ctx, tx, batchID); err != nil {
			return err
		}

		after, err := CheckIntegrity(ctx, tx)
		if err != nil {
			return err
		}
		known := map[Issue]bool{}
		for _, i := range before {
			known[i] = true
		}
		for _, i := range after {
			if !known[i] {
				return ErrUndoIntegrity.With("issue", i.Code, "id", i.ID)
			}
		}
		res = UndoResult{Deleted: len(p.created) - len(p.promoted), Demoted: len(p.promoted), PlansRemoved: p.PlansRemoved, Unlinked: len(p.revert), LeftAsIs: p.LinkChanged}
		return nil
	})
	if err != nil {
		return UndoResult{}, err
	}
	return res, nil
}

func planUndo(ctx context.Context, q db.Querier, batchID int64) (undoPlan, error) {
	b, err := db.GetImportBatch(ctx, q, batchID)
	if errors.Is(err, sql.ErrNoRows) {
		return undoPlan{}, ErrImportBatchNotFound.With("batch_id", batchID)
	}
	if err != nil {
		return undoPlan{}, err
	}
	if b.UndoneAt != "" {
		return undoPlan{}, ErrImportBatchUndone.With("batch_id", batchID)
	}
	p := undoPlan{UndoPreview: UndoPreview{BatchID: batchID}, batch: b}

	if p.LaterBatchIDs, err = db.ListLaterLinkBatches(ctx, q, batchID); err != nil {
		return undoPlan{}, err
	}
	if p.created, err = db.ListBatchTransactionIDs(ctx, q, batchID); err != nil {
		return undoPlan{}, err
	}
	lines, err := db.ListImportLines(ctx, q, batchID)
	if err != nil {
		return undoPlan{}, err
	}
	byTx := map[int64]db.ImportLine{}
	for _, l := range lines {
		if l.Outcome == db.ImportCreated && l.TransactionID != 0 {
			byTx[l.TransactionID] = l
		}
	}

	promos, err := db.ListPromotions(ctx, q, batchID)
	if err != nil {
		return undoPlan{}, err
	}
	p.promoted = map[int64]db.Promotion{}
	for _, pr := range promos {
		p.promoted[pr.TransactionID] = pr
	}
	p.Demote = len(p.promoted)
	p.Delete = len(p.created) - p.Demote
	if p.PlansRemoved, err = countRemovablePlans(ctx, q, batchID, p.created); err != nil {
		return undoPlan{}, err
	}
	for _, id := range p.created {
		if err := p.inspectCreated(ctx, q, id, byTx); err != nil {
			return undoPlan{}, err
		}
		delete(byTx, id)
	}
	p.dropMatchedLinks(lines)
	// What is left points to transactions of other batches (or none): transfer links.
	for _, l := range lines {
		if _, ok := byTx[l.TransactionID]; !ok || l.Outcome != db.ImportCreated {
			continue
		}
		if err := p.inspectLink(ctx, q, l); err != nil {
			return undoPlan{}, err
		}
	}
	return p, nil
}

// dropMatchedLinks queues the matched lines: they only lose their link, and the entry each repeats is
// never touched.
func (p *undoPlan) dropMatchedLinks(lines []db.ImportLine) {
	for _, l := range lines {
		if l.Outcome == db.ImportMatched && l.TransactionID != 0 {
			p.lines = append(p.lines, l)
			p.Matched++
		}
	}
}

// inspectCreated counts what happened to a transaction the batch created.
func (p *undoPlan) inspectCreated(ctx context.Context, q db.Querier, id int64, byTx map[int64]db.ImportLine) error {
	t, err := db.GetTransaction(ctx, q, id)
	if err != nil {
		return err
	}
	splits, err := db.ListSplitDetails(ctx, q, id)
	if err != nil {
		return err
	}
	tags, err := db.ListSplitTagsOfTransaction(ctx, q, id)
	if err != nil {
		return err
	}
	l, ok := byTx[id]
	// A transfer the import itself made (the other account chosen in the review) is not a later
	// transfer; the other side moved to any other real account is.
	cp := l.AssignedCounterpartAccountID
	reconciled, transferred := false, false
	for _, s := range splits {
		if s.ReconcileState == "reconciled" {
			reconciled = true
		}
		if s.AccountID != p.batch.AccountID && isReal(s.AccountType) && s.AccountID != cp {
			transferred = true
		}
	}
	if reconciled {
		p.Reconciled++
	}
	if transferred {
		p.Transferred++
	}

	if !ok {
		// No line to compare with (not expected): any tag counts as a retagging.
		if len(tags) > 0 {
			p.Retagged++
		}
		return nil
	}
	// The tags the import itself gave the transaction (proposed by the rules or chosen in the
	// review, recorded in import_line_tags) are not a retagging; any other set of tags is.
	assigned, err := db.ImportLineTagIDs(ctx, q, l.ID)
	if err != nil {
		return err
	}
	current := make([]int64, 0, len(tags))
	for _, t := range tags {
		current = append(current, t.TagID)
	}
	current = uniqueIDs(current)
	sort.Slice(current, func(i, j int) bool { return current[i] < current[j] })
	if !sameIDs(current, assigned) {
		p.Retagged++
	}
	// The payee the import itself assigned (l.AssignedPayeeID, 0 when none) is not an edit; any
	// other payee, or the removal of that one, is.
	// A discount the import recorded for an installment plan, and a forecast it promoted, have the
	// plan's or the schedule's own Expenses account, not the root: that is not an edit.
	planID, no, err := db.TransactionPlan(ctx, q, id)
	if err != nil {
		return err
	}
	_, promoted := p.promoted[id]
	ownCounterpart := promoted || (planID != 0 && no == 0)
	edited := t.Date != l.Date || deref(t.Time) != l.Time || t.Description != l.Description ||
		derefID(t.PayeeID) != l.AssignedPayeeID || t.Notes != "" || t.Status != StatusPosted || len(splits) != 2
	if !edited {
		sameCurrency := false
		if cp != 0 {
			var err error
			if sameCurrency, err = sameAccountCurrency(ctx, q, p.batch.AccountID, cp); err != nil {
				return err
			}
		}
		if err := checkCreatedSplits(ctx, q, p.batch.AccountID, l, cp, sameCurrency, ownCounterpart, splits, &edited); err != nil {
			return err
		}
	}
	if edited {
		p.Edited++
	}
	return nil
}

// inspectLink decides how a line linked as a transfer is reverted.
func (p *undoPlan) inspectLink(ctx context.Context, q db.Querier, l db.ImportLine) error {
	p.lines = append(p.lines, l)
	link, recorded, err := db.GetImportLineLink(ctx, q, l.ID)
	if err != nil {
		return err
	}
	splits, err := db.ListSplitDetails(ctx, q, l.TransactionID)
	if err != nil {
		return err
	}
	moved := findMovedSplit(splits, p.batch.AccountID, l.Amount, link, recorded)
	if moved == nil || moved.Amount == nil || len(splits) != 2 {
		p.LinkChanged++
		return nil
	}
	if moved.ReconcileState == "reconciled" {
		p.Reconciled++
		return nil
	}

	back := link.PreviousAccountID
	if back != 0 {
		acc, err := db.GetAccount(ctx, q, back)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			back = 0
		case err != nil:
			return err
		case acc.Placeholder || (acc.Type != TypeIncome && acc.Type != TypeExpense):
			back = 0
		}
	}
	if back == 0 {
		rootType := TypeExpense
		if l.Amount < 0 {
			rootType = TypeIncome
		}
		if back, err = db.RootAccountID(ctx, q, rootType); err != nil {
			return err
		}
	}
	p.revert = append(p.revert, linkRevert{
		lineID: l.ID, splitID: moved.ID, amount: *moved.Amount, account: back, tags: link.PreviousTagIDs,
		txID: l.TransactionID, payee: link.PreviousPayeeID,
	})
	p.Unlink++
	return nil
}

// revertLink returns a linked transaction's moved split to its previous account and tags, and the
// transaction to its previous payee.
func revertLink(ctx context.Context, tx *sql.Tx, r linkRevert) error {
	if err := db.UpdateSplitAccountAmount(ctx, tx, r.splitID, r.account, r.amount, r.amount, true); err != nil {
		return err
	}
	tags, err := db.ExistingTagIDs(ctx, tx, r.tags)
	if err != nil {
		return err
	}
	// A tag moved into another tag's tree since the link could make two of one tree: the first
	// (lowest id) stays.
	meta, err := loadTagMeta(ctx, tx)
	if err != nil {
		return err
	}
	if err := db.ReplaceSplitTags(ctx, tx, r.splitID, firstPerTree(tags, meta)); err != nil {
		return err
	}
	return restorePayee(ctx, tx, r.txID, r.payee)
}

// restorePayee gives a transaction back the payee a link removed, keeping any the user gave it
// since.
func restorePayee(ctx context.Context, tx db.Tx, transactionID, payeeID int64) error {
	if payeeID == 0 {
		return nil
	}
	t, err := db.GetTransaction(ctx, tx, transactionID)
	if err != nil || t.PayeeID != nil {
		return err
	}
	return db.SetTransactionPayee(ctx, tx, transactionID, &payeeID)
}

func derefID(id *int64) int64 {
	if id == nil {
		return 0
	}
	return *id
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func sameAccountCurrency(ctx context.Context, q db.Querier, aID, bID int64) (bool, error) {
	a, err := db.GetAccount(ctx, q, aID)
	if err != nil {
		return false, err
	}
	b, err := db.GetAccount(ctx, q, bID)
	if err != nil {
		return false, err
	}
	return a.Currency == b.Currency, nil
}

func checkCreatedSplits(ctx context.Context, q db.Querier, batchAccountID int64, l db.ImportLine, cp int64, sameCurrency, ownCounterpart bool, splits []db.SplitDetailRow, edited *bool) error {
	rootType := TypeExpense
	if l.Amount > 0 {
		rootType = TypeIncome
	}
	root, err := db.RootAccountID(ctx, q, rootType)
	if err != nil {
		return err
	}
	for _, s := range splits {
		switch {
		case s.AccountID == batchAccountID:
			*edited = *edited || s.Quantity == nil || *s.Quantity != l.Amount
		case cp != 0 && s.AccountID == cp:
			*edited = *edited || s.Quantity == nil || (sameCurrency && *s.Quantity != -l.Amount)
		case isReal(s.AccountType):
		default:
			*edited = *edited || cp != 0 || (!ownCounterpart && s.AccountID != root)
		}
	}
	return nil
}

func findMovedSplit(splits []db.SplitDetailRow, batchAccountID, amount int64, link db.ImportLineLink, recorded bool) *db.SplitDetailRow {
	for i, s := range splits {
		onTarget := s.AccountID == batchAccountID && s.Quantity != nil && *s.Quantity == amount
		if onTarget && (!recorded || link.SplitID == 0 || s.ID == link.SplitID) {
			return &splits[i]
		}
	}
	return nil
}
