package reports

import (
	"context"

	"financeplus/internal/db"
	"financeplus/internal/errs"
)

// The bounds of a tag comparison.
const (
	CompareMinTags = 2
	CompareMaxTags = 8
)

// ErrCompareTagsCount: the comparison needs between 2 and 8 distinct tags. Params: min, max,
// count (how many distinct tags were given).
var ErrCompareTagsCount = errs.New("report_compare_tags_count")

// CompareSeries is one compared tag (with all its descendants) over the months of a TagComparison.
// Amounts is aligned with TagComparison.Months and zero-filled.
type CompareSeries struct {
	TagID   int64   `json:"tagId"`
	Name    string  `json:"name"`
	Hidden  bool    `json:"hidden"`
	Amounts []int64 `json:"amounts"`
	Total   int64   `json:"total"`
	Count   int     `json:"count"`
}

// ComparePair is what two compared tags have in common: the splits under both. Nested says one of
// the two tags is an ancestor of the other, so one contains the other (Both then equals the
// smaller figure).
type ComparePair struct {
	TagA      int64 `json:"tagA"`
	TagB      int64 `json:"tagB"`
	Both      int64 `json:"both"`
	BothCount int   `json:"bothCount"`
	Nested    bool  `json:"nested"`
}

// TagComparison puts 2 to 8 tags side by side.
//
//   - Months: every month from the one of From to the one of To, in order.
//   - Series: one per chosen tag, in the order given (duplicates dropped); each tag counts with its
//     descendants, like in SpendingByTag.
//   - Pairs: every pair of chosen tags (i before j in Series order), also those with nothing in
//     common (Both 0), computed with the semantics of OverlapBetween.
//   - Total/Count: the DISTINCT total of the selection, each split once. It is at most the sum of
//     the series and at least the largest single series.
//
// The tag filter of the Filter is ignored (the selection replaces it); dates and accounts apply.
type TagComparison struct {
	Months []string        `json:"months"`
	Series []CompareSeries `json:"series"`
	Pairs  []ComparePair   `json:"pairs"`
	Total  int64           `json:"total"`
	Count  int             `json:"count"`
}

// SpendingByTags compares tagIDs (2 to 8 distinct) over the filter, in three grouped queries
// however many tags are chosen.
func SpendingByTags(ctx context.Context, q db.Querier, f Filter, kind Kind, tagIDs []int64) (TagComparison, error) {
	if err := checkKind(kind); err != nil {
		return TagComparison{}, err
	}
	ids := dedupe(tagIDs)
	if len(ids) < CompareMinTags || len(ids) > CompareMaxTags {
		return TagComparison{}, ErrCompareTagsCount.With("min", CompareMinTags, "max", CompareMaxTags, "count", len(ids))
	}
	f.TagIDs, f.IncludeUntagged = nil, false
	if err := f.Validate(ctx, q); err != nil {
		return TagComparison{}, err
	}
	tags, err := db.ListTags(ctx, q)
	if err != nil {
		return TagComparison{}, err
	}
	index := make(map[int64]db.Tag, len(tags))
	for _, t := range tags {
		index[t.ID] = t
	}
	for _, id := range ids {
		if _, ok := index[id]; !ok {
			return TagComparison{}, ErrUnknownTag.With("tag_id", id)
		}
	}
	rows, pairRows, total, count, err := db.ReportCompareTags(ctx, q, f.scope(kind), ids)
	if err != nil {
		return TagComparison{}, err
	}

	months := monthsBetween(f.From, f.To)
	pos := make(map[string]int, len(months))
	for i, m := range months {
		pos[m] = i
	}
	out := TagComparison{Months: months, Series: make([]CompareSeries, len(ids)), Pairs: []ComparePair{}, Total: total, Count: count}
	at := make(map[int64]int, len(ids))
	for i, id := range ids {
		t := index[id]
		out.Series[i] = CompareSeries{TagID: id, Name: t.Name, Hidden: t.Hidden, Amounts: make([]int64, len(months))}
		at[id] = i
	}
	for _, r := range rows {
		s := &out.Series[at[r.TagID]]
		s.Amounts[pos[r.Month]] += r.Amount
		s.Total += r.Amount
		s.Count += r.Count
	}
	type key struct{ a, b int64 }
	shared := make(map[key]db.ReportPairRow, len(pairRows))
	for _, r := range pairRows {
		shared[key{r.TagA, r.TagB}] = r
	}
	isAncestor := func(anc, id int64) bool {
		for t, hops := index[id], 0; t.ParentID != nil && hops <= len(index); hops++ {
			if *t.ParentID == anc {
				return true
			}
			t = index[*t.ParentID]
		}
		return false
	}
	for i, a := range ids {
		for _, b := range ids[i+1:] {
			lo, hi := a, b
			if lo > hi {
				lo, hi = hi, lo
			}
			r := shared[key{lo, hi}]
			out.Pairs = append(out.Pairs, ComparePair{TagA: a, TagB: b, Both: r.Amount, BothCount: r.Count,
				Nested: isAncestor(a, b) || isAncestor(b, a)})
		}
	}
	return out, nil
}
