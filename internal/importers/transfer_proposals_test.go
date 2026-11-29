package importers_test

import (
	"reflect"
	"testing"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/categorize"
	"financeplus/internal/importers"
)

const savingsMove = "TRANSF PARA RESERVA EXEMPLO"

func transferTo(text string, account int64) bookkeeping.RuleInput {
	return bookkeeping.RuleInput{Name: "Reserva", Conditions: contains(text), Actions: categorize.Actions{CounterpartID: account}}
}

func fromHistory(account int64) *importers.TransferProposal {
	return &importers.TransferProposal{AccountID: account, Source: importers.TransferFromHistory}
}

// proposalFor plans one line into the account and returns the transfer proposed for it.
func (l *ledger) proposalFor(account int64, x importers.StatementLine) *importers.TransferProposal {
	l.t.Helper()
	return l.plan(account, bankStatement(x)).Lines[0].Transfer
}

func TestPlanProposesTheAccountOfATransferRule(t *testing.T) {
	l := newLedger(t)
	savings := l.otherBank()
	tag := l.tag("Recorrente")
	l.rule(bookkeeping.RuleInput{Name: "Saídas", Continue: true,
		Conditions: categorize.Conditions{Direction: categorize.DirOut}, Actions: categorize.Actions{TagIDs: []int64{tag}}})
	id := l.rule(transferTo("reserva", savings))

	p := l.plan(l.checking, bankStatement(line("2026-03-10", -5000, savingsMove, "A1")))
	x := p.Lines[0]
	want := &importers.TransferProposal{AccountID: savings, Source: importers.TransferFromRule, RuleID: id}
	if !reflect.DeepEqual(x.Transfer, want) || x.Status != importers.StatusNew || x.Default != importers.ActionCreate {
		t.Fatalf("proposal: %+v", x.Transfer)
	}
	// What the line gets if it is not a transfer: the rules that classify it.
	if !reflect.DeepEqual(x.Rules.TagIDs, []int64{tag}) || x.Rules.CounterpartID != 0 || x.Suggestion.TagID != tag {
		t.Errorf("ordinary proposal: %+v %+v", x.Rules, x.Suggestion)
	}
	// A proposal only: committing without the choice creates an ordinary entry.
	r := l.commit(p, nil)
	if got := l.splitsOf(r.TransactionIDs[0]); got[l.expenses] != 5000 {
		t.Errorf("splits: %v", got)
	}
	// Imported into the rule's own account, the rule does not apply.
	if got := l.proposalFor(savings, line("2026-04-10", -5000, savingsMove, "B1")); got != nil {
		t.Errorf("own account: %+v", got)
	}
	// A zero line has nothing to move.
	if got := l.proposalFor(l.checking, line("2026-05-10", 0, savingsMove, "C1")); got != nil {
		t.Errorf("zero: %+v", got)
	}
}

func TestNoTransferIsProposedForALineWithSomethingToReconcile(t *testing.T) {
	l := newLedger(t)
	savings := l.otherBank()
	l.rule(transferTo("reserva", savings))

	// Duplicate.
	l.importAll(l.checking, bankStatement(line("2026-03-02", -100, savingsMove, "D1")))
	// Possible duplicate: a manual entry of the account.
	if _, err := bookkeeping.PostEntry(l.ctx, l.conn, bookkeeping.EntryInput{Kind: bookkeeping.EntryExpense,
		Amount: 200, FromID: l.checking, Date: "2026-03-10", Description: "Manual"}); err != nil {
		t.Fatal(err)
	}
	// Transfer pair: the other account already imported the opposite amount with the same FITID.
	l.importAll(savings, bankStatement(line("2026-03-20", 300, "Pix recebido FULANO DE TAL", "P1")))
	// Forecast.
	l.schedule("Aluguel", "fixed", 150000, "5", "")

	p := l.plan(l.checking, bankStatement(
		line("2026-03-02", -100, savingsMove, "D1"),
		line("2026-03-10", -200, savingsMove, "M1"),
		line("2026-03-20", -300, savingsMove, "P1"),
		line("2026-04-05", -150000, savingsMove, "F1"),
		line("2026-03-25", -400, savingsMove, "N1"),
	))
	want := []importers.LineStatus{importers.StatusDuplicate, importers.StatusPossibleDuplicate,
		importers.StatusTransferPair, importers.StatusNew, importers.StatusNew}
	for i, x := range p.Lines {
		if x.Status != want[i] {
			t.Fatalf("line %d: %s", i, x.Status)
		}
		if (x.Transfer != nil) != (i == 4) {
			t.Errorf("line %d (%s): %+v", i, x.Status, x.Transfer)
		}
	}
	if p.Lines[3].Forecast == nil {
		t.Fatal("the forecast line was not matched")
	}
}

func TestPlanOffersTheAccountOfTheLastTransfer(t *testing.T) {
	l := newLedger(t)
	savings := l.otherBank()
	march := bankStatement(line("2026-03-10", -5000, savingsMove, "A1"))
	next := line("2026-04-10", -7000, "Transf para  reserva exemplo", "B1")

	if got := l.proposalFor(l.checking, next); got != nil {
		t.Fatalf("no history: %+v", got)
	}
	if _, err := l.commitWith(l.plan(l.checking, march), importers.WithCounterparts(importers.CounterpartChoices{0: savings})); err != nil {
		t.Fatal(err)
	}
	if got := l.proposalFor(l.checking, next); !reflect.DeepEqual(got, fromHistory(savings)) {
		t.Fatalf("same description and direction: %+v", got)
	}
	for name, x := range map[string]importers.StatementLine{
		"other direction":   line("2026-04-10", 7000, savingsMove, "C1"),
		"other description": line("2026-04-10", -7000, savingsMove+" 2", "C2"),
	} {
		if got := l.proposalFor(l.checking, x); got != nil {
			t.Errorf("%s: %+v", name, got)
		}
	}
	// Another account's imports do not know it.
	third := l.account("Terceiro banco", bookkeeping.KindChecking)
	if got := l.proposalFor(third, next); got != nil {
		t.Errorf("other account: %+v", got)
	}
	// The latest import decides: recorded as an expense, there is nothing to offer.
	latest := l.importAll(l.checking, bankStatement(line("2026-03-15", -6000, savingsMove, "D1")))
	if got := l.proposalFor(l.checking, next); got != nil {
		t.Errorf("the last one was an expense: %+v", got)
	}
	if _, err := bookkeeping.UndoImport(l.ctx, l.conn, latest.BatchID, false); err != nil {
		t.Fatal(err)
	}
	if got := l.proposalFor(l.checking, next); !reflect.DeepEqual(got, fromHistory(savings)) {
		t.Errorf("after undoing it: %+v", got)
	}
	// A rule of any kind takes the history's place.
	tag := l.tag("Reserva")
	ruleID := l.rule(bookkeeping.RuleInput{Conditions: contains("reserva"), Actions: categorize.Actions{TagIDs: []int64{tag}}})
	if got := l.proposalFor(l.checking, next); got != nil {
		t.Errorf("a tag rule matches: %+v", got)
	}
	if err := bookkeeping.DeleteRule(l.ctx, l.conn, ruleID); err != nil {
		t.Fatal(err)
	}
	for _, column := range []string{"hidden", "closed"} {
		if _, err := l.conn.Exec(`UPDATE accounts SET `+column+` = 1 WHERE id = ?`, savings); err != nil {
			t.Fatal(err)
		}
		if got := l.proposalFor(l.checking, next); got != nil {
			t.Errorf("%s account: %+v", column, got)
		}
		if _, err := l.conn.Exec(`UPDATE accounts SET `+column+` = 0 WHERE id = ?`, savings); err != nil {
			t.Fatal(err)
		}
	}
}

// A line linked to the other bank's earlier entry counts as imported as a transfer, on both sides.
func TestHistoryKnowsALinkedTransfer(t *testing.T) {
	l := newLedger(t)
	other := l.otherBank()
	l.posted(l.checking, line("2026-03-04", -320000, sent, "A1"))
	l.commit(l.plan(other, bankStatement(line("2026-03-04", 320000, received, "B1"))), importers.Decisions{0: importers.ActionLink})

	if got := l.proposalFor(l.checking, line("2026-04-04", -100000, sent, "A2")); !reflect.DeepEqual(got, fromHistory(other)) {
		t.Errorf("the first side: %+v", got)
	}
	if got := l.proposalFor(other, line("2026-04-04", 100000, received, "B2")); !reflect.DeepEqual(got, fromHistory(l.checking)) {
		t.Errorf("the linking side: %+v", got)
	}
}

func TestCategorizeLinesProposesTheTransfer(t *testing.T) {
	l := newLedger(t)
	savings := l.otherBank()
	id := l.rule(transferTo("reserva", savings))
	got, err := importers.CategorizeLines(l.ctx, l.conn, l.checking, []importers.LineToCategorize{
		{Line: line("2026-03-10", -5000, savingsMove, "")},
		{Line: line("2026-03-10", -5000, "PADARIA", "")},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := &importers.TransferProposal{AccountID: savings, Source: importers.TransferFromRule, RuleID: id}
	if !reflect.DeepEqual(got[0].Transfer, want) || got[0].Rules.CounterpartID != 0 || got[1].Transfer != nil {
		t.Errorf("answers: %+v", got)
	}
}
