package reports

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"financeplus/internal/bookkeeping"
)

func (l *ledger) transfer(date string, amount, from, to int64) {
	l.t.Helper()
	if _, err := bookkeeping.PostEntry(context.Background(), l.conn, bookkeeping.EntryInput{
		Kind: bookkeeping.EntryTransfer, Amount: amount, FromID: from, ToID: to, Date: date}); err != nil {
		l.t.Fatal(err)
	}
}

// account creates an account with an opening balance on a date (natural terms).
func (l *ledger) account(name string, kind bookkeeping.Kind, opening int64, date string) int64 {
	l.t.Helper()
	id, err := bookkeeping.CreateAccount(context.Background(), l.conn, bookkeeping.NewAccount{Name: name, Kind: kind,
		GroupName: "G " + name, OpeningBalance: &opening, OpeningDate: date,
		OpeningDescription: "Opening", OpeningAccountName: "Opening balances"})
	if err != nil {
		l.t.Fatal(err)
	}
	return id
}

func (l *ledger) netWorth(f Filter, today string) []NetWorthPoint {
	l.t.Helper()
	s, err := NetWorth(context.Background(), l.conn, f, today)
	if err != nil {
		l.t.Fatal(err)
	}
	return s.Points
}

func nets(ps []NetWorthPoint) map[string]int64 {
	out := map[string]int64{}
	for _, p := range ps {
		out[p.Month] = p.Net
	}
	return out
}

func TestNetWorthSeries(t *testing.T) {
	const today = "2026-12-31"
	tests := []struct {
		name  string
		setup func(l *ledger)
		f     func(l *ledger) Filter
		today string
		want  []NetWorthPoint
	}{
		{
			name:  "empty ledger is zero filled",
			setup: func(l *ledger) {},
			f:     func(*ledger) Filter { return Filter{From: "2026-01-01", To: "2026-03-31"} },
			today: today,
			want: []NetWorthPoint{
				{Month: "2026-01", Date: "2026-01-31"}, {Month: "2026-02", Date: "2026-02-28"}, {Month: "2026-03", Date: "2026-03-31"}},
		},
		{
			name: "opening balance mid-period counts from its date, history before the range is folded in",
			setup: func(l *ledger) {
				l.account("Savings", bookkeeping.KindSavings, 100000, "2025-11-15") // before the range
				l.account("Fund", bookkeeping.KindSavings, 50000, "2026-03-10")     // mid-range
			},
			f:     func(*ledger) Filter { return Filter{From: "2026-01-01", To: "2026-04-30"} },
			today: today,
			want: []NetWorthPoint{
				{Month: "2026-01", Date: "2026-01-31", Assets: 100000, Net: 100000},
				{Month: "2026-02", Date: "2026-02-28", Assets: 100000, Net: 100000},
				{Month: "2026-03", Date: "2026-03-31", Assets: 150000, Net: 150000},
				{Month: "2026-04", Date: "2026-04-30", Assets: 150000, Net: 150000}},
		},
		{
			name: "card debt lowers net worth and paying it moves nothing in net",
			setup: func(l *ledger) {
				l.earn("2026-01-05", 300000, l.bank)
				l.spend("2026-02-10", 80000, l.card)            // owed
				l.transfer("2026-03-05", 50000, l.bank, l.card) // pays part of it
			},
			f:     func(*ledger) Filter { return Filter{From: "2026-01-01", To: "2026-03-31"} },
			today: today,
			want: []NetWorthPoint{
				{Month: "2026-01", Date: "2026-01-31", Assets: 300000, Net: 300000},
				{Month: "2026-02", Date: "2026-02-28", Assets: 300000, Liabilities: 80000, Net: 220000},
				{Month: "2026-03", Date: "2026-03-31", Assets: 250000, Liabilities: 30000, Net: 220000}},
		},
		{
			name: "transfer between assets leaves the net unchanged",
			setup: func(l *ledger) {
				l.earn("2026-01-05", 100000, l.bank)
				l.transfer("2026-02-03", 40000, l.bank, l.wallet)
			},
			f:     func(*ledger) Filter { return Filter{From: "2026-01-01", To: "2026-02-28"} },
			today: today,
			want: []NetWorthPoint{
				{Month: "2026-01", Date: "2026-01-31", Assets: 100000, Net: 100000},
				{Month: "2026-02", Date: "2026-02-28", Assets: 100000, Net: 100000}},
		},
		{
			name: "forecast entries never count",
			setup: func(l *ledger) {
				l.earn("2026-01-05", 100000, l.bank)
				l.forecast("2026-01-20", 30000)
			},
			f:     func(*ledger) Filter { return Filter{From: "2026-01-01", To: "2026-01-31"} },
			today: today,
			want:  []NetWorthPoint{{Month: "2026-01", Date: "2026-01-31", Assets: 100000, Net: 100000}},
		},
		{
			name: "leap-day month end, and a movement on the first of the next month belongs to it",
			setup: func(l *ledger) {
				l.earn("2028-02-29", 70000, l.bank)
				l.earn("2028-03-01", 10000, l.bank)
			},
			f:     func(*ledger) Filter { return Filter{From: "2028-01-01", To: "2028-03-31"} },
			today: "2030-01-01",
			want: []NetWorthPoint{
				{Month: "2028-01", Date: "2028-01-31"},
				{Month: "2028-02", Date: "2028-02-29", Assets: 70000, Net: 70000},
				{Month: "2028-03", Date: "2028-03-31", Assets: 80000, Net: 80000}},
		},
		{
			name: "the current month is measured as of today and later months are left out",
			setup: func(l *ledger) {
				l.earn("2026-05-10", 100000, l.bank)
				l.earn("2026-05-25", 5000, l.bank) // after today: not yet
			},
			f:     func(*ledger) Filter { return Filter{From: "2026-04-01", To: "2026-08-31"} },
			today: "2026-05-20",
			want: []NetWorthPoint{
				{Month: "2026-04", Date: "2026-04-30"},
				{Month: "2026-05", Date: "2026-05-20", Assets: 100000, Net: 100000}},
		},
		{
			name:  "a range entirely ahead has no points",
			setup: func(l *ledger) {},
			f:     func(*ledger) Filter { return Filter{From: "2027-01-01", To: "2027-03-31"} },
			today: "2026-05-20",
			want:  []NetWorthPoint{},
		},
		{
			name: "account filter narrows to the accounts, the tag filter does not apply",
			setup: func(l *ledger) {
				l.earn("2026-01-05", 100000, l.bank)
				l.earn("2026-01-06", 7000, l.wallet)
				l.spend("2026-02-01", 20000, l.card)
			},
			f: func(l *ledger) Filter {
				return Filter{From: "2026-01-01", To: "2026-02-28", AccountIDs: []int64{l.bank, l.card}, TagIDs: []int64{999}, IncludeUntagged: true}
			},
			today: today,
			want: []NetWorthPoint{
				{Month: "2026-01", Date: "2026-01-31", Assets: 100000, Net: 100000},
				{Month: "2026-02", Date: "2026-02-28", Assets: 100000, Liabilities: 20000, Net: 80000}},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			l := newLedger(t)
			tc.setup(l)
			before := l.counter()
			got := l.netWorth(tc.f(l), tc.today)
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("points\n got %+v\nwant %+v", got, tc.want)
			}
			if l.counter() != before {
				t.Error("a report must not bump the change counter")
			}
			l.integrity()
		})
	}
}

func TestNetWorthClosedAndHiddenAccountsCountWhileTheyHadBalance(t *testing.T) {
	l := newLedger(t)
	old := l.account("Old", bookkeeping.KindSavings, 90000, "2026-01-10")
	l.transfer("2026-03-15", 90000, old, l.bank) // emptied, then closed
	if err := bookkeeping.SetAccountClosed(context.Background(), l.conn, old, true); err != nil {
		t.Fatal(err)
	}
	hid := l.account("Hidden", bookkeeping.KindSavings, 10000, "2026-02-01")
	if err := bookkeeping.SetAccountHidden(context.Background(), l.conn, hid, true); err != nil {
		t.Fatal(err)
	}
	got := l.netWorth(Filter{From: "2026-01-01", To: "2026-04-30"}, "2026-12-31")
	want := map[string]int64{"2026-01": 90000, "2026-02": 100000, "2026-03": 100000, "2026-04": 100000}
	if !reflect.DeepEqual(nets(got), want) {
		t.Errorf("nets = %v, want %v", nets(got), want)
	}
	// Filtering by the closed account alone shows it holding money until the transfer.
	got = l.netWorth(Filter{From: "2026-01-01", To: "2026-04-30", AccountIDs: []int64{old}}, "2026-12-31")
	want = map[string]int64{"2026-01": 90000, "2026-02": 90000, "2026-03": 0, "2026-04": 0}
	if !reflect.DeepEqual(nets(got), want) {
		t.Errorf("closed account nets = %v, want %v", nets(got), want)
	}
}

func TestNetWorthEmptyFromStartsAtFirstMovement(t *testing.T) {
	l := newLedger(t)
	l.earn("2026-02-10", 1000, l.bank)
	got := l.netWorth(Filter{To: "2026-04-30"}, "2026-12-31")
	if len(got) != 3 || got[0].Month != "2026-02" || got[2].Net != 1000 {
		t.Errorf("got %+v", got)
	}
	empty := newLedger(t)
	if got := empty.netWorth(Filter{To: "2026-04-30"}, "2026-12-31"); len(got) != 0 {
		t.Errorf("empty ledger with open start: %+v", got)
	}
}

func TestNetWorthValidation(t *testing.T) {
	l := newLedger(t)
	ctx := context.Background()
	if _, err := NetWorth(ctx, l.conn, Filter{From: "2026-02-01", To: "2026-01-01"}, "2026-12-31"); !errors.Is(err, ErrRangeInvalid) {
		t.Errorf("reversed range: %v", err)
	}
	if _, err := NetWorth(ctx, l.conn, Filter{To: "nope"}, "2026-12-31"); !errors.Is(err, ErrRangeInvalid) {
		t.Errorf("open start, bad to: %v", err)
	}
	if _, err := NetWorth(ctx, l.conn, Filter{From: "2026-01-01", To: "2026-02-01", AccountIDs: []int64{l.expenses}}, "2026-12-31"); !errors.Is(err, ErrUnknownAccount) {
		t.Errorf("non-real account: %v", err)
	}
	if _, err := NetWorth(ctx, l.conn, Filter{From: "2026-01-01", To: "2026-02-01"}, "nope"); !errors.Is(err, ErrTodayInvalid) {
		t.Errorf("bad today: %v", err)
	}
}

// The last point must be exactly what the Home screen shows as net worth on the same day.
func TestNetWorthLastPointEqualsHome(t *testing.T) {
	l := newLedger(t)
	ctx := context.Background()
	l.account("Savings", bookkeeping.KindSavings, 250000, "2026-01-02")
	l.account("Loan", bookkeeping.KindLoan, 120000, "2026-01-02")
	l.earn("2026-02-10", 400000, l.bank)
	l.spend("2026-03-05", 90000, l.card)
	l.spend("2026-03-06", 1500, l.wallet)
	l.transfer("2026-04-01", 30000, l.bank, l.wallet)
	l.forecast("2026-04-20", 77777)
	const today = "2026-04-28"
	h, err := bookkeeping.Home(ctx, l.conn, today)
	if err != nil {
		t.Fatal(err)
	}
	pts := l.netWorth(Filter{From: "2025-05-01", To: "2026-04-30"}, today)
	last := pts[len(pts)-1]
	if last.Date != today || last.Net != h.NetWorth || last.Assets != h.AssetsTotal || last.Liabilities != h.LiabilitiesTotal {
		t.Errorf("last point %+v, Home net %d assets %d liabilities %d", last, h.NetWorth, h.AssetsTotal, h.LiabilitiesTotal)
	}
	if h.NetWorth == 0 || h.LiabilitiesTotal == 0 {
		t.Error("fixture should have a nonzero net worth and debt")
	}
}

func TestNetWorthTenThousandEntries(t *testing.T) {
	if testing.Short() {
		t.Skip("large ledger")
	}
	l, _ := fill(t, 10000)
	ctx := context.Background()
	for name, f := range map[string]Filter{
		"all months":     {From: "2025-01-01", To: "2026-12-31"},
		"account filter": {From: "2025-01-01", To: "2026-12-31", AccountIDs: []int64{l.bank, l.card}},
		"open start":     {To: "2026-12-31"},
	} {
		start := time.Now()
		if _, err := NetWorth(ctx, l.conn, f, "2026-12-31"); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		d := time.Since(start)
		t.Logf("net worth, %s: %v", name, d)
		if d > 300*time.Millisecond {
			t.Errorf("net worth, %s took %v, want under 300ms", name, d)
		}
	}
	if issues, err := bookkeeping.CheckIntegrity(ctx, l.conn); err != nil || len(issues) != 0 {
		t.Errorf("integrity: %v %v", issues, err)
	}
}

func BenchmarkNetWorth10k(b *testing.B) {
	l, _ := fill(b, 10000)
	f := Filter{From: "2025-01-01", To: "2026-12-31"}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := NetWorth(context.Background(), l.conn, f, "2026-12-31"); err != nil {
			b.Fatal(err)
		}
	}
}
