// Package reports computes the figures behind the report screens. It is read-only (never writes
// and never touches meta.change_counter); the SQL lives in internal/db.
//
// Shared semantics (the contract the screens rely on):
//
//   - Only posted transactions count. Forecast entries never do.
//   - Spending is the sum of splits on Expenses accounts in natural sign: a refund (a credit on
//     Expenses) reduces the figure and a month can come out negative. Income is the same over
//     Income accounts, with the sign flipped so earnings are positive. Transfers have no
//     Income/Expenses split, so they never count. Each installment is its own transaction and
//     counts on its own date.
//   - A month is the calendar month of the transaction date string (YYYY-MM); no time zone.
//   - Tag filter: a transaction split matches when it carries any of the chosen tags or any
//     descendant of one (ancestor plus descendant selected together do not double count: a split
//     is counted once). Hidden tags count like any other. IncludeUntagged adds the splits with no
//     tag at all; with IncludeUntagged and no TagIDs only untagged splits match. With neither,
//     the tag filter is off.
//   - A split carries at most one tag per tree, so rolling per-tag figures up a tree never counts
//     a split twice inside that tree. A split tagged in two trees appears in both trees' figures
//     (so per-tag rows can add up to more than the total) but only once in any total.
//   - Account filter: AccountIDs are real accounts (asset or liability). A transaction matches
//     when it has a split on one of them or on one of their descendants (so a card purchase
//     matches the card). The counted split is still the Income/Expenses one.
package reports

import (
	"context"
	"sort"
	"strings"
	"time"

	"financeplus/internal/dates"
	"financeplus/internal/db"
	"financeplus/internal/errs"
)

var (
	// ErrRangeInvalid: From or To is not a YYYY-MM-DD date, or From is after To. Params: from, to.
	ErrRangeInvalid = errs.New("report_range_invalid")
	// ErrUnknownTag: a tag in the filter (or the grouping parent, or an overlap tag) does not
	// exist. Params: tag_id.
	ErrUnknownTag = errs.New("report_filter_unknown_tag")
	// ErrUnknownKind: kind is neither "expense" nor "income". Params: kind.
	ErrUnknownKind = errs.New("report_kind_unknown")
	// ErrUnknownAccount: an account in the filter does not exist or is not a real (asset or
	// liability) account. Params: account_id.
	ErrUnknownAccount = errs.New("report_filter_unknown_account")
)

type Kind string

const (
	KindExpense Kind = "expense"
	KindIncome  Kind = "income"
)

// Filter narrows a report. See the package comment for the exact semantics.
type Filter struct {
	From, To        string  // inclusive, YYYY-MM-DD
	TagIDs          []int64 // any of, each with its descendants
	AccountIDs      []int64 // real accounts (asset/liability)
	IncludeUntagged bool
}

const dateLayout = "2006-01-02"

func checkKind(k Kind) error {
	if k != KindExpense && k != KindIncome {
		return ErrUnknownKind.With("kind", string(k))
	}
	return nil
}

func (f Filter) Validate(ctx context.Context, q db.Querier) error {
	if !dates.Valid(f.From) || !dates.Valid(f.To) || f.From > f.To {
		return ErrRangeInvalid.With("from", f.From, "to", f.To)
	}
	tags, err := db.ReportExistingTagIDs(ctx, q, f.TagIDs)
	if err != nil {
		return err
	}
	for _, id := range f.TagIDs {
		if !tags[id] {
			return ErrUnknownTag.With("tag_id", id)
		}
	}
	accs, err := db.AccountTypes(ctx, q, f.AccountIDs)
	if err != nil {
		return err
	}
	for _, id := range f.AccountIDs {
		if typ := accs[id]; typ != "asset" && typ != "liability" {
			return ErrUnknownAccount.With("account_id", id)
		}
	}
	return nil
}

func (f Filter) scope(kind Kind) db.ReportScope {
	s := db.ReportScope{From: f.From, To: f.To, AccountType: "expense", Sign: 1,
		TagIDs: dedupe(f.TagIDs), AccountIDs: dedupe(f.AccountIDs), IncludeUntagged: f.IncludeUntagged}
	if kind == KindIncome {
		s.AccountType, s.Sign = "income", -1
	}
	return s
}

func dedupe(ids []int64) []int64 {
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

type MonthAmount struct {
	Month  string `json:"month"` // YYYY-MM
	Amount int64  `json:"amount"`
	Count  int    `json:"count"`
}

// Monthly is a report by month. Months holds every calendar month from the one of From to the one
// of To, zero-filled, in order.
type Monthly struct {
	Months []MonthAmount `json:"months"`
	Total  int64         `json:"total"`
	Count  int           `json:"count"`
}

func SpendingByMonth(ctx context.Context, q db.Querier, f Filter, kind Kind) (Monthly, error) {
	if err := checkKind(kind); err != nil {
		return Monthly{}, err
	}
	if err := f.Validate(ctx, q); err != nil {
		return Monthly{}, err
	}
	rows, err := db.ReportMonthly(ctx, q, f.scope(kind))
	if err != nil {
		return Monthly{}, err
	}
	byMonth := make(map[string]db.ReportMonthRow, len(rows))
	for _, r := range rows {
		byMonth[r.Month] = r
	}
	out := Monthly{Months: []MonthAmount{}}
	for _, m := range monthsBetween(f.From, f.To) {
		r := byMonth[m]
		out.Months = append(out.Months, MonthAmount{Month: m, Amount: r.Amount, Count: r.Count})
		out.Total += r.Amount
		out.Count += r.Count
	}
	return out, nil
}

// Precondition: from and to are valid YYYY-MM-DD dates.
func monthsBetween(from, to string) []string {
	d, _ := time.Parse(dateLayout, from[:8]+"01")
	end, _ := time.Parse(dateLayout, to[:8]+"01")
	var out []string
	for !d.After(end) {
		out = append(out, d.Format("2006-01"))
		d = d.AddDate(0, 1, 0)
	}
	return out
}

// Grouping says where in the tag trees a breakdown sits: ParentID 0 is the top (the roots of all
// trees); a tag id breaks that tag down into its children.
type Grouping struct {
	ParentID int64 `json:"parentId"`
}

// TagRow is the figure of one tag with all its descendants (Direct: only the splits carrying
// exactly this tag).
type TagRow struct {
	TagID  int64  `json:"tagId"`
	Name   string `json:"name"`
	Hidden bool   `json:"hidden"`
	// HasChildren says whether the tag has child tags, so a screen can offer the drill-down
	// (GroupingBy that tag) whether or not the children have figures in this filter.
	HasChildren bool  `json:"hasChildren"`
	Amount      int64 `json:"amount"`
	Count       int   `json:"count"`
}

// TagBreakdown is the spending split by the tags at one level.
//
//   - Rows: the children of the grouping parent (the roots when ParentID is 0) that have splits
//     under the filter, biggest first. A row's figure includes its descendants.
//   - Direct: the splits carrying exactly the parent tag, i.e. "on the node itself" (TagID is the
//     parent; zero value at the top).
//   - Untagged: at the top only, the splits with no tag at all (TagID 0; zero value elsewhere).
//   - Total/Count: the figure of everything under the node (at the top: every split matching the
//     filter, each once). Within one tree Direct plus Rows add up to Total; across trees rows can
//     add up to more (see the package comment).
//   - Shared: at the top only, what each pair of rows has in common (pairs with nothing in common
//     are absent; refunds can bring a pair to zero or below).
//
// The drill-down in the UI is this call repeated with Grouping{ParentID: row.TagID}.
type TagBreakdown struct {
	ParentID int64    `json:"parentId"`
	Rows     []TagRow `json:"rows"`
	Direct   TagRow   `json:"direct"`
	Untagged TagRow   `json:"untagged"`
	Total    int64    `json:"total"`
	Count    int      `json:"count"`
	Shared   []Shared `json:"shared"`
}

// Shared is what the rows of two trees have in common, each split counted once.
type Shared struct {
	TagA   int64 `json:"tagA"`
	TagB   int64 `json:"tagB"`
	Amount int64 `json:"amount"`
}

func SpendingByTag(ctx context.Context, q db.Querier, f Filter, kind Kind, g Grouping) (TagBreakdown, error) {
	if err := checkKind(kind); err != nil {
		return TagBreakdown{}, err
	}
	if err := f.Validate(ctx, q); err != nil {
		return TagBreakdown{}, err
	}
	tags, err := db.ListTags(ctx, q)
	if err != nil {
		return TagBreakdown{}, err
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
			return TagBreakdown{}, ErrUnknownTag.With("tag_id", g.ParentID)
		}
	}
	scope := f.scope(kind)
	direct, err := db.ReportByTag(ctx, q, scope)
	if err != nil {
		return TagBreakdown{}, err
	}
	own := make(map[int64]db.ReportTagRow, len(direct))
	for _, r := range direct {
		own[r.TagID] = r
	}
	// subtree rolls a tag and its descendants up. Safe from double counting because a split has
	// at most one tag per tree.
	var subtree func(id int64) (int64, int)
	subtree = func(id int64) (int64, int) {
		r := own[id]
		amt, n := r.Amount, r.Count
		for _, c := range children[id] {
			a, k := subtree(c)
			amt, n = amt+a, n+k
		}
		return amt, n
	}
	out := TagBreakdown{ParentID: g.ParentID, Rows: []TagRow{}, Shared: []Shared{}}
	for _, id := range children[g.ParentID] {
		amt, n := subtree(id)
		if n == 0 {
			continue
		}
		t := index[id]
		out.Rows = append(out.Rows, TagRow{TagID: id, Name: t.Name, Hidden: t.Hidden,
			HasChildren: len(children[id]) > 0, Amount: amt, Count: n})
	}
	sort.SliceStable(out.Rows, func(i, j int) bool {
		a, b := out.Rows[i], out.Rows[j]
		if a.Amount != b.Amount {
			return a.Amount > b.Amount
		}
		if la, lb := strings.ToLower(a.Name), strings.ToLower(b.Name); la != lb {
			return la < lb
		}
		return a.TagID < b.TagID
	})
	if g.ParentID == 0 {
		if out.Total, out.Count, err = db.ReportTotal(ctx, q, scope, false); err != nil {
			return TagBreakdown{}, err
		}
		amt, n, err := db.ReportTotal(ctx, q, scope, true)
		if err != nil {
			return TagBreakdown{}, err
		}
		out.Untagged = TagRow{Amount: amt, Count: n}
		shared, err := db.ReportSharedByRoots(ctx, q, scope)
		if err != nil {
			return TagBreakdown{}, err
		}
		for _, r := range shared {
			out.Shared = append(out.Shared, Shared{TagA: r.RootA, TagB: r.RootB, Amount: r.Amount})
		}
		return out, nil
	}
	p := index[g.ParentID]
	out.Total, out.Count = subtree(g.ParentID)
	d := own[g.ParentID]
	out.Direct = TagRow{TagID: p.ID, Name: p.Name, Hidden: p.Hidden, HasChildren: len(children[p.ID]) > 0,
		Amount: d.Amount, Count: d.Count}
	return out, nil
}

// Overlap is how much of the filter falls under tag A, under tag B, and under both at once
// (each tag with its descendants). Both never exceeds A or B.
type Overlap struct {
	TagA      int64 `json:"tagA"`
	TagB      int64 `json:"tagB"`
	A         int64 `json:"a"`
	ACount    int   `json:"aCount"`
	B         int64 `json:"b"`
	BCount    int   `json:"bCount"`
	Both      int64 `json:"both"`
	BothCount int   `json:"bothCount"`
}

// OverlapBetween returns how much falls in both tagA and tagB. The figures are in the same terms
// as SpendingByTag: a split counts once in each of A, B and Both.
func OverlapBetween(ctx context.Context, q db.Querier, f Filter, kind Kind, tagA, tagB int64) (Overlap, error) {
	if err := checkKind(kind); err != nil {
		return Overlap{}, err
	}
	if err := f.Validate(ctx, q); err != nil {
		return Overlap{}, err
	}
	found, err := db.ReportExistingTagIDs(ctx, q, []int64{tagA, tagB})
	if err != nil {
		return Overlap{}, err
	}
	for _, id := range []int64{tagA, tagB} {
		if !found[id] {
			return Overlap{}, ErrUnknownTag.With("tag_id", id)
		}
	}
	r, err := db.ReportOverlap(ctx, q, f.scope(kind), tagA, tagB)
	if err != nil {
		return Overlap{}, err
	}
	return Overlap{TagA: tagA, TagB: tagB, A: r.A, ACount: r.ACount, B: r.B, BCount: r.BCount,
		Both: r.Both, BothCount: r.BothCount}, nil
}
