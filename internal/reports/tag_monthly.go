package reports

import (
	"context"
	"sort"
	"strings"

	"financeplus/internal/db"
)

// TagSeries is one tag (or bucket) over the months of a TagMonthly. Amounts is aligned with
// TagMonthly.Months and zero-filled; Total and Count add the whole period up.
type TagSeries struct {
	TagID       int64   `json:"tagId"`
	Name        string  `json:"name"`
	Hidden      bool    `json:"hidden"`
	HasChildren bool    `json:"hasChildren"`
	Amounts     []int64 `json:"amounts"`
	Total       int64   `json:"total"`
	Count       int     `json:"count"`
}

// TagMonthly is SpendingByTag spread over the calendar months of the filter, for a stacked chart of
// one level of the trees.
//
//   - Months: every month from the one of From to the one of To, in order.
//   - Series: the same children as TagBreakdown.Rows (same order, same figures per tag, each with
//     its descendants), month by month.
//   - Direct / Untagged: as in TagBreakdown (the parent's own splits; at the top, the splits with
//     no tag), month by month. Zero value (no amounts) when they do not apply.
//   - Totals: the node's figure per month (at the top: every split matching the filter, each once).
//
// The months of each series add up to the matching TagBreakdown figure for the same filter.
type TagMonthly struct {
	ParentID int64       `json:"parentId"`
	Months   []string    `json:"months"`
	Series   []TagSeries `json:"series"`
	Direct   TagSeries   `json:"direct"`
	Untagged TagSeries   `json:"untagged"`
	Totals   []int64     `json:"totals"`
	Total    int64       `json:"total"`
	Count    int         `json:"count"`
}

// SpendingByTagMonthly adds up the filter by tag at one level of the trees, per calendar month: one
// grouped query for the tags and months, plus the distinct monthly totals at the top.
func SpendingByTagMonthly(ctx context.Context, q db.Querier, f Filter, kind Kind, g Grouping) (TagMonthly, error) {
	if err := checkKind(kind); err != nil {
		return TagMonthly{}, err
	}
	if err := f.Validate(ctx, q); err != nil {
		return TagMonthly{}, err
	}
	tags, err := db.ListTags(ctx, q)
	if err != nil {
		return TagMonthly{}, err
	}
	index := make(map[int64]db.Tag, len(tags))
	children := map[int64][]int64{}
	for _, t := range tags {
		index[t.ID] = t
		var p int64
		if t.ParentID != nil {
			p = *t.ParentID
		}
		children[p] = append(children[p], t.ID)
	}
	if g.ParentID != 0 {
		if _, ok := index[g.ParentID]; !ok {
			return TagMonthly{}, ErrUnknownTag.With("tag_id", g.ParentID)
		}
	}
	scope := f.scope(kind)
	rows, err := db.ReportByTagMonthly(ctx, q, scope)
	if err != nil {
		return TagMonthly{}, err
	}
	months := monthsBetween(f.From, f.To)
	pos := make(map[string]int, len(months))
	for i, m := range months {
		pos[m] = i
	}
	type cell struct {
		amounts []int64
		count   int
	}
	own := map[int64]*cell{}
	for _, r := range rows {
		i, ok := pos[r.Month]
		if !ok {
			continue
		}
		c := own[r.TagID]
		if c == nil {
			c = &cell{amounts: make([]int64, len(months))}
			own[r.TagID] = c
		}
		c.amounts[i] += r.Amount
		c.count += r.Count
	}
	// subtree rolls a tag and its descendants up, month by month (a split has at most one tag per
	// tree, so nothing is counted twice).
	var subtree func(id int64) cell
	subtree = func(id int64) cell {
		out := cell{amounts: make([]int64, len(months))}
		if c := own[id]; c != nil {
			copy(out.amounts, c.amounts)
			out.count = c.count
		}
		for _, ch := range children[id] {
			k := subtree(ch)
			for i, a := range k.amounts {
				out.amounts[i] += a
			}
			out.count += k.count
		}
		return out
	}
	series := func(id int64, c cell) TagSeries {
		s := TagSeries{TagID: id, Amounts: c.amounts, Count: c.count}
		if s.Amounts == nil {
			s.Amounts = make([]int64, len(months))
		}
		for _, a := range s.Amounts {
			s.Total += a
		}
		if t, ok := index[id]; ok {
			s.Name, s.Hidden, s.HasChildren = t.Name, t.Hidden, len(children[id]) > 0
		}
		return s
	}
	out := TagMonthly{ParentID: g.ParentID, Months: months, Series: []TagSeries{}}
	for _, id := range children[g.ParentID] {
		c := subtree(id)
		if c.count == 0 {
			continue
		}
		out.Series = append(out.Series, series(id, c))
	}
	sort.SliceStable(out.Series, func(i, j int) bool {
		a, b := out.Series[i], out.Series[j]
		if a.Total != b.Total {
			return a.Total > b.Total
		}
		if la, lb := strings.ToLower(a.Name), strings.ToLower(b.Name); la != lb {
			return la < lb
		}
		return a.TagID < b.TagID
	})
	if g.ParentID == 0 {
		// The distinct total per month cannot be rebuilt from per-tag rows (a split in two trees
		// would count twice), so it has its own grouped query.
		monthly, err := db.ReportMonthly(ctx, q, scope)
		if err != nil {
			return TagMonthly{}, err
		}
		out.Totals = make([]int64, len(months))
		for _, r := range monthly {
			if i, ok := pos[r.Month]; ok {
				out.Totals[i] += r.Amount
				out.Total += r.Amount
				out.Count += r.Count
			}
		}
		if c := own[0]; c != nil {
			out.Untagged = series(0, *c)
		} else {
			out.Untagged = series(0, cell{})
		}
		out.Direct = series(0, cell{})
		return out, nil
	}
	total := subtree(g.ParentID)
	out.Totals = total.amounts
	out.Count = total.count
	for _, a := range total.amounts {
		out.Total += a
	}
	d := cell{}
	if c := own[g.ParentID]; c != nil {
		d = *c
	}
	out.Direct = series(g.ParentID, d)
	out.Untagged = series(0, cell{})
	return out, nil
}
