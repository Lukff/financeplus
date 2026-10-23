package bookkeeping

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"financeplus/internal/errs"
)

// splitFixture adds the S8 example setup: Expenses subaccounts and the tag trees
// food > groceries, home > cleaning, work and trip.
type splitFixture struct {
	*entryFixture
	foodAcc, homeAcc             int64
	food, groceries, home, clean int64
	work, trip                   int64
}

func newSplitFixture(t *testing.T) *splitFixture {
	t.Helper()
	e := newEntryFixture(t)
	sub := func(name string) int64 {
		r, err := e.conn.Exec(`INSERT INTO accounts (parent_id, name, type) VALUES (?, ?, 'expense')`, e.expenses, name)
		if err != nil {
			t.Fatal(err)
		}
		id, _ := r.LastInsertId()
		return id
	}
	f := &splitFixture{entryFixture: e, foodAcc: sub("Food"), homeAcc: sub("Home")}
	f.food = e.tag(t, 0, "food")
	f.groceries = e.tag(t, f.food, "groceries")
	f.home = e.tag(t, 0, "home")
	f.clean = e.tag(t, f.home, "cleaning")
	f.work = e.tag(t, 0, "work")
	f.trip = e.tag(t, 0, "trip")
	return f
}

// split300 creates R$ 300,00 from Nubank split into 250 groceries and 50 cleaning.
func (f *splitFixture) split300(t *testing.T) int64 {
	t.Helper()
	id, err := CreateTransaction(context.Background(), f.conn, NewTransaction{
		Header: TransactionHeader{Date: "2026-10-20", Description: " Market "},
		Splits: []SplitEdit{
			{AccountID: f.nubank, Amount: -30000},
			{AccountID: f.foodAcc, Amount: 25000, TagIDs: []int64{f.groceries}},
			{AccountID: f.homeAcc, Amount: 5000, TagIDs: []int64{f.clean, f.work}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func (f *splitFixture) detail(t *testing.T, id int64) TransactionDetail {
	t.Helper()
	d, err := GetTransactionDetail(context.Background(), f.conn, id)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func edits(d TransactionDetail) []SplitEdit {
	var out []SplitEdit
	for _, s := range d.Splits {
		e := SplitEdit{ID: s.ID, AccountID: s.AccountID, Amount: *s.Amount, Memo: s.Memo}
		for _, o := range s.Tags {
			e.TagIDs = append(e.TagIDs, o.ID)
		}
		out = append(out, e)
	}
	return out
}

func hdr(d TransactionDetail) TransactionHeader {
	return TransactionHeader{Date: d.Date, Time: d.Time, Description: d.Description, Notes: d.Notes}
}

func wantCode(t *testing.T, err error, want *errs.Error) *errs.Error {
	t.Helper()
	if !errors.Is(err, want) {
		t.Fatalf("err = %v, want code %s", err, want.Code)
	}
	e, _ := errs.As(err)
	return e
}

func TestSplitExampleFlowCreateAndRead(t *testing.T) {
	ctx := context.Background()
	f := newSplitFixture(t)
	before := f.counter(t)
	id := f.split300(t)
	if f.counter(t) != before+1 {
		t.Error("change_counter not bumped once")
	}
	if f.bal(t, f.nubank) != 150000-30000 || f.bal(t, f.foodAcc) != 25000 || f.bal(t, f.homeAcc) != 5000 {
		t.Errorf("balances: %d %d %d", f.bal(t, f.nubank), f.bal(t, f.foodAcc), f.bal(t, f.homeAcc))
	}
	d := f.detail(t, id)
	if d.Description != "Market" || d.Status != StatusPosted || len(d.Splits) != 3 {
		t.Fatalf("detail = %+v", d)
	}
	bank, food, home := d.Splits[0], d.Splits[1], d.Splits[2]
	if *bank.Amount != -30000 || bank.AccountPath != "Banks > Nubank" || bank.AccountType != TypeAsset ||
		len(bank.Tags) != 0 || bank.ReconcileState != ReconcileNone {
		t.Errorf("bank split = %+v", bank)
	}
	if food.AccountPath != "Expenses > Food" || *food.Amount != 25000 || len(food.Tags) != 1 ||
		food.Tags[0].Path != "food > groceries" {
		t.Errorf("food split = %+v tags=%+v", food, food.Tags)
	}
	// Tags ordered by path.
	if len(home.Tags) != 2 || home.Tags[0].Path != "home > cleaning" || home.Tags[1].Name != "work" {
		t.Errorf("home split = %+v", home)
	}
	if issues, _ := CheckIntegrity(ctx, f.conn); len(issues) != 0 {
		t.Errorf("integrity: %v", issues)
	}
	if _, err := GetTransactionDetail(ctx, f.conn, 9999); !errors.Is(err, ErrTransactionNotFound) {
		t.Errorf("unknown id: %v", err)
	}
}

func TestSplitCreateRefusals(t *testing.T) {
	f := newSplitFixture(t)
	closed := f.create(t, NewAccount{Name: "Old", Kind: KindCash, GroupName: "Cash"})
	if _, err := f.conn.Exec(`UPDATE accounts SET closed = 1 WHERE id = ?`, closed); err != nil {
		t.Fatal(err)
	}
	h := TransactionHeader{Date: "2026-10-20"}
	tests := []struct {
		name   string
		splits []SplitEdit
		want   *errs.Error
		remain any
	}{
		{"single split", []SplitEdit{{AccountID: f.nubank, Amount: 100}}, ErrTooFewSplits, nil},
		{"unbalanced", []SplitEdit{{AccountID: f.nubank, Amount: -30000}, {AccountID: f.foodAcc, Amount: 25000},
			{AccountID: f.homeAcc, Amount: 4000}}, ErrUnbalanced, int64(1000)},
		{"zero amount", []SplitEdit{{AccountID: f.nubank, Amount: -1}, {AccountID: f.foodAcc, Amount: 0}}, ErrZeroAmount, nil},
		{"placeholder", []SplitEdit{{AccountID: f.assetRoot, Amount: -1}, {AccountID: f.foodAcc, Amount: 1}}, ErrPlaceholderAccount, nil},
		{"closed", []SplitEdit{{AccountID: closed, Amount: -1}, {AccountID: f.foodAcc, Amount: 1}}, ErrAccountClosed, nil},
		{"unknown account", []SplitEdit{{AccountID: 9999, Amount: -1}, {AccountID: f.foodAcc, Amount: 1}}, ErrAccountNotFound, nil},
		{"tags on a real account", []SplitEdit{{AccountID: f.nubank, Amount: -1, TagIDs: []int64{f.food}},
			{AccountID: f.foodAcc, Amount: 1}}, ErrSplitTagsNotAllowed, nil},
		{"parent and child on one split", []SplitEdit{{AccountID: f.nubank, Amount: -1},
			{AccountID: f.foodAcc, Amount: 1, TagIDs: []int64{f.food, f.groceries}}}, ErrTagSameTree, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			txs, spl, ctr := f.count(t, "transactions"), f.count(t, "splits"), f.counter(t)
			_, err := CreateTransaction(context.Background(), f.conn, NewTransaction{Header: h, Splits: tc.splits})
			e := wantCode(t, err, tc.want)
			if tc.remain != nil && e.Params["remaining"] != tc.remain {
				t.Errorf("remaining = %v (%T), want %v", e.Params["remaining"], e.Params["remaining"], tc.remain)
			}
			if f.count(t, "transactions") != txs || f.count(t, "splits") != spl || f.counter(t) != ctr {
				t.Error("something was written")
			}
		})
	}
	_, err := CreateTransaction(context.Background(), f.conn, NewTransaction{Header: TransactionHeader{Date: "nope"},
		Splits: []SplitEdit{{AccountID: f.nubank, Amount: -1}, {AccountID: f.foodAcc, Amount: 1}}})
	wantCode(t, err, ErrInvalidDate)
}

func TestSplitUpdateKeepsIdsAndRewrites(t *testing.T) {
	ctx := context.Background()
	f := newSplitFixture(t)
	id := f.split300(t)
	d := f.detail(t, id)
	ids := []int64{d.Splits[0].ID, d.Splits[1].ID, d.Splits[2].ID}
	// A cleared bank split must keep its state when only its memo changes.
	if _, err := f.conn.Exec(`UPDATE splits SET reconcile_state = 'cleared' WHERE id = ?`, ids[0]); err != nil {
		t.Fatal(err)
	}
	before := f.counter(t)

	es := edits(d)
	es[0].Memo = "card ending 0000"
	es[1].Amount = 20000 // food 250 -> 200, plus a new 50 split keeps the sum
	es = append(es, SplitEdit{AccountID: f.foodAcc, Amount: 5000, Memo: "extra", TagIDs: []int64{f.groceries}})
	es[2].TagIDs = []int64{f.home, f.trip} // retag
	h := hdr(d)
	h.Notes, h.Description = "  edited ", "Market 2"
	if err := UpdateTransactionSplits(ctx, f.conn, id, SplitsUpdate{Header: h, Splits: es}); err != nil {
		t.Fatal(err)
	}
	if f.counter(t) != before+1 {
		t.Error("change_counter not bumped once")
	}
	n := f.detail(t, id)
	if n.Notes != "edited" || n.Description != "Market 2" || len(n.Splits) != 4 {
		t.Fatalf("header/splits = %+v", n)
	}
	for i := 0; i < 3; i++ {
		if n.Splits[i].ID != ids[i] {
			t.Errorf("split %d id changed: %d -> %d", i, ids[i], n.Splits[i].ID)
		}
	}
	if n.Splits[0].Memo != "card ending 0000" || n.Splits[0].ReconcileState != ReconcileCleared {
		t.Errorf("bank split = %+v", n.Splits[0])
	}
	if *n.Splits[1].Amount != 20000 || n.Splits[3].Memo != "extra" || n.Splits[3].Tags[0].ID != f.groceries {
		t.Errorf("splits = %+v", n.Splits)
	}
	if len(n.Splits[2].Tags) != 2 || n.Splits[2].Tags[0].ID != f.home || n.Splits[2].Tags[1].ID != f.trip {
		t.Errorf("retag = %+v", n.Splits[2])
	}
	if f.bal(t, f.foodAcc) != 25000 || f.bal(t, f.homeAcc) != 5000 {
		t.Errorf("balances = %d %d", f.bal(t, f.foodAcc), f.bal(t, f.homeAcc))
	}

	// Remove splits down to bank + food.
	es = edits(n)
	es = []SplitEdit{es[0], es[1]}
	es[1].Amount = 30000
	if err := UpdateTransactionSplits(ctx, f.conn, id, SplitsUpdate{Header: hdr(n), Splits: es}); err != nil {
		t.Fatal(err)
	}
	if got := f.detail(t, id); len(got.Splits) != 2 || got.Splits[1].ID != ids[1] {
		t.Errorf("after removal: %+v", got.Splits)
	}
	if f.count(t, "split_tags") != 1 {
		t.Errorf("split_tags = %d, removed splits' tags must go", f.count(t, "split_tags"))
	}
	// Clearing tags.
	es = edits(f.detail(t, id))
	es[1].TagIDs = nil
	if err := UpdateTransactionSplits(ctx, f.conn, id, SplitsUpdate{Header: hdr(n), Splits: es}); err != nil {
		t.Fatal(err)
	}
	if f.count(t, "split_tags") != 0 {
		t.Error("tags not cleared")
	}
	if issues, _ := CheckIntegrity(ctx, f.conn); len(issues) != 0 {
		t.Errorf("integrity: %v", issues)
	}
}

func TestSplitUpdateRefusalsRollBack(t *testing.T) {
	ctx := context.Background()
	f := newSplitFixture(t)
	id := f.split300(t)
	other := f.split300(t)
	d := f.detail(t, id)
	otherDetail := f.detail(t, other)
	closed := f.create(t, NewAccount{Name: "Old", Kind: KindCash, GroupName: "Cash"})
	if _, err := f.conn.Exec(`UPDATE accounts SET closed = 1 WHERE id IN (?, ?)`, closed, f.homeAcc); err != nil {
		t.Fatal(err)
	}

	mut := func(fn func(es []SplitEdit) []SplitEdit) []SplitEdit { return fn(edits(d)) }
	tests := []struct {
		name   string
		splits []SplitEdit
		want   *errs.Error
		remain any
	}{
		{"unbalanced", mut(func(es []SplitEdit) []SplitEdit { es[1].Amount = 24000; return es }), ErrUnbalanced, int64(1000)},
		{"unbalanced the other way", mut(func(es []SplitEdit) []SplitEdit { es[1].Amount = 26500; return es }), ErrUnbalanced, int64(-1500)},
		{"single split", mut(func(es []SplitEdit) []SplitEdit { return es[:1] }), ErrTooFewSplits, nil},
		{"two of one tree", mut(func(es []SplitEdit) []SplitEdit { es[2].TagIDs = []int64{f.home, f.clean}; return es }), ErrTagSameTree, nil},
		{"tags on bank split", mut(func(es []SplitEdit) []SplitEdit { es[0].TagIDs = []int64{f.food}; return es }), ErrSplitTagsNotAllowed, nil},
		{"closed account for new usage", mut(func(es []SplitEdit) []SplitEdit { es[1].AccountID = closed; return es }), ErrAccountClosed, nil},
		{"placeholder", mut(func(es []SplitEdit) []SplitEdit { es[1].AccountID = f.assetRoot; return es }), ErrPlaceholderAccount, nil},
		{"foreign split id", mut(func(es []SplitEdit) []SplitEdit { es[1].ID = otherDetail.Splits[1].ID; return es }), ErrSplitNotFound, nil},
		{"duplicate split id", mut(func(es []SplitEdit) []SplitEdit { es[2].ID = es[1].ID; return es }), ErrDuplicateSplit, nil},
		{"bad tag on a late split", mut(func(es []SplitEdit) []SplitEdit {
			es[1].Amount, es[2].Amount = 24000, 6000
			es[2].TagIDs = []int64{99999}
			return es
		}), ErrTagNotFound, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ctr := f.counter(t)
			h := hdr(d)
			h.Description = "SHOULD NOT PERSIST"
			err := UpdateTransactionSplits(ctx, f.conn, id, SplitsUpdate{Header: h, Splits: tc.splits})
			e := wantCode(t, err, tc.want)
			if tc.remain != nil && e.Params["remaining"] != tc.remain {
				t.Errorf("remaining = %v, want %v", e.Params["remaining"], tc.remain)
			}
			if f.counter(t) != ctr {
				t.Error("change_counter moved")
			}
			if got := f.detail(t, id); !reflect.DeepEqual(got, d) {
				t.Errorf("transaction changed:\n%+v\n%+v", got, d)
			}
		})
	}
	// A closed account may be kept by the split that already used it (home was closed above).
	es := edits(d)
	es[1].Amount, es[2].Amount = 24000, 6000
	if err := UpdateTransactionSplits(ctx, f.conn, id, SplitsUpdate{Header: hdr(d), Splits: es}); err != nil {
		t.Errorf("keeping a closed account: %v", err)
	}
	wantCode(t, UpdateTransactionSplits(ctx, f.conn, 9999, SplitsUpdate{Header: hdr(d), Splits: edits(d)}), ErrTransactionNotFound)
	fc, err := PostTransaction(ctx, f.conn, TransactionInput{Date: "2026-11-01", Status: StatusForecast, Splits: []SplitInput{
		{AccountID: f.nubank, Amount: Amt(-100)}, {AccountID: f.foodAcc, Amount: Amt(100)}}})
	if err != nil {
		t.Fatal(err)
	}
	wantCode(t, UpdateTransactionSplits(ctx, f.conn, fc, SplitsUpdate{Header: hdr(d), Splits: edits(d)}), ErrTransactionNotPosted)
}

func TestSplitTagsOnePerTree(t *testing.T) {
	f := newSplitFixture(t)
	mood := f.tag(t, 0, "Mood")
	a, b := f.tag(t, mood, "a"), f.tag(t, mood, "b")
	id := f.split300(t)
	d := f.detail(t, id)
	es := edits(d)
	// Siblings of one tree are refused; each split is checked on its own.
	es[1].TagIDs = []int64{f.groceries, a, b}
	err := UpdateTransactionSplits(context.Background(), f.conn, id, SplitsUpdate{Header: hdr(d), Splits: es})
	if e := wantCode(t, err, ErrTagSameTree); e.Params["root_tag_id"] != mood {
		t.Errorf("params = %v", e.Params)
	}
	// Many tags of different trees are fine, and another split may carry the same trees.
	es[1].TagIDs = []int64{f.groceries, a, f.work, f.trip}
	es[2].TagIDs = []int64{f.clean, b, f.work}
	if err := UpdateTransactionSplits(context.Background(), f.conn, id, SplitsUpdate{Header: hdr(d), Splits: es}); err != nil {
		t.Fatal(err)
	}
	if got := f.detail(t, id).Splits[1].Tags; len(got) != 4 {
		t.Errorf("tags = %+v", got)
	}
	f.integrity(t)
}

func TestSplitReconciledRequiresConfirmation(t *testing.T) {
	ctx := context.Background()
	f := newSplitFixture(t)
	id := f.split300(t)
	d := f.detail(t, id)
	bank, food := d.Splits[0].ID, d.Splits[1].ID
	if _, err := f.conn.Exec(
		`UPDATE splits SET reconcile_state = 'reconciled', reconcile_date = '2026-10-31' WHERE id IN (?, ?)`, bank, food); err != nil {
		t.Fatal(err)
	}
	d = f.detail(t, id)

	// Memo, tags and header edits need no confirmation and keep the state.
	es := edits(d)
	es[1].Memo, es[1].TagIDs = "fine", []int64{f.food}
	h := hdr(d)
	h.Description = "renamed"
	if err := UpdateTransactionSplits(ctx, f.conn, id, SplitsUpdate{Header: h, Splits: es}); err != nil {
		t.Fatal(err)
	}
	if n := f.detail(t, id); n.Splits[1].ReconcileState != ReconcileReconciled || n.Splits[1].ReconcileDate == nil {
		t.Errorf("state lost: %+v", n.Splits[1])
	}

	// Amount change, account change and removal of a reconciled split need confirmation.
	d = f.detail(t, id)
	changes := map[string]func([]SplitEdit) []SplitEdit{
		"amount":  func(es []SplitEdit) []SplitEdit { es[0].Amount, es[1].Amount = -31000, 26000; return es },
		"account": func(es []SplitEdit) []SplitEdit { es[1].AccountID = f.homeAcc; es[1].TagIDs = nil; return es },
		// The reconciled bank split goes away; a fresh wallet split replaces it.
		"removal": func(es []SplitEdit) []SplitEdit {
			return []SplitEdit{{AccountID: f.wallet, Amount: -30000}, es[1], es[2]}
		},
	}
	for name, fn := range changes {
		t.Run(name, func(t *testing.T) {
			ctr := f.counter(t)
			es := fn(edits(d))
			err := UpdateTransactionSplits(ctx, f.conn, id, SplitsUpdate{Header: hdr(d), Splits: es})
			e := wantCode(t, err, ErrReconciledSplit)
			ids, _ := e.Params["split_ids"].([]int64)
			if len(ids) == 0 || e.Params["transaction_id"] != id {
				t.Errorf("params = %v", e.Params)
			}
			if f.counter(t) != ctr || !reflect.DeepEqual(f.detail(t, id), d) {
				t.Error("changed despite refusal")
			}
		})
	}
	// Confirmed: figures change and the changed reconciled splits go back to none.
	es = edits(d)
	es[0].Amount, es[1].Amount = -31000, 26000
	es[2].Amount = 5000
	if err := UpdateTransactionSplits(ctx, f.conn, id, SplitsUpdate{Header: hdr(d), Splits: es, ConfirmReconciled: true}); err != nil {
		t.Fatal(err)
	}
	n := f.detail(t, id)
	for _, s := range n.Splits[:2] {
		if s.ReconcileState != ReconcileNone || s.ReconcileDate != nil {
			t.Errorf("split %d reconcile = %s %v", s.ID, s.ReconcileState, s.ReconcileDate)
		}
	}
	f.integrity(t)
}

func TestSplitRollbackOnDatabaseFailure(t *testing.T) {
	ctx := context.Background()
	f := newSplitFixture(t)
	id := f.split300(t)
	d := f.detail(t, id)
	// The trigger fails the last write, after the header and other splits were rewritten.
	if _, err := f.conn.Exec(`CREATE TRIGGER boom BEFORE INSERT ON splits WHEN NEW.memo = 'boom'
		BEGIN SELECT RAISE(ABORT, 'boom'); END`); err != nil {
		t.Fatal(err)
	}
	es := edits(d)
	es[1].Amount = 24000
	es = append(es, SplitEdit{AccountID: f.foodAcc, Amount: 1000, Memo: "boom"})
	h := hdr(d)
	h.Description = "SHOULD NOT PERSIST"
	ctr := f.counter(t)
	if err := UpdateTransactionSplits(ctx, f.conn, id, SplitsUpdate{Header: h, Splits: es}); err == nil {
		t.Fatal("expected failure")
	}
	if f.counter(t) != ctr || !reflect.DeepEqual(f.detail(t, id), d) {
		t.Error("partial write survived")
	}
	f.integrity(t)
}

func TestSplitSimpleEntryStillEditable(t *testing.T) {
	ctx := context.Background()
	f := newSplitFixture(t)
	id := f.spend(t, 1000, "2026-10-05", nil, "coffee")
	d := f.detail(t, id)
	if len(d.Splits) != 2 {
		t.Fatal("expected a simple transaction")
	}
	es := edits(d)
	es[0].Amount, es[1].Amount = 1500, -1500
	if err := UpdateTransactionSplits(ctx, f.conn, id, SplitsUpdate{Header: hdr(d), Splits: es}); err != nil {
		t.Fatal(err)
	}
	if f.bal(t, f.nubank) != 150000-1500 {
		t.Errorf("nubank = %d", f.bal(t, f.nubank))
	}
}
