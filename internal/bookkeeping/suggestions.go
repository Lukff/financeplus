package bookkeeping

import (
	"context"

	"financeplus/internal/categorize"
	"financeplus/internal/db"
)

// Categorizer is what proposing tags for a line needs: the rules and the tagged history (M2-S8).
// Rules come first; the history only suggests a tag when no rule gives one.
type Categorizer struct {
	Rules     RuleBook
	Suggester *categorize.Suggester
}

// LoadCategorizer reads the rules, the references they may name and the tagged history. texts
// gives the cleaned name of a description (see Texts), so the history is read like the lines.
func LoadCategorizer(ctx context.Context, q db.Querier, texts Texts) (Categorizer, error) {
	rules, err := LoadRuleBook(ctx, q)
	if err != nil {
		return Categorizer{}, err
	}
	rows, err := db.ListTagHistory(ctx, q)
	if err != nil {
		return Categorizer{}, err
	}
	read := map[string]string{} // descriptions repeat a lot: clean each one once
	var history []categorize.HistoryEntry
	lastSplit := int64(0)
	for _, r := range rows {
		if r.SplitID == lastSplit { // the rows of one split are adjacent
			h := &history[len(history)-1]
			h.TagIDs = append(h.TagIDs, r.TagID)
			continue
		}
		lastSplit = r.SplitID
		text, ok := read[r.Description]
		if !ok {
			l := categorize.Line{Description: r.Description}
			if texts != nil {
				l.Texts = texts(r.Description)
			}
			text = categorize.SuggestionText(l)
			read[r.Description] = text
		}
		history = append(history, categorize.HistoryEntry{Description: text, PayeeID: r.PayeeID, TagIDs: []int64{r.TagID}})
	}
	return Categorizer{Rules: rules, Suggester: categorize.NewSuggester(history, rules.Refs)}, nil
}

// Categorize runs the rules over the line and suggests its most likely tag.
func (c Categorizer) Categorize(l categorize.Line) (categorize.Result, categorize.Suggestion) {
	res := c.Rules.Evaluate(l)
	return res, c.Suggester.Suggest(res, l)
}
