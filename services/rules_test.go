package services

import (
	"context"
	"strings"
	"testing"

	"financeplus/internal/ledgers"
)

func TestRuleServiceEndToEnd(t *testing.T) {
	ctx := context.Background()
	session := ledgers.NewSession(ledgers.NewManager(t.TempDir()))
	t.Cleanup(func() { session.Close() })
	rules := NewRuleService(session)
	imports := NewImportService(session)
	tags := NewTagService(session)

	if _, err := rules.List(); ToPayload(err).Code != "no_ledger_open" {
		t.Fatalf("without a ledger: %v", err)
	}
	entry, _ := session.Manager().Create(ctx, "Ana")
	if _, err := session.Open(ctx, entry.ID, ""); err != nil {
		t.Fatal(err)
	}
	checking, err := NewAccountService(session).Create(NewAccountInput{Name: "Nubank", Kind: "checking", GroupName: "Bancos"})
	if err != nil {
		t.Fatal(err)
	}
	transport, err := tags.CreateTag(NewTagInput{Name: "Transporte"})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := rules.Create(RuleInput{Name: "x", Actions: RuleActions{TagIDs: []int64{transport}}}); ToPayload(err).Code != "rule_no_conditions" {
		t.Fatalf("no conditions: %v", err)
	}
	toll, err := rules.Create(RuleInput{Name: "Pedágio", Enabled: true,
		Conditions: RuleConditions{DescriptionOp: "contains", Description: "pedágio", Direction: "out"},
		Actions:    RuleActions{TagIDs: []int64{transport}}})
	if err != nil || toll.Position != 0 || toll.Actions.TagIDs == nil || toll.Problems == nil {
		t.Fatalf("create: %+v %v", toll, err)
	}
	other, err := rules.Duplicate(toll.ID, "Pedágio (cópia)")
	if err != nil || other.Position != 1 {
		t.Fatalf("duplicate: %+v %v", other, err)
	}
	if err := rules.Move(other.ID, 0); err != nil {
		t.Fatal(err)
	}
	if err := rules.SetEnabled(other.ID, false); err != nil {
		t.Fatal(err)
	}
	all, _ := rules.List()
	if len(all) != 2 || all[0].ID != other.ID || all[0].Enabled || all[1].Position != 1 {
		t.Fatalf("list: %+v", all)
	}

	// The review shows the proposal with the rule's name; the commit writes the confirmed tags.
	data := readSample(t, "nubank-account.ofx")
	req := ImportRequest{Data: data, FileName: "conta.ofx", AccountID: checking}
	plan, err := imports.Plan(req)
	if err != nil {
		t.Fatal(err)
	}
	var chosen []ImportLineTags
	for _, l := range plan.Lines {
		if l.Rules.TagIDs == nil || l.Rules.Rules == nil {
			t.Fatal("nil slices in the DTO")
		}
		if strings.Contains(l.Description, "PEDAGIO") {
			if len(l.Rules.TagIDs) != 1 || l.Rules.TagIDs[0] != transport || l.Rules.Rules[0].Name != "Pedágio" {
				t.Fatalf("proposal: %+v", l.Rules)
			}
			chosen = append(chosen, ImportLineTags{Index: l.Index, TagIDs: l.Rules.TagIDs})
		}
	}
	if len(chosen) != 3 {
		t.Fatalf("chosen %d", len(chosen))
	}
	// Leave one of them untagged: the apply below picks it up.
	res, err := imports.Commit(ImportCommitRequest{ImportRequest: req, Tags: chosen[:2]})
	if err != nil {
		t.Fatal(err)
	}
	undo, err := NewImportService(session).UndoPreview(res.BatchID)
	if err != nil || undo.Retagged != 0 {
		t.Fatalf("undo preview: %+v %v", undo, err)
	}

	prev, err := rules.Preview(RuleConditions{DescriptionOp: "contains", Description: "pedagio"})
	if err != nil || prev.Count != 3 || len(prev.Recent) != 3 {
		t.Fatalf("preview: %+v %v", prev, err)
	}
	apply, err := rules.PreviewApply()
	if err != nil || apply.Total != 1 || len(apply.Items) != 1 || apply.Items[0].RuleNames[0] != "Pedágio" ||
		len(apply.Items[0].TagIDs) != 1 || apply.Items[0].TagIDs[0] != transport || apply.Untagged == 0 {
		t.Fatalf("apply preview: %+v %v", apply, err)
	}
	n, err := rules.ApplyToUntagged(apply.TransactionIDs)
	if err != nil || n != 1 {
		t.Fatalf("apply: %d %v", n, err)
	}
	if err := rules.Delete(toll.ID); err != nil {
		t.Fatal(err)
	}
	if err := rules.Delete(toll.ID); ToPayload(err).Code != "rule_not_found" {
		t.Fatalf("delete twice: %v", err)
	}
}
