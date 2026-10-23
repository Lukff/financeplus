package importers_test

import (
	"errors"
	"reflect"
	"sort"
	"strings"
	"testing"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/categorize"
	"financeplus/internal/importers"
)

func (l *ledger) rule(in bookkeeping.RuleInput) int64 {
	l.t.Helper()
	in.Enabled = true
	if in.Name == "" {
		in.Name = "Regra"
	}
	r, err := bookkeeping.CreateRule(l.ctx, l.conn, in)
	if err != nil {
		l.t.Fatal(err)
	}
	return r.ID
}

func (l *ledger) splitTags(tx int64) []int64 {
	l.t.Helper()
	rows, err := l.conn.Query(`SELECT st.tag_id FROM split_tags st JOIN splits s ON s.id = st.split_id
		JOIN accounts a ON a.id = s.account_id WHERE s.transaction_id = ? AND a.type IN ('income', 'expense')
		ORDER BY st.tag_id`, tx)
	if err != nil {
		l.t.Fatal(err)
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		rows.Scan(&id)
		out = append(out, id)
	}
	return out
}

// proposedTags are the commit choices that accept every proposal of the rules.
func proposedTags(p importers.ImportPlan) importers.TagChoices {
	out := importers.TagChoices{}
	for _, x := range p.Lines {
		if ids := x.Rules.TagIDs; len(ids) > 0 {
			out[x.Index] = ids
		}
	}
	return out
}

func contains(s string) categorize.Conditions {
	return categorize.Conditions{DescriptionOp: categorize.OpContains, Description: s}
}

func TestPlanProposesTagsFromRules(t *testing.T) {
	l := newLedger(t)
	transport := l.tag("Transporte")
	toll := l.childTag(transport, "Pedágio")
	school := l.tag("Educação")
	recurring := l.tag("Recorrente")
	gone := l.tag("Apagada")

	// Continue rule first (it may add any tag), then the rules that stop.
	cont := l.rule(bookkeeping.RuleInput{Name: "Saídas", Continue: true,
		Conditions: categorize.Conditions{Direction: categorize.DirOut},
		Actions:    categorize.Actions{TagIDs: []int64{recurring}}})
	// The toll rule also brings recurring again (dropped: already there) and transport, of the
	// toll's own tree (dropped: the earlier toll wins).
	tollRule := l.rule(bookkeeping.RuleInput{Name: "Pedágio",
		Conditions: contains("pedagio"), Actions: categorize.Actions{TagIDs: []int64{toll, recurring}}})
	l.rule(bookkeeping.RuleInput{Name: "Transporte", Conditions: contains("pedagio"), Actions: categorize.Actions{TagIDs: []int64{transport}}})
	// Matches the cleaned name only ("Associacao Exemplo De Ensino"), with accent folding.
	edu := l.rule(bookkeeping.RuleInput{Name: "Escola",
		Conditions: categorize.Conditions{DescriptionOp: categorize.OpEquals, Description: "Associação Exemplo de Ensino"},
		Actions:    categorize.Actions{TagIDs: []int64{school}}})
	// A broken rule (its tag deleted afterwards) is skipped, not dropped.
	broken := l.rule(bookkeeping.RuleInput{Name: "Quebrada",
		Conditions: contains("pix"), Actions: categorize.Actions{TagIDs: []int64{gone}}})
	if err := bookkeeping.DeleteTag(l.ctx, l.conn, gone, false); err != nil {
		t.Fatal(err)
	}
	rules, err := bookkeeping.ListRules(l.ctx, l.conn)
	if err != nil || len(rules) != 5 || !reflect.DeepEqual(rules[4].Problems, []string{categorize.ProblemTag}) {
		t.Fatalf("rules = %+v %v", rules, err)
	}

	p := l.plan(l.checking, sample(t, "nubank-account.ofx"))
	tolls, schools, outs := 0, 0, 0
	for _, x := range p.Lines {
		r := x.Rules
		for _, id := range r.RuleIDs {
			if id == broken {
				t.Fatalf("broken rule matched %q", x.Line.Description)
			}
		}
		switch {
		case strings.Contains(x.Line.Description, "PEDAGIO"):
			tolls++
			if !reflect.DeepEqual(r.TagIDs, []int64{recurring, toll}) || !reflect.DeepEqual(r.TagRuleIDs, []int64{cont, tollRule}) ||
				!reflect.DeepEqual(r.RuleIDs, []int64{cont, tollRule}) {
				t.Errorf("toll: %+v", r)
			}
		case strings.Contains(x.Line.Description, "ENSINO"):
			schools++
			if !reflect.DeepEqual(r.TagIDs, []int64{recurring, school}) || r.TagRuleIDs[1] != edu {
				t.Errorf("school: %+v", r)
			}
		case x.Line.Amount < 0:
			if !reflect.DeepEqual(r.TagIDs, []int64{recurring}) {
				t.Errorf("out line %q: %+v", x.Line.Description, r)
			}
		default:
			if !r.Empty() {
				t.Errorf("in line %q: %+v", x.Line.Description, r)
			}
		}
		if x.Line.Amount < 0 {
			outs++
		}
	}
	if tolls != 3 || schools != 1 || outs == 0 {
		t.Fatalf("tolls %d schools %d outs %d", tolls, schools, outs)
	}

	// Disabling the continue rule leaves only the rules that stop.
	if err := bookkeeping.SetRuleEnabled(l.ctx, l.conn, cont, false); err != nil {
		t.Fatal(err)
	}
	p = l.plan(l.checking, sample(t, "nubank-account.ofx"))
	for _, x := range p.Lines {
		for _, id := range x.Rules.RuleIDs {
			if id == cont {
				t.Fatalf("disabled rule applied: %+v", x.Rules)
			}
		}
		if strings.Contains(x.Line.Description, "PEDAGIO") && !reflect.DeepEqual(x.Rules.TagIDs, []int64{toll, recurring}) {
			t.Fatalf("toll without the continue rule: %+v", x.Rules)
		}
	}
}

func TestRuleSetsThePayeeProposal(t *testing.T) {
	l := newLedger(t)
	school := l.tag("Educação")
	payee, err := bookkeeping.CreatePayee(l.ctx, l.conn, "Escola do Bairro")
	if err != nil {
		t.Fatal(err)
	}
	id := l.rule(bookkeeping.RuleInput{Name: "Escola", Conditions: contains("ensino"),
		Actions: categorize.Actions{TagIDs: []int64{school}, PayeeID: payee.ID}})
	p := l.plan(l.checking, sample(t, "nubank-account.ofx"))
	found := false
	for _, x := range p.Lines {
		if strings.Contains(x.Line.Description, "ENSINO") {
			found = true
			if x.Payee.Source != importers.PayeeFromRule || x.Payee.PayeeID != payee.ID || x.Payee.RuleID != id || x.Payee.AliasPattern == "" {
				t.Fatalf("payee = %+v", x.Payee)
			}
		} else if x.Payee.Source == importers.PayeeFromRule {
			t.Fatalf("rule payee on %q", x.Line.Description)
		}
	}
	if !found {
		t.Fatal("line not found")
	}
	// A rule's payee condition sees the payee an alias proposes.
	if _, err := bookkeeping.CreateAlias(l.ctx, l.conn, bookkeeping.AliasInput{Pattern: "associacao exemplo de ensino",
		MatchType: bookkeeping.MatchEquals, PayeeID: payee.ID}); err != nil {
		t.Fatal(err)
	}
	other := l.tag("Outra")
	if err := bookkeeping.DeleteRule(l.ctx, l.conn, id); err != nil {
		t.Fatal(err)
	}
	l.rule(bookkeeping.RuleInput{Conditions: categorize.Conditions{PayeeID: payee.ID}, Actions: categorize.Actions{TagIDs: []int64{other}}})
	p = l.plan(l.checking, sample(t, "nubank-account.ofx"))
	for _, x := range p.Lines {
		if strings.Contains(x.Line.Description, "ENSINO") && !reflect.DeepEqual(x.Rules.TagIDs, []int64{other}) {
			t.Fatalf("payee condition: %+v", x.Rules)
		}
	}
}

// Tags given at import are written on the counterpart split and recorded on the line, so the undo
// counts only tag changes made afterwards (the compatibility note from M2-S5/S6).
func TestCommitWritesTagsAndUndoIgnoresThem(t *testing.T) {
	l := newLedger(t)
	transport := l.tag("Transporte")
	other := l.tag("Outra")
	recurring := l.tag("Recorrente")
	l.rule(bookkeeping.RuleInput{Name: "Pedágio", Conditions: contains("pedagio"),
		Actions: categorize.Actions{TagIDs: []int64{transport, recurring}}})

	p := l.plan(l.checking, sample(t, "nubank-account.ofx"))
	choices := proposedTags(p)
	if len(choices) != 3 {
		t.Fatalf("choices = %v", choices)
	}
	c0 := l.counter()
	r, err := importers.Commit(l.ctx, l.conn, p, nil, importers.WithTags(choices))
	if err != nil {
		t.Fatal(err)
	}
	if l.counter() != c0+1 {
		t.Error("change counter not bumped once")
	}
	var tagged []int64
	want := []int64{transport, recurring}
	sort.Slice(want, func(i, j int) bool { return want[i] < want[j] })
	for i, x := range p.Lines {
		id := r.TransactionIDs[i]
		got := l.splitTags(id)
		if _, ok := choices[x.Index]; ok {
			if !reflect.DeepEqual(got, want) {
				t.Errorf("line %d tags %v", i, got)
			}
			tagged = append(tagged, id)
		} else if len(got) != 0 {
			t.Errorf("untagged line %d got %v", i, got)
		}
	}
	if n := l.count(`SELECT COUNT(*) FROM import_line_tags`); n != 6 {
		t.Errorf("import_line_tags = %d", n)
	}

	prev, err := bookkeeping.PreviewUndo(l.ctx, l.conn, r.BatchID)
	if err != nil || prev.Retagged != 0 || prev.NeedsConfirmation() {
		t.Fatalf("preview = %+v %v", prev, err)
	}
	// Changing the tags of one and removing the tags of another are tag changes.
	l.retag(other, tagged[0])
	if _, err := bookkeeping.BatchUpdate(l.ctx, l.conn, []int64{tagged[1]}, bookkeeping.BatchChanges{
		RemoveTagIDs: []int64{transport, recurring}}); err != nil {
		t.Fatal(err)
	}
	// Tagging a line the import left without tags is one too.
	var bare int64
	for _, id := range r.TransactionIDs {
		if len(l.splitTags(id)) == 0 && id != tagged[1] {
			bare = id
			break
		}
	}
	l.retag(other, bare)
	if prev, _ = bookkeeping.PreviewUndo(l.ctx, l.conn, r.BatchID); prev.Retagged != 3 {
		t.Fatalf("retagged = %d, want 3", prev.Retagged)
	}
	if _, err := bookkeeping.UndoImport(l.ctx, l.conn, r.BatchID, true); err != nil {
		t.Fatal(err)
	}
}

func TestCommitRefusesInvalidTags(t *testing.T) {
	l := newLedger(t)
	a := l.tag("A")
	b := l.childTag(a, "B")
	sib := l.childTag(a, "C")
	p := l.plan(l.checking, sample(t, "nubank-account.ofx"))
	for name, c := range map[string]struct {
		choices importers.TagChoices
		code    error
	}{
		"parent and child": {importers.TagChoices{0: {a, b}}, bookkeeping.ErrTagSameTree},
		"siblings":         {importers.TagChoices{1: {b, sib}}, bookkeeping.ErrTagSameTree},
		"missing tag":      {importers.TagChoices{0: {9999}}, bookkeeping.ErrTagNotFound},
		"bad line":         {importers.TagChoices{99: {a}}, importers.ErrInvalidDecision},
	} {
		_, err := importers.Commit(l.ctx, l.conn, p, nil, importers.WithTags(c.choices))
		if !errors.Is(err, c.code) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if l.count(`SELECT COUNT(*) FROM import_batches`) != 0 || l.count(`SELECT COUNT(*) FROM transactions`) != 0 {
		t.Error("a refused commit wrote")
	}
}
