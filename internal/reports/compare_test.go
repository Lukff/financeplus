package reports

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/errs"
)

func (l *ledger) compare(f Filter, kind Kind, ids ...int64) TagComparison {
	l.t.Helper()
	c, err := SpendingByTags(context.Background(), l.conn, f, kind, ids)
	if err != nil {
		l.t.Fatal(err)
	}
	return c
}

func pairOf(c TagComparison, a, b int64) ComparePair {
	for _, p := range c.Pairs {
		if (p.TagA == a && p.TagB == b) || (p.TagA == b && p.TagB == a) {
			return p
		}
	}
	return ComparePair{TagA: -1}
}

// checkProperties asserts the invariants every comparison must keep, and that every pair agrees
// with OverlapBetween and every series with SpendingByTag semantics (via Overlap's A and B).
func checkProperties(t *testing.T, l *ledger, f Filter, kind Kind, c TagComparison, refunds ...bool) {
	t.Helper()
	var sum, largest int64
	for _, s := range c.Series {
		sum += s.Total
		largest = max(largest, s.Total)
		var months int64
		for _, a := range s.Amounts {
			months += a
		}
		if months != s.Total || len(s.Amounts) != len(c.Months) {
			t.Errorf("series %d: months add to %d, total %d, len %d/%d", s.TagID, months, s.Total, len(s.Amounts), len(c.Months))
		}
	}
	netted := len(refunds) > 0 && refunds[0] // refunds net out, so the sum/largest bounds only hold without them
	if !netted && c.Total > sum {
		t.Errorf("distinct total %d > sum of series %d", c.Total, sum)
	}
	if !netted && c.Total < largest {
		t.Errorf("distinct total %d < largest series %d", c.Total, largest)
	}
	if n := len(c.Series); len(c.Pairs) != n*(n-1)/2 {
		t.Errorf("pairs = %d for %d series", len(c.Pairs), n)
	}
	for _, p := range c.Pairs {
		o, err := OverlapBetween(context.Background(), l.conn, f, kind, p.TagA, p.TagB)
		if err != nil {
			t.Fatal(err)
		}
		if o.Both != p.Both || o.BothCount != p.BothCount {
			t.Errorf("pair %d/%d = %d (%d), OverlapBetween says %d (%d)", p.TagA, p.TagB, p.Both, p.BothCount, o.Both, o.BothCount)
		}
		for _, s := range c.Series {
			if s.TagID == p.TagA && s.Total != o.A {
				t.Errorf("series %d total %d, overlap A %d", s.TagID, s.Total, o.A)
			}
			if s.TagID == p.TagB && s.Total != o.B {
				t.Errorf("series %d total %d, overlap B %d", s.TagID, s.Total, o.B)
			}
		}
	}
}

func TestSpendingByTags(t *testing.T) {
	l := newLedger(t)
	food := l.tag(0, "Food")
	rest := l.tag(food, "Restaurants")
	home := l.tag(0, "Home")
	trip := l.tag(0, "Trip")
	secret := l.tag(0, "Secret")
	l.spend("2026-01-10", 1000, l.bank, rest)        // Food > Restaurants
	l.spend("2026-01-20", 400, l.bank, food)         // Food directly
	l.spend("2026-03-05", 700, l.bank, home)         // Home
	l.spend("2026-03-06", 300, l.card, rest, trip)   // Restaurants + Trip
	l.spend("2026-03-07", 200, l.wallet, home, trip) // Home + Trip
	l.spend("2026-03-08", 50, l.bank, secret)
	l.spend("2026-03-09", 9, l.bank) // untagged: in no series
	if err := bookkeeping.SetTagHidden(context.Background(), l.conn, secret, true); err != nil {
		t.Fatal(err)
	}
	f := year("2026-01-01", "2026-03-31")

	t.Run("disjoint tags", func(t *testing.T) {
		c := l.compare(f, KindExpense, home, secret)
		if c.Total != 700+200+50 || c.Count != 3 {
			t.Errorf("total = %d (%d)", c.Total, c.Count)
		}
		if p := pairOf(c, home, secret); p.Both != 0 || p.BothCount != 0 || p.Nested {
			t.Errorf("pair = %+v", p)
		}
		if !reflect.DeepEqual(c.Months, []string{"2026-01", "2026-02", "2026-03"}) {
			t.Errorf("months = %v", c.Months)
		}
		checkProperties(t, l, f, KindExpense, c)
	})

	t.Run("overlapping tags of different trees, and month zero-fill", func(t *testing.T) {
		c := l.compare(f, KindExpense, home, trip)
		if got := c.Series[0]; got.TagID != home || got.Total != 900 || !reflect.DeepEqual(got.Amounts, []int64{0, 0, 900}) {
			t.Errorf("home = %+v", got)
		}
		if got := c.Series[1]; got.Total != 500 || !reflect.DeepEqual(got.Amounts, []int64{0, 0, 500}) {
			t.Errorf("trip = %+v", got)
		}
		if p := pairOf(c, home, trip); p.Both != 200 || p.BothCount != 1 || p.Nested {
			t.Errorf("pair = %+v", p)
		}
		// 900 + 500 - 200: the shared split counts once.
		if c.Total != 1200 || c.Count != 3 {
			t.Errorf("distinct = %d (%d)", c.Total, c.Count)
		}
		checkProperties(t, l, f, KindExpense, c)
	})

	t.Run("ancestor and descendant are flagged nested", func(t *testing.T) {
		c := l.compare(f, KindExpense, food, rest, trip)
		if p := pairOf(c, food, rest); !p.Nested || p.Both != 1300 || p.BothCount != 2 {
			t.Errorf("food/rest = %+v", p)
		}
		if p := pairOf(c, rest, trip); p.Nested || p.Both != 300 {
			t.Errorf("rest/trip = %+v", p)
		}
		if c.Series[0].Total != 1700 || c.Series[1].Total != 1300 {
			t.Errorf("series = %+v", c.Series)
		}
		// Food contains Restaurants; Trip adds Home's 200.
		if c.Total != 1700+200 {
			t.Errorf("distinct = %d", c.Total)
		}
		checkProperties(t, l, f, KindExpense, c)
	})

	t.Run("selection order is kept and duplicates dropped", func(t *testing.T) {
		c := l.compare(f, KindExpense, trip, home, trip)
		if len(c.Series) != 2 || c.Series[0].TagID != trip || c.Series[1].TagID != home {
			t.Errorf("series = %+v", c.Series)
		}
	})

	t.Run("hidden tags count and carry the flag", func(t *testing.T) {
		c := l.compare(f, KindExpense, secret, home)
		if !c.Series[0].Hidden || c.Series[0].Total != 50 || c.Series[1].Hidden {
			t.Errorf("series = %+v", c.Series)
		}
	})

	t.Run("period narrows", func(t *testing.T) {
		g := year("2026-01-01", "2026-01-31")
		c := l.compare(g, KindExpense, food, home)
		if c.Series[0].Total != 1400 || c.Series[1].Total != 0 || len(c.Months) != 1 {
			t.Errorf("january = %+v", c)
		}
		checkProperties(t, l, g, KindExpense, c)
	})

	t.Run("the filter's own tags are ignored, accounts apply", func(t *testing.T) {
		g := f
		g.TagIDs, g.IncludeUntagged = []int64{secret}, true
		if got := l.compare(g, KindExpense, home, trip).Total; got != 1200 {
			t.Errorf("total with tag filter = %d", got)
		}
		g.AccountIDs = []int64{l.card}
		c := l.compare(g, KindExpense, home, trip)
		if c.Total != 300 || c.Series[0].Total != 0 || c.Series[1].Total != 300 {
			t.Errorf("card only = %+v", c)
		}
	})

	t.Run("errors", func(t *testing.T) {
		ctx := context.Background()
		many := []int64{food, rest, home, trip, secret}
		for i := 0; i < 4; i++ {
			many = append(many, l.tag(0, string(rune('A'+i))))
		}
		before := l.counter()
		cases := []struct {
			name string
			ids  []int64
			kind Kind
			code error
		}{
			{"none", nil, KindExpense, ErrCompareTagsCount},
			{"one", []int64{home}, KindExpense, ErrCompareTagsCount},
			{"one twice", []int64{home, home}, KindExpense, ErrCompareTagsCount},
			{"nine", many, KindExpense, ErrCompareTagsCount},
			{"unknown", []int64{home, 9999}, KindExpense, ErrUnknownTag},
			{"kind", []int64{home, trip}, Kind("x"), ErrUnknownKind},
		}
		for _, tc := range cases {
			_, err := SpendingByTags(ctx, l.conn, f, tc.kind, tc.ids)
			if !errors.Is(err, tc.code) {
				t.Errorf("%s: err = %v, want %v", tc.name, err, tc.code)
			}
		}
		_, err := SpendingByTags(ctx, l.conn, f, KindExpense, many)
		if x, ok := errs.As(err); !ok || x.Params["min"] != 2 || x.Params["max"] != 8 || x.Params["count"] != 9 {
			t.Errorf("params = %v", x)
		}
		if _, err := SpendingByTags(ctx, l.conn, year("2026-05-01", "2026-04-01"), KindExpense, []int64{home, trip}); !errors.Is(err, ErrRangeInvalid) {
			t.Errorf("range: %v", err)
		}
		if l.counter() != before {
			t.Error("a report bumped change_counter")
		}
	})

	l.integrity()
}

func TestSpendingByTagsEightTags(t *testing.T) {
	l := newLedger(t)
	var ids []int64
	for i := 0; i < 8; i++ {
		id := l.tag(0, string(rune('A'+i)))
		ids = append(ids, id)
		l.spend("2026-02-01", int64(100*(i+1)), l.bank, id)
	}
	l.spend("2026-02-02", 5, l.bank, ids[0], ids[7])
	f := year("2026-01-01", "2026-02-28")
	c := l.compare(f, KindExpense, ids...)
	if len(c.Series) != 8 || len(c.Pairs) != 28 {
		t.Fatalf("series %d pairs %d", len(c.Series), len(c.Pairs))
	}
	if c.Total != 3600+5 {
		t.Errorf("total = %d", c.Total)
	}
	if p := pairOf(c, ids[0], ids[7]); p.Both != 5 || p.BothCount != 1 {
		t.Errorf("pair = %+v", p)
	}
	checkProperties(t, l, f, KindExpense, c)
}

func TestSpendingByTagsRefundForecastAndIncome(t *testing.T) {
	l := newLedger(t)
	a := l.tag(0, "A")
	b := l.tag(0, "B")
	l.spend("2026-04-02", 1000, l.bank, a, b)
	l.refund("2026-04-20", 300, a)
	l.forecast("2026-04-25", 9999, a, b)
	l.earn("2026-04-03", 5000, l.bank, a)
	f := year("2026-04-01", "2026-04-30")

	c := l.compare(f, KindExpense, a, b)
	if c.Series[0].Total != 700 || c.Series[0].Count != 2 || c.Series[1].Total != 1000 {
		t.Errorf("series = %+v", c.Series)
	}
	if p := pairOf(c, a, b); p.Both != 1000 || p.BothCount != 1 {
		t.Errorf("pair = %+v", p)
	}
	// The shared split once (1000) plus the refund under A only (-300).
	if c.Total != 700 || c.Count != 2 {
		t.Errorf("distinct = %d (%d)", c.Total, c.Count)
	}
	checkProperties(t, l, f, KindExpense, c, true)

	// Income is natural sign and posted only; the expense tags see none of it.
	in := l.compare(f, KindIncome, a, b)
	if in.Series[0].Total != 5000 || in.Series[1].Total != 0 || in.Total != 5000 {
		t.Errorf("income = %+v", in)
	}
}

func TestSpendingByTagsEmptyLedger(t *testing.T) {
	l := newLedger(t)
	a, b := l.tag(0, "A"), l.tag(0, "B")
	c := l.compare(year("2026-01-01", "2026-03-31"), KindExpense, a, b)
	if len(c.Months) != 3 || len(c.Series) != 2 || c.Total != 0 || len(c.Pairs) != 1 || len(c.Series[0].Amounts) != 3 {
		t.Errorf("empty = %+v", c)
	}
}

// TestSpendingByTagsWithTenThousandEntries: the comparison of eight tags (siblings, ancestors and
// tags of other trees) answers in under 300 ms and keeps its invariants on the big fixture.
func TestSpendingByTagsWithTenThousandEntries(t *testing.T) {
	if testing.Short() {
		t.Skip("large ledger")
	}
	l, tags := fill(t, 10000)
	f := Filter{From: "2025-01-01", To: "2026-12-31"}
	// Root 0, its child and leaf (nested), two other roots, and three tags of other trees.
	pick := []int64{tags[0], tags[1], tags[2], tags[11], tags[22], tags[33], tags[14], tags[25]}
	start := time.Now()
	c, err := SpendingByTags(context.Background(), l.conn, f, KindExpense, pick)
	d := time.Since(start)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("compare 8 tags: %v", d)
	if d > 300*time.Millisecond {
		t.Errorf("took %v, want under 300ms", d)
	}
	if len(c.Series) != 8 || len(c.Pairs) != 28 || c.Total <= 0 {
		t.Fatalf("unexpected result: %d series %d pairs total %d", len(c.Series), len(c.Pairs), c.Total)
	}
	checkProperties(t, l, f, KindExpense, c)
	if issues, err := bookkeeping.CheckIntegrity(context.Background(), l.conn); err != nil || len(issues) != 0 {
		t.Errorf("integrity: %v %v", issues, err)
	}
}
