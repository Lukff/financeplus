package reports

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"financeplus/internal/bookkeeping"
)

func (l *ledger) byTagMonthly(f Filter, kind Kind, parent int64) TagMonthly {
	l.t.Helper()
	b, err := SpendingByTagMonthly(context.Background(), l.conn, f, kind, Grouping{ParentID: parent})
	if err != nil {
		l.t.Fatal(err)
	}
	return b
}

func seriesByTag(b TagMonthly) map[int64]TagSeries {
	out := map[int64]TagSeries{}
	for _, s := range b.Series {
		out[s.TagID] = s
	}
	return out
}

func sum(xs []int64) (n int64) {
	for _, x := range xs {
		n += x
	}
	return n
}

// scenario: Food > Market > Fair, Food > Restaurants, Trip (second tree), a hidden tag Old under
// Food; a split in two trees, a refund, a forecast, an untagged spending and an income.
func monthlyScenario(t *testing.T) (*ledger, map[string]int64) {
	l := newLedger(t)
	ids := map[string]int64{}
	ids["food"] = l.tag(0, "Food")
	ids["market"] = l.tag(ids["food"], "Market")
	ids["fair"] = l.tag(ids["market"], "Fair")
	ids["rest"] = l.tag(ids["food"], "Restaurants")
	ids["trip"] = l.tag(0, "Trip")
	ids["old"] = l.tag(ids["food"], "Old")
	if err := bookkeeping.SetTagHidden(context.Background(), l.conn, ids["old"], true); err != nil {
		t.Fatal(err)
	}
	l.spend("2026-01-10", 1000, l.bank, ids["market"])
	l.spend("2026-01-11", 400, l.bank, ids["food"]) // directly on the node
	l.spend("2026-02-05", 2500, l.bank, ids["fair"])
	l.spend("2026-02-06", 700, l.card, ids["rest"], ids["trip"]) // two trees
	l.spend("2026-02-07", 300, l.bank, ids["old"])               // hidden tag
	l.spend("2026-03-01", 900, l.bank)                           // untagged
	l.spend("2026-03-02", 200, l.bank, ids["trip"])
	l.refund("2026-03-03", 150, ids["market"])
	l.forecast("2026-03-04", 9999, ids["food"]) // never counts
	l.earn("2026-02-10", 50000, l.bank)         // never counts as spending
	return l, ids
}

func TestSpendingByTagMonthly(t *testing.T) {
	l, ids := monthlyScenario(t)
	f := year("2026-01-01", "2026-04-30") // April is empty: zero-filled
	wantMonths := []string{"2026-01", "2026-02", "2026-03", "2026-04"}

	t.Run("top level", func(t *testing.T) {
		b := l.byTagMonthly(f, KindExpense, 0)
		if !reflect.DeepEqual(b.Months, wantMonths) {
			t.Fatalf("months = %v", b.Months)
		}
		s := seriesByTag(b)
		if len(b.Series) != 2 {
			t.Fatalf("series = %+v", b.Series)
		}
		// Food: 1000 + 400 + 2500 + 700 + 300 - 150; Trip: 700 + 200.
		if !reflect.DeepEqual(s[ids["food"]].Amounts, []int64{1400, 3500, -150, 0}) {
			t.Errorf("food = %v", s[ids["food"]].Amounts)
		}
		if !reflect.DeepEqual(s[ids["trip"]].Amounts, []int64{0, 700, 200, 0}) {
			t.Errorf("trip = %v", s[ids["trip"]].Amounts)
		}
		if b.Series[0].TagID != ids["food"] {
			t.Errorf("biggest first, got %v", b.Series[0].TagID)
		}
		if !reflect.DeepEqual(b.Untagged.Amounts, []int64{0, 0, 900, 0}) || b.Untagged.Count != 1 {
			t.Errorf("untagged = %+v", b.Untagged)
		}
		// The split in two trees counts once in the monthly totals.
		if !reflect.DeepEqual(b.Totals, []int64{1400, 3500 /* 2500+700+300 */, 950, 0}) {
			t.Errorf("totals = %v", b.Totals)
		}
		if len(b.Direct.Amounts) != len(wantMonths) || sum(b.Direct.Amounts) != 0 {
			t.Errorf("direct at the top should be empty: %+v", b.Direct)
		}
	})

	t.Run("children plus direct equal the parent, month by month", func(t *testing.T) {
		for _, parent := range []int64{ids["food"], ids["market"], ids["fair"], ids["rest"]} {
			b := l.byTagMonthly(f, KindExpense, parent)
			sumRows := make([]int64, len(b.Months))
			for _, s := range b.Series {
				for i, a := range s.Amounts {
					sumRows[i] += a
				}
			}
			for i := range sumRows {
				if got := sumRows[i] + b.Direct.Amounts[i]; got != b.Totals[i] {
					t.Errorf("parent %d month %s: children+direct = %d, total %d", parent, b.Months[i], got, b.Totals[i])
				}
			}
			if b.Direct.TagID != parent {
				t.Errorf("direct tag = %d", b.Direct.TagID)
			}
		}
		food := l.byTagMonthly(f, KindExpense, ids["food"])
		if !reflect.DeepEqual(food.Direct.Amounts, []int64{400, 0, 0, 0}) {
			t.Errorf("food direct = %v", food.Direct.Amounts)
		}
		// Hidden tags show up like any other.
		if old, ok := seriesByTag(food)[ids["old"]]; !ok || !old.Hidden || old.Total != 300 {
			t.Errorf("hidden series = %+v", old)
		}
	})

	t.Run("monthly sums equal the by-tag totals", func(t *testing.T) {
		for _, parent := range []int64{0, ids["food"], ids["market"], ids["trip"]} {
			flat := l.byTag(f, KindExpense, parent)
			b := l.byTagMonthly(f, KindExpense, parent)
			if b.Total != flat.Total || b.Count != flat.Count {
				t.Errorf("parent %d: total %d (%d) vs %d (%d)", parent, b.Total, b.Count, flat.Total, flat.Count)
			}
			if len(b.Series) != len(flat.Rows) {
				t.Fatalf("parent %d: %d series vs %d rows", parent, len(b.Series), len(flat.Rows))
			}
			for i, r := range flat.Rows {
				s := b.Series[i]
				if s.TagID != r.TagID || s.Total != r.Amount || s.Count != r.Count || s.HasChildren != r.HasChildren || s.Name != r.Name {
					t.Errorf("parent %d row %d: %+v vs %+v", parent, i, s, r)
				}
				if sum(s.Amounts) != s.Total {
					t.Errorf("series %d does not add up", s.TagID)
				}
			}
			if b.Direct.Total != flat.Direct.Amount || b.Direct.Count != flat.Direct.Count {
				t.Errorf("parent %d direct %+v vs %+v", parent, b.Direct, flat.Direct)
			}
			if b.Untagged.Total != flat.Untagged.Amount || b.Untagged.Count != flat.Untagged.Count {
				t.Errorf("parent %d untagged %+v vs %+v", parent, b.Untagged, flat.Untagged)
			}
			if got := l.month(f, KindExpense); parent == 0 && !reflect.DeepEqual(b.Totals, monthAmounts(got)) {
				t.Errorf("totals %v vs SpendingByMonth %v", b.Totals, monthAmounts(got))
			}
		}
	})

	t.Run("filters apply: period and extra tag", func(t *testing.T) {
		g := year("2026-02-01", "2026-02-28")
		b := l.byTagMonthly(g, KindExpense, 0)
		if !reflect.DeepEqual(b.Months, []string{"2026-02"}) || b.Total != 3500 {
			t.Errorf("february = %v %d", b.Months, b.Total)
		}
		h := f
		h.TagIDs = []int64{ids["trip"]}
		b = l.byTagMonthly(h, KindExpense, 0)
		if b.Total != 900 || b.Untagged.Total != 0 {
			t.Errorf("trip filter total = %d untagged = %d", b.Total, b.Untagged.Total)
		}
		// The split in Restaurants and Trip shows its Food side too.
		if got := seriesByTag(b)[ids["food"]].Total; got != 700 {
			t.Errorf("food under trip filter = %d", got)
		}
		h.TagIDs, h.IncludeUntagged = nil, true
		b = l.byTagMonthly(h, KindExpense, 0)
		if b.Total != 900 || b.Untagged.Total != 900 || len(b.Series) != 0 {
			t.Errorf("only untagged = %+v", b)
		}
	})

	t.Run("income and errors", func(t *testing.T) {
		if b := l.byTagMonthly(f, KindIncome, 0); b.Total != 50000 || b.Untagged.Total != 50000 {
			t.Errorf("income = %+v", b)
		}
		ctx := context.Background()
		if _, err := SpendingByTagMonthly(ctx, l.conn, f, "x", Grouping{}); !errors.Is(err, ErrUnknownKind) {
			t.Errorf("kind: %v", err)
		}
		if _, err := SpendingByTagMonthly(ctx, l.conn, f, KindExpense, Grouping{ParentID: 9999}); !errors.Is(err, ErrUnknownTag) {
			t.Errorf("parent: %v", err)
		}
		if _, err := SpendingByTagMonthly(ctx, l.conn, year("2026-05-01", "2026-04-01"), KindExpense, Grouping{}); !errors.Is(err, ErrRangeInvalid) {
			t.Errorf("range: %v", err)
		}
	})

	before := l.counter()
	l.byTagMonthly(f, KindExpense, ids["food"])
	if l.counter() != before {
		t.Error("a report bumped change_counter")
	}
	l.integrity()
}

func TestSpendingByTagMonthlyEmptyLedger(t *testing.T) {
	l := newLedger(t)
	b := l.byTagMonthly(year("2026-01-01", "2026-03-31"), KindExpense, 0)
	if len(b.Months) != 3 || len(b.Series) != 0 || b.Total != 0 || len(b.Totals) != 3 || len(b.Untagged.Amounts) != 3 {
		t.Errorf("empty = %+v", b)
	}
}

func monthAmounts(m Monthly) []int64 {
	out := make([]int64, len(m.Months))
	for i, x := range m.Months {
		out[i] = x.Amount
	}
	return out
}
