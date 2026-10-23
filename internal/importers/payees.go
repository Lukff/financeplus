package importers

import (
	"context"
	"sort"
	"strings"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/db"
	"financeplus/internal/textfold"
)

// PayeeSource says where a line's proposed payee came from.
type PayeeSource string

const (
	// PayeeNone: nothing to propose (the line names no merchant or person).
	PayeeNone PayeeSource = ""
	// PayeeFromAlias: an alias the user (or an earlier import) saved matches the line.
	PayeeFromAlias PayeeSource = "alias"
	// PayeeExisting: no alias matched, but a payee already has the cleaned name.
	PayeeExisting PayeeSource = "existing"
	// PayeeNew: no payee has the cleaned name; the proposal creates one when the import is confirmed.
	PayeeNew PayeeSource = "new"
	// PayeeFromRule: a categorization rule sets the payee (it wins over aliases and names).
	PayeeFromRule PayeeSource = "rule"
)

// PayeeProposal is the payee Plan suggests for a statement line. The user may change it, pick any
// existing payee or leave it empty before confirming.
type PayeeProposal struct {
	Source PayeeSource
	// PayeeID is the existing payee (alias or same name); 0 for a new one.
	PayeeID int64
	// Name is the existing payee's name or the name a new payee would get.
	Name string
	// AliasID is the alias that matched, 0 otherwise.
	AliasID int64
	// RuleID is the rule that set the payee (PayeeFromRule), 0 otherwise.
	RuleID int64
	// AliasPattern is the pattern "remember for next imports" would save for this line (an equals
	// alias on the cleaned name, in MatchKey form); empty when there is no name to remember.
	AliasPattern string
	// Cleaned is the reading of the raw description the proposal came from.
	Cleaned Cleaned
}

// aliasRank orders match types by how specific they are: the whole text, then a prefix, then a
// fragment.
func aliasRank(matchType string) int {
	switch matchType {
	case db.AliasEquals:
		return 3
	case db.AliasStartsWith:
		return 2
	case db.AliasContains:
		return 1
	}
	return 0
}

func aliasMatches(a db.PayeeAlias, key string) bool {
	switch a.MatchType {
	case db.AliasEquals:
		return key == a.Pattern
	case db.AliasStartsWith:
		return strings.HasPrefix(key, a.Pattern)
	case db.AliasContains:
		return strings.Contains(key, a.Pattern)
	}
	return false
}

// ResolveAlias picks the alias that applies to a line from those that match any of its keys (the
// MatchKey of the raw description and of the cleaned name). When several match the order is
// deterministic: the most specific match type first (equals, then starts_with, then contains),
// then the longer pattern, then the older alias (lower id).
func ResolveAlias(aliases []db.PayeeAlias, keys ...string) (db.PayeeAlias, bool) {
	var matched []db.PayeeAlias
	for _, a := range aliases {
		for _, k := range keys {
			if k != "" && aliasMatches(a, k) {
				matched = append(matched, a)
				break
			}
		}
	}
	if len(matched) == 0 {
		return db.PayeeAlias{}, false
	}
	sort.SliceStable(matched, func(i, j int) bool {
		a, b := matched[i], matched[j]
		if ra, rb := aliasRank(a.MatchType), aliasRank(b.MatchType); ra != rb {
			return ra > rb
		}
		if len(a.Pattern) != len(b.Pattern) {
			return len(a.Pattern) > len(b.Pattern)
		}
		return a.ID < b.ID
	})
	return matched[0], true
}

// payeeBook is what proposals read: the aliases and the payees of the ledger.
type payeeBook struct {
	aliases []db.PayeeAlias
	byID    map[int64]db.PayeeUsage
	byFold  map[string]db.PayeeUsage
}

func loadPayeeBook(ctx context.Context, q db.Querier) (payeeBook, error) {
	aliases, err := db.ListPayeeAliases(ctx, q)
	if err != nil {
		return payeeBook{}, err
	}
	payees, err := db.ListPayees(ctx, q)
	if err != nil {
		return payeeBook{}, err
	}
	b := payeeBook{aliases: aliases, byID: map[int64]db.PayeeUsage{}, byFold: map[string]db.PayeeUsage{}}
	for _, p := range payees {
		b.byID[p.ID] = p
		if _, taken := b.byFold[textfold.Fold(p.Name)]; !taken {
			b.byFold[textfold.Fold(p.Name)] = p
		}
	}
	return b, nil
}

// propose suggests a payee for a raw description: first an alias, otherwise the cleaned name (an
// existing payee with that name, or a new one), otherwise nothing.
func (b payeeBook) propose(description string) PayeeProposal {
	cleaned := CleanDescription(description)
	p := PayeeProposal{Cleaned: cleaned}
	nameKey := ""
	if cleaned.Name != "" {
		nameKey = bookkeeping.MatchKey(cleaned.Name)
		p.AliasPattern = nameKey
	}
	if a, ok := ResolveAlias(b.aliases, bookkeeping.MatchKey(description), nameKey); ok {
		if payee, found := b.byID[a.PayeeID]; found {
			p.Source, p.PayeeID, p.Name, p.AliasID = PayeeFromAlias, payee.ID, payee.Name, a.ID
			return p
		}
	}
	if cleaned.Name == "" {
		return p
	}
	if payee, found := b.byFold[textfold.Fold(cleaned.Name)]; found {
		p.Source, p.PayeeID, p.Name = PayeeExisting, payee.ID, payee.Name
		return p
	}
	p.Source, p.Name = PayeeNew, cleaned.Name
	return p
}
