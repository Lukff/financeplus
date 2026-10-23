package services

import (
	"context"
	"strings"
	"testing"

	"financeplus/internal/ledgers"
)

func TestImportSuggestionsEndToEnd(t *testing.T) {
	ctx := context.Background()
	session := ledgers.NewSession(ledgers.NewManager(t.TempDir()))
	t.Cleanup(func() { session.Close() })
	svc := NewImportService(session)
	if _, err := svc.SuggestLine(ImportSuggestRequest{Description: "x"}); ToPayload(err).Code != "no_ledger_open" {
		t.Fatalf("without a ledger: %v", err)
	}
	entry, _ := session.Manager().Create(ctx, "Ana")
	if _, err := session.Open(ctx, entry.ID, ""); err != nil {
		t.Fatal(err)
	}
	accounts := NewAccountService(session)
	checking, _ := accounts.Create(NewAccountInput{Name: "Nubank", Kind: "checking", GroupName: "Bancos"})
	savings, _ := accounts.Create(NewAccountInput{Name: "Poupança", Kind: "checking", GroupName: "Bancos"})
	tags := NewTagService(session)
	transport, err := tags.CreateTag(NewTagInput{Name: "Transporte"})
	if err != nil {
		t.Fatal(err)
	}

	// History: the three tolls of the account sample imported with Transporte.
	data := readSample(t, "nubank-account.ofx")
	p, err := svc.Plan(ImportRequest{Data: data, FileName: "conta.ofx", AccountID: checking})
	if err != nil {
		t.Fatal(err)
	}
	var lineTags []ImportLineTags
	for _, l := range p.Lines {
		if l.Suggestion.TagID != 0 || l.Suggestion.Source != "" || l.Suggestion.Confidence != "" {
			t.Fatalf("empty ledger suggests %+v", l.Suggestion)
		}
		if strings.Contains(l.Description, "PEDAGIO") {
			lineTags = append(lineTags, ImportLineTags{Index: l.Index, TagIDs: []int64{transport}})
			if l.CleanedName == "" {
				t.Errorf("no cleaned name for %q", l.Description)
			}
		}
	}
	if _, err := svc.Commit(ImportCommitRequest{ImportRequest: ImportRequest{Data: data, FileName: "conta.ofx", AccountID: checking}, Tags: lineTags}); err != nil {
		t.Fatal(err)
	}

	// The same file into another account: the tolls come back as a high suggestion from the history.
	p, err = svc.Plan(ImportRequest{Data: data, FileName: "conta.ofx", AccountID: savings})
	if err != nil {
		t.Fatal(err)
	}
	tolls := 0
	for _, l := range p.Lines {
		if strings.Contains(l.Description, "PEDAGIO") {
			tolls++
			s := l.Suggestion
			if s.TagID != transport || s.Source != "history" || s.Confidence != "high" || s.Support != 3 || s.Total != 3 {
				t.Errorf("toll suggestion %+v", s)
			}
		}
	}
	if tolls != 3 {
		t.Fatalf("tolls = %d", tolls)
	}

	// SuggestLine follows a payee change: with a payee rule, the rule comes first.
	payee, err := NewPayeeService(session).Create("Concessionária")
	if err != nil {
		t.Fatal(err)
	}
	rule, err := NewRuleService(session).Create(RuleInput{Name: "Concessionária", Enabled: true,
		Conditions: RuleConditions{PayeeID: payee.ID}, Actions: RuleActions{TagIDs: []int64{transport}}})
	if err != nil {
		t.Fatal(err)
	}
	req := ImportSuggestRequest{AccountID: savings, Description: "Outra coisa", Amount: -540}
	c, err := svc.SuggestLine(req)
	if err != nil || c.Suggestion.TagID != 0 || len(c.Rules.TagIDs) != 0 || c.Rules.Rules == nil {
		t.Fatalf("no payee: %+v %v", c, err)
	}
	req.PayeeID = payee.ID
	c, err = svc.SuggestLine(req)
	if err != nil || c.Suggestion.Source != "rule" || c.Suggestion.RuleID != rule.ID || c.Suggestion.RuleName != "Concessionária" ||
		len(c.Rules.TagIDs) != 1 || c.Rules.Rules[0].Name != "Concessionária" {
		t.Fatalf("with payee: %+v %v", c, err)
	}
}
