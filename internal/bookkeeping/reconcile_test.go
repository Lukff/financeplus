package bookkeeping

import (
	"context"
	"errors"
	"testing"

	"financeplus/internal/db"
	"financeplus/internal/errs"
)

// splitOf returns the id of the account's split in the transaction.
func (e *entryFixture) splitOf(t *testing.T, tx, acc int64) int64 {
	t.Helper()
	var id int64
	if err := e.conn.QueryRow(`SELECT id FROM splits WHERE transaction_id = ? AND account_id = ?`, tx, acc).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// openingOf returns the opening-balance split of the account.
func (e *entryFixture) openingOf(t *testing.T, acc int64) int64 {
	t.Helper()
	var id int64
	if err := e.conn.QueryRow(`SELECT id FROM splits WHERE account_id = ? ORDER BY id LIMIT 1`, acc).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func (e *entryFixture) state(t *testing.T, split int64) (string, string) {
	t.Helper()
	var st string
	var d *string
	if err := e.conn.QueryRow(`SELECT reconcile_state, reconcile_date FROM splits WHERE id = ?`, split).Scan(&st, &d); err != nil {
		t.Fatal(err)
	}
	if d == nil {
		return st, ""
	}
	return st, *d
}

func TestSetClearedToggleAndReconciledGuard(t *testing.T) {
	ctx := context.Background()
	e := newEntryFixture(t)
	a := e.spend(t, 1000, "2026-10-05", nil, "a")
	b := e.spend(t, 2000, "2026-10-06", nil, "b")
	sa, sb := e.splitOf(t, a, e.nubank), e.splitOf(t, b, e.nubank)

	before := e.counter(t)
	n, err := SetCleared(ctx, e.conn, e.nubank, []int64{a, b, a}, ReconcileCleared, false)
	if err != nil || n != 2 {
		t.Fatalf("clear = %d, %v", n, err)
	}
	if e.counter(t) != before+1 {
		t.Error("counter not bumped once")
	}
	if st, _ := e.state(t, sa); st != ReconcileCleared {
		t.Errorf("state = %s", st)
	}
	// Already cleared: nothing to change.
	if n, err := SetCleared(ctx, e.conn, e.nubank, []int64{a}, ReconcileCleared, false); err != nil || n != 0 {
		t.Errorf("again = %d, %v", n, err)
	}
	if n, err := SetCleared(ctx, e.conn, e.nubank, []int64{a}, ReconcileNone, false); err != nil || n != 1 {
		t.Errorf("unclear = %d, %v", n, err)
	}
	// The other side (Expenses) is untouched.
	if st, _ := e.state(t, e.splitOf(t, a, e.expenses)); st != ReconcileNone {
		t.Errorf("counterpart state = %s", st)
	}

	// Reconcile b, then try to toggle it.
	opening := e.openingOf(t, e.nubank)
	if _, err := ReconcileFinish(ctx, e.conn, e.nubank, "2026-10-31", 150000-2000, []int64{opening, sb}); err != nil {
		t.Fatal(err)
	}
	before = e.counter(t)
	_, err = SetCleared(ctx, e.conn, e.nubank, []int64{b}, ReconcileNone, false)
	if !errors.Is(err, ErrReconciledSplit) {
		t.Fatalf("toggle reconciled: %v", err)
	}
	if e.counter(t) != before {
		t.Error("counter bumped on refusal")
	}
	if st, d := e.state(t, sb); st != ReconcileReconciled || d != "2026-10-31" {
		t.Errorf("changed on refusal: %s %s", st, d)
	}
	if n, err := SetCleared(ctx, e.conn, e.nubank, []int64{b}, ReconcileNone, true); err != nil || n != 1 {
		t.Fatalf("confirmed = %d, %v", n, err)
	}
	if st, d := e.state(t, sb); st != ReconcileNone || d != "" {
		t.Errorf("after confirm: %s %s", st, d)
	}

	if _, err := SetCleared(ctx, e.conn, e.nubank, []int64{a}, "reconciled", false); !errors.Is(err, ErrInvalidReconcileState) {
		t.Errorf("bad state: %v", err)
	}
	if _, err := SetCleared(ctx, e.conn, 9999, []int64{a}, ReconcileCleared, false); !errors.Is(err, ErrAccountNotFound) {
		t.Errorf("unknown account: %v", err)
	}
	e.integrity(t)
}

func TestReconcileDifferenceArithmetic(t *testing.T) {
	tests := []struct {
		name                          string
		statement, reconciled, marked int64
		want                          int64
	}{
		{"exact", 5000, 3000, 2000, 0},
		{"missing marks", 5000, 3000, 1000, 1000},
		{"too many marks", 5000, 3000, 2500, -500},
		{"negative balance", -1500, 0, -1500, 0},
		{"nothing", 0, 0, 0, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := ReconcileDifference(tc.statement, tc.reconciled, tc.marked); got != tc.want {
				t.Errorf("got %d, want %d", got, tc.want)
			}
		})
	}
}

func TestReconcileAssetAccount(t *testing.T) {
	ctx := context.Background()
	e := newEntryFixture(t)
	a := e.spend(t, 1000, "2026-10-05", nil, "a")
	b := e.spend(t, 2000, "2026-10-06", nil, "b")
	late := e.spend(t, 4000, "2026-11-02", nil, "after statement")
	opening := e.openingOf(t, e.nubank)
	sa, sb, sLate := e.splitOf(t, a, e.nubank), e.splitOf(t, b, e.nubank), e.splitOf(t, late, e.nubank)
	// A forecast entry never shows up.
	if _, err := PostTransaction(ctx, e.conn, TransactionInput{Date: "2026-10-07", Description: "plan", Status: StatusForecast,
		Splits: []SplitInput{{AccountID: e.nubank, Amount: Amt(-999)}, {AccountID: e.expenses, Amount: Amt(999)}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := SetCleared(ctx, e.conn, e.nubank, []int64{a}, ReconcileCleared, false); err != nil {
		t.Fatal(err)
	}

	before := e.counter(t)
	s, err := ReconcileStart(ctx, e.conn, e.nubank, "2026-10-31", 150000-3000)
	if err != nil {
		t.Fatal(err)
	}
	if e.counter(t) != before {
		t.Error("start must not write")
	}
	if len(s.Candidates) != 3 || s.ReconciledBalance != 0 || s.LastReconcileDate != nil {
		t.Fatalf("session = %+v", s)
	}
	ids := []int64{}
	for _, c := range s.Candidates {
		ids = append(ids, c.SplitID)
		if c.SplitID == sLate {
			t.Error("split after the statement date listed")
		}
	}
	if ids[0] != opening || ids[1] != sa || ids[2] != sb {
		t.Errorf("order = %v", ids)
	}
	// Money out is negative, the opening positive; only a is pre-cleared.
	if s.Candidates[0].Amount != 150000 || s.Candidates[1].Amount != -1000 || !s.Candidates[1].Cleared || s.Candidates[2].Cleared {
		t.Errorf("candidates = %+v", s.Candidates)
	}
	if s.ClearedTotal != -1000 || s.Difference != 150000-3000-(-1000) {
		t.Errorf("cleared %d difference %d", s.ClearedTotal, s.Difference)
	}

	// Finish refuses while the difference is not zero, atomically, with the figures.
	before = e.counter(t)
	_, err = ReconcileFinish(ctx, e.conn, e.nubank, "2026-10-31", 150000-3000, []int64{opening, sa})
	if !errors.Is(err, ErrReconcileDifference) {
		t.Fatalf("finish with difference: %v", err)
	}
	if got := paramOf(err, "difference"); got != int64(-2000) {
		t.Errorf("difference param = %v", got)
	}
	if e.counter(t) != before {
		t.Error("counter bumped on refusal")
	}
	if st, _ := e.state(t, opening); st != ReconcileNone {
		t.Errorf("opening changed on refusal: %s", st)
	}

	// An invalid marked split rolls everything back.
	if _, err := ReconcileFinish(ctx, e.conn, e.nubank, "2026-10-31", 150000-3000, []int64{opening, sa, sb, sLate}); !errors.Is(err, ErrReconcileInvalidSplit) {
		t.Errorf("late split: %v", err)
	}
	if _, err := ReconcileFinish(ctx, e.conn, e.nubank, "2026-10-31", 150000-3000, []int64{opening, e.splitOf(t, a, e.expenses)}); !errors.Is(err, ErrReconcileInvalidSplit) {
		t.Errorf("other account split: %v", err)
	}

	// Reconcile a leaving b unmarked and b cleared: it must stay cleared.
	if _, err := SetCleared(ctx, e.conn, e.nubank, []int64{b}, ReconcileCleared, false); err != nil {
		t.Fatal(err)
	}
	before = e.counter(t)
	res, err := ReconcileFinish(ctx, e.conn, e.nubank, "2026-10-31", 150000-1000, []int64{opening, sa, opening})
	if err != nil || res.Reconciled != 2 || res.ReconciledBalance != 149000 {
		t.Fatalf("finish = %+v, %v", res, err)
	}
	if e.counter(t) != before+1 {
		t.Errorf("counter %d, want %d", e.counter(t), before+1)
	}
	for _, id := range []int64{opening, sa} {
		if st, d := e.state(t, id); st != ReconcileReconciled || d != "2026-10-31" {
			t.Errorf("split %d = %s %s", id, st, d)
		}
	}
	if st, d := e.state(t, sb); st != ReconcileCleared || d != "" {
		t.Errorf("unmarked cleared = %s %s", st, d)
	}
	if st, _ := e.state(t, sLate); st != ReconcileNone {
		t.Errorf("late = %s", st)
	}

	// The next session starts from the reconciled balance and no longer lists reconciled splits.
	s, err = ReconcileStart(ctx, e.conn, e.nubank, "2026-11-30", 150000-7000)
	if err != nil {
		t.Fatal(err)
	}
	if s.ReconciledBalance != 149000 || s.LastReconcileDate == nil || *s.LastReconcileDate != "2026-10-31" || len(s.Candidates) != 2 {
		t.Fatalf("second session = %+v", s)
	}
	if s.ClearedTotal != -2000 || s.Difference != 150000-7000-(149000-2000) {
		t.Errorf("second: cleared %d difference %d", s.ClearedTotal, s.Difference)
	}
	// Marking an already reconciled split is refused.
	if _, err := ReconcileFinish(ctx, e.conn, e.nubank, "2026-11-30", 0, []int64{sa}); !errors.Is(err, ErrReconcileInvalidSplit) {
		t.Errorf("re-reconcile: %v", err)
	}
	if _, err := ReconcileFinish(ctx, e.conn, e.nubank, "2026-11-30", 150000-7000, []int64{sb, sLate}); err != nil {
		t.Fatal(err)
	}
	// Nothing to mark and a matching statement is allowed (no-op).
	if res, err := ReconcileFinish(ctx, e.conn, e.nubank, "2026-12-31", 150000-7000, nil); err != nil || res.Reconciled != 0 {
		t.Errorf("empty finish = %+v, %v", res, err)
	}
	e.integrity(t)
}

func TestReconcileLiabilityUsesNaturalSign(t *testing.T) {
	ctx := context.Background()
	e := newEntryFixture(t)
	// Card: owes 300,00 at the start; spend 70,00 then pay 100,00 from the bank.
	spend := e.spendOn(t, e.visa, 7000, "2026-10-05")
	pay, err := PostEntry(ctx, e.conn, EntryInput{Kind: EntryTransfer, Amount: 10000, FromID: e.nubank, ToID: e.visa, Date: "2026-10-10", Description: "Pay"})
	if err != nil {
		t.Fatal(err)
	}
	opening, sSpend, sPay := e.openingOf(t, e.visa), e.splitOf(t, spend, e.visa), e.splitOf(t, pay, e.visa)

	s, err := ReconcileStart(ctx, e.conn, e.visa, "2026-10-31", 30000+7000-10000)
	if err != nil {
		t.Fatal(err)
	}
	by := map[int64]int64{}
	for _, c := range s.Candidates {
		by[c.SplitID] = c.Amount
	}
	// Debt grows with spending (+) and shrinks with payments (-).
	if by[opening] != 30000 || by[sSpend] != 7000 || by[sPay] != -10000 {
		t.Fatalf("amounts = %v", by)
	}
	if s.Difference != 27000 {
		t.Errorf("difference = %d", s.Difference)
	}
	if _, err := ReconcileFinish(ctx, e.conn, e.visa, "2026-10-31", 27000, []int64{opening, sSpend}); !errors.Is(err, ErrReconcileDifference) {
		t.Fatalf("partial: %v", err)
	}
	res, err := ReconcileFinish(ctx, e.conn, e.visa, "2026-10-31", 27000, []int64{opening, sSpend, sPay})
	if err != nil || res.Reconciled != 3 || res.ReconciledBalance != 27000 {
		t.Fatalf("finish = %+v, %v", res, err)
	}
	s, _ = ReconcileStart(ctx, e.conn, e.visa, "2026-11-30", 27000)
	if s.ReconciledBalance != 27000 || s.Difference != 0 || len(s.Candidates) != 0 {
		t.Errorf("after = %+v", s)
	}
	e.integrity(t)
}

func (e *entryFixture) spendOn(t *testing.T, acc, amount int64, date string) int64 {
	t.Helper()
	id, err := PostEntry(context.Background(), e.conn, EntryInput{
		Kind: EntryExpense, Amount: amount, FromID: acc, Date: date, Description: "spend",
	})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestReconcileRefusesNonRealAccountsAndBadInput(t *testing.T) {
	ctx := context.Background()
	e := newEntryFixture(t)
	if _, err := ReconcileStart(ctx, e.conn, e.expenses, "2026-10-31", 0); !errors.Is(err, ErrReconcileAccountType) {
		t.Errorf("expense account: %v", err)
	}
	if _, err := ReconcileStart(ctx, e.conn, 9999, "2026-10-31", 0); !errors.Is(err, ErrAccountNotFound) {
		t.Errorf("unknown: %v", err)
	}
	if _, err := ReconcileStart(ctx, e.conn, e.nubank, "31/10/2026", 0); !errors.Is(err, ErrInvalidDate) {
		t.Errorf("date: %v", err)
	}
	if _, err := ReconcileFinish(ctx, e.conn, e.expenses, "2026-10-31", 0, nil); !errors.Is(err, ErrReconcileAccountType) {
		t.Errorf("finish expense: %v", err)
	}
}

func TestRegisterShowsAndFiltersReconcileState(t *testing.T) {
	ctx := context.Background()
	e := newEntryFixture(t)
	a := e.spend(t, 1000, "2026-10-05", nil, "a")
	b := e.spend(t, 2000, "2026-10-06", nil, "b")
	c := e.spend(t, 3000, "2026-10-07", nil, "c")
	if _, err := SetCleared(ctx, e.conn, e.nubank, []int64{b, c}, ReconcileCleared, false); err != nil {
		t.Fatal(err)
	}
	if _, err := ReconcileFinish(ctx, e.conn, e.nubank, "2026-10-31", 150000-3000-1000, []int64{e.openingOf(t, e.nubank), e.splitOf(t, c, e.nubank), e.splitOf(t, a, e.nubank)}); err != nil {
		t.Fatal(err)
	}
	all := e.reg(t, e.nubank, RegisterQuery{})
	got := map[int64]RegisterEntry{}
	for _, x := range all.Entries {
		got[x.TransactionID] = x
	}
	if x := got[a]; x.ReconcileState != ReconcileReconciled || x.ReconcileDate == nil || *x.ReconcileDate != "2026-10-31" {
		t.Errorf("a = %+v", x)
	}
	if x := got[b]; x.ReconcileState != ReconcileCleared || x.ReconcileDate != nil {
		t.Errorf("b = %+v", x)
	}
	// The counterpart's register has its own, independent state.
	if x := e.reg(t, e.expenses, RegisterQuery{}).Entries[0]; x.ReconcileState != ReconcileNone {
		t.Errorf("expenses side = %+v", x)
	}
	for state, want := range map[string]int{"": 4, ReconcileNone: 0, ReconcileCleared: 1, ReconcileReconciled: 3} {
		p := e.reg(t, e.nubank, RegisterQuery{Filter: db.RegisterFilter{Reconcile: state}})
		if p.Total != want || len(p.Entries) != want {
			t.Errorf("filter %q: total %d entries %d, want %d", state, p.Total, len(p.Entries), want)
		}
	}
	// The filter combines with text search and does not change the running balance.
	p := e.reg(t, e.nubank, RegisterQuery{Filter: db.RegisterFilter{Reconcile: ReconcileCleared, Text: "b"}})
	if p.Total != 1 || p.Entries[0].TransactionID != b || p.Entries[0].Balance != 150000-1000-2000 {
		t.Errorf("text+filter = %+v", p)
	}
	if _, err := Register(ctx, e.conn, e.nubank, RegisterQuery{Limit: 10, Filter: db.RegisterFilter{Reconcile: "bogus"}}); !errors.Is(err, ErrInvalidReconcileState) {
		t.Errorf("bogus filter: %v", err)
	}
	sel, err := SelectRegister(ctx, e.conn, e.nubank, db.RegisterFilter{Reconcile: ReconcileReconciled})
	if err != nil || len(sel.TransactionIDs) != 3 {
		t.Errorf("select = %+v, %v", sel, err)
	}
}

func TestSimpleEditAndDeleteOfReconciledNeedConfirmation(t *testing.T) {
	ctx := context.Background()
	e := newEntryFixture(t)
	id := e.spend(t, 1000, "2026-10-05", nil, "lunch")
	sp := e.splitOf(t, id, e.nubank)
	if _, err := ReconcileFinish(ctx, e.conn, e.nubank, "2026-10-31", 150000-1000, []int64{e.openingOf(t, e.nubank), sp}); err != nil {
		t.Fatal(err)
	}
	edit := EntryInput{Kind: EntryExpense, Amount: 1500, FromID: e.nubank, Date: "2026-10-05", Description: "lunch"}

	before := e.counter(t)
	err := UpdateTransaction(ctx, e.conn, id, edit)
	if !errors.Is(err, ErrReconciledSplit) || paramOf(err, "transaction_id") != id {
		t.Fatalf("edit amount: %v", err)
	}
	if e.counter(t) != before {
		t.Error("counter bumped on refusal")
	}
	// Changing only the description, date or notes needs no confirmation and keeps the state.
	same := edit
	same.Amount, same.Description, same.Notes = 1000, "late lunch", "n"
	if err := UpdateTransaction(ctx, e.conn, id, same); err != nil {
		t.Fatal(err)
	}
	if st, _ := e.state(t, sp); st != ReconcileReconciled {
		t.Errorf("state after metadata edit = %s", st)
	}
	// Confirmed: the changed splits go back to not reconciled.
	edit.ConfirmReconciled = true
	if err := UpdateTransaction(ctx, e.conn, id, edit); err != nil {
		t.Fatal(err)
	}
	if st, d := e.state(t, sp); st != ReconcileNone || d != "" {
		t.Errorf("state after confirmed edit = %s %s", st, d)
	}

	// Delete.
	id2 := e.spend(t, 500, "2026-10-06", nil, "snack")
	sp2 := e.splitOf(t, id2, e.nubank)
	if _, err := ReconcileFinish(ctx, e.conn, e.nubank, "2026-10-31", 150000-1500-500, []int64{sp, sp2}); err != nil {
		t.Fatal(err)
	}
	if err := DeleteTransaction(ctx, e.conn, id2, false); !errors.Is(err, ErrReconciledSplit) {
		t.Fatalf("delete reconciled: %v", err)
	}
	if e.count(t, "transactions") == 0 {
		t.Fatal("deleted without confirmation")
	}
	if err := DeleteTransaction(ctx, e.conn, id2, true); err != nil {
		t.Fatal(err)
	}
	if err := DeleteTransaction(ctx, e.conn, id2, false); !errors.Is(err, ErrTransactionNotFound) {
		t.Errorf("delete gone: %v", err)
	}
	e.integrity(t)
}

// paramOf reads a parameter of a domain error.
func paramOf(err error, key string) any {
	if e, ok := errs.As(err); ok {
		return e.Params[key]
	}
	return nil
}
