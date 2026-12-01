package services

import (
	"context"
	"testing"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/db"
	"financeplus/internal/ledgers"
)

// A possible duplicate is matched to the entry it looks like: the plan shows the entry, the commit
// and the history count the match apart, the batch lists the line as matched, and the same file
// is all duplicates afterwards.
func TestImportServiceMatchesAPossibleDuplicate(t *testing.T) {
	ctx := context.Background()
	session := ledgers.NewSession(ledgers.NewManager(t.TempDir()))
	t.Cleanup(func() { session.Close() })
	svc := NewImportService(session)
	entry, _ := session.Manager().Create(ctx, "Ana")
	if _, err := session.Open(ctx, entry.ID, ""); err != nil {
		t.Fatal(err)
	}
	checking, err := NewAccountService(session).Create(NewAccountInput{Name: "Nubank", Kind: "checking", GroupName: "Bancos"})
	if err != nil {
		t.Fatal(err)
	}
	conn, err := session.DB()
	if err != nil {
		t.Fatal(err)
	}
	// The first line of the sample is a credit of 3,21 on 02/03/2026.
	manual, err := bookkeeping.PostEntry(ctx, conn, bookkeeping.EntryInput{
		Kind: bookkeeping.EntryIncome, Amount: 321, ToID: checking, Date: "2026-03-03", Description: "Rendimento",
	})
	if err != nil {
		t.Fatal(err)
	}

	req := ImportRequest{Data: readSample(t, "nubank-account.ofx"), FileName: "conta.ofx", AccountID: checking}
	plan, err := svc.Plan(req)
	if err != nil || plan.Counts.PossibleDuplicate != 1 {
		t.Fatalf("plan: %v %+v", err, plan.Counts)
	}
	idx := -1
	for _, l := range plan.Lines {
		if l.Status == "possible_duplicate" {
			idx = l.Index
			if l.MatchTransactionID != manual || l.MatchDate != "2026-03-03" || l.MatchDescription != "Rendimento" ||
				l.DefaultAction != "skip" || len(l.AllowedActions) != 3 || l.AllowedActions[2] != "match" {
				t.Fatalf("possible duplicate: %+v", l)
			}
		}
	}
	res, err := svc.Commit(ImportCommitRequest{ImportRequest: req, Decisions: []ImportLineDecision{{Index: idx, Action: "match"}}})
	if err != nil || res.Created != 21 || res.Matched != 1 || res.Skipped != 0 {
		t.Fatalf("commit: %v %+v", err, res)
	}
	hist, err := svc.History()
	if err != nil || len(hist) != 1 || hist[0].Created != 21 || hist[0].Matched != 1 || hist[0].Skipped != 0 {
		t.Fatalf("history: %v %+v", err, hist)
	}
	detail, err := svc.Batch(res.BatchID)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range detail.Lines {
		if (l.Outcome == "matched") != (l.LineNo == idx+1) || (l.Outcome == "matched" && l.TransactionID != manual) {
			t.Errorf("line %d: %+v", l.LineNo, l)
		}
	}
	again, err := svc.Plan(req)
	if err != nil || again.Counts.Duplicate != 22 {
		t.Fatalf("re-plan: %v %+v", err, again.Counts)
	}
	// Undoing the batch deletes what it created and leaves the entry.
	if _, err := svc.Undo(ImportUndoRequest{BatchID: res.BatchID}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.GetTransaction(ctx, conn, manual); err != nil {
		t.Errorf("the entry is gone: %v", err)
	}
}
