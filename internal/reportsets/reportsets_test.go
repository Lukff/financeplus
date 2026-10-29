package reportsets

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
	"financeplus/internal/reports"
)

type fixture struct {
	t         *testing.T
	conn      *sql.DB
	path      string
	bank      int64
	card      int64
	food, rst int64 // a tag and its child
	fun       int64
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "ledger.db")
	conn, err := db.Create(ctx, path, "Test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	f := &fixture{t: t, conn: conn, path: path}
	mk := func(name string, kind bookkeeping.Kind) int64 {
		id, err := bookkeeping.CreateAccount(ctx, conn, bookkeeping.NewAccount{Name: name, GroupName: "G " + name, Kind: kind})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	f.bank = mk("Bank", bookkeeping.KindChecking)
	f.card = mk("Card", bookkeeping.KindCreditCard)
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

// bumps runs fn and checks the change counter went up by want.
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

func (f *fixture) save(tab, name string, fl Filter) Saved {
	f.t.Helper()
	var res Saved
	f.bumps(1, func() {
		var err error
		res, err = Save(context.Background(), f.conn, tab, name, fl)
		if err != nil {
			f.t.Fatal(err)
		}
	})
	return res
}

func wantCode(t *testing.T, err error, want *errs.Error) {
	t.Helper()
	if err == nil || !errors.Is(err, want) {
		t.Fatalf("error = %v, want %s", err, want.Code)
	}
}

func TestSaveAndApply(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	res := f.save("gastos", "  Mercado nos dois cartões ", Filter{Period: "3-meses", TagIDs: []int64{f.rst, f.food, f.food}, AccountIDs: []int64{f.card, f.bank}})
	if !res.PeriodSaved || res.ID == 0 {
		t.Fatalf("saved = %+v", res)
	}
	got, err := Apply(ctx, f.conn, res.ID)
	if err != nil {
		t.Fatal(err)
	}
	want := Set{ID: res.ID, Tab: "gastos", Name: "Mercado nos dois cartões", Period: "3-meses",
		TagIDs: []int64{f.food, f.rst}, AccountIDs: []int64{f.bank, f.card}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("apply = %+v, want %+v", got, want)
	}
	// Apply reads only.
	before := f.counter()
	if _, err := Apply(ctx, f.conn, res.ID); err != nil || f.counter() != before {
		t.Fatal("apply must not write")
	}
	// The result is a valid report filter for the core once dates are resolved.
	if _, err := reports.SpendingByMonth(ctx, f.conn, reports.Filter{From: "2026-08-01", To: "2026-10-31",
		TagIDs: got.TagIDs, AccountIDs: got.AccountIDs}, reports.KindExpense); err != nil {
		t.Fatalf("the core refused an applied set: %v", err)
	}
}

func TestSaveRefusals(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	f.save("gastos", "Um", Filter{Period: "este-mes"})
	long := make([]rune, MaxNameLen+1)
	for i := range long {
		long[i] = 'a'
	}
	root, _ := db.RootAccountID(ctx, f.conn, "expense")
	cases := []struct {
		name string
		tab  string
		set  string
		fl   Filter
		want *errs.Error
	}{
		{"empty name", "gastos", "   ", Filter{Period: "este-mes"}, ErrNameInvalid},
		{"long name", "gastos", string(long), Filter{Period: "este-mes"}, ErrNameInvalid},
		{"nothing to save", "gastos", "Vazio", Filter{}, ErrEmpty},
		{"only a custom range", "gastos", "Vazio", Filter{Period: CustomPeriod}, ErrEmpty},
		{"tags on net worth only", "patrimonio", "Vazio", Filter{TagIDs: []int64{f.food}}, ErrEmpty},
		{"unknown tab", "nada", "X", Filter{Period: "este-mes"}, ErrUnknownTab},
		{"unknown period", "gastos", "X", Filter{Period: "semana"}, ErrUnknownPeriod},
		{"unknown tag", "gastos", "X", Filter{TagIDs: []int64{999}}, reports.ErrUnknownTag},
		{"unknown account", "gastos", "X", Filter{AccountIDs: []int64{999}}, reports.ErrUnknownAccount},
		{"not a real account", "gastos", "X", Filter{AccountIDs: []int64{root}}, reports.ErrUnknownAccount},
		{"duplicate", "gastos", "um", Filter{Period: "este-mes"}, ErrNameDuplicate},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			before := f.counter()
			_, err := Save(ctx, f.conn, c.tab, c.set, c.fl)
			wantCode(t, err, c.want)
			if f.counter() != before {
				t.Fatal("a refused save must not bump the counter")
			}
		})
	}
}

func TestDuplicateNameIgnoresCaseAndAccentsPerTab(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	f.save("gastos", "Cartão grande", Filter{Period: "este-mes"})
	for _, name := range []string{"CARTAO GRANDE", "cartão  grande", "Cartao Grande"} {
		_, err := Save(ctx, f.conn, "gastos", name, Filter{Period: "12-meses"})
		wantCode(t, err, ErrNameDuplicate)
	}
	// Another tab has its own names.
	f.save("caixa", "Cartão grande", Filter{Period: "este-mes"})
	// Renaming to the own name with other case is fine; to another set's name is not.
	other := f.save("gastos", "Outro", Filter{Period: "este-mes"})
	wantCode(t, Rename(ctx, f.conn, other.ID, "cartao GRANDE"), ErrNameDuplicate)
}

func TestCustomRangeIsNotStored(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	res := f.save("gastos", "Sem período", Filter{Period: CustomPeriod, TagIDs: []int64{f.fun}})
	if res.PeriodSaved {
		t.Fatal("a custom range must not be reported as saved")
	}
	got, _ := Apply(ctx, f.conn, res.ID)
	if got.Period != "" || !reflect.DeepEqual(got.TagIDs, []int64{f.fun}) {
		t.Fatalf("apply = %+v", got)
	}
	var stored sql.NullString
	if err := f.conn.QueryRow(`SELECT period FROM report_filter_sets WHERE id = ?`, res.ID).Scan(&stored); err != nil || stored.Valid {
		t.Fatalf("period column = %v, %v; want NULL", stored, err)
	}
}

func TestNetWorthTabStoresNoTags(t *testing.T) {
	f := newFixture(t)
	res := f.save("patrimonio", "Contas", Filter{Period: "este-ano", TagIDs: []int64{f.food}, AccountIDs: []int64{f.bank}})
	got, _ := Apply(context.Background(), f.conn, res.ID)
	if len(got.TagIDs) != 0 || !reflect.DeepEqual(got.AccountIDs, []int64{f.bank}) {
		t.Fatalf("apply = %+v", got)
	}
}

func TestRenameUpdateDelete(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	res := f.save("comparar", "Antes", Filter{Period: "6-meses", TagIDs: []int64{f.food}})
	f.bumps(1, func() {
		if err := Rename(ctx, f.conn, res.ID, " Depois "); err != nil {
			t.Fatal(err)
		}
	})
	f.bumps(1, func() {
		up, err := Update(ctx, f.conn, res.ID, Filter{Period: CustomPeriod, AccountIDs: []int64{f.card}})
		if err != nil || up.PeriodSaved {
			t.Fatalf("update = %+v, %v", up, err)
		}
	})
	got, _ := Apply(ctx, f.conn, res.ID)
	want := Set{ID: res.ID, Tab: "comparar", Name: "Depois", TagIDs: []int64{}, AccountIDs: []int64{f.card}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("after update = %+v, want %+v", got, want)
	}
	// An update that would leave nothing is refused and changes nothing.
	before := f.counter()
	_, err := Update(ctx, f.conn, res.ID, Filter{})
	wantCode(t, err, ErrEmpty)
	wantCode(t, Rename(ctx, f.conn, res.ID, ""), ErrNameInvalid)
	if f.counter() != before {
		t.Fatal("refusals must not bump")
	}
	f.bumps(1, func() {
		if err := Delete(ctx, f.conn, res.ID); err != nil {
			t.Fatal(err)
		}
	})
	_, err = Apply(ctx, f.conn, res.ID)
	wantCode(t, err, ErrNotFound)
	wantCode(t, Rename(ctx, f.conn, res.ID, "X"), ErrNotFound)
	_, err = Update(ctx, f.conn, res.ID, Filter{Period: "este-mes"})
	wantCode(t, err, ErrNotFound)
	wantCode(t, Delete(ctx, f.conn, res.ID), ErrNotFound)
	wantCode(t, SetDefault(ctx, f.conn, res.ID), ErrNotFound)
	wantCode(t, ClearDefault(ctx, f.conn, res.ID), ErrNotFound)
	// Its members went with it.
	var n int
	f.conn.QueryRow(`SELECT (SELECT COUNT(*) FROM report_filter_set_tags) + (SELECT COUNT(*) FROM report_filter_set_accounts)`).Scan(&n)
	if n != 0 {
		t.Fatalf("%d member rows left", n)
	}
}

func TestDefaultSwitching(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a := f.save("gastos", "A", Filter{Period: "este-mes"})
	b := f.save("gastos", "B", Filter{Period: "3-meses"})
	other := f.save("caixa", "C", Filter{Period: "este-mes"})

	f.bumps(1, func() {
		if err := SetDefault(ctx, f.conn, other.ID); err != nil {
			t.Fatal(err)
		}
	})
	f.bumps(1, func() {
		if err := SetDefault(ctx, f.conn, a.ID); err != nil {
			t.Fatal(err)
		}
	})
	f.bumps(1, func() { // moving the default is one write
		if err := SetDefault(ctx, f.conn, b.ID); err != nil {
			t.Fatal(err)
		}
	})
	list, err := List(ctx, f.conn, "gastos")
	if err != nil || len(list) != 2 || list[0].ID != b.ID || !list[0].IsDefault || list[1].IsDefault {
		t.Fatalf("list = %+v, %v", list, err)
	}
	if cx, _ := List(ctx, f.conn, "caixa"); len(cx) != 1 || !cx[0].IsDefault {
		t.Fatal("the default of another tab must stay")
	}
	f.bumps(0, func() { // already the default: nothing to write
		if err := SetDefault(ctx, f.conn, b.ID); err != nil {
			t.Fatal(err)
		}
		if err := ClearDefault(ctx, f.conn, a.ID); err != nil {
			t.Fatal(err)
		}
	})
	f.bumps(1, func() {
		if err := ClearDefault(ctx, f.conn, b.ID); err != nil {
			t.Fatal(err)
		}
	})
	list, _ = List(ctx, f.conn, "gastos")
	if list[0].IsDefault || list[1].IsDefault {
		t.Fatal("no default expected")
	}
	// An update keeps the default.
	f.bumps(1, func() {
		if err := SetDefault(ctx, f.conn, a.ID); err != nil {
			t.Fatal(err)
		}
	})
	if _, err := Update(ctx, f.conn, a.ID, Filter{Period: "este-ano"}); err != nil {
		t.Fatal(err)
	}
	if got, _ := Apply(ctx, f.conn, a.ID); !got.IsDefault || got.Period != "este-ano" {
		t.Fatalf("after update = %+v", got)
	}
}

func TestListOrderAndEmpty(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	list, err := List(ctx, f.conn, "gastos")
	if err != nil || list == nil || len(list) != 0 {
		t.Fatalf("empty list = %#v, %v", list, err)
	}
	f.save("gastos", "Zebra", Filter{Period: "este-mes"})
	f.save("gastos", "água", Filter{Period: "este-mes"})
	f.save("gastos", "Banco", Filter{Period: "este-mes"})
	list, _ = List(ctx, f.conn, "gastos")
	names := []string{list[0].Name, list[1].Name, list[2].Name}
	if !reflect.DeepEqual(names, []string{"água", "Banco", "Zebra"}) {
		t.Fatalf("order = %v", names)
	}
	_, err = List(ctx, f.conn, "nada")
	wantCode(t, err, ErrUnknownTab)
}

func TestTagAndAccountInASetBlockDeletes(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	extra, _ := bookkeeping.CreateTag(ctx, f.conn, bookkeeping.NewTag{Name: "Extra"})
	acc, err := bookkeeping.CreateAccount(ctx, f.conn, bookkeeping.NewAccount{Name: "Poupança", GroupName: "G P", Kind: bookkeeping.KindChecking})
	if err != nil {
		t.Fatal(err)
	}
	one := f.save("gastos", "Um", Filter{TagIDs: []int64{extra}, AccountIDs: []int64{acc}})
	two := f.save("comparar", "Dois", Filter{TagIDs: []int64{extra}})

	before := f.counter()
	err = bookkeeping.DeleteTag(ctx, f.conn, extra, true)
	wantCode(t, err, bookkeeping.ErrTagInFilterSet)
	var de *errs.Error
	if !errors.As(err, &de) || de.Params["count"] != 2 {
		t.Fatalf("params = %v", err)
	}
	wantCode(t, bookkeeping.DeleteAccount(ctx, f.conn, acc), bookkeeping.ErrAccountInFilterSet)
	if f.counter() != before {
		t.Fatal("refused deletes must not bump")
	}
	// Once the sets drop it or are deleted, the tag can go.
	if _, err := Update(ctx, f.conn, one.ID, Filter{Period: "este-mes"}); err != nil {
		t.Fatal(err)
	}
	wantCode(t, bookkeeping.DeleteTag(ctx, f.conn, extra, false), bookkeeping.ErrTagInFilterSet)
	if err := Delete(ctx, f.conn, two.ID); err != nil {
		t.Fatal(err)
	}
	if err := bookkeeping.DeleteTag(ctx, f.conn, extra, false); err != nil {
		t.Fatal(err)
	}
	if err := bookkeeping.DeleteAccount(ctx, f.conn, acc); err != nil {
		t.Fatal(err)
	}
	f.integrity()
}

func TestIntegrityReportsBrokenRows(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	res := f.save("gastos", "Um", Filter{TagIDs: []int64{f.fun}, AccountIDs: []int64{f.bank}})
	other := f.save("gastos", "Dois", Filter{Period: "este-mes"})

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
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := f.conn.ExecContext(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	// A set pointing at a missing tag (foreign keys off, as a damaged file would be).
	conn, err := f.conn.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, `PRAGMA foreign_keys = 0`); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(ctx, `DELETE FROM tags WHERE id = ?`, f.fun); err != nil {
		t.Fatal(err)
	}
	if !has(bookkeeping.IssueOrphanFilterSetMember, res.ID) {
		t.Fatal("a set with a missing tag must be reported")
	}
	if _, err := conn.ExecContext(ctx, `DELETE FROM accounts WHERE id = ?`, f.bank); err != nil {
		t.Fatal(err)
	}
	if !has(bookkeeping.IssueOrphanFilterSetMember, res.ID) {
		t.Fatal("a set with a missing account must be reported")
	}
	// Two defaults for one tab (the unique index is dropped to make the damage).
	exec(`DROP INDEX report_filter_sets_one_default`)
	exec(`UPDATE report_filter_sets SET is_default = 1`)
	if !has(bookkeeping.IssueFilterSetTwoDefaults, res.ID) {
		t.Fatalf("two defaults must be reported (sets %d, %d)", res.ID, other.ID)
	}
}

func TestSetsSurviveACopyOfTheLedgerAndTheSchemaCheck(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	res := f.save("gastos", "Levado", Filter{Period: "6-meses", TagIDs: []int64{f.food}, AccountIDs: []int64{f.card}})
	if err := SetDefault(ctx, f.conn, res.ID); err != nil {
		t.Fatal(err)
	}
	// What a send and a receive carry is the ledger file (VACUUM INTO): the other machine opens it.
	dest := filepath.Join(t.TempDir(), "received.db")
	if err := db.Backup(ctx, f.conn, dest); err != nil {
		t.Fatal(err)
	}
	info, err := db.Inspect(ctx, dest)
	if err != nil {
		t.Fatal(err)
	}
	supported, _ := db.SupportedSchemaVersion()
	if info.SchemaVersion != supported || supported < 20 {
		t.Fatalf("schema version = %d, supported = %d", info.SchemaVersion, supported)
	}
	other, err := db.Open(ctx, dest)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	got, err := Apply(ctx, other, res.ID)
	if err != nil || got.Name != "Levado" || !got.IsDefault || got.Period != "6-meses" ||
		!reflect.DeepEqual(got.TagIDs, []int64{f.food}) || !reflect.DeepEqual(got.AccountIDs, []int64{f.card}) {
		t.Fatalf("on the other machine: %+v, %v", got, err)
	}
	issues, err := bookkeeping.CheckIntegrity(ctx, other)
	if err != nil || len(issues) != 0 {
		t.Fatalf("integrity of the copy: %v %v", issues, err)
	}
}

func TestMigrationFromVersion19(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "m4.db")
	conn, err := db.MigrateUpTo(ctx, path, 19)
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
	if err := conn.QueryRow(`SELECT COUNT(*) FROM report_filter_sets`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("the table should exist and be empty: %d %v", n, err)
	}
}
