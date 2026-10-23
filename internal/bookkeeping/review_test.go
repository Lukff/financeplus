package bookkeeping

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"financeplus/internal/categorize"
	"financeplus/internal/db"
)

type reviewFixture struct {
	*entryFixture
	food, transport int64
}

func newReviewFixture(t *testing.T) *reviewFixture {
	t.Helper()
	e := newEntryFixture(t)
	return &reviewFixture{entryFixture: e, food: e.tag(t, 0, "Food"), transport: e.tag(t, 0, "Transport")}
}

func (r *reviewFixture) spendTagged(t *testing.T, amount int64, date, desc string, tags []int64, p *PayeeRef) int64 {
	t.Helper()
	return r.post(t, EntryInput{Kind: EntryExpense, Amount: amount, FromID: r.nubank, Date: date, Description: desc, TagIDs: tags, Payee: p})
}

func (r *reviewFixture) list(t *testing.T, f db.ReviewFilter) ReviewPage {
	t.Helper()
	p, err := ReviewList(context.Background(), r.conn, f, 100, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// tagsOf returns the tags of each transaction (ordered by id), as a printable list.
func (r *reviewFixture) tagsOf(t *testing.T, txs ...int64) string {
	t.Helper()
	out := [][]int64{}
	for _, tx := range txs {
		rows, err := r.conn.Query(`SELECT st.tag_id FROM split_tags st JOIN splits s ON s.id = st.split_id
			WHERE s.transaction_id = ? ORDER BY st.tag_id`, tx)
		if err != nil {
			t.Fatal(err)
		}
		ids := []int64{}
		for rows.Next() {
			var id int64
			rows.Scan(&id)
			ids = append(ids, id)
		}
		rows.Close()
		out = append(out, ids)
	}
	return fmt.Sprint(out)
}

func ids(p ReviewPage) []int64 {
	out := []int64{}
	for _, it := range p.Items {
		out = append(out, it.TransactionID)
	}
	return out
}

func TestReviewListSelectsUntaggedPostedTransactions(t *testing.T) {
	ctx := context.Background()
	r := newReviewFixture(t)
	work := r.tag(t, 0, "Work")
	market := r.tag(t, r.food, "Market")

	oldest := r.spendTagged(t, 1000, "2026-10-01", "Untagged expense", nil, nil)
	r.spendTagged(t, 2000, "2026-10-02", "Tagged", []int64{r.food}, nil)
	income := r.post(t, EntryInput{Kind: EntryIncome, Amount: 5000, ToID: r.nubank, Date: "2026-10-03", Description: "Untagged income"})
	r.post(t, EntryInput{Kind: EntryTransfer, Amount: 700, FromID: r.nubank, ToID: r.wallet, Date: "2026-10-04"})
	// Any tag of any tree is enough: there are no categories, only "has tags" or not.
	r.spendTagged(t, 300, "2026-10-05", "Only a work tag", []int64{work}, nil)
	r.spendTagged(t, 350, "2026-10-05", "A child tag", []int64{market}, nil)
	// A forecast never appears, however untagged.
	if _, err := PostTransaction(ctx, r.conn, TransactionInput{Date: "2026-10-06", Status: StatusForecast,
		Splits: []SplitInput{{AccountID: r.expenses, Amount: Amt(900)}, {AccountID: r.nubank, Amount: Amt(-900)}}}); err != nil {
		t.Fatal(err)
	}
	// A transaction with two Income/Expenses parts, one tagged and one not, still needs review.
	multi, err := PostTransaction(ctx, r.conn, TransactionInput{Date: "2026-10-07", Description: "Two parts",
		Splits: []SplitInput{{AccountID: r.expenses, Amount: Amt(400)}, {AccountID: r.expenses, Amount: Amt(600)}, {AccountID: r.nubank, Amount: Amt(-1000)}}})
	if err != nil {
		t.Fatal(err)
	}
	var first int64
	if err := r.conn.QueryRow(`SELECT MIN(id) FROM splits WHERE transaction_id = ? AND amount = 400`, multi).Scan(&first); err != nil {
		t.Fatal(err)
	}
	if err := db.ReplaceSplitTags(ctx, r.conn, first, []int64{r.food}); err != nil {
		t.Fatal(err)
	}

	p := r.list(t, db.ReviewFilter{})
	// Newest first; the multi-part one counts once.
	want := []int64{multi, income, oldest}
	if fmt.Sprint(ids(p)) != fmt.Sprint(want) || p.Total != 3 {
		t.Fatalf("list = %v (total %d), want %v", ids(p), p.Total, want)
	}
	// The count (Home, header) is the list's size.
	if n, err := ReviewCount(ctx, r.conn); err != nil || n != len(want) {
		t.Errorf("count = %d %v", n, err)
	}
	if h := r.home(t, "2026-10-21"); h.UntaggedCount != len(want) {
		t.Errorf("home count = %d", h.UntaggedCount)
	}
	// Amounts are seen from the real account.
	byID := map[int64]ReviewItem{}
	for _, it := range p.Items {
		byID[it.TransactionID] = it
	}
	if got := byID[oldest].Amount; got != -1000 {
		t.Errorf("expense amount = %d", got)
	}
	if got := byID[income].Amount; got != 5000 {
		t.Errorf("income amount = %d", got)
	}
	if got := byID[multi].Amount; got != -600 {
		t.Errorf("multi amount = %d, want only the untagged part", got)
	}
	if byID[oldest].AccountID != r.nubank {
		t.Errorf("account = %d", byID[oldest].AccountID)
	}
	// The register's "Sem tags" filter agrees on the Nubank account.
	reg := r.reg(t, r.nubank, RegisterQuery{Filter: db.RegisterFilter{Untagged: true}})
	if reg.Total != len(want) {
		t.Errorf("register untagged = %d", reg.Total)
	}
}

func TestReviewFilters(t *testing.T) {
	ctx := context.Background()
	r := newReviewFixture(t)
	a := r.spendTagged(t, 100, "2026-09-10", "September", nil, nil)
	b := r.spendTagged(t, 200, "2026-10-10", "October", nil, nil)
	c := r.post(t, EntryInput{Kind: EntryExpense, Amount: 300, FromID: r.wallet, Date: "2026-10-11", Description: "Wallet"})
	if _, err := r.conn.ExecContext(ctx, `INSERT INTO import_batches (source, file_sha256, account_id) VALUES ('ofx', ?, ?)`,
		strings.Repeat("a", 64), r.nubank); err != nil {
		t.Fatal(err)
	}
	if _, err := r.conn.ExecContext(ctx, `UPDATE transactions SET import_batch_id = 1 WHERE id = ?`, b); err != nil {
		t.Fatal(err)
	}
	from, to, batch, acc := "2026-10-01", "2026-10-10", int64(1), r.wallet
	nub := r.nubank
	tests := []struct {
		name string
		f    db.ReviewFilter
		want []int64
	}{
		{"none", db.ReviewFilter{}, []int64{c, b, a}},
		{"account", db.ReviewFilter{AccountID: &acc}, []int64{c}},
		{"other account", db.ReviewFilter{AccountID: &nub}, []int64{b, a}},
		{"batch", db.ReviewFilter{ImportBatchID: &batch}, []int64{b}},
		{"from", db.ReviewFilter{DateFrom: &from}, []int64{c, b}},
		{"period", db.ReviewFilter{DateFrom: &from, DateTo: &to}, []int64{b}},
		{"all combined", db.ReviewFilter{AccountID: &nub, ImportBatchID: &batch, DateFrom: &from, DateTo: &to}, []int64{b}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p := r.list(t, tc.f)
			if fmt.Sprint(ids(p)) != fmt.Sprint(tc.want) || p.Total != len(tc.want) {
				t.Errorf("got %v (total %d), want %v", ids(p), p.Total, tc.want)
			}
			all, err := ReviewIDs(ctx, r.conn, tc.f)
			if err != nil || fmt.Sprint(all) != fmt.Sprint(tc.want) {
				t.Errorf("ids = %v %v", all, err)
			}
		})
	}
	// Paging keeps the total.
	p, err := ReviewList(ctx, r.conn, db.ReviewFilter{}, 1, 1, nil)
	if err != nil || len(p.Items) != 1 || p.Items[0].TransactionID != b || p.Total != 3 {
		t.Errorf("page = %v %d %v", ids(p), p.Total, err)
	}
}

func TestReviewSuggestions(t *testing.T) {
	ctx := context.Background()
	r := newReviewFixture(t)
	padaria := PayeeRef{Name: "Padaria"}
	// Three tagged purchases at the same payee (one with a second tag, of another tree): the
	// history is a high suggestion for it.
	work := r.tag(t, 0, "Work")
	for i := 1; i <= 3; i++ {
		tags := []int64{r.food}
		if i == 2 {
			tags = append(tags, work)
		}
		r.spendTagged(t, 500, fmt.Sprintf("2026-09-0%d", i), "Padaria compra", tags, &padaria)
	}
	live := r.spendTagged(t, 800, "2026-10-01", "Padaria compra", nil, &PayeeRef{Name: "Padaria"})
	// A different payee with a single example: a low suggestion.
	r.spendTagged(t, 900, "2026-09-10", "Ônibus", []int64{r.transport}, &PayeeRef{Name: "Metrô"})
	lowLive := r.spendTagged(t, 450, "2026-10-02", "Ônibus", nil, &PayeeRef{Name: "Metrô"})
	none := r.spendTagged(t, 100, "2026-10-03", "Something new", nil, nil)

	// Import lines record suggestions: a low one (offered), a high one (a pre-filled tag that was
	// cleared on purpose: not offered again, and the history is not consulted).
	recordedLow := r.spendTagged(t, 1200, "2026-10-04", "Recorded low", nil, nil)
	recordedHigh := r.spendTagged(t, 1300, "2026-10-05", "Padaria compra", nil, &PayeeRef{Name: "Padaria"})
	if _, err := r.conn.ExecContext(ctx, `INSERT INTO import_batches (source, file_sha256, account_id) VALUES ('ofx', ?, ?)`,
		strings.Repeat("a", 64), r.nubank); err != nil {
		t.Fatal(err)
	}
	for i, l := range []struct {
		tx   int64
		tag  int64
		conf string
	}{{recordedLow, r.transport, "low"}, {recordedHigh, r.food, "high"}} {
		if _, err := r.conn.ExecContext(ctx, `INSERT INTO import_lines
			(batch_id, line_no, date, amount, fingerprint, outcome, transaction_id, suggested_tag_id, suggestion_source, suggestion_confidence)
			VALUES (1, ?, '2026-10-04', -1, ?, 'created', ?, ?, 'payee', ?)`,
			i+1, strings.Repeat(fmt.Sprint(i), 64), l.tx, l.tag, l.conf); err != nil {
			t.Fatal(err)
		}
	}

	p := r.list(t, db.ReviewFilter{})
	got := map[int64]*ReviewSuggestion{}
	for _, it := range p.Items {
		got[it.TransactionID] = it.Suggestion
	}
	if s := got[live]; s == nil || s.TagID != r.food || s.Confidence != categorize.ConfidenceHigh || s.Recorded ||
		s.Source != categorize.SuggestPayee || s.Support != 3 || s.Total != 3 {
		t.Errorf("live = %+v", s)
	}
	if s := got[lowLive]; s == nil || s.TagID != r.transport || s.Confidence != categorize.ConfidenceLow || s.Recorded {
		t.Errorf("low live = %+v", s)
	}
	if got[none] != nil {
		t.Errorf("nothing to suggest, got %+v", got[none])
	}
	if s := got[recordedLow]; s == nil || s.TagID != r.transport || s.Confidence != categorize.ConfidenceLow || !s.Recorded {
		t.Errorf("recorded low = %+v", s)
	}
	if s := got[recordedHigh]; s != nil {
		t.Errorf("a recorded high suggestion is not offered again, got %+v", s)
	}
}

func TestSetTags(t *testing.T) {
	ctx := context.Background()
	r := newReviewFixture(t)
	work := r.tag(t, 0, "Work")
	a := r.spendTagged(t, 100, "2026-10-01", "A", nil, nil)
	b := r.spendTagged(t, 200, "2026-10-02", "B", nil, nil)
	c := r.spendTagged(t, 300, "2026-10-03", "C", []int64{r.transport}, nil)
	before := r.counter(t)

	n, err := SetTags(ctx, r.conn, []TagAssignment{{a, []int64{r.food, work}}, {b, []int64{r.transport}}, {c, []int64{r.food}}})
	if err != nil {
		t.Fatal(err)
	}
	// c already had tags: left alone, not counted.
	if n != 2 {
		t.Errorf("changed = %d", n)
	}
	if r.counter(t) != before+1 {
		t.Errorf("change_counter moved by %d, want 1", r.counter(t)-before)
	}
	if got := r.tagsOf(t, a, b, c); got != fmt.Sprint([][]int64{{r.food, work}, {r.transport}, {r.transport}}) {
		t.Errorf("tags of a, b, c = %s", got)
	}
	if n, _ := ReviewCount(ctx, r.conn); n != 0 {
		t.Errorf("still %d to review", n)
	}
	r.integrity(t)
}

func TestSetTagsRefusals(t *testing.T) {
	ctx := context.Background()
	r := newReviewFixture(t)
	market := r.tag(t, r.food, "Market")
	a := r.spendTagged(t, 100, "2026-10-01", "A", nil, nil)
	forecast, err := PostTransaction(ctx, r.conn, TransactionInput{Date: "2026-10-06", Status: StatusForecast,
		Splits: []SplitInput{{AccountID: r.expenses, Amount: Amt(900)}, {AccountID: r.nubank, Amount: Amt(-900)}}})
	if err != nil {
		t.Fatal(err)
	}
	before := r.counter(t)
	tests := []struct {
		name string
		as   []TagAssignment
		want error
	}{
		{"nothing", nil, ErrBatchEmpty},
		{"no tags", []TagAssignment{{a, nil}}, ErrReviewNoTags},
		{"unknown tag", []TagAssignment{{a, []int64{9999}}}, ErrTagNotFound},
		{"two of one tree", []TagAssignment{{a, []int64{r.food, market}}}, ErrTagSameTree},
		{"unknown transaction", []TagAssignment{{9999, []int64{r.food}}}, ErrBatchNotFound},
		{"forecast", []TagAssignment{{a, []int64{r.food}}, {forecast, []int64{r.food}}}, ErrBatchNotPosted},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := SetTags(ctx, r.conn, tc.as); !errors.Is(err, tc.want) {
				t.Errorf("err = %v, want %v", err, tc.want)
			}
		})
	}
	// All or none: nothing was written and the counter did not move.
	if n, _ := ReviewCount(ctx, r.conn); n != 1 || r.counter(t) != before {
		t.Errorf("after refusals: %d to review, counter %d -> %d", n, before, r.counter(t))
	}
}
