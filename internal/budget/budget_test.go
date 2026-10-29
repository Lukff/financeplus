package budget

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"reflect"
	"testing"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/db"
	"financeplus/internal/errs"
)

type fixture struct {
	t         *testing.T
	conn      *sql.DB
	bank      int64
	card1     int64
	card2     int64
	food, rst int64 // a tag and its child
	fun       int64
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	ctx := context.Background()
	conn, err := db.Create(ctx, filepath.Join(t.TempDir(), "ledger.db"), "Test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	f := &fixture{t: t, conn: conn}
	mk := func(name string, kind bookkeeping.Kind) int64 {
		id, err := bookkeeping.CreateAccount(ctx, conn, bookkeeping.NewAccount{Name: name, GroupName: "G " + name, Kind: kind})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	f.bank = mk("Bank", bookkeeping.KindChecking)
	f.card1 = mk("Card 1", bookkeeping.KindCreditCard)
	f.card2 = mk("Card 2", bookkeeping.KindCreditCard)
	tag := func(parent int64, name string) int64 {
		id, err := bookkeeping.CreateTag(ctx, conn, bookkeeping.NewTag{ParentID: parent, Name: name})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	f.food = tag(0, "Mercado")
	f.rst = tag(f.food, "Feira")
	f.fun = tag(0, "Lazer")
	return f
}

func (f *fixture) counter() int64 {
	f.t.Helper()
	n, err := db.ChangeCounter(context.Background(), f.conn)
	if err != nil {
		f.t.Fatal(err)
	}
	return n
}

func (f *fixture) bumps(want int64, fn func()) {
	f.t.Helper()
	before := f.counter()
	fn()
	if got := f.counter() - before; got != want {
		f.t.Fatalf("change_counter went up by %d, want %d", got, want)
	}
	f.integrity()
}

func (f *fixture) integrity() {
	f.t.Helper()
	issues, err := bookkeeping.CheckIntegrity(context.Background(), f.conn)
	if err != nil || len(issues) != 0 {
		f.t.Fatalf("integrity: %v %v", issues, err)
	}
}

func (f *fixture) create(in Input) int64 {
	f.t.Helper()
	var id int64
	f.bumps(1, func() {
		var err error
		id, err = Create(context.Background(), f.conn, in)
		if err != nil {
			f.t.Fatal(err)
		}
	})
	return id
}

// refused runs fn and checks it failed with code and did not bump the counter.
func (f *fixture) refused(code *errs.Error, fn func() error) {
	f.t.Helper()
	before := f.counter()
	err := fn()
	var de *errs.Error
	if !errors.As(err, &de) || de.Code != code.Code {
		f.t.Fatalf("error = %v, want code %s", err, code.Code)
	}
	if f.counter() != before {
		f.t.Fatal("a refused write must not bump the counter")
	}
}

func (f *fixture) month(m string) []Row {
	f.t.Helper()
	rows, err := ListForMonth(context.Background(), f.conn, m)
	if err != nil {
		f.t.Fatal(err)
	}
	return rows
}

func TestCreateAndList(t *testing.T) {
	f := newFixture(t)
	d := f.create(Input{TagID: f.food, Amount: 80000})
	e := f.create(Input{Month: "2026-11", TagID: f.fun, Amount: 30000, AccountIDs: []int64{f.card2, f.card1, f.card1}})

	rows := f.month("2026-10")
	if len(rows) != 1 || rows[0].ID != d || !rows[0].FromDefault || rows[0].Month != "" ||
		rows[0].Amount != 80000 || !reflect.DeepEqual(rows[0].AccountIDs, []int64{}) {
		t.Fatalf("october: %+v", rows)
	}
	rows = f.month("2026-11")
	if len(rows) != 2 || rows[1].ID != e || rows[1].FromDefault || rows[1].Month != "2026-11" ||
		!reflect.DeepEqual(rows[1].AccountIDs, []int64{f.card1, f.card2}) {
		t.Fatalf("november: %+v", rows)
	}
	if _, err := ListForMonth(context.Background(), f.conn, "2026-13"); err == nil {
		t.Fatal("an invalid month must be refused")
	}
}

func TestCreateRefusals(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	expenses, err := db.RootAccountID(ctx, f.conn, "expense")
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		in   Input
		code *errs.Error
	}{
		{"zero amount", Input{TagID: f.food, Amount: 0}, ErrAmountInvalid},
		{"negative amount", Input{TagID: f.food, Amount: -5}, ErrAmountInvalid},
		{"missing tag", Input{TagID: 9999, Amount: 100}, ErrTagInvalid},
		{"no tag", Input{Amount: 100}, ErrTagInvalid},
		{"missing account", Input{TagID: f.food, Amount: 100, AccountIDs: []int64{9999}}, ErrAccountInvalid},
		{"expense account is not real", Input{TagID: f.food, Amount: 100, AccountIDs: []int64{expenses}}, ErrAccountInvalid},
		{"bad month", Input{Month: "2026-1", TagID: f.food, Amount: 100}, ErrMonthInvalid},
		{"month 13", Input{Month: "2026-13", TagID: f.food, Amount: 100}, ErrMonthInvalid},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f.refused(tc.code, func() error { _, err := Create(ctx, f.conn, tc.in); return err })
		})
	}
	f.integrity()
}

func TestDuplicateRules(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	all := f.create(Input{TagID: f.food, Amount: 100})
	create := func(in Input) func() error {
		return func() error { _, err := Create(ctx, f.conn, in); return err }
	}
	// "All accounts" overlaps with everything, and a set overlaps with "all".
	f.refused(ErrDuplicate, create(Input{TagID: f.food, Amount: 100}))
	f.refused(ErrDuplicate, create(Input{TagID: f.food, Amount: 100, AccountIDs: []int64{f.card1}}))
	if err := Delete(ctx, f.conn, all); err != nil {
		t.Fatal(err)
	}
	f.create(Input{TagID: f.food, Amount: 100, AccountIDs: []int64{f.card1}})
	// Disjoint sets are fine; an intersection is not; "all" now clashes.
	f.create(Input{TagID: f.food, Amount: 50, AccountIDs: []int64{f.card2, f.bank}})
	f.refused(ErrDuplicate, create(Input{TagID: f.food, Amount: 10, AccountIDs: []int64{f.bank}}))
	f.refused(ErrDuplicate, create(Input{TagID: f.food, Amount: 10}))
	// Another tag, another month value, and a parent/child pair do not clash.
	f.create(Input{TagID: f.fun, Amount: 10})
	f.create(Input{Month: "2026-10", TagID: f.food, Amount: 10})
	f.create(Input{TagID: f.rst, Amount: 10})
	f.create(Input{Month: "2026-10", TagID: f.rst, Amount: 10})
	// The same month value twice clashes for exceptions too.
	f.refused(ErrDuplicate, create(Input{Month: "2026-10", TagID: f.food, Amount: 10}))
}

func TestUpdate(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a := f.create(Input{TagID: f.food, Amount: 100, AccountIDs: []int64{f.card1}})
	b := f.create(Input{TagID: f.food, Amount: 100, AccountIDs: []int64{f.card2}})
	f.bumps(1, func() {
		if err := Update(ctx, f.conn, a, Change{TagID: f.fun, Amount: 250, AccountIDs: []int64{f.card1, f.bank}}); err != nil {
			t.Fatal(err)
		}
	})
	got, err := Get(ctx, f.conn, a)
	if err != nil || got.TagID != f.fun || got.Amount != 250 || got.Month != "" ||
		!reflect.DeepEqual(got.AccountIDs, []int64{f.bank, f.card1}) {
		t.Fatalf("after update: %+v %v", got, err)
	}
	// Saving a budget unchanged against itself is not a duplicate; against a sibling it is.
	f.bumps(1, func() {
		if err := Update(ctx, f.conn, a, Change{TagID: f.fun, Amount: 300, AccountIDs: []int64{f.card1}}); err != nil {
			t.Fatal(err)
		}
	})
	f.refused(ErrDuplicate, func() error {
		return Update(ctx, f.conn, b, Change{TagID: f.fun, Amount: 1})
	})
	f.refused(ErrAmountInvalid, func() error { return Update(ctx, f.conn, b, Change{TagID: f.food, Amount: 0}) })
	f.refused(ErrTagInvalid, func() error { return Update(ctx, f.conn, b, Change{TagID: 9999, Amount: 1}) })
	f.refused(ErrNotFound, func() error { return Update(ctx, f.conn, 9999, Change{TagID: f.food, Amount: 1}) })
	// Emptying the account list widens it to every account.
	f.bumps(1, func() {
		if err := Update(ctx, f.conn, b, Change{TagID: f.food, Amount: 100}); err != nil {
			t.Fatal(err)
		}
	})
	if got, _ := Get(ctx, f.conn, b); len(got.AccountIDs) != 0 {
		t.Fatalf("accounts = %v", got.AccountIDs)
	}
}

func TestDelete(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	id := f.create(Input{TagID: f.food, Amount: 100, AccountIDs: []int64{f.card1}})
	f.refused(ErrNotFound, func() error { return Delete(ctx, f.conn, 9999) })
	f.bumps(1, func() {
		if err := Delete(ctx, f.conn, id); err != nil {
			t.Fatal(err)
		}
	})
	var n int
	if err := f.conn.QueryRow(`SELECT COUNT(*) FROM budget_accounts`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("budget_accounts left: %d %v", n, err)
	}
	if len(f.month("2026-10")) != 0 {
		t.Fatal("deleted budget still listed")
	}
}

func TestExceptionReplacesTheDefaultAsAWhole(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	// Two default rows for Mercado (one per card) and one for Lazer.
	d1 := f.create(Input{TagID: f.food, Amount: 1000, AccountIDs: []int64{f.card1}})
	f.create(Input{TagID: f.food, Amount: 2000, AccountIDs: []int64{f.card2}})
	f.create(Input{TagID: f.fun, Amount: 500})
	if got := f.month("2026-12"); len(got) != 3 {
		t.Fatalf("rows = %d", len(got))
	}
	// An exception row written directly for one tag hides all that tag's default rows that month.
	ex := f.create(Input{Month: "2026-12", TagID: f.food, Amount: 3000})
	rows := f.month("2026-12")
	if len(rows) != 2 {
		t.Fatalf("december: %+v", rows)
	}
	for _, r := range rows {
		if r.TagID == f.food && (r.FromDefault || r.ID != ex || r.Amount != 3000) {
			t.Fatalf("food must come from the exception: %+v", r)
		}
		if r.TagID == f.fun && !r.FromDefault {
			t.Fatalf("lazer must stay on the default: %+v", r)
		}
	}
	if len(f.month("2026-11")) != 3 {
		t.Fatal("other months keep the default")
	}
	// Deleting the exception falls back to the default rows.
	f.bumps(1, func() {
		if err := Delete(ctx, f.conn, ex); err != nil {
			t.Fatal(err)
		}
	})
	if rows := f.month("2026-12"); len(rows) != 3 || !rows[0].FromDefault {
		t.Fatalf("after the fallback: %+v", rows)
	}
	// "Mudar só neste mês" copies every default row of the tag, once.
	var res Exception
	f.bumps(1, func() {
		var err error
		res, err = CreateException(ctx, f.conn, d1, "2026-12")
		if err != nil {
			t.Fatal(err)
		}
	})
	if len(res.IDs) != 2 || res.ID == 0 || res.ID == d1 {
		t.Fatalf("exception = %+v", res)
	}
	copy1, err := Get(ctx, f.conn, res.ID)
	if err != nil || copy1.Month != "2026-12" || copy1.Amount != 1000 || copy1.TagID != f.food ||
		!reflect.DeepEqual(copy1.AccountIDs, []int64{f.card1}) {
		t.Fatalf("copy = %+v %v", copy1, err)
	}
	rows = f.month("2026-12")
	if len(rows) != 3 {
		t.Fatalf("both food rows keep counting: %+v", rows)
	}
	for _, r := range rows {
		if r.TagID == f.food && r.FromDefault {
			t.Fatalf("food rows must be exceptions: %+v", r)
		}
	}
	// Changing the default no longer touches that month, but does touch the others.
	if err := Update(ctx, f.conn, d1, Change{TagID: f.food, Amount: 1111, AccountIDs: []int64{f.card1}}); err != nil {
		t.Fatal(err)
	}
	for _, r := range f.month("2026-12") {
		if r.ID == res.ID && r.Amount != 1000 {
			t.Fatal("the exception must not follow the default")
		}
	}
	found := false
	for _, r := range f.month("2025-03") {
		if r.ID == d1 && r.Amount == 1111 {
			found = true
		}
	}
	if !found {
		t.Fatal("a past month without an exception follows the default")
	}
	f.refused(ErrExceptionExists, func() error { _, err := CreateException(ctx, f.conn, d1, "2026-12"); return err })
	f.refused(ErrNotDefault, func() error { _, err := CreateException(ctx, f.conn, res.ID, "2027-01"); return err })
	f.refused(ErrNotFound, func() error { _, err := CreateException(ctx, f.conn, 9999, "2027-01"); return err })
	f.refused(ErrMonthInvalid, func() error { _, err := CreateException(ctx, f.conn, d1, "2027-00"); return err })
}

func TestEffectivePure(t *testing.T) {
	all := []db.Budget{
		{ID: 1, TagID: 1, Amount: 10},
		{ID: 2, Month: "2026-05", TagID: 1, Amount: 20},
		{ID: 3, Month: "2026-06", TagID: 2, Amount: 30},
		{ID: 4, TagID: 2, Amount: 40},
	}
	ids := func(rows []Row) []int64 {
		out := []int64{}
		for _, r := range rows {
			out = append(out, r.ID)
		}
		return out
	}
	for m, want := range map[string][]int64{"2026-04": {1, 4}, "2026-05": {2, 4}, "2026-06": {1, 3}} {
		if got := ids(Effective(all, m)); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %v, want %v", m, got, want)
		}
	}
}

func TestTagAndAccountInABudgetBlockDeletes(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	extra, err := bookkeeping.CreateTag(ctx, f.conn, bookkeeping.NewTag{Name: "Extra"})
	if err != nil {
		t.Fatal(err)
	}
	acc, err := bookkeeping.CreateAccount(ctx, f.conn, bookkeeping.NewAccount{Name: "Poupança", GroupName: "G P", Kind: bookkeeping.KindChecking})
	if err != nil {
		t.Fatal(err)
	}
	one := f.create(Input{TagID: extra, Amount: 100, AccountIDs: []int64{acc}})
	two := f.create(Input{Month: "2026-10", TagID: extra, Amount: 100})

	before := f.counter()
	err = bookkeeping.DeleteTag(ctx, f.conn, extra, true)
	var de *errs.Error
	if !errors.As(err, &de) || de.Code != "tag_in_budget" || de.Params["count"] != 2 {
		t.Fatalf("delete tag: %v", err)
	}
	err = bookkeeping.DeleteAccount(ctx, f.conn, acc)
	if !errors.As(err, &de) || de.Code != "account_in_budget" || de.Params["count"] != 1 {
		t.Fatalf("delete account: %v", err)
	}
	if f.counter() != before {
		t.Fatal("refused deletes must not bump")
	}
	// A tag that only has a parent with a budget can still be deleted when it has none of its own.
	if err := Delete(ctx, f.conn, one); err != nil {
		t.Fatal(err)
	}
	if err := bookkeeping.DeleteAccount(ctx, f.conn, acc); err != nil {
		t.Fatal(err)
	}
	if err := bookkeeping.DeleteTag(ctx, f.conn, extra, false); err == nil {
		t.Fatal("the exception still blocks the tag")
	}
	if err := Delete(ctx, f.conn, two); err != nil {
		t.Fatal(err)
	}
	if err := bookkeeping.DeleteTag(ctx, f.conn, extra, false); err != nil {
		t.Fatal(err)
	}
	f.integrity()
}

func TestIntegrityReportsBrokenRows(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a := f.create(Input{TagID: f.food, Amount: 100, AccountIDs: []int64{f.card1}})
	b := f.create(Input{TagID: f.food, Amount: 100, AccountIDs: []int64{f.card2}})
	g := f.create(Input{TagID: f.fun, Amount: 100, AccountIDs: []int64{f.bank}})

	has := func(code string, id int64) bool {
		issues, err := bookkeeping.CheckIntegrity(ctx, f.conn)
		if err != nil {
			t.Fatal(err)
		}
		for _, i := range issues {
			if i.Code == code && i.ID == id {
				return true
			}
		}
		return false
	}
	conn, err := f.conn.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := conn.ExecContext(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`PRAGMA foreign_keys = 0`)
	// Overlapping sets: b gets card1 too.
	exec(`INSERT INTO budget_accounts (budget_id, account_id) VALUES (?, ?)`, b, f.card1)
	if !has(bookkeeping.IssueBudgetOverlap, a) {
		t.Fatal("overlapping account sets must be reported")
	}
	exec(`DELETE FROM budget_accounts WHERE budget_id = ? AND account_id = ?`, b, f.card1)
	if has(bookkeeping.IssueBudgetOverlap, a) {
		t.Fatal("disjoint sets are sound")
	}
	// "All accounts" next to a narrowed one overlaps.
	exec(`DELETE FROM budget_accounts WHERE budget_id = ?`, b)
	if !has(bookkeeping.IssueBudgetOverlap, a) {
		t.Fatal("an all-accounts budget next to another of the tag must be reported")
	}
	exec(`INSERT INTO budget_accounts (budget_id, account_id) VALUES (?, ?)`, b, f.card2)
	// A budget_accounts row of a missing account, and of a missing budget.
	exec(`DELETE FROM accounts WHERE id = ?`, f.bank)
	if !has(bookkeeping.IssueOrphanBudgetAccount, g) {
		t.Fatal("a budget with a missing account must be reported")
	}
	exec(`INSERT INTO budget_accounts (budget_id, account_id) VALUES (777, ?)`, f.card1)
	if !has(bookkeeping.IssueOrphanBudgetAccount, 777) {
		t.Fatal("an account row of a missing budget must be reported")
	}
	// A budget on a missing tag.
	exec(`DELETE FROM tags WHERE id = ?`, f.fun)
	if !has(bookkeeping.IssueBudgetOrphanTag, g) {
		t.Fatal("a budget on a missing tag must be reported")
	}
}

func TestBudgetsSurviveACopyOfTheLedgerAndTheSchemaCheck(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	id := f.create(Input{TagID: f.food, Amount: 4200, AccountIDs: []int64{f.card1, f.card2}})
	dest := filepath.Join(t.TempDir(), "received.db")
	if err := db.Backup(ctx, f.conn, dest); err != nil {
		t.Fatal(err)
	}
	info, err := db.Inspect(ctx, dest)
	if err != nil {
		t.Fatal(err)
	}
	supported, _ := db.SupportedSchemaVersion()
	if info.SchemaVersion != supported || supported < 21 {
		t.Fatalf("schema version = %d, supported = %d", info.SchemaVersion, supported)
	}
	other, err := db.Open(ctx, dest)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	got, err := Get(ctx, other, id)
	if err != nil || got.Amount != 4200 || !reflect.DeepEqual(got.AccountIDs, []int64{f.card1, f.card2}) {
		t.Fatalf("on the other machine: %+v %v", got, err)
	}
	issues, err := bookkeeping.CheckIntegrity(ctx, other)
	if err != nil || len(issues) != 0 {
		t.Fatalf("integrity of the copy: %v %v", issues, err)
	}
}

func TestMigrationFromVersion20(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "m5.db")
	conn, err := db.MigrateUpTo(ctx, path, 20)
	if err != nil {
		t.Fatal(err)
	}
	conn.Close()
	conn, err = db.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	var n int
	if err := conn.QueryRow(`SELECT COUNT(*) FROM budgets`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("the table should exist and be empty: %d %v", n, err)
	}
	// The CHECK constraints are the second line of defense.
	if _, err := conn.Exec(`INSERT INTO budgets (month, tag_id, amount) VALUES (NULL, 1, 0)`); err == nil {
		t.Fatal("amount 0 must be refused by the table")
	}
	if _, err := conn.Exec(`INSERT INTO budgets (month, tag_id, amount) VALUES ('2026-13', 1, 5)`); err == nil {
		t.Fatal("month 13 must be refused by the table")
	}
}
