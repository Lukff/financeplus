package categorize

import (
	"reflect"
	"testing"
)

func transfer(id int64, prio int, c Conditions, account int64) Rule {
	return rule(id, prio, c, Actions{CounterpartID: account})
}

func TestEvaluateTransferRules(t *testing.T) {
	withCounterparts := refs
	withCounterparts.Counterparts = map[int64]bool{500: true, 501: true}
	cont := rule(1, 1, contains("pix"), tags(30))
	cont.Continue = true
	rules := []Rule{
		cont,
		transfer(2, 2, contains("pix"), 501),
		rule(3, 3, contains("pix"), Actions{TagIDs: []int64{1}, PayeeID: 100}),
	}
	l := Line{Description: "PIX ENVIADO", Amount: -100, AccountID: 500}

	got := Evaluate(rules, withCounterparts, l)
	want := Result{CounterpartID: 501, CounterpartRuleID: 2, RuleIDs: []int64{2}}
	if !reflect.DeepEqual(got, want) || got.Empty() {
		t.Errorf("the winning transfer rule carries only the account: %+v", got)
	}

	// A line of the rule's own account skips it and goes on to the next rules.
	same := l
	same.AccountID = 501
	got = Evaluate(rules, withCounterparts, same)
	if got.CounterpartID != 0 || !reflect.DeepEqual(got.TagIDs, []int64{30, 1}) || got.PayeeID != 100 {
		t.Errorf("own account: %+v", got)
	}

	got = Evaluate(WithoutTransfers(rules), withCounterparts, l)
	if got.CounterpartID != 0 || !reflect.DeepEqual(got.TagIDs, []int64{30, 1}) || !reflect.DeepEqual(got.RuleIDs, []int64{1, 3}) {
		t.Errorf("without transfers: %+v", got)
	}

	// A stopping rule before it wins as usual.
	first := []Rule{rule(4, 1, contains("pix"), tags(1)), transfer(2, 2, contains("pix"), 501)}
	if got = Evaluate(first, withCounterparts, l); got.CounterpartID != 0 || !reflect.DeepEqual(got.TagIDs, []int64{1}) {
		t.Errorf("earlier rule: %+v", got)
	}

	// An account that takes no transfer (deleted, closed, a group) breaks the rule.
	gone := withCounterparts
	gone.Counterparts = map[int64]bool{500: true}
	if p := rules[1].Problems(gone); !reflect.DeepEqual(p, []string{ProblemCounterpart}) {
		t.Errorf("problems: %v", p)
	}
	if got = Evaluate(rules, gone, l); got.CounterpartID != 0 || len(got.TagIDs) != 2 {
		t.Errorf("broken transfer rule is skipped: %+v", got)
	}

	if MayContinue(Actions{CounterpartID: 501}, withCounterparts) ||
		MayContinue(Actions{TagIDs: []int64{1}, CounterpartID: 501}, withCounterparts) {
		t.Error("a transfer rule may not continue")
	}
	if (Actions{CounterpartID: 501}).Empty() {
		t.Error("the account is an action")
	}
}
