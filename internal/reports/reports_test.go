package reports

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/db"
	"financeplus/internal/errs"
)

type ledger struct {
	t    testing.TB
	conn interface {
		db.DBTX
		bookkeeping.TxBeginner
	}
	bank, wallet, card int64
	expenses, income   int64
}

func newLedger(t testing.TB) *ledger {
	t.Helper()
	ctx := context.Background()
	conn, err := db.Create(ctx, filepath.Join(t.TempDir(), "ledger.db"), "Test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	l := &ledger{t: t, conn: conn}
	mk := func(in bookkeeping.NewAccount) int64 {
		in.GroupName = "G " + in.Name
		id, err := bookkeeping.CreateAccount(ctx, conn, in)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	l.bank = mk(bookkeeping.NewAccount{Name: "Bank", Kind: bookkeeping.KindChecking})
	l.wallet = mk(bookkeeping.NewAccount{Name: "Wallet", Kind: bookkeeping.KindCash})
	l.card = mk(bookkeeping.NewAccount{Name: "Card", Kind: bookkeeping.KindCreditCard})
	l.expenses, _ = db.RootAccountID(ctx, conn, "expense")
	l.income, _ = db.RootAccountID(ctx, conn, "income")
	return l
}

func (l *ledger) tag(parent int64, name string) int64 {
	l.t.Helper()
	id, err := bookkeeping.CreateTag(context.Background(), l.conn, bookkeeping.NewTag{ParentID: parent, Name: name})
	if err != nil {
		l.t.Fatal(err)
	}
	return id
}

func (l *ledger) spend(date string, amount, from int64, tags ...int64) int64 {
	l.t.Helper()
	id, err := bookkeeping.PostEntry(context.Background(), l.conn, bookkeeping.EntryInput{
		Kind: bookkeeping.EntryExpense, Amount: amount, FromID: from, Date: date, TagIDs: tags})
	if err != nil {
		l.t.Fatal(err)
	}
	return id
}

func (l *ledger) earn(date string, amount, to int64, tags ...int64) {
	l.t.Helper()
	if _, err := bookkeeping.PostEntry(context.Background(), l.conn, bookkeeping.EntryInput{
		Kind: bookkeeping.EntryIncome, Amount: amount, ToID: to, Date: date, TagIDs: tags}); err != nil {
		l.t.Fatal(err)
	}
}

// refund posts a credit on Expenses (money back into the bank), tagged.
func (l *ledger) refund(date string, amount int64, tags ...int64) {
	l.t.Helper()
	ctx := context.Background()
	id, err := bookkeeping.PostTransaction(ctx, l.conn, bookkeeping.TransactionInput{Date: date, Splits: []bookkeeping.SplitInput{
		{AccountID: l.bank, Amount: bookkeeping.Amt(amount)}, {AccountID: l.expenses, Amount: bookkeeping.Amt(-amount)}}})
	if err != nil {
		l.t.Fatal(err)
	}
	splits, _ := db.ListTransactionSplits(ctx, l.conn, id)
	for _, s := range splits {
		if s.AccountID == l.expenses && len(tags) > 0 {
			if err := bookkeeping.ReplaceSplitTags(ctx, l.conn, s.ID, tags); err != nil {
				l.t.Fatal(err)
			}
		}
	}
}

func (l *ledger) forecast(date string, amount int64, tags ...int64) {
	l.t.Helper()
	ctx := context.Background()
	id, err := bookkeeping.PostTransaction(ctx, l.conn, bookkeeping.TransactionInput{Date: date, Status: bookkeeping.StatusForecast,
		Splits: []bookkeeping.SplitInput{{AccountID: l.expenses, Amount: bookkeeping.Amt(amount)},
			{AccountID: l.bank, Amount: bookkeeping.Amt(-amount)}}})
	if err != nil {
		l.t.Fatal(err)
	}
	splits, _ := db.ListTransactionSplits(ctx, l.conn, id)
	for _, s := range splits {
		if s.AccountID == l.expenses && len(tags) > 0 {
			if err := bookkeeping.ReplaceSplitTags(ctx, l.conn, s.ID, tags); err != nil {
				l.t.Fatal(err)
			}
		}
	}
}

func (l *ledger) integrity() {
	l.t.Helper()
	if issues, err := bookkeeping.CheckIntegrity(context.Background(), l.conn); err != nil || len(issues) != 0 {
		l.t.Errorf("integrity: %v %v", issues, err)
	}
}

func (l *ledger) counter() int64 {
	l.t.Helper()
	n, err := db.ChangeCounter(context.Background(), l.conn)
	if err != nil {
		l.t.Fatal(err)
	}
	return n
}

func (l *ledger) month(f Filter, kind Kind) Monthly {
	l.t.Helper()
	m, err := SpendingByMonth(context.Background(), l.conn, f, kind)
	if err != nil {
		l.t.Fatal(err)
	}
	return m
}

func (l *ledger) byTag(f Filter, kind Kind, parent int64) TagBreakdown {
	l.t.Helper()
	b, err := SpendingByTag(context.Background(), l.conn, f, kind, Grouping{ParentID: parent})
	if err != nil {
		l.t.Fatal(err)
	}
	return b
}

func amounts(m Monthly) map[string]int64 {
	out := map[string]int64{}
	for _, x := range m.Months {
		out[x.Month] = x.Amount
	}
	return out
}

func rowAmounts(b TagBreakdown) map[int64]int64 {
	out := map[int64]int64{}
	for _, r := range b.Rows {
		out[r.TagID] = r.Amount
	}
	return out
}

func year(from, to string) Filter { return Filter{From: from, To: to} }

func TestSpendingByMonth(t *testing.T) {
	l := newLedger(t)
	food := l.tag(0, "Food")
	l.spend("2026-01-31", 1000, l.bank, food) // last day of January
	l.spend("2026-02-01", 2000, l.bank)       // first day of February
	l.spend("2026-02-28", 500, l.card, food)
	l.spend("2028-02-29", 700, l.bank) // leap day
	l.spend("2028-03-01", 300, l.bank)
	l.refund("2026-02-10", 400, food)
	l.forecast("2026-02-15", 99999, food)
	// A transfer and an income never count as spending.
	if _, err := bookkeeping.PostEntry(context.Background(), l.conn, bookkeeping.EntryInput{
		Kind: bookkeeping.EntryTransfer, Amount: 5000, FromID: l.bank, ToID: l.wallet, Date: "2026-02-02"}); err != nil {
		t.Fatal(err)
	}
	l.earn("2026-02-05", 9000, l.bank)

	tests := []struct {
		name   string
		filter Filter
		kind   Kind
		want   map[string]int64
		total  int64
		months int
	}{
		{"month boundaries, forecast and refund", year("2026-01-01", "2026-03-31"), KindExpense,
			map[string]int64{"2026-01": 1000, "2026-02": 2000 + 500 - 400, "2026-03": 0}, 1000 + 2100, 3},
		{"range cuts inside a month", year("2026-02-01", "2026-02-01"), KindExpense, map[string]int64{"2026-02": 2000}, 2000, 1},
		{"last day of range included", year("2026-01-31", "2026-01-31"), KindExpense, map[string]int64{"2026-01": 1000}, 1000, 1},
		{"leap year", year("2028-02-01", "2028-03-31"), KindExpense, map[string]int64{"2028-02": 700, "2028-03": 300}, 1000, 2},
		{"income kind", year("2026-02-01", "2026-02-28"), KindIncome, map[string]int64{"2026-02": 9000}, 9000, 1},
		{"empty range zero filled", year("2027-05-10", "2027-07-02"), KindExpense,
			map[string]int64{"2027-05": 0, "2027-06": 0, "2027-07": 0}, 0, 3},
		{"tag filter", Filter{From: "2026-01-01", To: "2026-12-31", TagIDs: []int64{food}}, KindExpense,
			map[string]int64{"2026-01": 1000, "2026-02": 100}, 1100, 12},
		{"untagged only", Filter{From: "2026-01-01", To: "2026-12-31", IncludeUntagged: true}, KindExpense,
			map[string]int64{"2026-02": 2000}, 2000, 12},
		{"card account", Filter{From: "2026-01-01", To: "2026-12-31", AccountIDs: []int64{l.card}}, KindExpense,
			map[string]int64{"2026-02": 500}, 500, 12},
		{"transfer never matches the wallet", Filter{From: "2026-01-01", To: "2026-12-31", AccountIDs: []int64{l.wallet}}, KindExpense,
			map[string]int64{}, 0, 12},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m := l.month(tc.filter, tc.kind)
			if len(m.Months) != tc.months {
				t.Errorf("months = %d, want %d", len(m.Months), tc.months)
			}
			if m.Total != tc.total {
				t.Errorf("total = %d, want %d", m.Total, tc.total)
			}
			got := amounts(m)
			for k, v := range tc.want {
				if got[k] != v {
					t.Errorf("%s = %d, want %d", k, got[k], v)
				}
			}
		})
	}
	l.integrity()
}

func TestEmptyLedger(t *testing.T) {
	l := newLedger(t)
	f := year("2026-01-01", "2026-12-31")
	m := l.month(f, KindExpense)
	if m.Total != 0 || len(m.Months) != 12 {
		t.Errorf("monthly = %+v", m)
	}
	b := l.byTag(f, KindExpense, 0)
	if b.Total != 0 || len(b.Rows) != 0 || b.Rows == nil || b.Untagged.Count != 0 {
		t.Errorf("by tag = %+v", b)
	}
}

func TestTagDescendantsAndNoDoubleCounting(t *testing.T) {
	l := newLedger(t)
	food := l.tag(0, "Food")
	rest := l.tag(food, "Restaurants")
	fast := l.tag(rest, "Fast food")
	deep := l.tag(fast, "Combo")
	l.spend("2026-03-01", 100, l.bank, food)
	l.spend("2026-03-02", 200, l.bank, rest)
	l.spend("2026-03-03", 400, l.bank, fast)
	l.spend("2026-03-04", 800, l.bank, deep)
	l.spend("2026-03-05", 1600, l.bank)

	period := year("2026-03-01", "2026-03-31")
	tests := []struct {
		name string
		tags []int64
		want int64
	}{
		{"root includes whole tree", []int64{food}, 1500},
		{"middle node", []int64{rest}, 1400},
		{"deep leaf", []int64{deep}, 800},
		{"ancestor and descendant together", []int64{food, rest, deep}, 1500},
		{"duplicate ids", []int64{rest, rest}, 1400},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := period
			f.TagIDs = tc.tags
			if got := l.month(f, KindExpense).Total; got != tc.want {
				t.Errorf("total = %d, want %d", got, tc.want)
			}
		})
	}

	// Hidden tags still count.
	if err := bookkeeping.SetTagHidden(context.Background(), l.conn, rest, true); err != nil {
		t.Fatal(err)
	}
	if got := l.byTag(period, KindExpense, 0).Rows[0].Amount; got != 1500 {
		t.Errorf("hidden middle tag changed the root figure: %d", got)
	}

	// Drill-down: root, then food, then restaurants.
	b := l.byTag(period, KindExpense, 0)
	if len(b.Rows) != 1 || b.Rows[0].TagID != food || !b.Rows[0].HasChildren || b.Untagged.Amount != 1600 || b.Untagged.Count != 1 || b.Total != 3100 {
		t.Errorf("top = %+v", b)
	}
	b = l.byTag(period, KindExpense, food)
	if b.Direct.Amount != 100 || b.Direct.TagID != food || len(b.Rows) != 1 || b.Rows[0].TagID != rest || b.Rows[0].Amount != 1400 ||
		b.Total != 1500 || b.Untagged.Count != 0 {
		t.Errorf("food = %+v", b)
	}
	if !rowsHidden(b, rest) {
		t.Error("hidden flag missing on row")
	}
	b = l.byTag(period, KindExpense, deep)
	if b.Direct.Amount != 800 || len(b.Rows) != 0 || b.Total != 800 {
		t.Errorf("leaf = %+v", b)
	}
	l.integrity()
}

func rowsHidden(b TagBreakdown, id int64) bool {
	for _, r := range b.Rows {
		if r.TagID == id {
			return r.Hidden
		}
	}
	return false
}

func TestTagInTwoTreesCountsInBothButOncePerTotal(t *testing.T) {
	l := newLedger(t)
	food := l.tag(0, "Food")
	rest := l.tag(food, "Restaurants")
	trip := l.tag(0, "Trip")
	l.spend("2026-03-01", 1000, l.bank, rest, trip) // both trees
	l.spend("2026-03-02", 500, l.bank, rest)
	l.spend("2026-03-03", 300, l.bank, trip)
	f := year("2026-03-01", "2026-03-31")

	b := l.byTag(f, KindExpense, 0)
	got := rowAmounts(b)
	if got[food] != 1500 || got[trip] != 1300 {
		t.Errorf("rows = %v", got)
	}
	if b.Total != 1800 || b.Count != 3 {
		t.Errorf("total = %d (%d), want each split once = 1800", b.Total, b.Count)
	}
	// Selecting both trees counts the shared split once.
	f.TagIDs = []int64{food, trip}
	if got := l.month(f, KindExpense).Total; got != 1800 {
		t.Errorf("both trees selected = %d, want 1800", got)
	}
	// Selecting one tree and breaking down shows the other tree's tags on those splits.
	f.TagIDs = []int64{food}
	got = rowAmounts(l.byTag(f, KindExpense, 0))
	if got[food] != 1500 || got[trip] != 1000 {
		t.Errorf("filtered rows = %v", got)
	}
	l.integrity()
}

func TestOverlapBetween(t *testing.T) {
	ctx := context.Background()
	l := newLedger(t)
	food := l.tag(0, "Food")
	rest := l.tag(food, "Restaurants")
	trip := l.tag(0, "Trip")
	work := l.tag(0, "Work")
	l.spend("2026-03-01", 1000, l.bank, rest, trip)
	l.spend("2026-03-02", 500, l.bank, rest)
	l.spend("2026-03-03", 300, l.bank, trip)
	l.spend("2026-03-04", 200, l.bank, food, trip)
	l.spend("2026-03-05", 50, l.bank, work)
	l.refund("2026-03-06", 100, rest, trip) // refund reduces the overlap
	l.forecast("2026-03-07", 7777, rest, trip)

	f := year("2026-03-01", "2026-03-31")
	tests := []struct {
		name       string
		a, b       int64
		both, a1   int64
		bothCount  int
		wantFilter func(*Filter)
	}{
		{"different trees", food, trip, 1000 + 200 - 100, 1000 + 500 + 200 - 100, 3, nil},
		{"swapped", trip, food, 1000 + 200 - 100, 1000 + 300 + 200 - 100, 3, nil},
		{"disjoint", food, work, 0, 1000 + 500 + 200 - 100, 0, nil},
		{"ancestor and descendant is the descendant", food, rest, 1000 + 500 - 100, 1000 + 500 + 200 - 100, 3, nil},
		{"narrowed by an account filter", food, trip, 0, 0, 0, func(f *Filter) { f.AccountIDs = []int64{l.card} }},
		{"narrowed by dates", food, trip, 1000, 1000 + 500, 1, func(f *Filter) { f.To = "2026-03-02" }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ff := f
			if tc.wantFilter != nil {
				tc.wantFilter(&ff)
			}
			o, err := OverlapBetween(ctx, l.conn, ff, KindExpense, tc.a, tc.b)
			if err != nil {
				t.Fatal(err)
			}
			if o.Both != tc.both || o.BothCount != tc.bothCount {
				t.Errorf("both = %d (%d), want %d (%d)", o.Both, o.BothCount, tc.both, tc.bothCount)
			}
			if tc.a1 != 0 && o.A != tc.a1 {
				t.Errorf("a = %d, want %d", o.A, tc.a1)
			}
		})
	}

	// Property: the overlap never exceeds either tag's own total, for every pair of tags and
	// for filters that cut the data differently. (All fixture amounts are positive except the
	// refund, so compare counts as well as amounts.)
	tags := []int64{food, rest, trip, work}
	filters := []Filter{f, {From: "2026-03-01", To: "2026-03-03"}, {From: "2026-03-02", To: "2026-03-31", AccountIDs: []int64{l.bank}}}
	for _, ff := range filters {
		for _, a := range tags {
			for _, b := range tags {
				o, err := OverlapBetween(ctx, l.conn, ff, KindExpense, a, b)
				if err != nil {
					t.Fatal(err)
				}
				if o.BothCount > o.ACount || o.BothCount > o.BCount {
					t.Errorf("count overlap %d exceeds a=%d b=%d (%d,%d)", o.BothCount, o.ACount, o.BCount, a, b)
				}
				fa, fb := ff, ff
				fa.TagIDs, fb.TagIDs = []int64{a}, []int64{b}
				if ta := l.month(fa, KindExpense).Total; ta != o.A {
					t.Errorf("A total %d != month total %d", o.A, ta)
				}
				if tb := l.month(fb, KindExpense).Total; tb != o.B {
					t.Errorf("B total %d != month total %d", o.B, tb)
				}
				// With no refund inside the window, amounts are non-negative: overlap <= each.
				if ff.To == "2026-03-03" && (o.Both > o.A || o.Both > o.B) {
					t.Errorf("overlap %d exceeds a=%d b=%d", o.Both, o.A, o.B)
				}
			}
		}
	}
}

func TestMonthTotalEqualsTagTotal(t *testing.T) {
	l := newLedger(t)
	food := l.tag(0, "Food")
	trip := l.tag(0, "Trip")
	l.spend("2026-04-01", 1000, l.bank, food, trip)
	l.spend("2026-04-15", 500, l.card, food)
	l.spend("2026-05-02", 250, l.wallet)
	l.refund("2026-05-03", 80, food)
	l.spend("2026-06-30", 90, l.bank, trip)
	filters := []Filter{
		year("2026-01-01", "2026-12-31"),
		{From: "2026-04-01", To: "2026-05-31", TagIDs: []int64{food}},
		{From: "2026-04-01", To: "2026-06-30", TagIDs: []int64{trip}, IncludeUntagged: true},
		{From: "2026-01-01", To: "2026-12-31", AccountIDs: []int64{l.bank}},
	}
	for _, f := range filters {
		for _, kind := range []Kind{KindExpense, KindIncome} {
			m := l.month(f, kind)
			b := l.byTag(f, kind, 0)
			if m.Total != b.Total || m.Count != b.Count {
				t.Errorf("%+v %s: month %d/%d vs tag %d/%d", f, kind, m.Total, m.Count, b.Total, b.Count)
			}
		}
	}
}

func TestIncomeUsesNaturalSign(t *testing.T) {
	l := newLedger(t)
	job := l.tag(0, "Job")
	l.earn("2026-02-01", 5000, l.bank, job)
	l.earn("2026-02-02", 700, l.bank)
	f := year("2026-02-01", "2026-02-28")
	b := l.byTag(f, KindIncome, 0)
	if b.Total != 5700 || rowAmounts(b)[job] != 5000 || b.Untagged.Amount != 700 {
		t.Errorf("income = %+v", b)
	}
	if got := l.byTag(f, KindExpense, 0).Total; got != 0 {
		t.Errorf("expense total = %d", got)
	}
}

func TestAccountFilterCardAndDescendants(t *testing.T) {
	l := newLedger(t)
	food := l.tag(0, "Food")
	// An installment plan: three purchases on the card, each on its own date.
	for _, d := range []string{"2026-01-15", "2026-02-15", "2026-03-15"} {
		l.spend(d, 1000, l.card, food)
	}
	l.spend("2026-02-16", 40, l.bank, food)
	f := Filter{From: "2026-01-01", To: "2026-03-31", AccountIDs: []int64{l.card}}
	m := l.month(f, KindExpense)
	if got := amounts(m); got["2026-01"] != 1000 || got["2026-02"] != 1000 || got["2026-03"] != 1000 || m.Total != 3000 {
		t.Errorf("card = %+v", m)
	}
	// The group (parent) of the card matches its descendants.
	var group int64
	if err := l.conn.QueryRowContext(context.Background(), `SELECT parent_id FROM accounts WHERE id = ?`, l.card).Scan(&group); err != nil {
		t.Fatal(err)
	}
	// Group is a placeholder liability container; it is a valid account of type liability.
	f.AccountIDs = []int64{group}
	if got := l.month(f, KindExpense).Total; got != 3000 {
		t.Errorf("group = %d", got)
	}
	f.AccountIDs = []int64{l.card, l.bank}
	if got := l.month(f, KindExpense).Total; got != 3040 {
		t.Errorf("card+bank = %d", got)
	}
}

func TestValidation(t *testing.T) {
	ctx := context.Background()
	l := newLedger(t)
	tag := l.tag(0, "Food")
	ok := Filter{From: "2026-01-01", To: "2026-01-31"}
	tests := []struct {
		name   string
		filter Filter
		code   error
		param  string
		value  any
	}{
		{"from after to", Filter{From: "2026-02-01", To: "2026-01-31"}, ErrRangeInvalid, "from", "2026-02-01"},
		{"bad date", Filter{From: "2026-02-30", To: "2026-03-01"}, ErrRangeInvalid, "from", "2026-02-30"},
		{"non leap day", Filter{From: "2027-01-01", To: "2027-02-29"}, ErrRangeInvalid, "to", "2027-02-29"},
		{"empty dates", Filter{}, ErrRangeInvalid, "from", ""},
		{"loose format", Filter{From: "2026-1-1", To: "2026-01-31"}, ErrRangeInvalid, "from", "2026-1-1"},
		{"unknown tag", Filter{From: ok.From, To: ok.To, TagIDs: []int64{tag, 9999}}, ErrUnknownTag, "tag_id", int64(9999)},
		{"unknown account", Filter{From: ok.From, To: ok.To, AccountIDs: []int64{9999}}, ErrUnknownAccount, "account_id", int64(9999)},
		{"expense account is not real", Filter{From: ok.From, To: ok.To, AccountIDs: []int64{l.expenses}}, ErrUnknownAccount, "account_id", l.expenses},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			before := l.counter()
			var err error
			_, err = SpendingByMonth(ctx, l.conn, tc.filter, KindExpense)
			check := func(err error) {
				t.Helper()
				if !errors.Is(err, tc.code) {
					t.Fatalf("err = %v, want %v", err, tc.code)
				}
			}
			check(err)
			_, err = SpendingByTag(ctx, l.conn, tc.filter, KindExpense, Grouping{})
			check(err)
			_, err = OverlapBetween(ctx, l.conn, tc.filter, KindExpense, tag, tag)
			check(err)
			if x, ok := errs.As(err); !ok || x.Params[tc.param] != tc.value {
				t.Errorf("params = %v, want %s=%v", x, tc.param, tc.value)
			}
			if l.counter() != before {
				t.Error("a report bumped change_counter")
			}
		})
	}
	if _, err := SpendingByTag(ctx, l.conn, ok, KindExpense, Grouping{ParentID: 4242}); !errors.Is(err, ErrUnknownTag) {
		t.Errorf("unknown grouping parent: %v", err)
	}
	if _, err := OverlapBetween(ctx, l.conn, ok, KindExpense, tag, 4242); !errors.Is(err, ErrUnknownTag) {
		t.Errorf("unknown overlap tag: %v", err)
	}
	if _, err := SpendingByMonth(ctx, l.conn, ok, Kind("nope")); !errors.Is(err, ErrUnknownKind) {
		t.Errorf("unknown kind: %v", err)
	}
	// A valid filter on the real accounts and the group passes.
	if err := (Filter{From: ok.From, To: ok.To, AccountIDs: []int64{l.bank, l.card}}).Validate(ctx, l.conn); err != nil {
		t.Errorf("valid filter: %v", err)
	}
}

func TestReportsDoNotBumpTheChangeCounter(t *testing.T) {
	l := newLedger(t)
	food := l.tag(0, "Food")
	l.spend("2026-03-01", 100, l.bank, food)
	before := l.counter()
	f := year("2026-03-01", "2026-03-31")
	l.month(f, KindExpense)
	l.byTag(f, KindExpense, 0)
	if _, err := OverlapBetween(context.Background(), l.conn, f, KindExpense, food, food); err != nil {
		t.Fatal(err)
	}
	if l.counter() != before {
		t.Error("change_counter moved")
	}
}
