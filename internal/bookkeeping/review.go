package bookkeeping

import (
	"context"
	"database/sql"

	"financeplus/internal/categorize"
	"financeplus/internal/db"
	"financeplus/internal/errs"
)

// ErrReviewNoTags: an assignment of the to-review list with no tag (param transaction_id).
var ErrReviewNoTags = errs.New("review_no_tags")

// The to-review list (M2-S9, M2-S11): posted transactions with an Income/Expenses split that has
// no tags at all, newest first. It is the same query as the register's "Sem tags" filter and the
// Home count; forecast entries never appear.
//
// Each item may carry a suggested tag, from one of two places:
//
//  1. The suggestion the import recorded for the line that created the transaction
//     (import_lines.suggested_tag_id). Only a low-confidence one is offered: a high one was
//     pre-filled in the import review, so if the transaction is still untagged the user
//     cleared it on purpose and it is not offered again. Having a recorded suggestion at all
//     (high or low) settles the question: the history is not consulted for that item.
//  2. Otherwise (a manual entry, a line imported before there was anything to suggest, or a
//     suggestion whose tag was deleted) the same rules and history are run live over the
//     transaction as it is now (Categorizer.Categorize), once per call for the whole page.
//
// Both can be accepted with one click; accepting goes through SetTags.

// ReviewSuggestion is the tag offered for a to-review item.
type ReviewSuggestion struct {
	TagID      int64
	Source     categorize.SuggestionSource
	Confidence categorize.Confidence
	// Support and Total say how much history is behind it (live suggestions only).
	Support, Total int
	// Recorded is true for the suggestion the import stored, false for a live one.
	Recorded bool
}

// ReviewItem is one transaction of the to-review list.
type ReviewItem struct {
	db.ReviewRow
	// Suggestion is nil when there is nothing to offer.
	Suggestion *ReviewSuggestion
}

// ReviewPage is a page of the list and the number of transactions matching the filter.
type ReviewPage struct {
	Items []ReviewItem
	Total int
}

// ReviewList returns one page of the to-review list. texts gives the cleaned name of a description
// for the live suggestions (see Texts); nil reads descriptions as they are.
func ReviewList(ctx context.Context, q db.Querier, f db.ReviewFilter, limit, offset int, texts Texts) (ReviewPage, error) {
	rows, total, err := db.ListToReview(ctx, q, f, limit, offset)
	if err != nil {
		return ReviewPage{}, err
	}
	page := ReviewPage{Total: total, Items: make([]ReviewItem, len(rows))}
	needLive := false
	for i, r := range rows {
		page.Items[i] = ReviewItem{ReviewRow: r}
		if r.SuggestedTagID == 0 {
			needLive = true
			continue
		}
		if r.SuggestionConfidence == string(categorize.ConfidenceLow) {
			page.Items[i].Suggestion = &ReviewSuggestion{
				TagID: r.SuggestedTagID, Source: categorize.SuggestionSource(r.SuggestionSource),
				Confidence: categorize.ConfidenceLow, Recorded: true,
			}
		}
	}
	if !needLive {
		return page, nil
	}
	cat, err := LoadCategorizer(ctx, q, texts)
	if err != nil {
		return ReviewPage{}, err
	}
	for i, r := range rows {
		if r.SuggestedTagID != 0 {
			continue
		}
		l := categorize.Line{Description: r.Description, PayeeID: r.PayeeID, Amount: r.Amount, AccountID: r.AccountID}
		if texts != nil {
			l.Texts = texts(r.Description)
		}
		if _, s := cat.Categorize(l); !s.Empty() {
			page.Items[i].Suggestion = &ReviewSuggestion{
				TagID: s.TagID, Source: s.Source, Confidence: s.Confidence, Support: s.Support, Total: s.Total,
			}
		}
	}
	return page, nil
}

// ReviewIDs returns the ids of every transaction matching the filter, newest first.
func ReviewIDs(ctx context.Context, q db.Querier, f db.ReviewFilter) ([]int64, error) {
	return db.ListToReviewIDs(ctx, q, f)
}

// ReviewCount is the number of transactions in the to-review list.
func ReviewCount(ctx context.Context, q db.Querier) (int, error) {
	_, total, err := db.ListToReview(ctx, q, db.ReviewFilter{}, 1, 0)
	return total, err
}

// TagAssignment gives one transaction of the to-review list its tags.
type TagAssignment struct {
	TransactionID int64
	// TagIDs are one or more tags, at most one per tree.
	TagIDs []int64
}

// SetTags gives each transaction its tags in one database transaction (all or none), bumping
// meta.change_counter once. The tags go on every Income/Expenses split of the transaction that has
// no tags yet; a split that already has some is left alone, and so is a transaction that was
// tagged meanwhile. Unknown or non-posted transactions, an assignment without tags
// (ErrReviewNoTags), unknown tags and two tags of one tree (ErrTagSameTree) are refused before
// anything is written. A transaction assigned twice takes the last assignment. It returns the
// number of transactions changed.
func SetTags(ctx context.Context, conn TxBeginner, as []TagAssignment) (int, error) {
	tagsOf := map[int64][]int64{}
	var ids []int64
	for _, a := range as {
		if _, seen := tagsOf[a.TransactionID]; !seen {
			ids = append(ids, a.TransactionID)
		}
		tagsOf[a.TransactionID] = a.TagIDs
	}
	ids, err := checkBatchIDs(ids)
	if err != nil {
		return 0, err
	}
	changed := 0
	err = inTx(ctx, conn, func(tx *sql.Tx) error {
		meta, err := loadTagMeta(ctx, tx)
		if err != nil {
			return err
		}
		for _, id := range ids {
			if len(tagsOf[id]) == 0 {
				return ErrReviewNoTags.With("transaction_id", id)
			}
			clean, err := checkTagSet(tagsOf[id], meta)
			if err != nil {
				return err
			}
			tagsOf[id] = clean
		}
		bc, err := loadBatch(ctx, tx, ids, true)
		if err != nil {
			return err
		}
		for _, id := range ids {
			touched := false
			for _, s := range bc.splits[id] {
				if !isTaggable(s.AccountType) || s.Amount == nil || len(bc.tags[s.ID]) > 0 {
					continue
				}
				if err := db.ReplaceSplitTags(ctx, tx, s.ID, tagsOf[id]); err != nil {
					return err
				}
				touched = true
			}
			if touched {
				changed++
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return changed, nil
}
