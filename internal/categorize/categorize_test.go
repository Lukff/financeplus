package categorize

import (
	"math/rand"
	"reflect"
	"testing"
)

// Tag ids of the test ledger, by tree (root id): 1 with its children 2 and 3; 10 with 11; 20 with
// 21; 30 alone.
var refs = Refs{
	Tags: map[int64]TagFact{
		1: {RootID: 1}, 2: {RootID: 1}, 3: {RootID: 1},
		10: {RootID: 10}, 11: {RootID: 10},
		20: {RootID: 20}, 21: {RootID: 20},
		30: {RootID: 30},
	},
	Payees:   map[int64]bool{100: true, 101: true},
	Accounts: map[int64]bool{500: true, 501: true},
}

func amt(n int64) *int64 { return &n }

func rule(id int64, prio int, c Conditions, a Actions) Rule {
	return Rule{ID: id, Name: "r", Priority: prio, Enabled: true, Conditions: c, Actions: a}
}

func tags(ids ...int64) Actions { return Actions{TagIDs: ids} }

func contains(s string) Conditions { return Conditions{DescriptionOp: OpContains, Description: s} }

func TestMatches(t *testing.T) {
	out := Line{Description: "Compra no débito - CAFÉ DO PONTO", Texts: []string{"Café do Ponto"}, Amount: -1250, AccountID: 500, PayeeID: 100}
	in := Line{Description: "Transferência recebida", Amount: 50000, AccountID: 501}
	cases := []struct {
		name string
		c    Conditions
		l    Line
		want bool
	}{
		{"no conditions never match", Conditions{}, out, false},
		{"contains folds accents", contains("cafe do"), out, true},
		{"contains folds case", contains("PONTO"), out, true},
		{"contains misses", contains("padaria"), out, false},
		{"equals on the raw description", Conditions{DescriptionOp: OpEquals, Description: "compra no debito - cafe do ponto"}, out, true},
		{"equals on the cleaned name", Conditions{DescriptionOp: OpEquals, Description: "Cafe  do Ponto"}, out, true},
		{"equals is whole text", Conditions{DescriptionOp: OpEquals, Description: "cafe"}, out, false},
		{"starts_with raw", Conditions{DescriptionOp: OpStartsWith, Description: "compra no"}, out, true},
		{"starts_with cleaned", Conditions{DescriptionOp: OpStartsWith, Description: "café"}, out, true},
		{"starts_with misses", Conditions{DescriptionOp: OpStartsWith, Description: "ponto"}, out, false},
		{"Cafe matches Café", contains("Cafe"), Line{Description: "Café", Amount: -1}, true},
		{"Café matches Cafe", contains("Café"), Line{Description: "CAFE", Amount: -1}, true},
		{"payee", Conditions{PayeeID: 100}, out, true},
		{"other payee", Conditions{PayeeID: 101}, out, false},
		{"min inclusive on the absolute amount", Conditions{AmountMin: amt(1250)}, out, true},
		{"below min", Conditions{AmountMin: amt(1251)}, out, false},
		{"max inclusive", Conditions{AmountMax: amt(1250)}, out, true},
		{"above max", Conditions{AmountMax: amt(1249)}, out, false},
		{"range", Conditions{AmountMin: amt(1000), AmountMax: amt(2000)}, out, true},
		{"range on income", Conditions{AmountMin: amt(1000), AmountMax: amt(2000)}, in, false},
		{"direction out", Conditions{Direction: DirOut}, out, true},
		{"direction out on income", Conditions{Direction: DirOut}, in, false},
		{"direction in", Conditions{Direction: DirIn}, in, true},
		{"direction in on expense", Conditions{Direction: DirIn}, out, false},
		{"zero amount has no direction", Conditions{Direction: DirIn}, Line{Amount: 0}, false},
		{"account", Conditions{AccountID: 500}, out, true},
		{"other account", Conditions{AccountID: 501}, out, false},
		{"all hold", Conditions{DescriptionOp: OpContains, Description: "ponto", Direction: DirOut, AccountID: 500, AmountMax: amt(5000)}, out, true},
		{"one fails", Conditions{DescriptionOp: OpContains, Description: "ponto", Direction: DirIn}, out, false},
	}
	for _, c := range cases {
		if got := Matches(c.c, c.l); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestEvaluatePriorityAndFirstMatch(t *testing.T) {
	l := Line{Description: "UBER TRIP", Amount: -2000, AccountID: 500}
	rules := []Rule{
		rule(1, 2, contains("uber"), tags(2)),
		rule(2, 1, contains("trip"), Actions{TagIDs: []int64{1}, PayeeID: 100}),
		rule(3, 3, contains("uber"), tags(3, 10)),
	}
	got := Evaluate(rules, refs, l)
	want := Result{TagIDs: []int64{1}, TagRuleIDs: []int64{2}, PayeeID: 100, PayeeRuleID: 2, RuleIDs: []int64{2}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}

	// Same priority: the lower id first.
	tie := []Rule{rule(9, 1, contains("uber"), tags(2)), rule(4, 1, contains("uber"), tags(3))}
	if got := Evaluate(tie, refs, l); !reflect.DeepEqual(got.TagIDs, []int64{3}) || got.TagRuleIDs[0] != 4 {
		t.Fatalf("tie: %+v", got)
	}

	// Disabled rules are skipped; nothing matching gives an empty result.
	off := rule(2, 1, contains("trip"), tags(1))
	off.Enabled = false
	if got := Evaluate([]Rule{off}, refs, l); !got.Empty() || len(got.RuleIDs) != 0 {
		t.Fatalf("disabled: %+v", got)
	}
}

func TestEvaluateManyTags(t *testing.T) {
	// One rule may give several tags of different trees; all of them come out, in order.
	l := Line{Description: "Hotel Praia", Amount: -50000}
	got := Evaluate([]Rule{rule(1, 1, contains("hotel"), tags(21, 2, 30))}, refs, l)
	if !reflect.DeepEqual(got.TagIDs, []int64{21, 2, 30}) || !reflect.DeepEqual(got.TagRuleIDs, []int64{1, 1, 1}) {
		t.Fatalf("got %+v", got)
	}
}

func TestEvaluateContinue(t *testing.T) {
	l := Line{Description: "iFood *Restaurante", Amount: -4500, AccountID: 500}
	c1 := rule(1, 1, contains("ifood"), tags(10))
	c1.Continue = true
	c2 := rule(2, 2, Conditions{Direction: DirOut}, tags(30))
	c2.Continue = true
	stop := rule(3, 3, contains("restaurante"), tags(2, 20))
	after := rule(4, 4, contains("ifood"), tags(3, 21))

	got := Evaluate([]Rule{after, stop, c2, c1}, refs, l)
	want := Result{
		TagIDs: []int64{10, 30, 2, 20}, TagRuleIDs: []int64{1, 2, 3, 3},
		RuleIDs: []int64{1, 2, 3},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}

	// Without continue the first match stops everything.
	c1.Continue = false
	if got := Evaluate([]Rule{after, stop, c2, c1}, refs, l); !reflect.DeepEqual(got.TagIDs, []int64{10}) {
		t.Fatalf("no continue: %+v", got)
	}
}

func TestEvaluateTreeConflicts(t *testing.T) {
	l := Line{Description: "mercado", Amount: -100}
	// A continue rule brings a tag of tree 10; a later rule brings another tag of the same tree (and
	// of tree 1): the earlier tag stays, the later one is dropped.
	first := rule(1, 1, contains("mercado"), tags(20, 10))
	first.Continue = true
	second := rule(2, 2, contains("mercado"), tags(1, 21, 11, 30))
	got := Evaluate([]Rule{first, second}, refs, l)
	if !reflect.DeepEqual(got.TagIDs, []int64{20, 10, 1, 30}) || !reflect.DeepEqual(got.TagRuleIDs, []int64{1, 1, 2, 2}) {
		t.Fatalf("got %+v", got)
	}
	// Inside one rule too (a rule saved before a tag moved into another tag's tree): the first tag
	// of the tree in the rule's order stays. Siblings conflict as well as parent and child.
	odd := rule(3, 1, contains("mercado"), tags(2, 3, 1))
	if got := Evaluate([]Rule{odd}, refs, l); !reflect.DeepEqual(got.TagIDs, []int64{2}) {
		t.Fatalf("same tree in one rule: %+v", got)
	}
	// Two tags of one tree can never come out, whatever the order of the rules.
	for seed := int64(0); seed < 20; seed++ {
		rs := []Rule{first, second, odd, rule(4, 4, contains("merc"), tags(3))}
		for i := range rs {
			rs[i].Continue = true
		}
		rand.New(rand.NewSource(seed)).Shuffle(len(rs), func(i, j int) { rs[i], rs[j] = rs[j], rs[i] })
		res := Evaluate(rs, refs, l)
		seen := map[int64]bool{}
		for _, id := range res.TagIDs {
			root := refs.Tags[id].RootID
			if seen[root] {
				t.Fatalf("seed %d: two tags of tree %d in %+v", seed, root, res)
			}
			seen[root] = true
		}
	}
}

func TestBrokenRulesAreSkipped(t *testing.T) {
	l := Line{Description: "farmacia", Amount: -100, AccountID: 500, PayeeID: 100}
	cases := []struct {
		name    string
		r       Rule
		problem string
	}{
		{"deleted tag", rule(1, 1, contains("farm"), tags(99)), ProblemTag},
		{"one deleted tag among others", rule(1, 1, contains("farm"), tags(10, 98)), ProblemTag},
		{"deleted payee condition", rule(1, 1, Conditions{PayeeID: 77}, tags(1)), ProblemPayee},
		{"deleted payee action", rule(1, 1, contains("farm"), Actions{PayeeID: 77}), ProblemSetPayee},
		{"deleted account", rule(1, 1, Conditions{AccountID: 77}, tags(1)), ProblemAccount},
	}
	for _, c := range cases {
		if p := c.r.Problems(refs); len(p) != 1 || p[0] != c.problem {
			t.Errorf("%s: problems %v", c.name, p)
		}
		// The broken rule is skipped and the next one applies.
		next := rule(2, 2, contains("farm"), tags(2))
		got := Evaluate([]Rule{c.r, next}, refs, l)
		if !reflect.DeepEqual(got.TagIDs, []int64{2}) || !reflect.DeepEqual(got.RuleIDs, []int64{2}) {
			t.Errorf("%s: got %+v", c.name, got)
		}
	}
	if p := rule(1, 1, contains("x"), Actions{TagIDs: []int64{1, 10}, PayeeID: 100}).Problems(refs); len(p) != 0 {
		t.Fatalf("sound rule: %v", p)
	}
}

func TestMayContinue(t *testing.T) {
	cases := []struct {
		a    Actions
		want bool
	}{
		{tags(10, 30), true},
		{tags(1), true},
		{Actions{TagIDs: []int64{10}, PayeeID: 100}, false},
		{Actions{PayeeID: 100}, false},
		{Actions{}, false},
		{tags(99), false},
	}
	for i, c := range cases {
		if got := MayContinue(c.a, refs); got != c.want {
			t.Errorf("%d: got %v", i, got)
		}
	}
}

func TestEvaluateIsDeterministic(t *testing.T) {
	l := Line{Description: "Posto Shell", Amount: -15000, AccountID: 500}
	base := []Rule{
		rule(1, 3, contains("posto"), tags(1)),
		rule(2, 1, Conditions{AmountMin: amt(20000)}, tags(2)),
		rule(3, 2, contains("shell"), tags(3)),
	}
	want := Evaluate(base, refs, l)
	for seed := int64(0); seed < 10; seed++ {
		rs := append([]Rule(nil), base...)
		rand.New(rand.NewSource(seed)).Shuffle(len(rs), func(i, j int) { rs[i], rs[j] = rs[j], rs[i] })
		if got := Evaluate(rs, refs, l); !reflect.DeepEqual(got, want) {
			t.Fatalf("seed %d: %+v vs %+v", seed, got, want)
		}
	}
	if !reflect.DeepEqual(want.TagIDs, []int64{3}) {
		t.Fatalf("got %+v", want)
	}
}

func TestMatchesMultiCurrency(t *testing.T) {
	qty := int64(-10000) // -$100.00 in USD account
	known := Line{Description: "HOTEL", Amount: -55000, Quantity: &qty, AccountID: 500}
	unknown := Line{Description: "HOTEL", Amount: 0, Quantity: &qty, MainAmountUnknown: true, AccountID: 500}

	cases := []struct {
		name string
		c    Conditions
		l    Line
		want bool
	}{
		{"unscoped min/max compares main amount (matches)", Conditions{AmountMin: amt(50000), AmountMax: amt(60000)}, known, true},
		{"unscoped min/max compares main amount (misses quantity range)", Conditions{AmountMin: amt(5000), AmountMax: amt(15000)}, known, false},
		{"account-scoped min/max compares quantity (matches)", Conditions{AccountID: 500, AmountMin: amt(5000), AmountMax: amt(15000)}, known, true},
		{"account-scoped min/max compares quantity (misses main range)", Conditions{AccountID: 500, AmountMin: amt(50000)}, known, false},
		{"unknown main amount never matches unscoped amount rule", Conditions{AmountMin: amt(1)}, unknown, false},
		{"unknown main amount still matches direction from quantity", Conditions{Direction: DirOut}, unknown, true},
		{"unknown main amount still matches account-scoped amount rule", Conditions{AccountID: 500, AmountMin: amt(10000), AmountMax: amt(10000)}, unknown, true},
	}
	for _, tc := range cases {
		if got := Matches(tc.c, tc.l); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}
