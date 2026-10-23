package services

import (
	"context"
	"errors"
	"testing"

	"financeplus/internal/ledgers"
)

func TestReviewServiceNeedsAnOpenLedger(t *testing.T) {
	session := ledgers.NewSession(ledgers.NewManager(t.TempDir()))
	if _, err := NewReviewService(session).List(ReviewQuery{Limit: 10}); !errors.Is(err, ledgers.ErrNoLedgerOpen) {
		t.Fatalf("List: %v", err)
	}
}

func TestReviewServiceListAndCategorize(t *testing.T) {
	ctx := context.Background()
	session := ledgers.NewSession(ledgers.NewManager(t.TempDir()))
	t.Cleanup(func() { session.Close() })
	entry, _ := session.Manager().Create(ctx, "Ana")
	if _, err := session.Open(ctx, entry.ID, ""); err != nil {
		t.Fatal(err)
	}
	bank, err := NewAccountService(session).Create(NewAccountInput{
		Name: "Nubank", Kind: "checking", GroupName: "Bancos",
		OpeningBalance: 100000, OpeningDate: "2026-10-01", OpeningAccountName: "Saldos iniciais",
	})
	if err != nil {
		t.Fatal(err)
	}
	tags := NewTagService(session)
	food, err := tags.CreateTag(NewTagInput{Name: "Mercado"})
	if err != nil {
		t.Fatal(err)
	}
	work, _ := tags.CreateTag(NewTagInput{Name: "Trabalho"})
	organic, _ := tags.CreateTag(NewTagInput{ParentID: food, Name: "Orgânico"})
	entries := NewEntryService(session)
	var firstID int64
	for i, d := range []string{"2026-10-18", "2026-10-19"} {
		id, err := entries.Create(EntryInput{Kind: "expense", Amount: 2850, FromID: bank, Date: d, Description: "Mercado Pomar"})
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			firstID = id
		}
	}
	svc := NewReviewService(session)

	if _, err := svc.List(ReviewQuery{}); err == nil {
		t.Error("a page needs a limit")
	}
	page, err := svc.List(ReviewQuery{Limit: 10})
	if err != nil || page.Total != 2 || len(page.Entries) != 2 {
		t.Fatalf("list = %+v %v", page, err)
	}
	if e := page.Entries[0]; e.Date != "2026-10-19" || e.Amount != -2850 || e.AccountID != bank || e.AccountName != "Bancos > Nubank" {
		t.Errorf("entry = %+v", e)
	}
	if n, err := svc.Count(); err != nil || n != 2 {
		t.Errorf("count = %d %v", n, err)
	}
	if ids, err := svc.SelectAll(ReviewQuery{DateTo: "2026-10-18"}); err != nil || len(ids) != 1 || ids[0] != firstID {
		t.Errorf("select all = %v %v", ids, err)
	}

	if _, err := svc.SetTags([]int64{firstID}, nil); ToPayload(err).Code != "review_no_tags" {
		t.Errorf("no tags: %+v", ToPayload(err))
	}
	if _, err := svc.SetTags([]int64{firstID}, []int64{food, organic}); ToPayload(err).Code != "tag_same_tree" {
		t.Errorf("same tree: %+v", ToPayload(err))
	}
	n, err := svc.SetTags([]int64{firstID}, []int64{food, work})
	if err != nil || n != 1 {
		t.Fatalf("set tags = %d %v", n, err)
	}
	page, _ = svc.List(ReviewQuery{Limit: 10})
	if page.Total != 1 {
		t.Errorf("total after = %d", page.Total)
	}
	// With one tagged example the same description now gets a low suggestion (one tag: the most
	// likely; food and work tie, the lower id wins).
	if s := page.Entries[0].Suggestion; s == nil || s.Tag.ID != food || s.Tag.RootID != food || s.Confidence != "low" || s.Recorded {
		t.Errorf("suggestion = %+v", s)
	}
	n, err = svc.SetTagsEach([]ReviewAssignment{{TransactionID: page.Entries[0].TransactionID, TagIDs: []int64{food}}})
	if err != nil || n != 1 {
		t.Fatalf("set tags each = %d %v", n, err)
	}
	if n, _ := svc.Count(); n != 0 {
		t.Errorf("count after = %d", n)
	}
}
