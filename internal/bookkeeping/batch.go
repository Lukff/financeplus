package bookkeeping

import (
	"context"
	"database/sql"
	"errors"
	"sort"

	"financeplus/internal/db"
	"financeplus/internal/errs"
)

// MaxBatchSize bounds the transactions of one batch call.
const MaxBatchSize = 50000

// maxListedIDs bounds the ids a batch error carries in its params; "count" always has the total.
const maxListedIDs = 50

// Domain errors of batch edits. The refusals that name transactions carry the params
// "transaction_ids" (up to 50 ids, in the order given) and "count" (how many in all).
//
// Policy: a batch is all-or-nothing. If any transaction cannot take the change, the whole call is
// refused and nothing is written; the error names every offending transaction (of the first kind
// of problem found) so the user can deselect them and try again. Nothing is silently skipped.
var (
	ErrBatchEmpty     = errs.New("batch_empty")
	ErrBatchTooLarge  = errs.New("batch_too_large")
	ErrBatchNoChanges = errs.New("batch_no_changes")
	// ErrBatchTagConflict: a tag is both added and removed.
	ErrBatchTagConflict      = errs.New("batch_tag_conflict")
	ErrDescriptionEmpty      = errs.New("description_empty")
	ErrBatchNotFound         = errs.New("batch_not_found")
	ErrBatchNotPosted        = errs.New("batch_not_posted")
	ErrBatchNotSimple        = errs.New("batch_not_simple")
	ErrBatchCounterpartType  = errs.New("batch_counterpart_type")
	ErrBatchTagsNotAvailable = errs.New("batch_tags_not_applicable")
	ErrBatchTagExclusive     = errs.New("batch_tag_exclusive")
	ErrBatchReconciled       = errs.New("batch_reconciled")
)

// CategoryChange sets the Category tag of the Income/Expenses split(s); TagID 0 clears it.
type CategoryChange struct{ TagID int64 }

// CounterpartChange moves the "other side" of simple (two-split) transactions, as seen from the
// register of RegisterAccountID, to AccountID. The new account must be of the same kind as the
// old counterpart (an expense account for an expense account, an income source for an income
// source, a real account for a real account), so tags stay valid.
type CounterpartChange struct {
	RegisterAccountID int64
	AccountID         int64
}

// BatchChanges are the edits of a batch; every field is optional (nil or empty leaves it alone).
type BatchChanges struct {
	// Category sets or (TagID 0) clears the Category tag on each Income/Expenses split.
	Category *CategoryChange
	// AddTagIDs and RemoveTagIDs change tags of other groups on the Income/Expenses splits.
	// Adding a tag to an exclusive group that already has another tag on the split is refused
	// (ErrBatchTagExclusive).
	AddTagIDs, RemoveTagIDs []int64
	Counterpart             *CounterpartChange
	Date                    *string // YYYY-MM-DD
	Description             *string // trimmed, must not be empty
	// Payee sets the payee (see PayeeRef); an empty reference clears it.
	Payee *PayeeRef
	// ConfirmReconciled allows changing the account of reconciled splits (their state goes back
	// to none). Without it ErrBatchReconciled is returned.
	ConfirmReconciled bool
}

func (c BatchChanges) empty() bool {
	return c.Category == nil && len(c.AddTagIDs) == 0 && len(c.RemoveTagIDs) == 0 &&
		c.Counterpart == nil && c.Date == nil && c.Description == nil && c.Payee == nil
}

func batchIDsErr(base *errs.Error, ids []int64) error {
	listed := ids
	if len(listed) > maxListedIDs {
		listed = listed[:maxListedIDs]
	}
	return base.With("transaction_ids", listed, "count", len(ids))
}

// uniqueIDs drops duplicates keeping the first occurrence.
func uniqueIDs(ids []int64) []int64 {
	seen := make(map[int64]bool, len(ids))
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

func checkBatchIDs(ids []int64) ([]int64, error) {
	ids = uniqueIDs(ids)
	if len(ids) == 0 {
		return nil, ErrBatchEmpty
	}
	if len(ids) > MaxBatchSize {
		return nil, ErrBatchTooLarge.With("max", MaxBatchSize, "count", len(ids))
	}
	return ids, nil
}

// batchContext is what the checks need to know about the selected transactions.
type batchContext struct {
	ids     []int64
	headers map[int64]db.TransactionRow
	splits  map[int64][]db.BatchSplit // by transaction
	tags    map[int64][]int64         // by split: tag ids
}

// loadBatch loads headers, splits and split tags of the transactions and refuses missing and
// non-posted ones.
func loadBatch(ctx context.Context, q db.Querier, ids []int64, withTags bool) (*batchContext, error) {
	bc := &batchContext{ids: ids, splits: map[int64][]db.BatchSplit{}, tags: map[int64][]int64{}}
	var err error
	if bc.headers, err = db.ListTransactionHeaders(ctx, q, ids); err != nil {
		return nil, err
	}
	var missing, notPosted []int64
	for _, id := range ids {
		h, ok := bc.headers[id]
		switch {
		case !ok:
			missing = append(missing, id)
		case h.Status != StatusPosted:
			notPosted = append(notPosted, id)
		}
	}
	if len(missing) > 0 {
		return nil, batchIDsErr(ErrBatchNotFound, missing)
	}
	if len(notPosted) > 0 {
		return nil, batchIDsErr(ErrBatchNotPosted, notPosted)
	}
	splits, err := db.ListBatchSplits(ctx, q, ids)
	if err != nil {
		return nil, err
	}
	for _, s := range splits {
		bc.splits[s.TransactionID] = append(bc.splits[s.TransactionID], s)
	}
	if withTags {
		rows, err := db.ListBatchSplitTags(ctx, q, ids)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			bc.tags[r.SplitID] = append(bc.tags[r.SplitID], r.TagID)
		}
	}
	return bc, nil
}

type tagMeta struct {
	group     int64
	exclusive bool
	category  bool
}

func loadTagMeta(ctx context.Context, q db.Querier) (map[int64]tagMeta, error) {
	tags, err := db.ListTags(ctx, q)
	if err != nil {
		return nil, err
	}
	groups, err := db.ListTagGroups(ctx, q)
	if err != nil {
		return nil, err
	}
	g := make(map[int64]db.TagGroup, len(groups))
	for _, x := range groups {
		g[x.ID] = x
	}
	out := make(map[int64]tagMeta, len(tags))
	for _, t := range tags {
		out[t.ID] = tagMeta{group: t.GroupID, exclusive: g[t.GroupID].Exclusive, category: g[t.GroupID].Kind == db.TagGroupCategory}
	}
	return out, nil
}

func isTaggable(accountType string) bool {
	return accountType == TypeIncome || accountType == TypeExpense
}

func counterpartClass(accountType string) string {
	if isTaggable(accountType) {
		return accountType
	}
	return "real"
}

// BatchUpdate applies the changes to every transaction in one database transaction: either all
// are updated or none is, and meta.change_counter goes up once. It returns the number of
// transactions processed.
//
// Validation covers the whole batch before anything is written: transactions must exist and be
// posted (forecast entries are refused); tags must exist, the category tag must be a Category
// tag and the added/removed ones must not, and no exclusive group may end up with two tags on a
// split; tags are applied to the Income/Expenses splits and a change that needs one is refused on
// transactions without it (a transfer, ErrBatchTagsNotAvailable); a counterpart change needs
// simple two-split transactions touching the register account (ErrBatchNotSimple), keeps the kind
// of the other account (ErrBatchCounterpartType), and moving a reconciled split needs
// ConfirmReconciled (ErrBatchReconciled). Closed and placeholder accounts are refused for new use.
// After writing, every touched transaction is checked to still balance.
func BatchUpdate(ctx context.Context, conn TxBeginner, ids []int64, ch BatchChanges) (int, error) {
	ids, err := checkBatchIDs(ids)
	if err != nil {
		return 0, err
	}
	if ch.empty() {
		return 0, ErrBatchNoChanges
	}
	var date, desc string
	if ch.Date != nil {
		date = *ch.Date
		if !validDate(date) {
			return 0, ErrInvalidDate.With("date", date)
		}
	}
	if ch.Description != nil {
		if desc = cleanPayeeName(*ch.Description); desc == "" {
			return 0, ErrDescriptionEmpty
		}
	}
	if ch.Counterpart != nil && ch.Counterpart.AccountID == ch.Counterpart.RegisterAccountID {
		return 0, ErrSameAccount.With("account_id", ch.Counterpart.AccountID)
	}

	err = inTx(ctx, conn, func(tx *sql.Tx) error {
		meta, err := loadTagMeta(ctx, tx)
		if err != nil {
			return err
		}
		if err := checkBatchTags(ch, meta); err != nil {
			return err
		}
		var newCounterpart db.Account
		if ch.Counterpart != nil {
			if newCounterpart, err = loadBatchAccount(ctx, tx, ch.Counterpart.AccountID); err != nil {
				return err
			}
			if newCounterpart.Placeholder {
				return ErrPlaceholderAccount.With("account_id", newCounterpart.ID)
			}
			if newCounterpart.Closed {
				return ErrAccountClosed.With("account_id", newCounterpart.ID)
			}
			if _, err := loadBatchAccount(ctx, tx, ch.Counterpart.RegisterAccountID); err != nil {
				return err
			}
		}
		bc, err := loadBatch(ctx, tx, ids, ch.Category != nil || len(ch.AddTagIDs) > 0 || len(ch.RemoveTagIDs) > 0)
		if err != nil {
			return err
		}

		type tagWrite struct {
			splitID int64
			rows    []db.SplitTagRow
		}
		type accountMove struct {
			splitID int64
			reset   bool
		}
		var (
			tagWrites                                 []tagWrite
			moves                                     []accountMove
			noTagSplit, exclusive, notSimple, badType []int64
			reconciled                                []int64
		)
		for _, id := range ids {
			splits := bc.splits[id]

			if ch.Category != nil || len(ch.AddTagIDs) > 0 || len(ch.RemoveTagIDs) > 0 {
				found := false
				for _, s := range splits {
					if !isTaggable(s.AccountType) {
						continue
					}
					found = true
					final, ok := applyTagChanges(bc.tags[s.ID], ch, meta)
					if !ok {
						exclusive = append(exclusive, id)
						break
					}
					if !sameIDs(bc.tags[s.ID], final) {
						rows := make([]db.SplitTagRow, len(final))
						for i, tagID := range final {
							m := meta[tagID]
							rows[i] = db.SplitTagRow{TagID: tagID, GroupID: m.group, Exclusive: m.exclusive}
						}
						tagWrites = append(tagWrites, tagWrite{s.ID, rows})
					}
				}
				if !found && ((ch.Category != nil && ch.Category.TagID != 0) || len(ch.AddTagIDs) > 0) {
					noTagSplit = append(noTagSplit, id)
				}
			}

			if ch.Counterpart != nil {
				var reg, other *db.BatchSplit
				if len(splits) == 2 {
					for i := range splits {
						if splits[i].AccountID == ch.Counterpart.RegisterAccountID && reg == nil {
							reg = &splits[i]
						} else {
							other = &splits[i]
						}
					}
				}
				if reg == nil || other == nil || other.AccountID == ch.Counterpart.RegisterAccountID {
					notSimple = append(notSimple, id)
				} else if counterpartClass(other.AccountType) != counterpartClass(newCounterpart.Type) {
					badType = append(badType, id)
				} else if other.AccountID != newCounterpart.ID {
					if other.ReconcileState == ReconcileReconciled {
						reconciled = append(reconciled, id)
					}
					moves = append(moves, accountMove{other.ID, other.ReconcileState != ReconcileNone})
				}
			}
		}
		for _, p := range []struct {
			base *errs.Error
			ids  []int64
		}{
			{ErrBatchTagsNotAvailable, noTagSplit}, {ErrBatchTagExclusive, exclusive},
			{ErrBatchNotSimple, notSimple}, {ErrBatchCounterpartType, badType},
		} {
			if len(p.ids) > 0 {
				return batchIDsErr(p.base, p.ids)
			}
		}
		if len(reconciled) > 0 && !ch.ConfirmReconciled {
			return batchIDsErr(ErrBatchReconciled, reconciled)
		}

		var payeeID *int64
		if ch.Payee != nil {
			if payeeID, err = resolvePayee(ctx, tx, *ch.Payee); err != nil {
				return err
			}
		}
		for _, id := range ids {
			if ch.Date != nil || ch.Description != nil {
				h := bc.headers[id]
				if ch.Date != nil {
					h.Date = date
				}
				if ch.Description != nil {
					h.Description = desc
				}
				if err := db.UpdateTransactionHeader(ctx, tx, id, h); err != nil {
					return err
				}
			}
			if ch.Payee != nil {
				if err := db.SetTransactionPayee(ctx, tx, id, payeeID); err != nil {
					return err
				}
			}
		}
		for _, m := range moves {
			if err := db.SetSplitAccount(ctx, tx, m.splitID, newCounterpart.ID, m.reset); err != nil {
				return err
			}
		}
		for _, w := range tagWrites {
			if err := db.ReplaceSplitTags(ctx, tx, w.splitID, w.rows); err != nil {
				return err
			}
		}
		bad, err := db.UnbalancedAmong(ctx, tx, ids)
		if err != nil {
			return err
		}
		if len(bad) > 0 {
			return batchIDsErr(ErrUnbalanced, bad)
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return len(ids), nil
}

func loadBatchAccount(ctx context.Context, q db.Querier, id int64) (db.Account, error) {
	a, err := db.GetAccount(ctx, q, id)
	if errors.Is(err, sql.ErrNoRows) {
		return db.Account{}, ErrAccountNotFound.With("account_id", id)
	}
	return a, err
}

// checkBatchTags validates the tag part of the changes against the existing tags.
func checkBatchTags(ch BatchChanges, meta map[int64]tagMeta) error {
	if ch.Category != nil && ch.Category.TagID != 0 {
		m, ok := meta[ch.Category.TagID]
		if !ok {
			return tagNotFound(ch.Category.TagID)
		}
		if !m.category {
			return ErrTagNotCategory.With("tag_id", ch.Category.TagID)
		}
	}
	adding := map[int64]bool{}
	perGroup := map[int64]int{}
	for _, id := range ch.AddTagIDs {
		m, ok := meta[id]
		if !ok {
			return tagNotFound(id)
		}
		if m.category {
			return ErrTagIsCategory.With("tag_id", id)
		}
		if !adding[id] {
			adding[id] = true
			if perGroup[m.group]++; m.exclusive && perGroup[m.group] > 1 {
				return ErrTagExclusive.With("group_id", m.group, "tag_id", id)
			}
		}
	}
	for _, id := range ch.RemoveTagIDs {
		m, ok := meta[id]
		if !ok {
			return tagNotFound(id)
		}
		if m.category {
			return ErrTagIsCategory.With("tag_id", id)
		}
		if adding[id] {
			return ErrBatchTagConflict.With("tag_id", id)
		}
	}
	return nil
}

// applyTagChanges returns the split's tag ids after the changes, sorted. ok is false when an
// exclusive group would end up with two tags.
func applyTagChanges(current []int64, ch BatchChanges, meta map[int64]tagMeta) ([]int64, bool) {
	set := map[int64]bool{}
	for _, id := range current {
		set[id] = true
	}
	if ch.Category != nil {
		for id := range set {
			if meta[id].category {
				delete(set, id)
			}
		}
		if ch.Category.TagID != 0 {
			set[ch.Category.TagID] = true
		}
	}
	for _, id := range ch.RemoveTagIDs {
		delete(set, id)
	}
	for _, id := range ch.AddTagIDs {
		set[id] = true
	}
	out := make([]int64, 0, len(set))
	perGroup := map[int64]int{}
	for id := range set {
		out = append(out, id)
		if m := meta[id]; m.exclusive {
			if perGroup[m.group]++; perGroup[m.group] > 1 {
				return nil, false
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out, true
}

// sameIDs compares two sorted id lists.
func sameIDs(a, b []int64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// BatchDelete removes the transactions and their splits in one database transaction (all or
// none), bumping meta.change_counter once. Missing or forecast transactions are refused, and
// transactions with reconciled splits need confirmReconciled (ErrBatchReconciled). It returns the
// number of transactions deleted.
func BatchDelete(ctx context.Context, conn TxBeginner, ids []int64, confirmReconciled bool) (int, error) {
	ids, err := checkBatchIDs(ids)
	if err != nil {
		return 0, err
	}
	err = inTx(ctx, conn, func(tx *sql.Tx) error {
		bc, err := loadBatch(ctx, tx, ids, false)
		if err != nil {
			return err
		}
		var reconciled []int64
		for _, id := range ids {
			for _, s := range bc.splits[id] {
				if s.ReconcileState == ReconcileReconciled {
					reconciled = append(reconciled, id)
					break
				}
			}
		}
		if len(reconciled) > 0 && !confirmReconciled {
			return batchIDsErr(ErrBatchReconciled, reconciled)
		}
		for _, id := range ids {
			ok, err := db.DeleteTransaction(ctx, tx, id)
			if err != nil {
				return err
			}
			if !ok {
				return batchIDsErr(ErrBatchNotFound, []int64{id})
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return len(ids), nil
}

// BatchSummary describes a set of selected transactions as seen from one account's register.
type BatchSummary struct {
	// Count is the number of selected posted transactions that touch the account.
	Count int
	// Missing is the number of selected ids that are not in that register (deleted, forecast or
	// belonging to other accounts).
	Missing int
	// Total is the net effect on the account in natural terms (same sign as the register's
	// Amount column): money in is positive for an asset, debt added is positive for a liability.
	Total int64
}

// SummarizeSelection counts the transactions and adds up their natural amounts in the account.
func SummarizeSelection(ctx context.Context, q db.Querier, accountID int64, ids []int64) (BatchSummary, error) {
	acc, err := loadBatchAccount(ctx, q, accountID)
	if err != nil {
		return BatchSummary{}, err
	}
	ids = uniqueIDs(ids)
	nets, err := db.NetAmounts(ctx, q, accountID, ids)
	if err != nil {
		return BatchSummary{}, err
	}
	var raw int64
	for _, v := range nets {
		raw += v
	}
	return BatchSummary{Count: len(nets), Missing: len(ids) - len(nets), Total: natural(acc.Type, raw)}, nil
}

// RegisterSelection is every transaction matching a register filter: the ids (newest first, the
// register's order) and their natural total. It backs "select all filtered" for lists that load
// only a window of rows.
type RegisterSelection struct {
	TransactionIDs []int64
	Total          int64
}

// SelectRegister returns all ids and the natural total of the rows matching the filter.
func SelectRegister(ctx context.Context, q db.Querier, accountID int64, f db.RegisterFilter) (RegisterSelection, error) {
	acc, err := loadBatchAccount(ctx, q, accountID)
	if err != nil {
		return RegisterSelection{}, err
	}
	rows, err := db.ListRegisterAmounts(ctx, q, accountID, f)
	if err != nil {
		return RegisterSelection{}, err
	}
	sel := RegisterSelection{TransactionIDs: make([]int64, len(rows))}
	var raw int64
	for i, r := range rows {
		sel.TransactionIDs[i] = r.TransactionID
		raw += r.Amount
	}
	sel.Total = natural(acc.Type, raw)
	return sel, nil
}
