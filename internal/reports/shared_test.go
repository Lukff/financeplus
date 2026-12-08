package reports

import (
	"context"
	"reflect"
	"testing"
)

func TestSpendingByTagShared(t *testing.T) {
	l := newLedger(t)
	food := l.tag(0, "Food")
	rest := l.tag(food, "Restaurants")
	trip := l.tag(0, "Trip")
	who := l.tag(0, "Who")
	l.spend("2026-03-01", 1000, l.bank, rest, trip, who)
	l.spend("2026-03-02", 500, l.bank, rest)
	l.spend("2026-03-03", 200, l.card, food, trip)
	l.spend("2026-04-01", 9000, l.bank, food, trip) // outside the period
	l.refund("2026-03-06", 100, rest, trip)
	l.forecast("2026-03-07", 7000, food, trip)

	got := func(f Filter, parent int64) []Shared {
		t.Helper()
		b, err := SpendingByTag(context.Background(), l.conn, f, KindExpense, Grouping{ParentID: parent})
		if err != nil {
			t.Fatal(err)
		}
		return b.Shared
	}
	march := year("2026-03-01", "2026-03-31")
	want := []Shared{{food, trip, 1100}, {food, who, 1000}, {trip, who, 1000}}
	if g := got(march, 0); !reflect.DeepEqual(g, want) {
		t.Errorf("shared = %+v, want %+v", g, want)
	}
	card := march
	card.AccountIDs = []int64{l.card}
	if g := got(card, 0); !reflect.DeepEqual(g, []Shared{{food, trip, 200}}) {
		t.Errorf("by account = %+v", g)
	}
	if g := got(march, food); len(g) != 0 {
		t.Errorf("inside a tree = %+v", g)
	}
}
