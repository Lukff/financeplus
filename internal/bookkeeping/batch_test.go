package bookkeeping

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"testing"
	"time"

	"financeplus/internal/db"
	"financeplus/internal/errs"
)

type batchFixture struct {
	*splitFixture
	who, alice, bob    int64 // a tree with two tags (siblings under who)
	lunch, dinner, bus int64 // expenses from Nubank
	salary             int64 // income into Nubank
	move               int64 // transfer Nubank -> Wallet
	forecast           int64
}

func newBatchFixture(t *testing.T) *batchFixture {
	t.Helper()
	ctx := context.Background()
	f := &batchFixture{splitFixture: newSplitFixture(t)}
	f.who = f.tag(t, 0, "Who")
	f.alice = f.tag(t, f.who, "alice")
	f.bob = f.tag(t, f.who, "bob")
	post := func(in EntryInput) int64 {
		id, err := PostEntry(ctx, f.conn, in)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	f.lunch = post(EntryInput{Kind: EntryExpense, Amount: 3000, FromID: f.nubank, ToID: f.foodAcc, Date: "2026-10-10",
		Description: "Lunch", TagIDs: []int64{f.groceries, f.work, f.alice}})
	f.dinner = post(EntryInput{Kind: EntryExpense, Amount: 5000, FromID: f.nubank, ToID: f.foodAcc, Date: "2026-10-11",
		Description: "Dinner"})
	f.bus = post(EntryInput{Kind: EntryExpense, Amount: 450, FromID: f.nubank, Date: "2026-10-12", Description: "Bus"})
	f.salary = post(EntryInput{Kind: EntryIncome, Amount: 100000, ToID: f.nubank, Date: "2026-10-05", Description: "Salary"})
	f.move = post(EntryInput{Kind: EntryTransfer, Amount: 20000, FromID: f.nubank, ToID: f.wallet, Date: "2026-10-06",
		Description: "Cash"})
	var err error
	f.forecast, err = PostTransaction(ctx, f.conn, TransactionInput{Date: "2026-11-01", Status: StatusForecast,
		Splits: []SplitInput{{AccountID: f.foodAcc, Amount: Amt(100)}, {AccountID: f.nubank, Amount: Amt(-100)}}})
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *batchFixture) tagsOf(t *testing.T, txID int64) []int64 {
	t.Helper()
	rows, err := f.conn.Query(`SELECT st.tag_id FROM split_tags st JOIN splits s ON s.id = st.split_id
		WHERE s.transaction_id = ? ORDER BY st.tag_id`, txID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		rows.Scan(&id)
		out = append(out, id)
	}
	return out
}

func (f *batchFixture) integrity(t *testing.T) {
	t.Helper()
	if issues, err := CheckIntegrity(context.Background(), f.conn); err != nil || len(issues) != 0 {
		t.Fatalf("integrity: %v %v", issues, err)
	}
}

func TestBatchUpdateApplies(t *testing.T) {
	ctx := context.Background()
	date := "2026-09-30"
	desc := "  Eating out  "
	tests := []struct {
		name  string
		ids   func(f *batchFixture) []int64
		ch    func(f *batchFixture) BatchChanges
		check func(t *testing.T, f *batchFixture)
	}{
		{
			name: "swapping a tag for another of its tree (remove and add) keeps the other tags",
			ids:  func(f *batchFixture) []int64 { return []int64{f.lunch, f.dinner} },
			ch: func(f *batchFixture) BatchChanges {
				return BatchChanges{AddTagIDs: []int64{f.clean}, RemoveTagIDs: []int64{f.groceries}}
			},
			check: func(t *testing.T, f *batchFixture) {
				if got, want := f.tagsOf(t, f.lunch), sortedIDs(f.clean, f.work, f.alice); !reflect.DeepEqual(got, want) {
					t.Errorf("lunch tags = %v, want %v", got, want)
				}
				if got := f.tagsOf(t, f.dinner); !reflect.DeepEqual(got, []int64{f.clean}) {
					t.Errorf("dinner tags = %v", got)
				}
			},
		},
		{
			name: "swapping siblings of one tree",
			ids:  func(f *batchFixture) []int64 { return []int64{f.lunch} },
			ch: func(f *batchFixture) BatchChanges {
				return BatchChanges{AddTagIDs: []int64{f.bob}, RemoveTagIDs: []int64{f.alice}}
			},
			check: func(t *testing.T, f *batchFixture) {
				if got, want := f.tagsOf(t, f.lunch), sortedIDs(f.groceries, f.work, f.bob); !reflect.DeepEqual(got, want) {
					t.Errorf("lunch tags = %v, want %v", got, want)
				}
			},
		},
		{
			name: "removing a tag keeps the others",
			ids:  func(f *batchFixture) []int64 { return []int64{f.lunch, f.dinner} },
			ch:   func(f *batchFixture) BatchChanges { return BatchChanges{RemoveTagIDs: []int64{f.groceries}} },
			check: func(t *testing.T, f *batchFixture) {
				if got, want := f.tagsOf(t, f.lunch), sortedIDs(f.work, f.alice); !reflect.DeepEqual(got, want) {
					t.Errorf("lunch tags = %v, want %v", got, want)
				}
				if got := f.tagsOf(t, f.dinner); len(got) != 0 {
					t.Errorf("dinner tags = %v", got)
				}
			},
		},
		{
			name: "adding many tags of different trees",
			ids:  func(f *batchFixture) []int64 { return []int64{f.dinner} },
			ch: func(f *batchFixture) BatchChanges {
				return BatchChanges{AddTagIDs: []int64{f.groceries, f.trip, f.work, f.bob}}
			},
			check: func(t *testing.T, f *batchFixture) {
				if got, want := f.tagsOf(t, f.dinner), sortedIDs(f.groceries, f.trip, f.work, f.bob); !reflect.DeepEqual(got, want) {
					t.Errorf("dinner tags = %v, want %v", got, want)
				}
			},
		},
		{
			name: "add and remove tags",
			ids:  func(f *batchFixture) []int64 { return []int64{f.lunch, f.dinner, f.salary} },
			ch: func(f *batchFixture) BatchChanges {
				return BatchChanges{AddTagIDs: []int64{f.trip}, RemoveTagIDs: []int64{f.work}}
			},
			check: func(t *testing.T, f *batchFixture) {
				if got, want := f.tagsOf(t, f.lunch), sortedIDs(f.groceries, f.trip, f.alice); !reflect.DeepEqual(got, want) {
					t.Errorf("lunch tags = %v, want %v", got, want)
				}
				if got := f.tagsOf(t, f.dinner); !reflect.DeepEqual(got, []int64{f.trip}) {
					t.Errorf("dinner tags = %v", got)
				}
				if got := f.tagsOf(t, f.salary); !reflect.DeepEqual(got, []int64{f.trip}) {
					t.Errorf("salary tags = %v", got)
				}
			},
		},
		{
			name: "removing a tag from a transfer is a harmless no-op",
			ids:  func(f *batchFixture) []int64 { return []int64{f.lunch, f.move} },
			ch:   func(f *batchFixture) BatchChanges { return BatchChanges{RemoveTagIDs: []int64{f.work}} },
			check: func(t *testing.T, f *batchFixture) {
				if got, want := f.tagsOf(t, f.lunch), sortedIDs(f.groceries, f.alice); !reflect.DeepEqual(got, want) {
					t.Errorf("lunch tags = %v, want %v", got, want)
				}
			},
		},
		{
			name: "date and description",
			ids:  func(f *batchFixture) []int64 { return []int64{f.lunch, f.move} },
			ch:   func(f *batchFixture) BatchChanges { return BatchChanges{Date: &date, Description: &desc} },
			check: func(t *testing.T, f *batchFixture) {
				for _, id := range []int64{f.lunch, f.move} {
					d := f.detail(t, id)
					if d.Date != "2026-09-30" || d.Description != "Eating out" {
						t.Errorf("tx %d = %s %q", id, d.Date, d.Description)
					}
				}
				if d := f.detail(t, f.dinner); d.Date != "2026-10-11" || d.Description != "Dinner" {
					t.Errorf("unselected tx changed: %s %q", d.Date, d.Description)
				}
			},
		},
		{
			name: "payee created on the fly, then cleared",
			ids:  func(f *batchFixture) []int64 { return []int64{f.lunch, f.dinner} },
			ch:   func(f *batchFixture) BatchChanges { return BatchChanges{Payee: &PayeeRef{Name: "  Padaria  Sol "}} },
			check: func(t *testing.T, f *batchFixture) {
				for _, id := range []int64{f.lunch, f.dinner} {
					if d := f.detail(t, id); d.PayeeName != "Padaria Sol" {
						t.Errorf("payee = %q", d.PayeeName)
					}
				}
				if _, err := BatchUpdate(ctx, f.conn, []int64{f.lunch}, BatchChanges{Payee: &PayeeRef{}}); err != nil {
					t.Fatal(err)
				}
				if d := f.detail(t, f.lunch); d.PayeeID != nil {
					t.Errorf("payee not cleared: %v", d.PayeeName)
				}
				if d := f.detail(t, f.dinner); d.PayeeID == nil {
					t.Error("clearing one payee cleared the other")
				}
			},
		},
		{
			name: "counterpart between expense accounts keeps tags and amounts",
			ids:  func(f *batchFixture) []int64 { return []int64{f.lunch, f.dinner} },
			ch: func(f *batchFixture) BatchChanges {
				return BatchChanges{Counterpart: &CounterpartChange{RegisterAccountID: f.nubank, AccountID: f.homeAcc}}
			},
			check: func(t *testing.T, f *batchFixture) {
				if got := f.bal(t, f.homeAcc); got != 8000 {
					t.Errorf("home = %d", got)
				}
				if got := f.bal(t, f.foodAcc); got != 0 {
					t.Errorf("food = %d", got)
				}
				if got, want := f.tagsOf(t, f.lunch), sortedIDs(f.groceries, f.work, f.alice); !reflect.DeepEqual(got, want) {
					t.Errorf("lunch tags = %v, want %v", got, want)
				}
				if got := f.bal(t, f.nubank); got != 150000-3000-5000-450+100000-20000 {
					t.Errorf("nubank = %d", got)
				}
			},
		},
		{
			name: "everything at once",
			ids:  func(f *batchFixture) []int64 { return []int64{f.dinner, f.bus} },
			ch: func(f *batchFixture) BatchChanges {
				return BatchChanges{
					AddTagIDs: []int64{f.food, f.bob}, Date: &date, Description: &desc,
					Payee:       &PayeeRef{Name: "Cafe"},
					Counterpart: &CounterpartChange{RegisterAccountID: f.nubank, AccountID: f.homeAcc},
				}
			},
			check: func(t *testing.T, f *batchFixture) {
				for _, id := range []int64{f.dinner, f.bus} {
					d := f.detail(t, id)
					if d.Date != date || d.Description != "Eating out" || d.PayeeName != "Cafe" {
						t.Errorf("header = %+v", d)
					}
					if got, want := f.tagsOf(t, id), sortedIDs(f.food, f.bob); !reflect.DeepEqual(got, want) {
						t.Errorf("tags = %v, want %v", got, want)
					}
				}
				if got := f.bal(t, f.homeAcc); got != 5450 {
					t.Errorf("home = %d", got)
				}
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newBatchFixture(t)
			before := f.counter(t)
			n, err := BatchUpdate(ctx, f.conn, tc.ids(f), tc.ch(f))
			if err != nil {
				t.Fatal(err)
			}
			if n != len(tc.ids(f)) {
				t.Errorf("updated = %d", n)
			}
			if got := f.counter(t); got != before+1 {
				t.Errorf("change_counter %d -> %d, want one bump", before, got)
			}
			tc.check(t, f)
			f.integrity(t)
		})
	}
}

func sortedIDs(ids ...int64) []int64 {
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids
}

func TestBatchUpdateRefusals(t *testing.T) {
	ctx := context.Background()
	baddate := "2026-02-30"
	empty := "   "
	newDate := "2026-01-01"
	tests := []struct {
		name    string
		ids     func(f *batchFixture) []int64
		ch      func(f *batchFixture) BatchChanges
		code    string
		offends func(f *batchFixture) []int64 // nil: no transaction_ids param expected
	}{
		{"no ids", func(f *batchFixture) []int64 { return nil },
			func(f *batchFixture) BatchChanges { return BatchChanges{Date: &newDate} }, "batch_empty", nil},
		{"no changes", func(f *batchFixture) []int64 { return []int64{f.lunch} },
			func(f *batchFixture) BatchChanges { return BatchChanges{} }, "batch_no_changes", nil},
		{"bad date", func(f *batchFixture) []int64 { return []int64{f.lunch} },
			func(f *batchFixture) BatchChanges { return BatchChanges{Date: &baddate} }, "invalid_date", nil},
		{"empty description", func(f *batchFixture) []int64 { return []int64{f.lunch} },
			func(f *batchFixture) BatchChanges { return BatchChanges{Description: &empty} }, "description_empty", nil},
		{"unknown transaction", func(f *batchFixture) []int64 { return []int64{f.lunch, 9999} },
			func(f *batchFixture) BatchChanges { return BatchChanges{Date: &newDate} }, "batch_not_found",
			func(f *batchFixture) []int64 { return []int64{9999} }},
		{"forecast is refused", func(f *batchFixture) []int64 { return []int64{f.lunch, f.forecast} },
			func(f *batchFixture) BatchChanges { return BatchChanges{Date: &newDate} }, "batch_not_posted",
			func(f *batchFixture) []int64 { return []int64{f.forecast} }},
		{"tags on a transfer names it", func(f *batchFixture) []int64 { return []int64{f.lunch, f.move, f.dinner} },
			func(f *batchFixture) BatchChanges {
				return BatchChanges{AddTagIDs: []int64{f.trip}, Date: &newDate}
			}, "batch_tags_not_applicable", func(f *batchFixture) []int64 { return []int64{f.move} }},
		{"added sibling collides with a tag of its tree already on the split", func(f *batchFixture) []int64 { return []int64{f.dinner, f.lunch} },
			func(f *batchFixture) BatchChanges { return BatchChanges{AddTagIDs: []int64{f.bob}} },
			"batch_tag_same_tree", func(f *batchFixture) []int64 { return []int64{f.lunch} }},
		{"added parent collides with its child on the split", func(f *batchFixture) []int64 { return []int64{f.lunch, f.dinner} },
			func(f *batchFixture) BatchChanges { return BatchChanges{AddTagIDs: []int64{f.food}} },
			"batch_tag_same_tree", func(f *batchFixture) []int64 { return []int64{f.lunch} }},
		{"two tags of one tree in the same change", func(f *batchFixture) []int64 { return []int64{f.dinner} },
			func(f *batchFixture) BatchChanges { return BatchChanges{AddTagIDs: []int64{f.alice, f.bob}} },
			"tag_same_tree", nil},
		{"unknown tag", func(f *batchFixture) []int64 { return []int64{f.dinner} },
			func(f *batchFixture) BatchChanges { return BatchChanges{AddTagIDs: []int64{9999}} },
			"tag_not_found", nil},
		{"tag both added and removed", func(f *batchFixture) []int64 { return []int64{f.dinner} },
			func(f *batchFixture) BatchChanges {
				return BatchChanges{AddTagIDs: []int64{f.trip}, RemoveTagIDs: []int64{f.trip}}
			},
			"batch_tag_conflict", nil},
		{"counterpart on a transfer to an expense account", func(f *batchFixture) []int64 { return []int64{f.dinner, f.move} },
			func(f *batchFixture) BatchChanges {
				return BatchChanges{Counterpart: &CounterpartChange{RegisterAccountID: f.nubank, AccountID: f.homeAcc}}
			}, "batch_counterpart_type", func(f *batchFixture) []int64 { return []int64{f.move} }},
		{"counterpart on a transaction of another register", func(f *batchFixture) []int64 { return []int64{f.dinner, f.move} },
			func(f *batchFixture) BatchChanges {
				return BatchChanges{Counterpart: &CounterpartChange{RegisterAccountID: f.visa, AccountID: f.homeAcc}}
			}, "batch_not_simple", func(f *batchFixture) []int64 { return []int64{f.dinner, f.move} }},
		{"counterpart equal to the register account", func(f *batchFixture) []int64 { return []int64{f.move} },
			func(f *batchFixture) BatchChanges {
				return BatchChanges{Counterpart: &CounterpartChange{RegisterAccountID: f.nubank, AccountID: f.nubank}}
			}, "entry_same_account", nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newBatchFixture(t)
			before := f.counter(t)
			snap := f.snapshot(t)
			_, err := BatchUpdate(ctx, f.conn, tc.ids(f), tc.ch(f))
			var e *errs.Error
			if !errors.As(err, &e) || e.Code != tc.code {
				t.Fatalf("err = %v, want code %s", err, tc.code)
			}
			if tc.offends != nil {
				got, _ := e.Params["transaction_ids"].([]int64)
				want := tc.offends(f)
				if !reflect.DeepEqual(got, want) {
					t.Errorf("transaction_ids = %v, want %v", got, want)
				}
				if e.Params["count"] != len(want) {
					t.Errorf("count = %v", e.Params["count"])
				}
			}
			if f.counter(t) != before {
				t.Error("change_counter bumped by a refused batch")
			}
			if after := f.snapshot(t); after != snap {
				t.Errorf("refused batch changed the ledger:\n%s\n%s", snap, after)
			}
		})
	}
}

// snapshot is a digest of everything a batch can touch.
func (f *batchFixture) snapshot(t *testing.T) string {
	t.Helper()
	var out string
	for _, q := range []string{
		`SELECT id, date, COALESCE(time,''), description, COALESCE(payee_id,0), status FROM transactions ORDER BY id`,
		`SELECT id, transaction_id, account_id, COALESCE(amount,0), reconcile_state FROM splits ORDER BY id`,
		`SELECT split_id, tag_id FROM split_tags ORDER BY split_id, tag_id`,
		`SELECT id, name FROM payees ORDER BY id`,
	} {
		rows, err := f.conn.Query(q)
		if err != nil {
			t.Fatal(err)
		}
		cols, _ := rows.Columns()
		for rows.Next() {
			vals := make([]any, len(cols))
			ptrs := make([]any, len(cols))
			for i := range vals {
				ptrs[i] = &vals[i]
			}
			rows.Scan(ptrs...)
			out += fmt.Sprint(vals...) + "\n"
		}
		rows.Close()
	}
	return out
}

func TestBatchUpdateRollsBackWhenOneItemFails(t *testing.T) {
	ctx := context.Background()
	f := newBatchFixture(t)
	before, snap := f.counter(t), f.snapshot(t)
	date := "2026-01-01"
	// The transfer cannot take tags: nothing at all may change, not even the earlier ones.
	_, err := BatchUpdate(ctx, f.conn, []int64{f.lunch, f.dinner, f.bus, f.move}, BatchChanges{
		AddTagIDs: []int64{f.trip}, Date: &date, Payee: &PayeeRef{Name: "Brand new payee"}})
	if !errors.Is(err, ErrBatchTagsNotAvailable) {
		t.Fatalf("err = %v", err)
	}
	if f.counter(t) != before || f.snapshot(t) != snap {
		t.Error("partial changes survived (including the payee created on the fly)")
	}
	f.integrity(t)
}

func TestBatchUpdateCounterpartAndMultiSplit(t *testing.T) {
	ctx := context.Background()
	f := newBatchFixture(t)
	multi := f.split300(t)
	_, err := BatchUpdate(ctx, f.conn, []int64{f.dinner, multi}, BatchChanges{
		Counterpart: &CounterpartChange{RegisterAccountID: f.nubank, AccountID: f.homeAcc}})
	var e *errs.Error
	if !errors.As(err, &e) || e.Code != "batch_not_simple" || !reflect.DeepEqual(e.Params["transaction_ids"], []int64{multi}) {
		t.Fatalf("err = %v", err)
	}
	// Closed and placeholder accounts are refused for new use.
	closed := f.create(t, NewAccount{Name: "Old card", Kind: KindCash, GroupName: "Cash"})
	if _, err := f.conn.Exec(`UPDATE accounts SET closed = 1 WHERE id = ?`, closed); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		acc  int64
		code string
	}{{f.root(t, TypeAsset), "placeholder_account"}, {closed, "account_closed"}} {
		_, err := BatchUpdate(ctx, f.conn, []int64{f.move}, BatchChanges{
			Counterpart: &CounterpartChange{RegisterAccountID: f.nubank, AccountID: tc.acc}})
		if !errors.As(err, &e) || e.Code != tc.code {
			t.Errorf("account %d: err = %v, want %s", tc.acc, err, tc.code)
		}
	}
	// A transfer can be re-pointed to another real account.
	if _, err := BatchUpdate(ctx, f.conn, []int64{f.move}, BatchChanges{
		Counterpart: &CounterpartChange{RegisterAccountID: f.nubank, AccountID: f.visa}}); err != nil {
		t.Fatal(err)
	}
	f.integrity(t)
}

func TestBatchUpdateReconciledNeedsConfirmation(t *testing.T) {
	ctx := context.Background()
	f := newBatchFixture(t)
	if _, err := f.conn.Exec(`UPDATE splits SET reconcile_state = 'reconciled', reconcile_date = '2026-10-31'
		WHERE transaction_id = ? AND account_id = ?`, f.dinner, f.foodAcc); err != nil {
		t.Fatal(err)
	}
	if _, err := f.conn.Exec(`UPDATE splits SET reconcile_state = 'cleared'
		WHERE transaction_id = ? AND account_id = ?`, f.lunch, f.foodAcc); err != nil {
		t.Fatal(err)
	}
	ch := BatchChanges{Counterpart: &CounterpartChange{RegisterAccountID: f.nubank, AccountID: f.homeAcc}}
	before := f.counter(t)
	_, err := BatchUpdate(ctx, f.conn, []int64{f.lunch, f.dinner}, ch)
	var e *errs.Error
	if !errors.As(err, &e) || e.Code != "batch_reconciled" || !reflect.DeepEqual(e.Params["transaction_ids"], []int64{f.dinner}) {
		t.Fatalf("err = %v", err)
	}
	if f.counter(t) != before {
		t.Error("counter bumped")
	}
	// Editing text and tags of reconciled splits never needs confirmation.
	d := "Renamed"
	if _, err := BatchUpdate(ctx, f.conn, []int64{f.dinner}, BatchChanges{Description: &d, AddTagIDs: []int64{f.food}}); err != nil {
		t.Fatal(err)
	}
	ch.ConfirmReconciled = true
	if _, err := BatchUpdate(ctx, f.conn, []int64{f.lunch, f.dinner}, ch); err != nil {
		t.Fatal(err)
	}
	var states []string
	rows, _ := f.conn.Query(`SELECT reconcile_state FROM splits WHERE account_id = ?`, f.homeAcc)
	for rows.Next() {
		var s string
		rows.Scan(&s)
		states = append(states, s)
	}
	rows.Close()
	if !reflect.DeepEqual(states, []string{"none", "none"}) {
		t.Errorf("states after moving = %v, want reset to none", states)
	}
	f.integrity(t)
}

func TestBatchDelete(t *testing.T) {
	ctx := context.Background()
	f := newBatchFixture(t)
	before, total := f.counter(t), f.count(t, "transactions")
	if _, err := BatchDelete(ctx, f.conn, []int64{f.lunch, f.forecast}, false); !errors.Is(err, ErrBatchNotPosted) {
		t.Fatalf("forecast: %v", err)
	}
	if _, err := BatchDelete(ctx, f.conn, nil, false); !errors.Is(err, ErrBatchEmpty) {
		t.Fatalf("empty: %v", err)
	}
	if _, err := f.conn.Exec(`UPDATE splits SET reconcile_state = 'reconciled', reconcile_date = '2026-10-31'
		WHERE transaction_id = ? AND account_id = ?`, f.bus, f.nubank); err != nil {
		t.Fatal(err)
	}
	if _, err := BatchDelete(ctx, f.conn, []int64{f.lunch, f.bus}, false); !errors.Is(err, ErrBatchReconciled) {
		t.Fatalf("reconciled: %v", err)
	}
	if _, err := BatchDelete(ctx, f.conn, []int64{f.lunch, 9999}, false); !errors.Is(err, ErrBatchNotFound) {
		t.Fatalf("missing: %v", err)
	}
	if f.counter(t) != before || f.count(t, "transactions") != total {
		t.Fatal("a refused delete changed something")
	}
	n, err := BatchDelete(ctx, f.conn, []int64{f.lunch, f.bus, f.lunch, f.move}, true)
	if err != nil || n != 3 {
		t.Fatalf("delete = %d, %v", n, err)
	}
	if f.counter(t) != before+1 {
		t.Errorf("counter = %d, want one bump", f.counter(t))
	}
	if f.count(t, "transactions") != total-3 || f.count(t, "split_tags") != 0 {
		t.Errorf("transactions = %d, tags = %d", f.count(t, "transactions"), f.count(t, "split_tags"))
	}
	f.integrity(t)
}

func TestSummarizeAndSelectRegister(t *testing.T) {
	ctx := context.Background()
	f := newBatchFixture(t)
	// Asset register: money out is negative, money in positive.
	s, err := SummarizeSelection(ctx, f.conn, f.nubank, []int64{f.lunch, f.dinner, f.salary, f.lunch, 9999, f.forecast})
	if err != nil {
		t.Fatal(err)
	}
	if want := (BatchSummary{Count: 3, Missing: 2, Total: -3000 - 5000 + 100000}); s != want {
		t.Errorf("nubank = %+v, want %+v", s, want)
	}
	// An expense account's register shows the amount spent as positive.
	s, _ = SummarizeSelection(ctx, f.conn, f.foodAcc, []int64{f.lunch, f.dinner})
	if s.Count != 2 || s.Total != 8000 {
		t.Errorf("food = %+v", s)
	}
	// A liability grows with debt: spending on the card is positive.
	if _, err := PostEntry(ctx, f.conn, EntryInput{Kind: EntryExpense, Amount: 700, FromID: f.visa, Date: "2026-10-13", Description: "Café"}); err != nil {
		t.Fatal(err)
	}
	sel, err := SelectRegister(ctx, f.conn, f.visa, db.RegisterFilter{})
	if err != nil || len(sel.TransactionIDs) != 2 || sel.Total != 30000+700 { // opening balance 300,00 is a row too
		t.Fatalf("visa = %+v, %v", sel, err)
	}

	// The ids follow the register's order and the filter, and the total matches the loaded page.
	all, err := SelectRegister(ctx, f.conn, f.nubank, db.RegisterFilter{})
	if err != nil {
		t.Fatal(err)
	}
	page := f.reg(t, f.nubank, RegisterQuery{Limit: 100})
	if len(all.TransactionIDs) != page.Total {
		t.Fatalf("ids = %d, register total = %d", len(all.TransactionIDs), page.Total)
	}
	var sum int64
	for i, e := range page.Entries {
		sum += e.Amount
		if all.TransactionIDs[i] != e.TransactionID {
			t.Fatalf("order differs at %d", i)
		}
	}
	if all.Total != sum {
		t.Errorf("total = %d, sum of lines = %d", all.Total, sum)
	}
	text := "CAFE"
	byText, _ := SelectRegister(ctx, f.conn, f.visa, db.RegisterFilter{Text: text})
	if len(byText.TransactionIDs) != 1 || byText.Total != 700 {
		t.Errorf("text filter = %+v", byText)
	}
	from := "2026-10-11"
	byDate, _ := SelectRegister(ctx, f.conn, f.nubank, db.RegisterFilter{DateFrom: &from})
	if len(byDate.TransactionIDs) != 2 || byDate.Total != -5000-450 {
		t.Errorf("date filter = %+v", byDate)
	}
	if _, err := SelectRegister(ctx, f.conn, 9999, db.RegisterFilter{}); !errors.Is(err, ErrAccountNotFound) {
		t.Errorf("unknown account: %v", err)
	}
}

func TestBatchAtTenThousandTransactions(t *testing.T) {
	if testing.Short() {
		t.Skip("scale test")
	}
	ctx := context.Background()
	f := newBatchFixture(t)
	const n = 10000
	tx, err := f.conn.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < n; i++ {
		r, err := tx.Exec(`INSERT INTO transactions (date, description, status) VALUES (?, ?, 'posted')`,
			fmt.Sprintf("2025-%02d-%02d", i%12+1, i%28+1), fmt.Sprintf("Bulk %d", i))
		if err != nil {
			t.Fatal(err)
		}
		id, _ := r.LastInsertId()
		tx.Exec(`INSERT INTO splits (transaction_id, account_id, amount, currency) VALUES (?, ?, 100, 'BRL')`, id, f.foodAcc)
		tx.Exec(`INSERT INTO splits (transaction_id, account_id, amount, currency) VALUES (?, ?, -100, 'BRL')`, id, f.nubank)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	sel, err := SelectRegister(ctx, f.conn, f.nubank, db.RegisterFilter{Text: "bulk"})
	if err != nil || len(sel.TransactionIDs) != n || sel.Total != -100*n {
		t.Fatalf("select = %d ids, total %d, %v", len(sel.TransactionIDs), sel.Total, err)
	}
	sum, err := SummarizeSelection(ctx, f.conn, f.nubank, sel.TransactionIDs)
	if err != nil || sum.Count != n || sum.Total != -100*n {
		t.Fatalf("summary = %+v, %v", sum, err)
	}
	before := f.counter(t)
	d := "2026-01-02"
	if _, err := BatchUpdate(ctx, f.conn, sel.TransactionIDs, BatchChanges{
		AddTagIDs: []int64{f.groceries, f.work}, Date: &d,
		Payee:       &PayeeRef{Name: "Bulk payee"},
		Counterpart: &CounterpartChange{RegisterAccountID: f.nubank, AccountID: f.homeAcc}}); err != nil {
		t.Fatal(err)
	}
	if f.counter(t) != before+1 {
		t.Error("counter not bumped exactly once")
	}
	if got := f.bal(t, f.homeAcc); got != 100*n {
		t.Errorf("home = %d", got)
	}
	f.integrity(t)
	if _, err := BatchDelete(ctx, f.conn, sel.TransactionIDs, false); err != nil {
		t.Fatal(err)
	}
	f.integrity(t)
	if d := time.Since(start); d > 30*time.Second {
		t.Errorf("10k batch took %s", d)
	}
}
