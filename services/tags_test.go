package services

import (
	"context"
	"testing"

	"financeplus/internal/ledgers"
)

func TestTagServiceEndToEnd(t *testing.T) {
	ctx := context.Background()
	session := ledgers.NewSession(ledgers.NewManager(t.TempDir()))
	t.Cleanup(func() { session.Close() })
	tags := NewTagService(session)
	entries := NewEntryService(session)
	register := NewRegisterService(session)
	accounts := NewAccountService(session)

	if _, err := tags.List(); ToPayload(err).Code != "no_ledger_open" {
		t.Fatalf("without a ledger: %v", err)
	}
	entry, _ := session.Manager().Create(ctx, "Ana")
	if _, err := session.Open(ctx, entry.ID, ""); err != nil {
		t.Fatal(err)
	}
	bank, err := accounts.Create(NewAccountInput{Name: "Nubank", Kind: "checking", GroupName: "Bancos",
		OpeningBalance: 100000, OpeningDate: "2026-10-01", OpeningAccountName: "Saldos iniciais"})
	if err != nil {
		t.Fatal(err)
	}

	tree, err := tags.List()
	if err != nil || len(tree) != 1 || tree[0].Kind != "category" || !tree[0].Exclusive || len(tree[0].Tags) != 0 {
		t.Fatalf("seed tree = %+v %v", tree, err)
	}
	cat := tree[0].ID
	food, err := tags.CreateTag(NewTagInput{GroupID: cat, Name: "Alimentação"})
	if err != nil {
		t.Fatal(err)
	}
	groceries, _ := tags.CreateTag(NewTagInput{GroupID: cat, ParentID: food, Name: "Mercado"})
	if _, err := tags.CreateTag(NewTagInput{GroupID: cat, Name: "alimentação"}); ToPayload(err).Code != "tag_name_taken" {
		t.Errorf("duplicate: %v", err)
	}
	ctxGroup, _ := tags.CreateGroup("Contexto", false)
	work, _ := tags.CreateTag(NewTagInput{GroupID: ctxGroup, Name: "Trabalho"})

	id, err := entries.Create(EntryInput{Kind: "expense", Amount: 2500, FromID: bank, Date: "2026-10-20",
		CategoryTagID: &groceries, OtherTagIDs: []int64{work}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := entries.Create(EntryInput{Kind: "expense", Amount: 100, FromID: bank, Date: "2026-10-21"}); err != nil {
		t.Fatal(err)
	}

	tree, _ = tags.List()
	n := tree[0].Tags[0]
	if n.Name != "Alimentação" || n.ColorSlot != 1 || n.TotalUsage != 1 || n.Usage != 0 ||
		len(n.Children) != 1 || n.Children[0].ColorSlot != 1 || n.Children[0].OwnColorSlot != 0 ||
		n.Children[0].Path != "Alimentação > Mercado" || n.Children[0].Usage != 1 {
		t.Errorf("node = %+v", n)
	}

	page, err := register.List(RegisterQuery{AccountID: bank, Limit: 10, TagID: &food})
	if err != nil || page.Total != 1 {
		t.Fatalf("filter: %+v %v", page, err)
	}
	e := page.Entries[0]
	if e.TransactionID != id || e.CategoryTag == nil || e.CategoryTag.Path != "Alimentação > Mercado" ||
		e.CategoryTag.ColorSlot != 1 || len(e.OtherTags) != 1 || e.Uncategorized {
		t.Errorf("entry = %+v", e)
	}
	page, _ = register.List(RegisterQuery{AccountID: bank, Limit: 10, Uncategorized: true})
	if page.Total != 1 || !page.Entries[0].Uncategorized || page.Entries[0].CategoryTag != nil {
		t.Errorf("uncategorized = %+v", page)
	}
	un, err := tags.Uncategorized(10, 0)
	if err != nil || un.Total != 1 || un.Items[0].Kind != "expense" || un.Items[0].Amount != 100 {
		t.Errorf("uncategorized list = %+v %v", un, err)
	}

	// Edit without tag fields keeps them; with fields replaces.
	if err := register.Update(id, EntryInput{Kind: "expense", Amount: 2600, FromID: bank, Date: "2026-10-20"}); err != nil {
		t.Fatal(err)
	}
	page, _ = register.List(RegisterQuery{AccountID: bank, Limit: 10, TagID: &groceries})
	if page.Total != 1 {
		t.Errorf("tags lost on edit")
	}
	if err := register.Update(id, EntryInput{Kind: "expense", Amount: 2600, FromID: bank, Date: "2026-10-20",
		CategoryTagID: nil, OtherTagIDs: []int64{}}); err != nil {
		t.Fatal(err)
	}
	page, _ = register.List(RegisterQuery{AccountID: bank, Limit: 10, TagID: &groceries})
	if page.Total != 0 {
		t.Errorf("sending the fields with a null category must clear it, got total %d", page.Total)
	}
	if err := register.Update(id, EntryInput{Kind: "expense", Amount: 2600, FromID: bank, Date: "2026-10-20",
		CategoryTagID: &groceries}); err != nil {
		t.Fatal(err)
	}

	if err := tags.DeleteTag(groceries, false); ToPayload(err).Code != "tag_in_use" {
		t.Errorf("delete in use: %+v", ToPayload(err))
	}
	if err := tags.SetGroupExclusive(ctxGroup, true); err != nil {
		t.Error(err)
	}
	if err := tags.DeleteTag(groceries, true); err != nil {
		t.Error(err)
	}
}
