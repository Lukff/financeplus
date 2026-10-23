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

	// A new ledger has no tags (and no groups: only trees of tags).
	tree, err := tags.List()
	if err != nil || len(tree) != 0 || tree == nil {
		t.Fatalf("seed tree = %+v %v", tree, err)
	}
	food, err := tags.CreateTag(NewTagInput{Name: "Alimentação"})
	if err != nil {
		t.Fatal(err)
	}
	groceries, _ := tags.CreateTag(NewTagInput{ParentID: food, Name: "Mercado"})
	restaurant, _ := tags.CreateTag(NewTagInput{ParentID: food, Name: "Restaurante"})
	if _, err := tags.CreateTag(NewTagInput{Name: "alimentação"}); ToPayload(err).Code != "tag_name_taken" {
		t.Errorf("duplicate: %v", err)
	}
	work, _ := tags.CreateTag(NewTagInput{Name: "Trabalho"})

	id, err := entries.Create(EntryInput{Kind: "expense", Amount: 2500, FromID: bank, Date: "2026-10-20",
		TagIDs: []int64{groceries, work}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := entries.Create(EntryInput{Kind: "expense", Amount: 100, FromID: bank, Date: "2026-10-21"}); err != nil {
		t.Fatal(err)
	}
	// Two tags of one tree are refused with the conflicting tags and the tree.
	_, err = entries.Create(EntryInput{Kind: "expense", Amount: 100, FromID: bank, Date: "2026-10-21",
		TagIDs: []int64{groceries, restaurant}})
	if p := ToPayload(err); p.Code != "tag_same_tree" || p.Params["root_tag_id"] != food {
		t.Errorf("same tree: %+v", p)
	}

	tree, _ = tags.List()
	if len(tree) != 2 || tree[0].Name != "Alimentação" || tree[1].Name != "Trabalho" {
		t.Fatalf("tree = %+v", tree)
	}
	n := tree[0]
	if n.ColorSlot != 1 || n.RootID != food || n.TotalUsage != 1 || n.Usage != 0 ||
		len(n.Children) != 2 || n.Children[0].ColorSlot != 1 || n.Children[0].OwnColorSlot != 0 ||
		n.Children[0].Path != "Alimentação > Mercado" || n.Children[0].Usage != 1 || n.Children[0].RootID != food {
		t.Errorf("node = %+v", n)
	}
	if tree[1].ColorSlot != 2 {
		t.Errorf("second top-level tag color = %d, want 2", tree[1].ColorSlot)
	}

	page, err := register.List(RegisterQuery{AccountID: bank, Limit: 10, TagID: &food})
	if err != nil || page.Total != 1 {
		t.Fatalf("filter: %+v %v", page, err)
	}
	e := page.Entries[0]
	if e.TransactionID != id || len(e.Tags) != 2 || e.Tags[0].Path != "Alimentação > Mercado" ||
		e.Tags[0].ColorSlot != 1 || e.Tags[0].RootID != food || e.Tags[1].Name != "Trabalho" || e.Untagged {
		t.Errorf("entry = %+v", e)
	}
	page, _ = register.List(RegisterQuery{AccountID: bank, Limit: 10, Untagged: true})
	if page.Total != 1 || !page.Entries[0].Untagged || len(page.Entries[0].Tags) != 0 {
		t.Errorf("untagged = %+v", page)
	}
	un, err := tags.Untagged(10, 0)
	if err != nil || un.Total != 1 || un.Items[0].Kind != "expense" || un.Items[0].Amount != 100 {
		t.Errorf("untagged list = %+v %v", un, err)
	}

	// Edit without tagIds keeps the tags; with tagIds replaces them; [] clears.
	if err := register.Update(id, EntryInput{Kind: "expense", Amount: 2600, FromID: bank, Date: "2026-10-20"}); err != nil {
		t.Fatal(err)
	}
	page, _ = register.List(RegisterQuery{AccountID: bank, Limit: 10, TagID: &groceries})
	if page.Total != 1 {
		t.Errorf("tags lost on edit")
	}
	if err := register.Update(id, EntryInput{Kind: "expense", Amount: 2600, FromID: bank, Date: "2026-10-20",
		TagIDs: []int64{}}); err != nil {
		t.Fatal(err)
	}
	page, _ = register.List(RegisterQuery{AccountID: bank, Limit: 10, TagID: &groceries})
	if page.Total != 0 {
		t.Errorf("an empty tagIds must clear them, got total %d", page.Total)
	}
	if err := register.Update(id, EntryInput{Kind: "expense", Amount: 2600, FromID: bank, Date: "2026-10-20",
		TagIDs: []int64{groceries}}); err != nil {
		t.Fatal(err)
	}

	// Moving Trabalho under Alimentação is fine (no split carries both)...
	if err := tags.MoveTag(work, food); err != nil {
		t.Errorf("move: %v", err)
	}
	if err := tags.MoveTag(work, 0); err != nil {
		t.Fatal(err)
	}
	// ...but not once a split carries both.
	if _, err := entries.Create(EntryInput{Kind: "expense", Amount: 100, FromID: bank, Date: "2026-10-22",
		TagIDs: []int64{groceries, work}}); err != nil {
		t.Fatal(err)
	}
	if p := ToPayload(tags.MoveTag(work, food)); p.Code != "tag_move_conflicts" || p.Params["splits"] != 1 {
		t.Errorf("move conflict: %+v", p)
	}

	if err := tags.DeleteTag(groceries, false); ToPayload(err).Code != "tag_in_use" {
		t.Errorf("delete in use: %+v", ToPayload(err))
	}
	if err := tags.DeleteTag(groceries, true); err != nil {
		t.Error(err)
	}
}
