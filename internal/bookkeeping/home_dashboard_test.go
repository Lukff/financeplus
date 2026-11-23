package bookkeeping_test

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"testing"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/db"

	"financeplus/internal/schedule/businessday"
)

func TestHomeLayoutDefaultSetGet(t *testing.T) {
	ctx := context.Background()
	f := newSchedFixture(t)
	got, err := bookkeeping.HomeLayout(ctx, f.conn)
	if err != nil || !slices.Equal(got, bookkeeping.HomeCards) {
		t.Fatalf("default = %v, %v", got, err)
	}

	tests := []struct {
		name string
		in   []string
		want []string
	}{
		{"reorder and hide", []string{"cashflow", "upcoming"}, []string{"cashflow", "upcoming"}},
		{"unknown ids dropped", []string{"nope", "spending", "", "networth"}, []string{"spending", "networth"}},
		{"duplicates dropped", []string{"upcoming", "upcoming", "networth", "upcoming"}, []string{"upcoming", "networth"}},
		{"the retired budget card becomes spending, in its first place", []string{"networth", "budget", "upcoming", "spending"}, []string{"networth", "spending", "upcoming"}},
		{"everything off is valid", []string{}, []string{}},
		{"nil is everything off", nil, []string{}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := bookkeeping.SetHomeLayout(ctx, f.conn, tc.in); err != nil {
				t.Fatal(err)
			}
			got, err := bookkeeping.HomeLayout(ctx, f.conn)
			if err != nil || !slices.Equal(got, tc.want) {
				t.Errorf("layout = %v (%v), want %v", got, err, tc.want)
			}
			f.integrity()
		})
	}
}

func TestHomeLayoutStoredLegacy(t *testing.T) {
	ctx := context.Background()
	f := newSchedFixture(t)
	if err := db.SetMeta(ctx, f.conn, bookkeeping.MetaHomeLayout, `{"cards":["upcoming","budget","spending","cashflow"]}`); err != nil {
		t.Fatal(err)
	}
	got, err := bookkeeping.HomeLayout(ctx, f.conn)
	if err != nil || !slices.Equal(got, []string{"upcoming", "spending", "cashflow"}) {
		t.Errorf("old layout = %v, %v", got, err)
	}
}

func TestSetHomeLayoutCounter(t *testing.T) {
	ctx := context.Background()
	f := newSchedFixture(t)
	start := f.counter()

	// Setting the default layout while nothing is stored changes nothing.
	if _, err := bookkeeping.SetHomeLayout(ctx, f.conn, bookkeeping.DefaultHomeLayout()); err != nil {
		t.Fatal(err)
	}
	if f.counter() != start {
		t.Errorf("unchanged set bumped the counter: %d -> %d", start, f.counter())
	}

	if _, err := bookkeeping.SetHomeLayout(ctx, f.conn, []string{"spending", "upcoming"}); err != nil {
		t.Fatal(err)
	}
	if f.counter() != start+1 {
		t.Errorf("changed set: counter %d, want %d", f.counter(), start+1)
	}
	// Same layout, even sent with noise that cleans to it: no write.
	if _, err := bookkeeping.SetHomeLayout(ctx, f.conn, []string{"spending", "x", "upcoming", "spending", "budget"}); err != nil {
		t.Fatal(err)
	}
	if f.counter() != start+1 {
		t.Errorf("repeated set bumped the counter: %d", f.counter())
	}
	f.integrity()
}

func TestSetHomeLayoutTooLong(t *testing.T) {
	f := newSchedFixture(t)
	start := f.counter()
	ids := make([]string, bookkeeping.MaxHomeLayoutIDs+1)
	_, err := bookkeeping.SetHomeLayout(context.Background(), f.conn, ids)
	if !errors.Is(err, bookkeeping.ErrHomeLayoutInvalid) {
		t.Errorf("err = %v, want home_layout_invalid", err)
	}
	if f.counter() != start {
		t.Error("a refused set must not bump the counter")
	}
}

func TestHomeLayoutCorruptMetaFallsBackToDefault(t *testing.T) {
	ctx := context.Background()
	f := newSchedFixture(t)
	for _, raw := range []string{"not json", `{"cards":null}`, `{}`} {
		if err := db.SetMeta(ctx, f.conn, bookkeeping.MetaHomeLayout, raw); err != nil {
			t.Fatal(err)
		}
		got, err := bookkeeping.HomeLayout(ctx, f.conn)
		if err != nil || !slices.Equal(got, bookkeeping.HomeCards) {
			t.Errorf("%q -> %v, %v", raw, got, err)
		}
	}
}

func TestHomeLayoutTravelsWithASnapshot(t *testing.T) {
	ctx := context.Background()
	f := newSchedFixture(t)
	if _, err := bookkeeping.SetHomeLayout(ctx, f.conn, []string{"networth", "upcoming"}); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(t.TempDir(), "copy.db")
	if err := db.Backup(ctx, f.conn, dest); err != nil {
		t.Fatal(err)
	}
	copyConn, err := db.Open(ctx, dest)
	if err != nil {
		t.Fatal(err)
	}
	defer copyConn.Close()
	got, err := bookkeeping.HomeLayout(ctx, copyConn)
	if err != nil || !slices.Equal(got, []string{"networth", "upcoming"}) {
		t.Errorf("copy layout = %v, %v", got, err)
	}
}

func TestHomeUpcoming(t *testing.T) {
	ctx := context.Background()
	f := newSchedFixture(t)
	const today = "2026-10-15"

	// Rent on day 5 (known amount), a bill on day 25 (known), and one whose amount is unknown.
	f.create(f.rent(today, businessday.None))
	pay := f.rent(today, businessday.None)
	pay.Name, pay.Amount, pay.Rule = "Internet", 9990, rule(t, "25 *")
	pay.Payee = nil
	f.create(pay)
	unknown := f.rent(today, businessday.None)
	unknown.Name, unknown.AmountState, unknown.Amount, unknown.Rule, unknown.Payee = "Luz", bookkeeping.AmountUnknown, 0, rule(t, "20 *"), nil
	f.create(unknown)

	// A card with a closed unpaid statement (due 2026-10-20) and an open one (due 2026-11-20).
	card, err := bookkeeping.CreateAccount(ctx, f.conn, bookkeeping.NewAccount{Name: "Visa", Kind: bookkeeping.KindCreditCard, GroupName: "Cartões", ClosingDay: 10, DueDay: 20})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []struct {
		date   string
		amount int64
	}{{"2026-10-05", 20000}, {"2026-10-12", 5000}} {
		if _, err := bookkeeping.PostEntry(ctx, f.conn, bookkeeping.EntryInput{Kind: bookkeeping.EntryExpense, Amount: p.amount, FromID: card, Date: p.date, Description: "Compra"}); err != nil {
			t.Fatal(err)
		}
	}
	// A card without a cycle is skipped, not an error.
	if _, err := bookkeeping.CreateAccount(ctx, f.conn, bookkeeping.NewAccount{Name: "Sem ciclo", Kind: bookkeeping.KindCreditCard, GroupName: "Cartões"}); err != nil {
		t.Fatal(err)
	}
	start := f.counter()

	all, err := bookkeeping.HomeUpcoming(ctx, f.conn, today, 20)
	if err != nil {
		t.Fatal(err)
	}
	type row struct {
		date, kind string
		amount     int64
	}
	var got []row
	for _, it := range all {
		if it.Amount <= 0 {
			t.Errorf("non-positive amount: %+v", it)
		}
		got = append(got, row{it.Date, it.Kind, it.Amount})
	}
	if len(got) < 5 {
		t.Fatalf("rows = %v", got)
	}
	want := []row{
		{"2026-10-20", "statement", 20000},
		{"2026-10-25", "forecast", 9990},
		{"2026-11-05", "forecast", 150000},
		{"2026-11-20", "statement", 5000},
	}
	for i, w := range want {
		if got[i] != w {
			t.Errorf("row %d = %+v, want %+v (all: %v)", i, got[i], w, got)
		}
	}
	for _, it := range all {
		if it.Description == "Luz" {
			t.Errorf("a forecast without an amount must be skipped: %+v", it)
		}
		if it.Date < today {
			t.Errorf("overdue item listed: %+v", it)
		}
	}
	if !all[0].Estimated && all[0].Month == "" {
		t.Errorf("statement item without month: %+v", all[0])
	}
	// Ordering is by date and the limit cuts after sorting.
	for i := 1; i < len(all); i++ {
		if all[i].Date < all[i-1].Date {
			t.Errorf("not sorted: %v", got)
		}
	}
	top, err := bookkeeping.HomeUpcoming(ctx, f.conn, today, 2)
	if err != nil || len(top) != 2 || top[0].Date != "2026-10-20" || top[1].Date != "2026-10-25" {
		t.Errorf("limit 2 = %+v, %v", top, err)
	}
	def, _ := bookkeeping.HomeUpcoming(ctx, f.conn, today, 0)
	if len(def) != 5 {
		t.Errorf("default limit gave %d items", len(def))
	}

	// Read only: nothing written, forecasts still outside the balances.
	if f.counter() != start {
		t.Error("Upcoming must not bump the counter")
	}
	f.integrity()
	home, err := bookkeeping.Home(ctx, f.conn, today)
	if err != nil {
		t.Fatal(err)
	}
	if home.Expenses != 25000 {
		t.Errorf("forecasts leaked into the month: expenses = %d", home.Expenses)
	}

	if _, err := bookkeeping.HomeUpcoming(ctx, f.conn, "bad", 5); err == nil {
		t.Error("a bad date must be refused")
	}
}

func TestHomeUpcomingPaidStatementIsLeftOut(t *testing.T) {
	ctx := context.Background()
	f := newSchedFixture(t)
	const today = "2026-10-15"
	card, err := bookkeeping.CreateAccount(ctx, f.conn, bookkeeping.NewAccount{Name: "Visa", Kind: bookkeeping.KindCreditCard, GroupName: "Cartões", ClosingDay: 10, DueDay: 20})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := bookkeeping.PostEntry(ctx, f.conn, bookkeeping.EntryInput{Kind: bookkeeping.EntryExpense, Amount: 20000, FromID: card, Date: "2026-09-05", Description: "Compra"}); err != nil {
		t.Fatal(err)
	}
	// The September statement (closed 09-10, due 09-20) is in the past: not listed.
	got, err := bookkeeping.HomeUpcoming(ctx, f.conn, today, 5)
	if err != nil || len(got) != 0 {
		t.Errorf("got %+v, %v", got, err)
	}
}

func TestHomeHiddenTrees(t *testing.T) {
	ctx := context.Background()
	f := newSchedFixture(t)
	got, err := bookkeeping.HomeHiddenTrees(ctx, f.conn)
	if err != nil || len(got) != 0 {
		t.Fatalf("default = %v, %v", got, err)
	}
	start := f.counter()

	got, err = bookkeeping.SetHomeHiddenTrees(ctx, f.conn, []int64{9, 3, 0, -2, 9})
	if err != nil || !slices.Equal(got, []int64{3, 9}) {
		t.Fatalf("set = %v, %v", got, err)
	}
	if f.counter() != start+1 {
		t.Errorf("changed set: counter %d, want %d", f.counter(), start+1)
	}
	if _, err := bookkeeping.SetHomeHiddenTrees(ctx, f.conn, []int64{3, 9, 3}); err != nil {
		t.Fatal(err)
	}
	if f.counter() != start+1 {
		t.Errorf("same set bumped the counter: %d", f.counter())
	}
	got, _ = bookkeeping.HomeHiddenTrees(ctx, f.conn)
	if !slices.Equal(got, []int64{3, 9}) {
		t.Errorf("read back = %v", got)
	}
	if got, err = bookkeeping.SetHomeHiddenTrees(ctx, f.conn, nil); err != nil || len(got) != 0 {
		t.Errorf("clear = %v, %v", got, err)
	}

	tooMany := make([]int64, bookkeeping.MaxHomeHiddenTrees+1)
	if _, err := bookkeeping.SetHomeHiddenTrees(ctx, f.conn, tooMany); !errors.Is(err, bookkeeping.ErrHomeHiddenTreesInvalid) {
		t.Errorf("too many ids: err = %v", err)
	}

	if err := db.SetMeta(ctx, f.conn, bookkeeping.MetaHomeHiddenTrees, `garbage`); err != nil {
		t.Fatal(err)
	}
	if got, err = bookkeeping.HomeHiddenTrees(ctx, f.conn); err != nil || len(got) != 0 {
		t.Errorf("unreadable = %v, %v", got, err)
	}
	f.integrity()
}
