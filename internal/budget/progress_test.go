package budget

import (
	"context"
	"fmt"
	"reflect"
	"testing"
	"time"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/db"
)

const today = "2026-10-29"

func (f *fixture) expenses() int64 {
	id, err := db.RootAccountID(context.Background(), f.conn, "expense")
	if err != nil {
		f.t.Fatal(err)
	}
	return id
}

func (f *fixture) spend(date string, amount, from int64, tags ...int64) {
	f.t.Helper()
	if _, err := bookkeeping.PostEntry(context.Background(), f.conn, bookkeeping.EntryInput{
		Kind: bookkeeping.EntryExpense, Amount: amount, FromID: from, Date: date, TagIDs: tags}); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) twoSided(date, status string, expensesAmount int64, tags ...int64) {
	f.t.Helper()
	ctx := context.Background()
	exp := f.expenses()
	id, err := bookkeeping.PostTransaction(ctx, f.conn, bookkeeping.TransactionInput{Date: date, Status: status,
		Splits: []bookkeeping.SplitInput{{AccountID: exp, Amount: bookkeeping.Amt(expensesAmount)},
			{AccountID: f.bank, Amount: bookkeeping.Amt(-expensesAmount)}}})
	if err != nil {
		f.t.Fatal(err)
	}
	splits, _ := db.ListTransactionSplits(ctx, f.conn, id)
	for _, s := range splits {
		if s.AccountID == exp && len(tags) > 0 {
			if err := bookkeeping.ReplaceSplitTags(ctx, f.conn, s.ID, tags); err != nil {
				f.t.Fatal(err)
			}
		}
	}
}

func (f *fixture) progress(month string) MonthProgress {
	f.t.Helper()
	p, err := Progress(context.Background(), f.conn, month, today)
	if err != nil {
		f.t.Fatal(err)
	}
	return p
}

func (f *fixture) item(month string, id int64) Item {
	f.t.Helper()
	for _, it := range f.progress(month).Items {
		if it.ID == id {
			return it
		}
	}
	f.t.Fatalf("budget %d not in %s", id, month)
	return Item{}
}

func TestProgressStates(t *testing.T) {
	cases := []struct {
		spent     int64
		state     string
		percent   int64
		remaining int64
	}{
		{0, StateWithin, 0, 10000},
		{7999, StateWithin, 79, 2001},
		{8000, StateNear, 80, 2000}, // exactly 80%
		{10000, StateNear, 100, 0},  // exactly 100% is still near
		{10001, StateOver, 100, -1}, // one centavo above
		{15000, StateOver, 150, -5000},
	}
	for _, c := range cases {
		t.Run(fmt.Sprint(c.spent), func(t *testing.T) {
			f := newFixture(t)
			id := f.create(Input{TagID: f.food, Amount: 10000})
			if c.spent > 0 {
				f.spend("2026-10-05", c.spent, f.bank, f.food)
			}
			it := f.item("2026-10", id)
			if it.State != c.state || it.Percent != c.percent || it.Remaining != c.remaining ||
				it.Realized != c.spent || it.Planned != 10000 {
				t.Fatalf("%+v", it)
			}
		})
	}
}

func TestProgressRefundLowersRealized(t *testing.T) {
	f := newFixture(t)
	id := f.create(Input{TagID: f.food, Amount: 10000})
	f.spend("2026-10-02", 9000, f.bank, f.food)
	f.twoSided("2026-10-10", bookkeeping.StatusPosted, -3000, f.food) // credit on Expenses
	it := f.item("2026-10", id)
	if it.Realized != 6000 || it.State != StateWithin {
		t.Fatalf("%+v", it)
	}
}

func TestProgressMonthsAndInstallmentDates(t *testing.T) {
	// A purchase billed in installments is one entry per cycle date; each counts in its own month.
	f := newFixture(t)
	id := f.create(Input{TagID: f.food, Amount: 10000})
	f.spend("2026-08-31", 3000, f.card1, f.food)
	f.spend("2026-09-30", 3000, f.card1, f.food)
	f.spend("2026-10-01", 3000, f.card1, f.food)
	f.spend("2026-11-01", 3000, f.card1, f.food)
	for month, want := range map[string]int64{"2026-08": 3000, "2026-09": 3000, "2026-10": 3000, "2026-11": 3000, "2026-07": 0} {
		if got := f.item(month, id).Realized; got != want {
			t.Errorf("%s realized = %d, want %d", month, got, want)
		}
	}
}

func TestProgressForecast(t *testing.T) {
	f := newFixture(t)
	id := f.create(Input{TagID: f.food, Amount: 10000})
	f.spend("2026-10-05", 2000, f.bank, f.food)
	f.twoSided("2026-10-29", bookkeeping.StatusForecast, 700, f.food)  // today: not ahead
	f.twoSided("2026-10-30", bookkeeping.StatusForecast, 1100, f.food) // ahead
	f.twoSided("2026-10-31", bookkeeping.StatusForecast, 400, f.rst)   // ahead, child tag
	f.twoSided("2026-10-31", bookkeeping.StatusForecast, 900, f.fun)   // other tag
	f.twoSided("2026-11-02", bookkeeping.StatusForecast, 5000, f.food) // other month
	it := f.item("2026-10", id)
	if it.Realized != 2000 {
		t.Fatalf("forecast must not count in realized: %+v", it)
	}
	if it.ForecastAhead == nil || *it.ForecastAhead != 1500 {
		t.Fatalf("forecastAhead = %v, want 1500", it.ForecastAhead)
	}
	// Other months carry no forecast line, even a future one.
	for _, m := range []string{"2026-09", "2026-11"} {
		p := f.progress(m)
		if len(p.Items) != 1 || p.Items[0].ForecastAhead != nil || p.Current {
			t.Fatalf("%s: %+v", m, p)
		}
	}
	if !f.progress("2026-10").Current {
		t.Fatal("october is the current month")
	}
	// A budget with nothing ahead still shows the line, at zero.
	g := f.create(Input{TagID: f.fun, Amount: 5000, AccountIDs: []int64{f.card1}})
	if a := f.item("2026-10", g).ForecastAhead; a == nil || *a != 0 {
		t.Fatalf("forecastAhead = %v, want 0", a)
	}
}

func TestProgressAccountNarrowing(t *testing.T) {
	f := newFixture(t)
	both := f.create(Input{TagID: f.food, Amount: 10000, AccountIDs: []int64{f.card1, f.card2}})
	one := f.create(Input{TagID: f.fun, Amount: 10000, AccountIDs: []int64{f.card1}})
	all := f.create(Input{TagID: f.rst, Amount: 10000})
	f.spend("2026-10-02", 100, f.card1, f.food)
	f.spend("2026-10-03", 200, f.card2, f.food)
	f.spend("2026-10-04", 400, f.bank, f.food) // outside the narrowing
	f.spend("2026-10-05", 800, f.card2, f.fun) // not card1
	f.spend("2026-10-06", 1600, f.card1, f.fun)
	f.spend("2026-10-07", 3200, f.bank, f.rst)
	if got := f.item("2026-10", both).Realized; got != 300 {
		t.Errorf("two cards = %d", got)
	}
	if got := f.item("2026-10", one).Realized; got != 1600 {
		t.Errorf("card 1 only = %d", got)
	}
	if got := f.item("2026-10", all).Realized; got != 3200 {
		t.Errorf("every account = %d", got)
	}
}

func TestProgressParentAndChild(t *testing.T) {
	f := newFixture(t)
	parent := f.create(Input{TagID: f.food, Amount: 10000})
	child := f.create(Input{TagID: f.rst, Amount: 3000})
	f.spend("2026-10-02", 1000, f.bank, f.food)
	f.spend("2026-10-03", 2500, f.bank, f.rst)
	f.spend("2026-10-04", 700, f.bank, f.fun)
	if p := f.item("2026-10", parent); p.Realized != 3500 {
		t.Errorf("parent counts the child: %+v", p)
	}
	if c := f.item("2026-10", child); c.Realized != 2500 || c.State != StateNear {
		t.Errorf("child: %+v", c)
	}
}

func TestProgressExceptionVersusDefault(t *testing.T) {
	f := newFixture(t)
	def := f.create(Input{TagID: f.food, Amount: 10000})
	ex, err := CreateException(context.Background(), f.conn, def, "2026-09")
	if err != nil {
		t.Fatal(err)
	}
	if err := Update(context.Background(), f.conn, ex.ID, Change{TagID: f.food, Amount: 20000}); err != nil {
		t.Fatal(err)
	}
	f.spend("2026-09-10", 15000, f.bank, f.food)
	f.spend("2026-10-10", 15000, f.bank, f.food)
	if s := f.progress("2026-09").Items; len(s) != 1 || s[0].Planned != 20000 || s[0].State != StateWithin {
		t.Errorf("september uses the exception: %+v", s)
	}
	if s := f.progress("2026-10").Items; len(s) != 1 || s[0].Planned != 10000 || s[0].State != StateOver || !s[0].FromDefault {
		t.Errorf("october uses the default: %+v", s)
	}
}

func TestProgressHiddenTagAndEmptyMonth(t *testing.T) {
	f := newFixture(t)
	id := f.create(Input{TagID: f.fun, Amount: 10000})
	f.spend("2026-10-02", 4000, f.bank, f.fun)
	if err := bookkeeping.SetTagHidden(context.Background(), f.conn, f.fun, true); err != nil {
		t.Fatal(err)
	}
	if it := f.item("2026-10", id); it.Realized != 4000 {
		t.Errorf("a hidden tag keeps its figure: %+v", it)
	}
	e := newFixture(t)
	p := e.progress("2026-10")
	if p.Items == nil || len(p.Items) != 0 {
		t.Errorf("empty month must be an empty list, got %#v", p.Items)
	}
	if _, err := Progress(context.Background(), e.conn, "2026-13", today); err == nil {
		t.Error("an invalid month must be refused")
	}
}

func TestProgressReadsOnly(t *testing.T) {
	f := newFixture(t)
	id := f.create(Input{TagID: f.food, Amount: 10000})
	f.spend("2026-10-02", 400, f.bank, f.food)
	f.bumps(0, func() {
		f.progress("2026-10")
		if _, err := OverCount(context.Background(), f.conn, today); err != nil {
			t.Fatal(err)
		}
		if _, err := HistoryOf(context.Background(), f.conn, id, 12, today); err != nil {
			t.Fatal(err)
		}
	})
}

func TestOverCount(t *testing.T) {
	f := newFixture(t)
	f.create(Input{TagID: f.food, Amount: 1000})
	f.create(Input{TagID: f.fun, Amount: 1000})
	f.create(Input{TagID: f.rst, Amount: 1000})
	count := func() int {
		n, err := OverCount(context.Background(), f.conn, today)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	if count() != 0 {
		t.Fatal("nothing spent yet")
	}
	f.spend("2026-10-02", 1001, f.bank, f.fun)  // over
	f.spend("2026-10-03", 1000, f.bank, f.rst)  // exactly 100%, near; also pushes food (parent) to 1000
	f.spend("2026-09-03", 9999, f.bank, f.food) // another month, not counted
	if got := count(); got != 1 {
		t.Fatalf("over count = %d, want 1", got)
	}
	f.spend("2026-10-04", 1, f.bank, f.food) // food now 1001
	if got := count(); got != 2 {
		t.Fatalf("over count = %d, want 2", got)
	}
}

func TestHistory(t *testing.T) {
	f := newFixture(t)
	def := f.create(Input{TagID: f.food, Amount: 10000})
	ex, err := CreateException(context.Background(), f.conn, def, "2026-08")
	if err != nil {
		t.Fatal(err)
	}
	if err := Update(context.Background(), f.conn, ex.ID, Change{TagID: f.food, Amount: 5000}); err != nil {
		t.Fatal(err)
	}
	other := f.create(Input{TagID: f.food, Amount: 777, Month: "2026-05", AccountIDs: []int64{f.card1}}) // other account set
	_ = other
	f.spend("2026-10-02", 1200, f.bank, f.food)
	f.spend("2026-08-31", 6000, f.bank, f.rst)
	f.spend("2025-10-30", 99, f.bank, f.food) // outside the 12 months (ends 2025-11)

	h, err := HistoryOf(context.Background(), f.conn, def, 0, today)
	if err != nil {
		t.Fatal(err)
	}
	if len(h.Points) != 12 || h.Points[0].Month != "2025-11" || h.Points[11].Month != "2026-10" || h.TagID != f.food {
		t.Fatalf("shape: %+v", h)
	}
	by := map[string]HistoryPoint{}
	for _, p := range h.Points {
		by[p.Month] = p
	}
	want := map[string]HistoryPoint{
		"2025-11": {Month: "2025-11", Planned: 10000, Budgeted: true},                 // zero-filled, default
		"2026-05": {Month: "2026-05"},                                                 // an exception of another account set replaces the default of the tag as a whole
		"2026-08": {Month: "2026-08", Planned: 5000, Realized: 6000, Budgeted: true},  // exception, child spending counts
		"2026-10": {Month: "2026-10", Planned: 10000, Realized: 1200, Budgeted: true}, // current month, partial
	}
	for m, w := range want {
		if by[m] != w {
			t.Errorf("%s = %+v, want %+v", m, by[m], w)
		}
	}
	h6, _ := HistoryOf(context.Background(), f.conn, def, 6, today)
	if len(h6.Points) != 6 || h6.Points[0].Month != "2026-05" {
		t.Errorf("6 months: %+v", h6.Points)
	}
	h24, _ := HistoryOf(context.Background(), f.conn, def, 24, today)
	if len(h24.Points) != 24 || h24.Points[0].Month != "2024-11" || h24.Points[0].Realized != 0 {
		t.Errorf("24 months: %+v", h24.Points[0])
	}
	// A month with no budget of that tag and accounts is not budgeted.
	cards := f.create(Input{Month: "2026-10", TagID: f.fun, Amount: 100})
	hc, _ := HistoryOf(context.Background(), f.conn, cards, 3, today)
	if hc.Points[0].Budgeted || hc.Points[2].Planned != 100 || !hc.Points[2].Budgeted {
		t.Errorf("only october has a budget: %+v", hc.Points)
	}
	if !reflect.DeepEqual(hc.AccountIDs, []int64{}) {
		t.Errorf("accountIds = %#v", hc.AccountIDs)
	}
	for _, bad := range []int{-1, 61} {
		if _, err := HistoryOf(context.Background(), f.conn, def, bad, today); err == nil {
			t.Errorf("months %d must be refused", bad)
		}
	}
	if _, err := HistoryOf(context.Background(), f.conn, 9999, 12, today); err == nil {
		t.Error("unknown budget must be refused")
	}
	f.integrity()
}

func TestHistoryAccountSet(t *testing.T) {
	f := newFixture(t)
	id := f.create(Input{TagID: f.food, Amount: 10000, AccountIDs: []int64{f.card1, f.card2}})
	f.spend("2026-10-02", 100, f.card1, f.food)
	f.spend("2026-10-03", 900, f.bank, f.food)
	h, err := HistoryOf(context.Background(), f.conn, id, 1, today)
	if err != nil || h.Points[0].Realized != 100 || h.Points[0].Planned != 10000 {
		t.Fatalf("%+v %v", h, err)
	}
}

// bulkLedger writes n posted expenses over 24 months straight into the tables in one transaction.
func bulkLedger(t *testing.T, f *fixture, n int, tags []int64) {
	t.Helper()
	ctx := context.Background()
	tx, err := f.conn.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	exp := f.expenses()
	insTx, _ := tx.PrepareContext(ctx, `INSERT INTO transactions (date, description) VALUES (?, 'x')`)
	insSplit, _ := tx.PrepareContext(ctx, `INSERT INTO splits (transaction_id, account_id, amount) VALUES (?, ?, ?)`)
	insTag, _ := tx.PrepareContext(ctx, `INSERT INTO split_tags (split_id, tag_id) VALUES (?, ?)`)
	start := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	from := []int64{f.bank, f.card1, f.card2}
	for i := 0; i < n; i++ {
		res, err := insTx.ExecContext(ctx, start.AddDate(0, 0, i%730).Format("2006-01-02"))
		if err != nil {
			t.Fatal(err)
		}
		id, _ := res.LastInsertId()
		amt := int64(100 + i%9000)
		sres, err := insSplit.ExecContext(ctx, id, exp, amt)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := insSplit.ExecContext(ctx, id, from[i%3], -amt); err != nil {
			t.Fatal(err)
		}
		if i%5 != 0 {
			sid, _ := sres.LastInsertId()
			if _, err := insTag.ExecContext(ctx, sid, tags[i%len(tags)]); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
}

func TestProgressWithTenThousandEntries(t *testing.T) {
	if testing.Short() {
		t.Skip("large ledger")
	}
	f := newFixture(t)
	bulkLedger(t, f, 10000, []int64{f.food, f.rst, f.fun})
	var ids []int64
	for _, in := range []Input{
		{TagID: f.food, Amount: 100000}, {TagID: f.rst, Amount: 50000, AccountIDs: []int64{f.card1, f.card2}},
		{TagID: f.fun, Amount: 80000}, {TagID: f.fun, Amount: 1000, Month: "2026-03"},
	} {
		ids = append(ids, f.create(in))
	}
	today10k := "2026-03-15"
	run := map[string]func() error{
		"progress": func() error { _, err := Progress(context.Background(), f.conn, "2026-03", today10k); return err },
		"over count": func() error {
			_, err := OverCount(context.Background(), f.conn, today10k)
			return err
		},
		"history 24": func() error { _, err := HistoryOf(context.Background(), f.conn, ids[0], 24, today10k); return err },
	}
	for name, fn := range run {
		start := time.Now()
		if err := fn(); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		d := time.Since(start)
		t.Logf("%s: %v", name, d)
		if d > 300*time.Millisecond {
			t.Errorf("%s took %v, want under 300ms", name, d)
		}
	}
	f.integrity()
}

func TestLimitsByMonth(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	def := f.create(Input{TagID: f.food, Amount: 10000})
	ex, err := CreateException(ctx, f.conn, def, "2026-09")
	if err != nil {
		t.Fatal(err)
	}
	if err := Update(ctx, f.conn, ex.ID, Change{TagID: f.food, Amount: 20000}); err != nil {
		t.Fatal(err)
	}
	// A budget narrowed to one account is not the tag's limit.
	f.create(Input{TagID: f.fun, Amount: 999, AccountIDs: []int64{f.bank}})

	got, err := LimitsByMonth(ctx, f.conn, f.food, nil, "2026-08", "2026-10")
	if err != nil {
		t.Fatal(err)
	}
	want := []MonthLimit{{"2026-08", 10000, true}, {"2026-09", 20000, true}, {"2026-10", 10000, true}}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("month %d: got %+v, want %+v", i, got[i], want[i])
		}
	}

	for _, tag := range []int64{f.fun, f.rst} { // only narrowed / no budget at all
		none, err := LimitsByMonth(ctx, f.conn, tag, nil, "2026-08", "2026-08")
		if err != nil || len(none) != 1 || none[0].Budgeted {
			t.Errorf("tag %d without a limit: %+v %v", tag, none, err)
		}
	}
	// With the same account set the narrowed budget is the limit.
	if got, err := LimitsByMonth(ctx, f.conn, f.fun, []int64{f.bank}, "2026-08", "2026-08"); err != nil || !got[0].Budgeted || got[0].Planned != 999 {
		t.Errorf("narrowed with its accounts: %+v %v", got, err)
	}
	for _, bad := range [][2]string{{"2026-13", "2026-12"}, {"2020-01", "2026-01"}} {
		if _, err := LimitsByMonth(ctx, f.conn, f.food, nil, bad[0], bad[1]); err == nil {
			t.Errorf("%v: want an error", bad)
		}
	}
}

func TestListDefaults(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	def := f.create(Input{TagID: f.food, Amount: 10000})
	if _, err := CreateException(ctx, f.conn, def, "2026-09"); err != nil {
		t.Fatal(err)
	}
	f.create(Input{TagID: f.fun, Amount: 500})
	got, err := ListDefaults(ctx, f.conn)
	if err != nil || len(got) != 2 {
		t.Fatalf("defaults = %+v, %v", got, err)
	}
	for _, r := range got {
		if r.Month != "" || !r.FromDefault {
			t.Errorf("not a default: %+v", r)
		}
	}
}
