package reports

import (
	"context"
	"errors"
	"testing"
)

func TestOverlapBetweenRefusesBadInput(t *testing.T) {
	l := newLedger(t)
	ctx := context.Background()
	casa := l.tag(0, "Casa")
	ok := Filter{From: "2026-01-01", To: "2026-01-31"}
	tests := []struct {
		name string
		f    Filter
		kind Kind
		b    int64
		want error
	}{
		{"unknown kind", ok, Kind("transfer"), casa, ErrUnknownKind},
		{"bad range", Filter{From: "2026-02-01", To: "2026-01-01"}, KindExpense, casa, ErrRangeInvalid},
		{"unknown tag", ok, KindExpense, 4242, ErrUnknownTag},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := OverlapBetween(ctx, l.conn, tt.f, tt.kind, casa, tt.b); !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
		})
	}
}

// Tags that spent the same amount are listed by name (case-insensitive), in the breakdown and in
// the month-by-month series alike.
func TestTiedTagsAreOrderedByName(t *testing.T) {
	l := newLedger(t)
	zebra := l.tag(0, "zebra")
	alfa := l.tag(0, "Alfa")
	l.spend("2026-01-05", 1000, l.bank, zebra)
	l.spend("2026-01-06", 1000, l.bank, alfa)
	f := Filter{From: "2026-01-01", To: "2026-01-31"}

	b, err := SpendingByTag(context.Background(), l.conn, f, KindExpense, Grouping{})
	if err != nil {
		t.Fatal(err)
	}
	if len(b.Rows) != 2 || b.Rows[0].TagID != alfa || b.Rows[1].TagID != zebra {
		t.Fatalf("breakdown rows = %+v", b.Rows)
	}
	m, err := SpendingByTagMonthly(context.Background(), l.conn, f, KindExpense, Grouping{})
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Series) != 2 || m.Series[0].TagID != alfa || m.Series[1].TagID != zebra {
		t.Fatalf("monthly series = %+v", m.Series)
	}
}

// The month-by-month and the comparison reports refuse the same bad input as the others.
func TestMonthlyAndCompareRefuseBadInput(t *testing.T) {
	l := newLedger(t)
	ctx := context.Background()
	casa := l.tag(0, "Casa")
	ok := Filter{From: "2026-01-01", To: "2026-01-31"}
	if _, err := SpendingByTagMonthly(ctx, l.conn, ok, Kind("transfer"), Grouping{}); !errors.Is(err, ErrUnknownKind) {
		t.Errorf("monthly, unknown kind: %v", err)
	}
	bad := Filter{From: "2026-02-01", To: "2026-01-01"}
	if _, err := SpendingByTagMonthly(ctx, l.conn, bad, KindExpense, Grouping{}); !errors.Is(err, ErrRangeInvalid) {
		t.Errorf("monthly, bad range: %v", err)
	}
	if _, err := SpendingByTags(ctx, l.conn, ok, KindExpense, []int64{casa, 4242}); !errors.Is(err, ErrUnknownTag) {
		t.Errorf("compare, unknown tag: %v", err)
	}
}
