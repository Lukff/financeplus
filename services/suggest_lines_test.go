package services

import (
	"context"
	"testing"

	"financeplus/internal/ledgers"
)

func TestSuggestLinesFollowsTheCurrentRuleSet(t *testing.T) {
	ctx := context.Background()
	session := ledgers.NewSession(ledgers.NewManager(t.TempDir()))
	t.Cleanup(func() { session.Close() })
	svc := NewImportService(session)
	if _, err := svc.SuggestLines(ImportSuggestLinesRequest{}); ToPayload(err).Code != "no_ledger_open" {
		t.Fatalf("without a ledger: %v", err)
	}
	entry, _ := session.Manager().Create(ctx, "Ana")
	if _, err := session.Open(ctx, entry.ID, ""); err != nil {
		t.Fatal(err)
	}
	checking, _ := NewAccountService(session).Create(NewAccountInput{Name: "Nubank", Kind: "checking", GroupName: "Bancos"})
	food, err := NewTagService(session).CreateTag(NewTagInput{Name: "Mercado"})
	if err != nil {
		t.Fatal(err)
	}
	payee, err := NewPayeeService(session).Create("Supermercado Sol")
	if err != nil {
		t.Fatal(err)
	}
	lines := []ImportSuggestLine{
		{Index: 3, Description: "Compra no debito SUPERMERCADO SOL", Amount: -4500},
		{Index: 7, Description: "Outra coisa", Amount: -900},
	}
	req := ImportSuggestLinesRequest{AccountID: checking, Lines: lines}
	before, err := svc.SuggestLines(req)
	if err != nil || len(before) != 2 || before[0].Index != 3 || before[1].Index != 7 {
		t.Fatalf("before: %+v %v", before, err)
	}
	for _, a := range before {
		if len(a.Rules.TagIDs) != 0 || a.Payee.Source != "" || a.Rules.Rules == nil {
			t.Fatalf("no rule yet but got %+v", a)
		}
	}

	rule, err := NewRuleService(session).Create(RuleInput{Name: "Sol", Enabled: true,
		Conditions: RuleConditions{DescriptionOp: "contains", Description: "supermercado sol"},
		Actions:    RuleActions{TagIDs: []int64{food}, PayeeID: payee.ID}})
	if err != nil {
		t.Fatal(err)
	}
	after, err := svc.SuggestLines(req)
	if err != nil {
		t.Fatal(err)
	}
	hit, miss := after[0], after[1]
	if hit.Index != 3 || len(hit.Rules.TagIDs) != 1 || hit.Rules.TagIDs[0] != food || hit.Rules.TagRuleIDs[0] != rule.ID ||
		hit.Rules.Rules[0].Name != "Sol" || hit.Suggestion.Source != "rule" {
		t.Errorf("matching line: %+v", hit)
	}
	if hit.Payee.Source != "rule" || hit.Payee.PayeeID != payee.ID || hit.Payee.Name != "Supermercado Sol" ||
		hit.Payee.RuleID != rule.ID || hit.Payee.RuleName != "Sol" {
		t.Errorf("rule payee: %+v", hit.Payee)
	}
	if len(miss.Rules.TagIDs) != 0 || miss.Payee.Source != "" {
		t.Errorf("non-matching line: %+v", miss)
	}

	// Same answer as the one-line method for the same payee.
	one, err := svc.SuggestLine(ImportSuggestRequest{AccountID: checking, Description: lines[0].Description, Amount: lines[0].Amount})
	if err != nil || len(one.Rules.TagIDs) != len(hit.Rules.TagIDs) || one.Suggestion != hit.Suggestion {
		t.Errorf("SuggestLine differs: %+v vs %+v (%v)", one, hit, err)
	}

	if out, err := svc.SuggestLines(ImportSuggestLinesRequest{AccountID: checking}); err != nil || out == nil || len(out) != 0 {
		t.Errorf("no lines: %v %v", out, err)
	}
}
