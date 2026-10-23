package bookkeeping

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"financeplus/internal/categorize"
	"financeplus/internal/db"
	"financeplus/internal/errs"
)

func amtPtr(n int64) *int64 { return &n }

func descRule(name, text string, a categorize.Actions) RuleInput {
	return RuleInput{Name: name, Enabled: true,
		Conditions: categorize.Conditions{DescriptionOp: categorize.OpContains, Description: text}, Actions: a}
}

func ruleIDs(t *testing.T, f *batchFixture) []int64 {
	t.Helper()
	all, err := ListRules(context.Background(), f.conn)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]int64, len(all))
	for i, r := range all {
		out[i] = r.ID
		if r.Priority != i+1 {
			t.Fatalf("priorities not dense: %+v", all)
		}
	}
	return out
}

func TestRuleValidation(t *testing.T) {
	ctx := context.Background()
	f := newBatchFixture(t)
	payee := f.mustPayee(t, "Padaria")
	cat := categorize.Actions{TagIDs: []int64{f.groceries}}
	cases := []struct {
		name string
		in   RuleInput
		want *errs.Error
	}{
		{"empty name", RuleInput{Name: "  ", Conditions: categorize.Conditions{Direction: categorize.DirOut}, Actions: cat}, ErrRuleNameEmpty},
		{"long name", RuleInput{Name: strings.Repeat("a", 81), Conditions: categorize.Conditions{Direction: categorize.DirOut}, Actions: cat}, ErrRuleNameTooLong},
		{"no conditions", RuleInput{Name: "x", Actions: cat}, ErrRuleNoConditions},
		{"no actions", descRule("x", "pao", categorize.Actions{}), ErrRuleNoActions},
		{"bad op", RuleInput{Name: "x", Conditions: categorize.Conditions{DescriptionOp: "like", Description: "a"}, Actions: cat}, ErrRuleDescriptionOp},
		{"empty text", descRule("x", "   ", cat), ErrRuleDescriptionEmpty},
		{"min above max", RuleInput{Name: "x", Conditions: categorize.Conditions{AmountMin: amtPtr(10), AmountMax: amtPtr(5)}, Actions: cat}, ErrRuleAmountRange},
		{"negative", RuleInput{Name: "x", Conditions: categorize.Conditions{AmountMin: amtPtr(-1)}, Actions: cat}, ErrRuleAmountRange},
		{"direction", RuleInput{Name: "x", Conditions: categorize.Conditions{Direction: "up"}, Actions: cat}, ErrRuleDirection},
		{"missing account", RuleInput{Name: "x", Conditions: categorize.Conditions{AccountID: 9999}, Actions: cat}, ErrRuleAccount},
		{"not a real account", RuleInput{Name: "x", Conditions: categorize.Conditions{AccountID: f.foodAcc}, Actions: cat}, ErrRuleAccount},
		{"missing payee", RuleInput{Name: "x", Conditions: categorize.Conditions{PayeeID: 9999}, Actions: cat}, ErrRulePayee},
		{"missing payee action", descRule("x", "pao", categorize.Actions{PayeeID: 9999}), ErrRulePayee},
		{"missing tag", descRule("x", "pao", categorize.Actions{TagIDs: []int64{9999}}), ErrRuleTag},
		{"siblings of one tree", descRule("x", "pao", categorize.Actions{TagIDs: []int64{f.alice, f.bob}}), ErrRuleTagSameTree},
		{"parent and child", descRule("x", "pao", categorize.Actions{TagIDs: []int64{f.work, f.groceries, f.food}}), ErrRuleTagSameTree},
		{"continue with only a payee", RuleInput{Name: "x", Continue: true, Conditions: categorize.Conditions{Direction: categorize.DirOut}, Actions: categorize.Actions{PayeeID: payee}}, ErrRuleContinue},
		{"continue with a payee", RuleInput{Name: "x", Continue: true, Conditions: categorize.Conditions{Direction: categorize.DirOut}, Actions: categorize.Actions{TagIDs: []int64{f.work}, PayeeID: payee}}, ErrRuleContinue},
	}
	for _, c := range cases {
		if _, err := CreateRule(ctx, f.conn, c.in); !errors.Is(err, c.want) {
			t.Errorf("%s: err = %v, want %s", c.name, err, c.want.Code)
		}
	}
	if f.count(t, "categorization_rules") != 0 {
		t.Fatal("a refused rule was stored")
	}

	// A sound rule is normalized and stored.
	r, err := CreateRule(ctx, f.conn, RuleInput{Name: "  Padaria   do bairro ", Enabled: true, Continue: true,
		Conditions: categorize.Conditions{DescriptionOp: categorize.OpContains, Description: "  pão  quente ",
			PayeeID: payee, AmountMin: amtPtr(100), AmountMax: amtPtr(5000), Direction: categorize.DirOut, AccountID: f.nubank},
		Actions: categorize.Actions{TagIDs: []int64{f.work, f.trip, f.work}}})
	if err != nil {
		t.Fatal(err)
	}
	if r.Name != "Padaria do bairro" || r.Conditions.Description != "pão quente" || !reflect.DeepEqual(r.Actions.TagIDs, []int64{f.work, f.trip}) ||
		r.PayeeName != "Padaria" || len(r.Problems) != 0 || r.Priority != 1 || !r.Continue {
		t.Fatalf("rule = %+v", r)
	}
	// A continue rule may add any tags, of any tree (a parent tag included).
	if _, err := CreateRule(ctx, f.conn, RuleInput{Name: "c", Enabled: true, Continue: true,
		Conditions: categorize.Conditions{Direction: categorize.DirOut}, Actions: categorize.Actions{TagIDs: []int64{f.groceries, f.alice}}}); err != nil {
		t.Errorf("continue with tags: %v", err)
	}
	wantCode(t, errOf(UpdateRule(ctx, f.conn, 9999, descRule("x", "a", cat))), ErrRuleNotFound)
}

func TestRuleOrderingDuplicateAndDelete(t *testing.T) {
	ctx := context.Background()
	f := newBatchFixture(t)
	cat := categorize.Actions{TagIDs: []int64{f.groceries}}
	a, _ := CreateRule(ctx, f.conn, descRule("A", "a", cat))
	b, _ := CreateRule(ctx, f.conn, descRule("B", "b", cat))
	c, _ := CreateRule(ctx, f.conn, descRule("C", "c", cat))
	if got := ruleIDs(t, f); !reflect.DeepEqual(got, []int64{a.ID, b.ID, c.ID}) {
		t.Fatalf("order = %v", got)
	}
	c0 := f.counter(t)
	if err := MoveRule(ctx, f.conn, c.ID, 0); err != nil {
		t.Fatal(err)
	}
	if f.counter(t) != c0+1 {
		t.Error("move did not bump the change counter once")
	}
	if got := ruleIDs(t, f); !reflect.DeepEqual(got, []int64{c.ID, a.ID, b.ID}) {
		t.Fatalf("after move = %v", got)
	}
	if err := MoveRule(ctx, f.conn, c.ID, 2); err != nil {
		t.Fatal(err)
	}
	if got := ruleIDs(t, f); !reflect.DeepEqual(got, []int64{a.ID, b.ID, c.ID}) {
		t.Fatalf("after move down = %v", got)
	}
	wantCode(t, MoveRule(ctx, f.conn, a.ID, 3), ErrRuleMove)
	wantCode(t, MoveRule(ctx, f.conn, a.ID, -1), ErrRuleMove)

	// Duplicate goes right after the original, with the same conditions and actions.
	if err := SetRuleEnabled(ctx, f.conn, a.ID, false); err != nil {
		t.Fatal(err)
	}
	d, err := DuplicateRule(ctx, f.conn, a.ID, "A (cópia)")
	if err != nil || d.Name != "A (cópia)" || d.Enabled || d.Conditions.Description != "a" || !reflect.DeepEqual(d.Actions.TagIDs, []int64{f.groceries}) {
		t.Fatalf("duplicate = %+v %v", d, err)
	}
	if got := ruleIDs(t, f); !reflect.DeepEqual(got, []int64{a.ID, d.ID, b.ID, c.ID}) {
		t.Fatalf("after duplicate = %v", got)
	}
	wantCode(t, errOf(DuplicateRule(ctx, f.conn, a.ID, " ")), ErrRuleNameEmpty)

	// Update keeps the place.
	if _, err := UpdateRule(ctx, f.conn, b.ID, descRule("B2", "bb", cat)); err != nil {
		t.Fatal(err)
	}
	if got := ruleIDs(t, f); !reflect.DeepEqual(got, []int64{a.ID, d.ID, b.ID, c.ID}) {
		t.Fatalf("after update = %v", got)
	}

	// Delete renumbers; past transactions keep the tags a rule gave them.
	if _, err := ApplyRules(ctx, f.conn, []int64{f.dinner}, nil); err != nil {
		t.Fatal(err)
	}
	if err := DeleteRule(ctx, f.conn, d.ID); err != nil {
		t.Fatal(err)
	}
	if got := ruleIDs(t, f); !reflect.DeepEqual(got, []int64{a.ID, b.ID, c.ID}) {
		t.Fatalf("after delete = %v", got)
	}
	wantCode(t, DeleteRule(ctx, f.conn, d.ID), ErrRuleNotFound)
	if n := f.count(t, "categorization_rule_tags"); n != 3 {
		t.Errorf("rule tags = %d, want the 3 of the remaining rules", n)
	}
	f.integrity(t)
}

// Deleting a tag, payee or account a rule names leaves the rule in the list, marked broken, and
// the evaluation skips it.
func TestRulesBreakWhenReferencesAreDeleted(t *testing.T) {
	ctx := context.Background()
	f := newBatchFixture(t)
	payee := f.mustPayee(t, "Someone")
	spare := f.tag(t, 0, "spare")
	acc := f.create(t, NewAccount{Name: "Spare bank", Kind: KindChecking, GroupName: "Banks"})
	byTag, _ := CreateRule(ctx, f.conn, descRule("tag", "dinner", categorize.Actions{TagIDs: []int64{spare}}))
	byPayee, _ := CreateRule(ctx, f.conn, RuleInput{Name: "payee", Enabled: true,
		Conditions: categorize.Conditions{PayeeID: payee}, Actions: categorize.Actions{TagIDs: []int64{f.groceries}}})
	byAccount, _ := CreateRule(ctx, f.conn, RuleInput{Name: "account", Enabled: true,
		Conditions: categorize.Conditions{AccountID: acc}, Actions: categorize.Actions{TagIDs: []int64{f.groceries}}})

	if err := DeleteTag(ctx, f.conn, spare, false); err != nil {
		t.Fatal(err)
	}
	if err := DeletePayee(ctx, f.conn, payee); err != nil {
		t.Fatal(err)
	}
	if err := DeleteAccount(ctx, f.conn, acc); err != nil {
		t.Fatal(err)
	}
	all, err := ListRules(ctx, f.conn)
	if err != nil || len(all) != 3 {
		t.Fatalf("rules = %+v %v", all, err)
	}
	want := map[int64][]string{
		byTag.ID: {categorize.ProblemTag}, byPayee.ID: {categorize.ProblemPayee}, byAccount.ID: {categorize.ProblemAccount},
	}
	for _, r := range all {
		if !reflect.DeepEqual(r.Problems, want[r.ID]) {
			t.Errorf("%s: problems %v", r.Name, r.Problems)
		}
	}
	book, err := LoadRuleBook(ctx, f.conn)
	if err != nil {
		t.Fatal(err)
	}
	if res := book.Evaluate(categorize.Line{Description: "Dinner", Amount: -5000}); !res.Empty() {
		t.Fatalf("broken rule applied: %+v", res)
	}
	// A broken rule can still be updated into a sound one.
	if _, err := UpdateRule(ctx, f.conn, byTag.ID, descRule("tag", "dinner", categorize.Actions{TagIDs: []int64{f.work}})); err != nil {
		t.Fatal(err)
	}
}

func TestPreviewRule(t *testing.T) {
	ctx := context.Background()
	f := newBatchFixture(t)
	p, err := PreviewRule(ctx, f.conn, categorize.Conditions{Direction: categorize.DirOut}, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Lunch, dinner and bus: the transfer has no Income/Expenses part, the forecast is not posted.
	if p.Count != 3 || len(p.Recent) != 3 || p.Recent[0].TransactionID != f.bus || p.Recent[0].Amount != -450 || p.Recent[0].AccountID != f.nubank {
		t.Fatalf("preview = %+v", p)
	}
	p, _ = PreviewRule(ctx, f.conn, categorize.Conditions{DescriptionOp: categorize.OpEquals, Description: "SALÁRY"}, nil)
	if p.Count != 1 || p.Recent[0].TransactionID != f.salary || p.Recent[0].Amount != 100000 {
		t.Fatalf("equals folds case and accents = %+v", p)
	}
	texts := func(d string) []string { return []string{"x" + d} }
	p, _ = PreviewRule(ctx, f.conn, categorize.Conditions{DescriptionOp: categorize.OpStartsWith, Description: "xsal"}, texts)
	if p.Count != 1 || p.Recent[0].TransactionID != f.salary {
		t.Fatalf("texts = %+v", p)
	}
	if p, _ = PreviewRule(ctx, f.conn, categorize.Conditions{}, nil); p.Count != 0 || p.Recent == nil {
		t.Fatalf("empty = %+v", p)
	}
	// At most ten are listed, the count covers all.
	for i := 0; i < 12; i++ {
		f.spendTo(t, 100, "2026-09-01", "Coffee", nil)
	}
	if p, _ = PreviewRule(ctx, f.conn, categorize.Conditions{DescriptionOp: categorize.OpContains, Description: "coffee"}, nil); p.Count != 12 || len(p.Recent) != RulePreviewSize {
		t.Fatalf("limit = %d %d", p.Count, len(p.Recent))
	}
}

func TestApplyRulesToUntagged(t *testing.T) {
	ctx := context.Background()
	f := newBatchFixture(t)
	payee := f.mustPayee(t, "Bakery")
	other := f.mustPayee(t, "Bus company")
	if err := db.SetTransactionPayee(ctx, f.conn, f.bus, &other); err != nil {
		t.Fatal(err)
	}
	// The continue rule gives alice (tree "Who") first; the dinner rule's bob is of the same tree,
	// so it is dropped: the earlier tag wins.
	cont, _ := CreateRule(ctx, f.conn, RuleInput{Name: "out", Enabled: true, Continue: true,
		Conditions: categorize.Conditions{Direction: categorize.DirOut}, Actions: categorize.Actions{TagIDs: []int64{f.work, f.alice}}})
	meal, _ := CreateRule(ctx, f.conn, RuleInput{Name: "meals", Enabled: true,
		Conditions: categorize.Conditions{DescriptionOp: categorize.OpContains, Description: "LUNCH"},
		Actions:    categorize.Actions{TagIDs: []int64{f.food}, PayeeID: payee}})
	dinner, _ := CreateRule(ctx, f.conn, RuleInput{Name: "dinner", Enabled: true,
		Conditions: categorize.Conditions{DescriptionOp: categorize.OpContains, Description: "dinner"},
		Actions:    categorize.Actions{TagIDs: []int64{f.food, f.bob}, PayeeID: payee}})
	bus, _ := CreateRule(ctx, f.conn, RuleInput{Name: "bus", Enabled: true,
		Conditions: categorize.Conditions{DescriptionOp: categorize.OpEquals, Description: "bus"},
		Actions:    categorize.Actions{TagIDs: []int64{f.home}, PayeeID: payee}})
	_ = meal

	p, err := PreviewApplyRules(ctx, f.conn, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Lunch is tagged already: left out. Salary matches nothing. Dinner and bus change.
	if p.Total != 2 || p.Untagged != 3 || !reflect.DeepEqual(p.TransactionIDs, []int64{f.bus, f.dinner}) {
		t.Fatalf("preview = %+v", p)
	}
	byTx := map[int64]RuleApplication{}
	for _, it := range p.Items {
		byTx[it.TransactionID] = it
	}
	if d := byTx[f.dinner]; !reflect.DeepEqual(d.TagIDs, []int64{f.work, f.alice, f.food}) || d.PayeeID != payee ||
		!reflect.DeepEqual(d.RuleIDs, []int64{cont.ID, dinner.ID}) {
		t.Errorf("dinner = %+v", d)
	}
	if b := byTx[f.bus]; !reflect.DeepEqual(b.TagIDs, []int64{f.work, f.alice, f.home}) || b.PayeeID != 0 ||
		!reflect.DeepEqual(b.RuleIDs, []int64{cont.ID, bus.ID}) {
		t.Errorf("bus (has a payee) = %+v", b)
	}

	c0 := f.counter(t)
	n, err := ApplyRules(ctx, f.conn, p.TransactionIDs, nil)
	if err != nil || n != 2 {
		t.Fatalf("apply = %d %v", n, err)
	}
	if f.counter(t) != c0+1 {
		t.Error("apply did not bump the counter once")
	}
	if got := f.tagsOf(t, f.dinner); !reflect.DeepEqual(got, sortedIDs(f.food, f.work, f.alice)) {
		t.Errorf("dinner tags %v", got)
	}
	if got := f.tagsOf(t, f.bus); !reflect.DeepEqual(got, sortedIDs(f.home, f.work, f.alice)) {
		t.Errorf("bus tags %v", got)
	}
	if f.payeeID(t, f.dinner) != payee || f.payeeID(t, f.bus) != other {
		t.Error("payees")
	}
	// Running it again finds nothing: they are tagged now.
	if p, _ = PreviewApplyRules(ctx, f.conn, nil); p.Total != 0 {
		t.Fatalf("again = %+v", p)
	}
	if n, err := ApplyRules(ctx, f.conn, []int64{f.dinner, f.lunch}, nil); err != nil || n != 0 {
		t.Fatalf("stale apply = %d %v", n, err)
	}
	wantCode(t, errOf(ApplyRules(ctx, f.conn, nil, nil)), ErrBatchEmpty)
	f.integrity(t)
}
