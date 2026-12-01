package importers_test

import (
	"testing"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/db"
	"financeplus/internal/importers"
)

const matchDesc = "Compra no débito - MERCADO"

// manualEntry posts an expense of 49,90 on the checking account.
func (l *ledger) manualEntry(date string) int64 {
	l.t.Helper()
	id, err := bookkeeping.PostEntry(l.ctx, l.conn, bookkeeping.EntryInput{
		Kind: bookkeeping.EntryExpense, Amount: 4990, FromID: l.checking, Date: date, Description: "Mercado",
	})
	if err != nil {
		l.t.Fatal(err)
	}
	return id
}

func matchLine(fitid string) importers.Statement {
	return bankStatement(line("2026-03-10", -4990, matchDesc, fitid))
}

func (l *ledger) matchIt(st importers.Statement) importers.CommitResult {
	l.t.Helper()
	p := l.plan(l.checking, st)
	if p.Lines[0].Status != importers.StatusPossibleDuplicate {
		l.t.Fatalf("line is %+v", p.Lines[0])
	}
	return l.commit(p, importers.Decisions{0: importers.ActionMatch})
}

// A possible duplicate offers skip (the default), create and match.
func TestPossibleDuplicateOffersMatch(t *testing.T) {
	l := newLedger(t)
	l.manualEntry("2026-03-09")
	p := l.plan(l.checking, matchLine("m1"))
	x := p.Lines[0]
	want := []importers.Action{importers.ActionSkip, importers.ActionCreate, importers.ActionMatch}
	got := x.AllowedActions()
	if len(got) != 3 || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] || x.Default != importers.ActionSkip {
		t.Errorf("actions %v default %q", got, x.Default)
	}
	// Other statuses never match.
	for _, s := range []importers.LineStatus{importers.StatusNew, importers.StatusDuplicate, importers.StatusTransferPair} {
		for _, a := range (importers.PlannedLine{Status: s}).AllowedActions() {
			if a == importers.ActionMatch {
				t.Errorf("%s allows match", s)
			}
		}
	}
	if _, err := importers.Commit(l.ctx, l.conn, l.plan(l.checking, bankStatement(line("2026-04-01", -100, "x", "n1"))),
		importers.Decisions{0: importers.ActionMatch}); err == nil {
		t.Error("a new line was matched")
	}
}

// Matching writes the line as matched to the entry and changes nothing on it, even when it is
// reconciled; later imports see a duplicate whatever happens to the entry, and the entry is no
// longer a possible duplicate of another line.
func TestMatchRecordsTheLineAndLeavesTheEntryAlone(t *testing.T) {
	l := newLedger(t)
	entry := l.manualEntry("2026-03-09")
	if _, err := l.conn.Exec(`UPDATE splits SET reconcile_state = 'reconciled', reconcile_date = '2026-03-31'
		WHERE transaction_id = ?`, entry); err != nil {
		t.Fatal(err)
	}
	before, _ := db.GetTransaction(l.ctx, l.conn, entry)
	splitsBefore := l.count(`SELECT COUNT(*) FROM splits WHERE transaction_id = ? AND reconcile_state = 'reconciled'`, entry)
	c0 := l.counter()

	st := matchLine("m1")
	r := l.matchIt(st)
	if r.Matched != 1 || r.Created != 0 || r.Skipped != 0 || r.Linked != 0 || len(r.TransactionIDs) != 0 {
		t.Fatalf("result: %+v", r)
	}
	if c := l.counter(); c != c0+1 {
		t.Errorf("change counter %d, want %d", c, c0+1)
	}
	after, _ := db.GetTransaction(l.ctx, l.conn, entry)
	if (before.PayeeID == nil) != (after.PayeeID == nil) || after.Date != before.Date || after.Description != before.Description || after.Notes != before.Notes {
		t.Errorf("entry changed: %+v -> %+v", before, after)
	}
	if n := l.count(`SELECT COUNT(*) FROM splits WHERE transaction_id = ? AND reconcile_state = 'reconciled'`, entry); n != splitsBefore {
		t.Errorf("reconcile state changed: %d", n)
	}
	b, _ := db.GetImportBatch(l.ctx, l.conn, r.BatchID)
	if b.MatchedCount != 1 || b.CreatedCount != 0 || b.SkippedCount != 0 {
		t.Errorf("batch: %+v", b)
	}
	lines, _ := db.ListImportLines(l.ctx, l.conn, r.BatchID)
	if lines[0].Outcome != db.ImportMatched || lines[0].TransactionID != entry {
		t.Errorf("line: %+v", lines[0])
	}

	// The same file again: a duplicate pointing to the entry, never a possible duplicate.
	p := l.plan(l.checking, st)
	if x := p.Lines[0]; x.Status != importers.StatusDuplicate || x.MatchTransactionID != entry {
		t.Fatalf("re-import: %+v", x)
	}
	// Without FITID too (fingerprint).
	entry2 := l.manualEntry("2026-04-20")
	st2 := bankStatement(line("2026-04-21", -4990, "Compra no débito - PADARIA", ""))
	l.matchIt(st2)
	if x := l.plan(l.checking, st2).Lines[0]; x.Status != importers.StatusDuplicate || x.MatchTransactionID != entry2 {
		t.Errorf("re-import without FITID: %+v", x)
	}
	// Another line with the same amount is not offered the matched entry any more.
	other := bankStatement(line("2026-03-11", -4990, "OUTRO MERCADO", "m2"))
	if x := l.plan(l.checking, other).Lines[0]; x.Status != importers.StatusNew {
		t.Errorf("matched entry offered again: %+v", x)
	}
}

// Editing the entry (date, amount) does not bring the line back as new or possible duplicate.
func TestMatchedLineStaysADuplicateWhenTheEntryIsEdited(t *testing.T) {
	l := newLedger(t)
	entry := l.manualEntry("2026-03-09")
	st := matchLine("m1")
	l.matchIt(st)
	if err := bookkeeping.UpdateTransaction(l.ctx, l.conn, entry, bookkeeping.EntryInput{
		Kind: bookkeeping.EntryExpense, Amount: 5500, FromID: l.checking, Date: "2026-05-20", Description: "Outra coisa",
	}); err != nil {
		t.Fatal(err)
	}
	if x := l.plan(l.checking, st).Lines[0]; x.Status != importers.StatusDuplicate || x.MatchTransactionID != entry {
		t.Errorf("after edit: %+v", x)
	}
}

// A matched line counts only while its transaction exists: deleting the entry brings the line back.
func TestMatchedLineComesBackWhenTheEntryIsDeleted(t *testing.T) {
	l := newLedger(t)
	entry := l.manualEntry("2026-03-09")
	st := matchLine("m1")
	l.matchIt(st)
	if err := bookkeeping.DeleteTransaction(l.ctx, l.conn, entry, false); err != nil {
		t.Fatal(err)
	}
	if x := l.plan(l.checking, st).Lines[0]; x.Status != importers.StatusNew {
		t.Errorf("after delete: %+v", x)
	}
}

// Undoing the matching batch removes the link only; the entry stays, and the line is a possible
// duplicate again.
func TestUndoOfTheMatchingBatchKeepsTheEntry(t *testing.T) {
	l := newLedger(t)
	entry := l.manualEntry("2026-03-09")
	st := matchLine("m1")
	r := l.matchIt(st)
	p, err := bookkeeping.PreviewUndo(l.ctx, l.conn, r.BatchID)
	if err != nil || p.Delete != 0 || p.Matched != 1 || p.NeedsConfirmation() {
		t.Fatalf("preview: %v %+v", err, p)
	}
	res, err := bookkeeping.UndoImport(l.ctx, l.conn, r.BatchID, false)
	if err != nil || res.Deleted != 0 {
		t.Fatalf("undo: %v %+v", err, res)
	}
	if n := l.count(`SELECT COUNT(*) FROM transactions WHERE id = ?`, entry); n != 1 {
		t.Fatal("the entry is gone")
	}
	lines, _ := db.ListImportLines(l.ctx, l.conn, r.BatchID)
	if lines[0].Outcome != db.ImportMatched || lines[0].TransactionID != 0 {
		t.Errorf("undone line: %+v", lines[0])
	}
	if x := l.plan(l.checking, st).Lines[0]; x.Status != importers.StatusPossibleDuplicate || x.MatchTransactionID != entry {
		t.Errorf("after undo: %+v", x)
	}
}

// The entry an import created and a later import matched: undoing the first batch is allowed (the
// entry goes, the matched line comes back); undoing the matching one first leaves the entry.
func TestMatchingAnEntryAnotherImportCreated(t *testing.T) {
	// Account B's line is a transfer entry between A and B that A's import made (the review chose B
	// as the other account); B's statement then finds it as a possible duplicate and matches it.
	setup := func(t *testing.T) (*ledger, int64, int64, int64, int64, importers.Statement) {
		l := newLedger(t)
		other := l.otherBank()
		pa := l.plan(l.checking, bankStatement(line("2026-03-10", -4990, sent, "a1")))
		ra, err := importers.Commit(l.ctx, l.conn, pa, nil, importers.WithCounterparts(importers.CounterpartChoices{0: other}))
		if err != nil {
			t.Fatal(err)
		}
		entry := ra.TransactionIDs[0]
		st := bankStatement(line("2026-03-10", 4990, received, "b1"))
		pb := l.plan(other, st)
		if x := pb.Lines[0]; x.Status != importers.StatusPossibleDuplicate || x.MatchTransactionID != entry {
			t.Fatalf("B line: %+v", x)
		}
		rb := l.commit(pb, importers.Decisions{0: importers.ActionMatch})
		if rb.Matched != 1 {
			t.Fatalf("match: %+v", rb)
		}
		if x := l.plan(other, st).Lines[0]; x.Status != importers.StatusDuplicate {
			t.Fatalf("re-import into B: %+v", x)
		}
		return l, other, entry, ra.BatchID, rb.BatchID, st
	}

	t.Run("undo the creating batch first", func(t *testing.T) {
		l, other, entry, ra, rb, st := setup(t)
		if _, err := bookkeeping.UndoImport(l.ctx, l.conn, ra, false); err != nil {
			t.Fatalf("undo A: %v", err)
		}
		if n := l.count(`SELECT COUNT(*) FROM transactions WHERE id = ?`, entry); n != 0 {
			t.Fatal("entry not deleted")
		}
		if x := l.plan(other, st).Lines[0]; x.Status != importers.StatusNew {
			t.Errorf("line did not come back: %+v", x)
		}
		// The matching batch can still be undone: it has nothing to remove.
		if res, err := bookkeeping.UndoImport(l.ctx, l.conn, rb, false); err != nil || res.Deleted != 0 {
			t.Errorf("undo B: %v %+v", err, res)
		}
	})
	t.Run("undo the matching batch first", func(t *testing.T) {
		l, other, entry, ra, rb, st := setup(t)
		if _, err := bookkeeping.UndoImport(l.ctx, l.conn, rb, false); err != nil {
			t.Fatalf("undo B: %v", err)
		}
		if n := l.count(`SELECT COUNT(*) FROM transactions WHERE id = ?`, entry); n != 1 {
			t.Fatal("entry deleted")
		}
		if x := l.plan(other, st).Lines[0]; x.Status != importers.StatusPossibleDuplicate || x.MatchTransactionID != entry {
			t.Errorf("after undoing B: %+v", x)
		}
		if _, err := bookkeeping.UndoImport(l.ctx, l.conn, ra, false); err != nil {
			t.Errorf("undo A: %v", err)
		}
	})
}
