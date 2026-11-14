package bookkeeping

import (
	"context"
	"fmt"
	"testing"

	"financeplus/internal/db"
)

type allFixture struct {
	*entryFixture
	food, restaurant, transport int64
	// Posted transactions, oldest to newest, plus the forecast one.
	lunch, market, fee, rent, salary, move, forecast int64
}

func newAllFixture(t *testing.T) *allFixture {
	t.Helper()
	ctx := context.Background()
	e := newEntryFixture(t)
	f := &allFixture{entryFixture: e}
	var err error
	if f.food, err = CreateTag(ctx, e.conn, NewTag{Name: "Food"}); err != nil {
		t.Fatal(err)
	}
	if f.restaurant, err = CreateTag(ctx, e.conn, NewTag{Name: "Restaurant", ParentID: f.food}); err != nil {
		t.Fatal(err)
	}
	if f.transport, err = CreateTag(ctx, e.conn, NewTag{Name: "Transport"}); err != nil {
		t.Fatal(err)
	}
	tag := func(splitID int64, tags ...int64) {
		t.Helper()
		if err := db.ReplaceSplitTags(ctx, e.conn, splitID, tags); err != nil {
			t.Fatal(err)
		}
	}
	// A split of the transaction on the account.
	splitOn := func(tx, acc int64) int64 {
		t.Helper()
		var id int64
		if err := e.conn.QueryRow(`SELECT id FROM splits WHERE transaction_id = ? AND account_id = ?`, tx, acc).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	post := func(in EntryInput) int64 {
		t.Helper()
		id, err := PostEntry(ctx, e.conn, in)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}

	f.lunch = post(EntryInput{Kind: EntryExpense, Amount: 1000, FromID: e.nubank, Date: "2026-10-05",
		Description: "Almoço café", Notes: "com a equipe"})
	tag(splitOn(f.lunch, e.expenses), f.restaurant)
	f.market = post(EntryInput{Kind: EntryExpense, Amount: 2500, FromID: e.visa, Date: "2026-10-06",
		Description: "Mercado", Payee: &PayeeRef{Name: "Padaria"}})
	tag(splitOn(f.market, e.expenses), f.food)
	f.fee = post(EntryInput{Kind: EntryExpense, Amount: 700, FromID: e.nubank, Date: "2026-10-07", Description: "Taxa"})

	res, err := e.conn.Exec(`INSERT INTO accounts (parent_id, name, type) VALUES (?, 'Rent', 'expense')`, e.expenses)
	if err != nil {
		t.Fatal(err)
	}
	rentAcc, _ := res.LastInsertId()
	tm := "09:00"
	f.rent, err = PostTransaction(ctx, e.conn, TransactionInput{Date: "2026-10-08", Time: &tm, Description: "Moradia", Splits: []SplitInput{
		{AccountID: e.nubank, Amount: Amt(-3000)},
		{AccountID: e.expenses, Amount: Amt(1800)},
		{AccountID: rentAcc, Amount: Amt(1200)},
	}})
	if err != nil {
		t.Fatal(err)
	}
	tag(splitOn(f.rent, e.expenses), f.food)

	f.salary = post(EntryInput{Kind: EntryIncome, Amount: 5000, ToID: e.nubank, Date: "2026-10-09", Description: "Salário"})
	f.move = post(EntryInput{Kind: EntryTransfer, Amount: 4000, FromID: e.nubank, ToID: e.wallet, Date: "2026-10-10", Description: "Saque"})
	f.forecast, err = PostTransaction(ctx, e.conn, TransactionInput{Date: "2026-10-11", Description: "Futuro", Status: StatusForecast, Splits: []SplitInput{
		{AccountID: e.nubank, Amount: Amt(-999)}, {AccountID: e.expenses, Amount: Amt(999)},
	}})
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *allFixture) all(t *testing.T, q AllEntriesQuery) AllEntriesPage {
	t.Helper()
	if q.Limit == 0 {
		q.Limit = 100
	}
	p, err := AllEntries(context.Background(), f.conn, q)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func entryIDs(p AllEntriesPage) []int64 {
	ids := []int64{}
	for _, e := range p.Entries {
		ids = append(ids, e.TransactionID)
	}
	return ids
}

func TestAllEntriesFilters(t *testing.T) {
	f := newAllFixture(t)
	from := "2026-10-02" // leaves the three opening balances out
	to := "2026-10-06"
	noOpening := db.AllEntriesFilter{DateFrom: &from}
	with := func(mod func(*db.AllEntriesFilter)) db.AllEntriesFilter {
		x := noOpening
		mod(&x)
		return x
	}
	cases := []struct {
		name   string
		filter db.AllEntriesFilter
		want   []int64
		sum    int64
	}{
		{"all posted, newest first", noOpening,
			[]int64{f.move, f.salary, f.rent, f.fee, f.market, f.lunch}, -1000 - 2500 - 700 - 3000 + 5000},
		{"period", with(func(x *db.AllEntriesFilter) { x.DateTo = &to }),
			[]int64{f.market, f.lunch}, -3500},
		{"tag counts only its splits and descendants", with(func(x *db.AllEntriesFilter) { x.TagID = &f.food }),
			[]int64{f.rent, f.market, f.lunch}, -1800 - 2500 - 1000},
		{"leaf tag", with(func(x *db.AllEntriesFilter) { x.TagID = &f.restaurant }),
			[]int64{f.lunch}, -1000},
		{"tag without splits", with(func(x *db.AllEntriesFilter) { x.TagID = &f.transport }), []int64{}, 0},
		{"untagged counts only untagged splits", with(func(x *db.AllEntriesFilter) { x.Untagged = true }),
			[]int64{f.salary, f.rent, f.fee}, 5000 - 1200 - 700},
		{"card account", with(func(x *db.AllEntriesFilter) { x.AccountID = &f.visa }), []int64{f.market}, -2500},
		{"bank account", with(func(x *db.AllEntriesFilter) { x.AccountID = &f.nubank }),
			[]int64{f.move, f.salary, f.rent, f.fee, f.lunch}, -1000 - 700 - 3000 + 5000},
		{"payee", with(func(x *db.AllEntriesFilter) {
			var id int64
			if err := f.conn.QueryRow(`SELECT id FROM payees WHERE name = 'Padaria'`).Scan(&id); err != nil {
				t.Fatal(err)
			}
			x.PayeeID = &id
		}), []int64{f.market}, -2500},
		{"text ignores case and accents in the description", with(func(x *db.AllEntriesFilter) { x.Text = "ALMOCO CAFE" }),
			[]int64{f.lunch}, -1000},
		{"text in the notes", with(func(x *db.AllEntriesFilter) { x.Text = "EQUIPÉ" }), []int64{f.lunch}, -1000},
		{"text and tag", with(func(x *db.AllEntriesFilter) { x.Text = "salario"; x.TagID = &f.food }), []int64{}, 0},
		{"text finds a transfer, left out of the sum", with(func(x *db.AllEntriesFilter) { x.Text = "saque" }), []int64{f.move}, 0},
		{"text finds the payee name", with(func(x *db.AllEntriesFilter) { x.Text = "padaria" }), []int64{f.market}, -2500},
		{"amount alone matches the amount moved", with(func(x *db.AllEntriesFilter) { v := int64(3000); x.Amount = &v }), []int64{f.rent}, -3000},
		{"amount matches a transfer", with(func(x *db.AllEntriesFilter) { v := int64(4000); x.Amount = &v }), []int64{f.move}, 0},
		{"text or amount", with(func(x *db.AllEntriesFilter) { v := int64(700); x.Text = "mercado"; x.Amount = &v }),
			[]int64{f.fee, f.market}, -700 - 2500},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := f.all(t, AllEntriesQuery{Filter: tc.filter})
			if got := entryIDs(p); fmt.Sprint(got) != fmt.Sprint(tc.want) {
				t.Errorf("ids = %v, want %v", got, tc.want)
			}
			if p.Total != len(tc.want) || p.Sum != tc.sum {
				t.Errorf("total/sum = %d/%d, want %d/%d", p.Total, p.Sum, len(tc.want), tc.sum)
			}
		})
	}
}

func TestAllEntriesRowContent(t *testing.T) {
	f := newAllFixture(t)
	byID := map[int64]AllEntry{}
	p := f.all(t, AllEntriesQuery{})
	for _, e := range p.Entries {
		byID[e.TransactionID] = e
	}
	if p.Total != 9 || len(p.Entries) != 9 {
		t.Fatalf("total %d, entries %d, want 9 (3 opening balances, 6 posted)", p.Total, len(p.Entries))
	}
	if _, ok := byID[f.forecast]; ok {
		t.Error("forecast entry listed")
	}

	mv := byID[f.move]
	if !mv.Transfer || mv.Amount != 4000 || fmt.Sprint(mv.AccountIDs) != fmt.Sprint([]int64{f.nubank, f.wallet}) ||
		fmt.Sprint(mv.AccountNames) != fmt.Sprint([]string{"Nubank", "Wallet"}) || len(mv.Tags) != 0 {
		t.Errorf("transfer = %+v", mv)
	}
	if p.Sum != -1000-2500-700-3000+5000 {
		t.Errorf("sum = %d: transfers and openings must stay out", p.Sum)
	}

	if e := byID[f.market]; e.Transfer || e.Amount != -2500 || e.PayeeName != "Padaria" ||
		fmt.Sprint(e.AccountIDs) != fmt.Sprint([]int64{f.visa}) || len(e.Tags) != 1 || e.Tags[0].ID != f.food || e.Untagged {
		t.Errorf("card expense = %+v", e)
	}
	if e := byID[f.salary]; e.Amount != 5000 || e.Transfer || !e.Untagged {
		t.Errorf("income = %+v", e)
	}
	r := byID[f.rent]
	if r.Amount != -3000 || !r.Untagged || len(r.Tags) != 1 || r.Time == nil || *r.Time != "09:00" {
		t.Errorf("split expense = %+v", r)
	}
	// With the tag filter only the tagged part counts.
	tagged := f.all(t, AllEntriesQuery{Filter: db.AllEntriesFilter{TagID: &f.food}})
	for _, e := range tagged.Entries {
		if e.TransactionID == f.rent && (e.Amount != -1800 || len(e.Tags) != 1) {
			t.Errorf("split expense under the tag = %+v", e)
		}
	}
}

func TestAllEntriesPagingKeepsTotalAndSum(t *testing.T) {
	f := newAllFixture(t)
	full := f.all(t, AllEntriesQuery{})
	for _, tc := range []struct {
		limit, offset, n int
	}{{2, 0, 2}, {2, 1, 2}, {4, 8, 1}, {3, 20, 0}} {
		p := f.all(t, AllEntriesQuery{Limit: tc.limit, Offset: tc.offset})
		if len(p.Entries) != tc.n || p.Total != full.Total || p.Sum != full.Sum {
			t.Errorf("limit %d offset %d: %d entries, total %d, sum %d; want %d, %d, %d",
				tc.limit, tc.offset, len(p.Entries), p.Total, p.Sum, tc.n, full.Total, full.Sum)
		}
		if tc.n > 0 && p.Entries[0].TransactionID != full.Entries[tc.offset].TransactionID {
			t.Errorf("limit %d offset %d starts at the wrong entry", tc.limit, tc.offset)
		}
	}
	for _, bad := range []AllEntriesQuery{{Limit: 0}, {Limit: MaxRegisterPageSize + 1}, {Limit: 1, Offset: -1}} {
		if _, err := AllEntries(context.Background(), f.conn, bad); !isCode(err, ErrInvalidRegisterPage) {
			t.Errorf("query %+v: err = %v", bad, err)
		}
	}
}

// The list's sum is what the spending report shows for the same tag and period.
func TestAllEntriesSumMatchesReports(t *testing.T) {
	ctx := context.Background()
	f := newAllFixture(t)
	from, to := "2026-10-01", "2026-10-31"
	for _, tc := range []struct {
		name     string
		tag      *int64
		untagged bool
	}{{"tag with descendants", &f.food, false}, {"leaf tag", &f.restaurant, false}, {"untagged", nil, true}} {
		t.Run(tc.name, func(t *testing.T) {
			scope := db.ReportScope{From: from, To: to, AccountType: "expense", Sign: 1}
			if tc.tag != nil {
				scope.TagIDs = []int64{*tc.tag}
			}
			report, _, err := db.ReportTotal(ctx, f.conn, scope, tc.untagged)
			if err != nil {
				t.Fatal(err)
			}
			filter := db.AllEntriesFilter{DateFrom: &from, DateTo: &to, TagID: tc.tag, Untagged: tc.untagged}
			p := f.all(t, AllEntriesQuery{Filter: filter})
			if tc.untagged {
				// The list also shows the untagged income; leave it out to compare with the expense report.
				for _, e := range p.Entries {
					if e.TransactionID == f.salary {
						p.Sum -= e.Amount
					}
				}
			}
			if report == 0 || p.Sum != -report {
				t.Errorf("list sum %d, report total %d", p.Sum, report)
			}
		})
	}
	// Spending in the food tree runs through the bank and the card.
	p := f.all(t, AllEntriesQuery{Filter: db.AllEntriesFilter{TagID: &f.food}})
	accounts := map[int64]bool{}
	for _, e := range p.Entries {
		for _, id := range e.AccountIDs {
			accounts[id] = true
		}
	}
	if !accounts[f.nubank] || !accounts[f.visa] {
		t.Errorf("accounts in the tag's list = %v", accounts)
	}
}
