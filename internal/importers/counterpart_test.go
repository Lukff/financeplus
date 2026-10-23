package importers_test

import (
	"errors"
	"testing"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/db"
	"financeplus/internal/importers"
)

// Synthetic lines of a Pix between two of the user's own banks: what one bank's statement says and
// what the other's says about the same movement (invented names and identifiers).
const (
	pixIn  = "Transferência recebida pelo Pix - FULANO DE TAL - •••.123.456-•• - BANCO EXEMPLO (0999) Agência: 1 Conta: 12345-6"
	pixOut = "PIX ENVIADO FULANO DE TAL"
)

func (l *ledger) commitWith(p importers.ImportPlan, opts ...importers.CommitOption) (importers.CommitResult, error) {
	return importers.Commit(l.ctx, l.conn, p, nil, opts...)
}

func (l *ledger) splitsOf(txID int64) map[int64]int64 {
	l.t.Helper()
	splits, err := db.ListTransactionSplits(l.ctx, l.conn, txID)
	if err != nil {
		l.t.Fatal(err)
	}
	out := map[int64]int64{}
	for _, s := range splits {
		out[s.AccountID] += *s.Amount
	}
	if len(splits) != 2 {
		l.t.Fatalf("transaction %d has %d splits", txID, len(splits))
	}
	return out
}

// A line pointed at another of the user's accounts becomes a two-split transfer between the target
// account and it, in the direction of the line's sign, with no payee, no tags and no suggestion,
// recorded on the import line; one change counter bump for the whole import.
func TestCounterpartMakesATransfer(t *testing.T) {
	l := newLedger(t)
	other := l.account("Outro banco", bookkeeping.KindChecking)
	food := l.tag("Mercado")
	st := bankStatement(
		line("2026-03-10", 50000, pixIn, "A1"),
		line("2026-03-11", -12000, "Pix enviado para a outra conta", "A2"),
		line("2026-03-12", -3500, "MERCADO EXEMPLO", "A3"),
	)
	p := l.plan(l.checking, st)
	c0 := l.counter()
	r, err := l.commitWith(p,
		importers.WithCounterparts(importers.CounterpartChoices{0: other, 1: other}),
		importers.WithPayees(importers.PayeeChoices{2: {Name: "Mercado Exemplo"}}),
		importers.WithTags(importers.TagChoices{2: {food}}),
	)
	if err != nil {
		t.Fatal(err)
	}
	if r.Created != 3 || len(r.TransactionIDs) != 3 || l.counter() != c0+1 {
		t.Fatalf("commit: %+v counter %d -> %d", r, c0, l.counter())
	}
	if got := l.splitsOf(r.TransactionIDs[0]); got[l.checking] != 50000 || got[other] != -50000 {
		t.Errorf("money in from the other account: %v", got)
	}
	if got := l.splitsOf(r.TransactionIDs[1]); got[l.checking] != -12000 || got[other] != 12000 {
		t.Errorf("money out to the other account: %v", got)
	}
	if got := l.splitsOf(r.TransactionIDs[2]); got[l.expenses] != 3500 {
		t.Errorf("ordinary line: %v", got)
	}
	for _, id := range r.TransactionIDs[:2] {
		tx, _ := db.GetTransaction(l.ctx, l.conn, id)
		if tx.PayeeID != nil || tx.Description == "" {
			t.Errorf("transfer header: %+v", tx)
		}
		if n := l.count(`SELECT COUNT(*) FROM split_tags st JOIN splits s ON s.id = st.split_id WHERE s.transaction_id = ?`, id); n != 0 {
			t.Errorf("transfer %d has %d tags", id, n)
		}
	}
	lines, _ := db.ListImportLines(l.ctx, l.conn, r.BatchID)
	for i, x := range lines {
		want := int64(0)
		if i < 2 {
			want = other
		}
		if x.Outcome != db.ImportCreated || x.AssignedCounterpartAccountID != want {
			t.Errorf("line %d: %+v", i, x)
		}
		if i < 2 && (x.AssignedPayeeID != 0 || x.SuggestedTagID != 0 || x.SuggestionSource != "") {
			t.Errorf("transfer line %d carries a payee or suggestion: %+v", i, x)
		}
	}
	// Transfers are neither income nor expense, and never wait in the to-review list.
	if inc, _ := db.RawTotalByType(l.ctx, l.conn, bookkeeping.TypeIncome); inc != 0 {
		t.Errorf("income %d", inc)
	}
	if exp, _ := db.RawTotalByType(l.ctx, l.conn, bookkeeping.TypeExpense); exp != 3500 {
		t.Errorf("expenses %d", exp)
	}
	ids, err := bookkeeping.ReviewIDs(l.ctx, l.conn, db.ReviewFilter{})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range ids {
		if id == r.TransactionIDs[0] || id == r.TransactionIDs[1] {
			t.Errorf("transfer %d is in the to-review list", id)
		}
	}
	// The same file again: all exact duplicates, nothing created twice.
	if p2 := l.plan(l.checking, st); p2.Counts.Duplicate != 3 {
		t.Errorf("re-import: %+v", p2.Counts)
	}
	// A skipped line ignores its counterpart, like payees and tags.
	p3 := l.plan(l.checking, bankStatement(line("2026-03-20", 100, pixIn, "B1")))
	r3, err := importers.Commit(l.ctx, l.conn, p3, importers.Decisions{0: importers.ActionSkip},
		importers.WithCounterparts(importers.CounterpartChoices{0: other}))
	if err != nil || r3.Skipped != 1 || r3.Created != 0 {
		t.Errorf("skipped line: %+v %v", r3, err)
	}
}

// Importing the other bank's statement afterwards finds the same movement as a possible duplicate
// of the transfer (it did not come from an import into that account), skipped by default, so the
// money is not counted twice; and the other way round for the first bank.
func TestCounterpartThenTheOtherBanksStatement(t *testing.T) {
	l := newLedger(t)
	other := l.account("Outro banco", bookkeeping.KindChecking)
	first := bankStatement(line("2026-03-10", 50000, pixIn, "NU-1"), line("2026-03-11", -2000, "PADARIA", "NU-2"))
	r, err := l.commitWith(l.plan(l.checking, first), importers.WithCounterparts(importers.CounterpartChoices{0: other}))
	if err != nil {
		t.Fatal(err)
	}
	transfer := r.TransactionIDs[0]

	// The other bank dates it a day earlier, with its own identifiers and wording.
	second := bankStatement(line("2026-03-09", -50000, pixOut, "BR-1"), line("2026-03-09", -900, "TARIFA", "BR-2"))
	p := l.plan(other, second)
	if p.Lines[0].Status != importers.StatusPossibleDuplicate || p.Lines[0].MatchTransactionID != transfer ||
		p.Lines[0].Default != importers.ActionSkip || p.Lines[1].Status != importers.StatusNew {
		t.Fatalf("other bank's plan: %+v / %+v", p.Lines[0], p.Lines[1])
	}
	r2 := l.commit(p, nil)
	if r2.Created != 1 || r2.Skipped != 1 {
		t.Fatalf("other bank's commit: %+v", r2)
	}
	if got := l.balance(other); got != -50000-900 {
		t.Errorf("other account balance %d", got)
	}
	if got := l.balance(l.checking); got != 50000-2000 {
		t.Errorf("checking balance %d", got)
	}
	if n := l.count(`SELECT COUNT(*) FROM splits WHERE account_id = ? AND amount = -50000`, other); n != 1 {
		t.Errorf("the transfer is counted %d times on the other account", n)
	}
	// Both files again: nothing new on either side.
	if p := l.plan(l.checking, first); p.Counts.Duplicate != 2 {
		t.Errorf("first again: %+v", p.Counts)
	}
	if p := l.plan(other, second); p.Counts.Duplicate != 1 || p.Counts.PossibleDuplicate != 1 {
		t.Errorf("second again: %+v", p.Counts)
	}
}

// The undo deletes the transfer cleanly and does not warn about the account the import itself
// chose; a later move of that side to yet another account, or back to Income, does warn.
func TestUndoOfACounterpartTransfer(t *testing.T) {
	cases := []struct {
		name        string
		change      func(l *ledger, txID, other, third int64)
		transferred int
		edited      int
	}{
		{name: "untouched"},
		{
			name: "moved to another account",
			change: func(l *ledger, txID, other, third int64) {
				if err := bookkeeping.UpdateTransaction(l.ctx, l.conn, txID, bookkeeping.EntryInput{
					Kind: bookkeeping.EntryTransfer, Amount: 50000, FromID: third, ToID: l.checking, Date: "2026-03-10", Description: pixIn,
				}); err != nil {
					l.t.Fatal(err)
				}
			},
			transferred: 1,
		},
		{
			name: "made an income",
			change: func(l *ledger, txID, other, third int64) {
				if err := bookkeeping.UpdateTransaction(l.ctx, l.conn, txID, bookkeeping.EntryInput{
					Kind: bookkeeping.EntryIncome, Amount: 50000, ToID: l.checking, Date: "2026-03-10", Description: pixIn,
				}); err != nil {
					l.t.Fatal(err)
				}
			},
			edited: 1,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			l := newLedger(t)
			other := l.account("Outro banco", bookkeeping.KindChecking)
			third := l.account("Poupança", bookkeeping.KindSavings)
			r, err := l.commitWith(l.plan(l.checking, bankStatement(line("2026-03-10", 50000, pixIn, "A1"))),
				importers.WithCounterparts(importers.CounterpartChoices{0: other}))
			if err != nil {
				t.Fatal(err)
			}
			if tc.change != nil {
				tc.change(l, r.TransactionIDs[0], other, third)
			}
			p, err := bookkeeping.PreviewUndo(l.ctx, l.conn, r.BatchID)
			if err != nil || p.Delete != 1 || p.Transferred != tc.transferred || p.Edited != tc.edited || p.Retagged != 0 {
				t.Fatalf("preview: %v %+v", err, p)
			}
			res, err := bookkeeping.UndoImport(l.ctx, l.conn, r.BatchID, tc.change != nil)
			if err != nil || res.Deleted != 1 {
				t.Fatalf("undo: %v %+v", err, res)
			}
			for _, id := range []int64{l.checking, other, third, l.income} {
				if b := l.balance(id); b != 0 {
					t.Errorf("account %d balance %d after undo", id, b)
				}
			}
		})
	}
}

// Every refusal names the line and the account, and leaves the ledger untouched.
func TestCounterpartRefusals(t *testing.T) {
	l := newLedger(t)
	other := l.account("Outro banco", bookkeeping.KindChecking)
	closed := l.account("Encerrada", bookkeeping.KindChecking)
	if _, err := l.conn.Exec(`UPDATE accounts SET closed = 1 WHERE id = ?`, closed); err != nil {
		t.Fatal(err)
	}
	var group int64
	if err := l.conn.QueryRow(`SELECT parent_id FROM accounts WHERE id = ?`, other).Scan(&group); err != nil {
		t.Fatal(err)
	}
	tag := l.tag("Mercado")
	st := bankStatement(line("2026-03-10", 50000, pixIn, "A1"))
	cases := []struct {
		name    string
		account int64
		opts    []importers.CommitOption
		want    error
	}{
		{"same account", l.checking, nil, bookkeeping.ErrCounterpartSameAccount},
		{"not found", 9999, nil, bookkeeping.ErrCounterpartNotFound},
		{"closed", closed, nil, bookkeeping.ErrCounterpartClosed},
		{"placeholder", group, nil, bookkeeping.ErrCounterpartPlaceholder},
		{"not real", l.income, nil, bookkeeping.ErrCounterpartNotReal},
		{"with a payee", other, []importers.CommitOption{importers.WithPayees(importers.PayeeChoices{0: {Name: "Fulano"}})}, bookkeeping.ErrCounterpartWithPayeeOrTags},
		{"with tags", other, []importers.CommitOption{importers.WithTags(importers.TagChoices{0: {tag}})}, bookkeeping.ErrCounterpartWithPayeeOrTags},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c0 := l.counter()
			opts := append([]importers.CommitOption{importers.WithCounterparts(importers.CounterpartChoices{0: tc.account})}, tc.opts...)
			_, err := l.commitWith(l.plan(l.checking, st), opts...)
			if !errors.Is(err, tc.want) || errParam(err, "line") != 1 || errParam(err, "account_id") != tc.account {
				t.Fatalf("got %v", err)
			}
			if l.counter() != c0 || l.count(`SELECT COUNT(*) FROM import_batches`) != 0 {
				t.Error("a refused commit wrote something")
			}
		})
	}
	// An empty payee choice is no payee: allowed.
	if _, err := l.commitWith(l.plan(l.checking, st), importers.WithCounterparts(importers.CounterpartChoices{0: other}),
		importers.WithPayees(importers.PayeeChoices{0: {}})); err != nil {
		t.Errorf("empty payee choice: %v", err)
	}
	if _, err := l.commitWith(l.plan(l.checking, st), importers.WithCounterparts(importers.CounterpartChoices{5: other})); !errors.Is(err, importers.ErrInvalidDecision) {
		t.Errorf("out of range: %v", err)
	}
}
