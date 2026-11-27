// Package categorize evaluates categorization rules against statement lines and existing
// transactions. It is pure Go: no database, no clock. Given the same rules, tag facts and line it
// always returns the same result.
//
// Semantics:
//   - Rules run in priority order (lower first, ties by id). Disabled and broken rules are skipped.
//   - All the conditions a rule sets must hold (AND); a rule without conditions never matches.
//   - The first matching rule wins and stops the evaluation, unless it is a "continue" rule: those
//     may only add tags (no payee), and let the later rules add more.
//   - A result never holds two tags of one tree (same root ancestor): when a tag of a tree that
//     already has one comes along (from a later rule, or later in the same rule), the earlier tag
//     stays and the later one is dropped.
//   - The payee is set by the first matching rule that sets one.
package categorize

import (
	"sort"
	"strings"

	"financeplus/internal/textfold"
)

type DescriptionOp string

const (
	OpContains   DescriptionOp = "contains"
	OpStartsWith DescriptionOp = "starts_with"
	OpEquals     DescriptionOp = "equals"
)

func (o DescriptionOp) Valid() bool {
	return o == OpContains || o == OpStartsWith || o == OpEquals
}

// Direction is which way the money goes, seen from the line's account.
type Direction string

const (
	DirAny Direction = ""
	DirIn  Direction = "in"  // positive line
	DirOut Direction = "out" // negative line
)

// Conditions are what a line must satisfy; zero values mean "no condition".
type Conditions struct {
	DescriptionOp DescriptionOp // empty for none
	Description   string
	PayeeID       int64
	// AmountMin and AmountMax bound the absolute amount in centavos, inclusive; nil is open.
	AmountMin, AmountMax *int64
	Direction            Direction
	AccountID            int64
}

func (c Conditions) Empty() bool {
	return c.DescriptionOp == "" && c.PayeeID == 0 && c.AmountMin == nil && c.AmountMax == nil &&
		c.Direction == DirAny && c.AccountID == 0
}

type Actions struct {
	// TagIDs are the tags the rule adds, in order (at most one per tree).
	TagIDs  []int64
	PayeeID int64
}

func (a Actions) Empty() bool {
	return len(a.TagIDs) == 0 && a.PayeeID == 0
}

type Rule struct {
	ID       int64
	Name     string
	Priority int
	Enabled  bool
	Continue bool
	Conditions
	Actions
}

type Line struct {
	// Description is the raw description; Texts are other readings of it (the cleaned merchant or
	// counterparty name). The description condition holds when it holds for any of them.
	Description string
	Texts       []string
	PayeeID     int64 // 0 for none
	// Amount is signed centavos in the ledger's main currency from the account's perspective.
	Amount int64
	// Quantity, when set, is signed minor units in the account's own currency. Rules scoped to an
	// account compare AmountMin/AmountMax against Quantity; unscoped rules compare against Amount.
	Quantity *int64
	// MainAmountUnknown is true when a foreign-currency statement line has no rate yet; unscoped
	// AmountMin/AmountMax rules do not match it.
	MainAmountUnknown bool
	AccountID         int64
}

// TagFact is what the evaluation needs to know about a tag: its tree (the root ancestor's id,
// the tag's own id when it is top-level).
type TagFact struct {
	RootID int64
}

// Refs is the ledger as the rules see it: which tags, payees and accounts exist. A rule naming
// something missing is broken.
type Refs struct {
	Tags     map[int64]TagFact
	Payees   map[int64]bool
	Accounts map[int64]bool
}

const (
	ProblemTag      = "tag_missing"
	ProblemPayee    = "payee_missing"     // the payee condition
	ProblemSetPayee = "set_payee_missing" // the payee action
	ProblemAccount  = "account_missing"
)

// Problems lists what is broken in the rule (deleted tag, payee or account), in a fixed order;
// empty when the rule is sound.
func (r Rule) Problems(refs Refs) []string {
	var out []string
	for _, id := range r.TagIDs {
		if _, ok := refs.Tags[id]; !ok {
			out = append(out, ProblemTag)
			break
		}
	}
	if r.Conditions.PayeeID != 0 && !refs.Payees[r.Conditions.PayeeID] {
		out = append(out, ProblemPayee)
	}
	if r.Actions.PayeeID != 0 && !refs.Payees[r.Actions.PayeeID] {
		out = append(out, ProblemSetPayee)
	}
	if r.AccountID != 0 && !refs.Accounts[r.AccountID] {
		out = append(out, ProblemAccount)
	}
	return out
}

func (r Rule) Broken(refs Refs) bool { return len(r.Problems(refs)) > 0 }

func Sort(rules []Rule) {
	sort.SliceStable(rules, func(i, j int) bool {
		if rules[i].Priority != rules[j].Priority {
			return rules[i].Priority < rules[j].Priority
		}
		return rules[i].ID < rules[j].ID
	})
}

// Matches reports whether the line satisfies every condition set. Text comparisons ignore case,
// accents and repeated spaces (pt-BR: "Cafe" matches "Café"). Conditions that are all empty never
// match.
func Matches(c Conditions, l Line) bool {
	if c.Empty() {
		return false
	}
	if c.DescriptionOp != "" && !matchesText(c.DescriptionOp, c.Description, l) {
		return false
	}
	if c.PayeeID != 0 && c.PayeeID != l.PayeeID {
		return false
	}
	if !matchesAmount(c, l) || !matchesDirection(c.Direction, l) {
		return false
	}
	if c.AccountID != 0 && c.AccountID != l.AccountID {
		return false
	}
	return true
}

func matchesAmount(c Conditions, l Line) bool {
	if c.AmountMin == nil && c.AmountMax == nil {
		return true
	}
	var cmp int64
	switch {
	case c.AccountID != 0 && l.Quantity != nil:
		cmp = *l.Quantity
	case l.MainAmountUnknown:
		return false
	default:
		cmp = l.Amount
	}
	if cmp < 0 {
		cmp = -cmp
	}
	return (c.AmountMin == nil || cmp >= *c.AmountMin) && (c.AmountMax == nil || cmp <= *c.AmountMax)
}

func matchesDirection(d Direction, l Line) bool {
	dirAmt := l.Amount
	if l.Quantity != nil {
		dirAmt = *l.Quantity
	}
	switch d {
	case DirIn:
		return dirAmt > 0
	case DirOut:
		return dirAmt < 0
	}
	return true
}

func matchesText(op DescriptionOp, value string, l Line) bool {
	want := textfold.Fold(value)
	if want == "" {
		return false
	}
	texts := append([]string{l.Description}, l.Texts...)
	for _, t := range texts {
		got := textfold.Fold(t)
		if got == "" {
			continue
		}
		switch op {
		case OpEquals:
			if got == want {
				return true
			}
		case OpStartsWith:
			if strings.HasPrefix(got, want) {
				return true
			}
		case OpContains:
			if strings.Contains(got, want) {
				return true
			}
		}
	}
	return false
}

// Result is what the rules give a line.
type Result struct {
	// TagIDs are the tags in the order they were added (at most one per tree); TagRuleIDs[i] is the
	// rule that added TagIDs[i].
	TagIDs     []int64
	TagRuleIDs []int64
	// PayeeID is the payee, 0 for none; PayeeRuleID the rule that set it.
	PayeeID     int64
	PayeeRuleID int64
	// RuleIDs are the rules that matched, in evaluation order.
	RuleIDs []int64
}

func (r Result) Empty() bool {
	return len(r.TagIDs) == 0 && r.PayeeID == 0
}

// Evaluate runs the rules over the line; rules need not be sorted.
func Evaluate(rules []Rule, refs Refs, l Line) Result {
	ordered := append([]Rule(nil), rules...)
	Sort(ordered)
	var res Result
	treeTaken := map[int64]bool{}
	for _, r := range ordered {
		if !r.Enabled || r.Broken(refs) || !Matches(r.Conditions, l) {
			continue
		}
		res.RuleIDs = append(res.RuleIDs, r.ID)
		for _, id := range r.TagIDs {
			root := refs.Tags[id].RootID
			if treeTaken[root] {
				continue
			}
			treeTaken[root] = true
			res.TagIDs = append(res.TagIDs, id)
			res.TagRuleIDs = append(res.TagRuleIDs, r.ID)
		}
		if r.Actions.PayeeID != 0 && res.PayeeID == 0 {
			res.PayeeID, res.PayeeRuleID = r.Actions.PayeeID, r.ID
		}
		if !r.Continue {
			break
		}
	}
	return res
}

// MayContinue reports whether actions qualify for a "continue" rule (existing tags only, no payee).
func MayContinue(a Actions, refs Refs) bool {
	if a.PayeeID != 0 || len(a.TagIDs) == 0 {
		return false
	}
	for _, id := range a.TagIDs {
		if _, ok := refs.Tags[id]; !ok {
			return false
		}
	}
	return true
}
