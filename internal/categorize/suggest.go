package categorize

import (
	"math"
	"sort"
	"strings"
	"unicode"

	"financeplus/internal/textfold"
)

// History suggestions (M2-S8, tags only since M2-S11). A line gets at most one suggested tag, the
// single most likely one, from the first of these sources that has something to say:
//
//  1. the rules (Evaluate): the first tag the rules give always wins, with high confidence;
//  2. the payee: the tag the line's payee's transactions carry most often in the tagged history;
//  3. the description: token similarity of the normalized description (its cleaned name when it has
//     one) against the tagged history, each similar transaction weighing its similarity (so
//     frequent descriptions weigh more).
//
// A past transaction with several tags (of different trees) counts once for each of them, and
// once in the totals the shares are taken against: a tag carried by every transaction of a payee
// has a share of 100% even when some of them carry other tags too.
//
// A source that has evidence decides, even with low confidence: a lower source is never consulted
// to overrule it. Everything is local and deterministic (no clock, no randomness, no map order).

// SuggestionSource says where a suggested tag came from.
type SuggestionSource string

const (
	SuggestNone    SuggestionSource = ""
	SuggestRule    SuggestionSource = "rule"
	SuggestPayee   SuggestionSource = "payee"
	SuggestHistory SuggestionSource = "history"
)

// Confidence grades a suggestion. High ones are pre-filled in the review; low ones are offered and
// left out unless the user accepts them.
type Confidence string

const (
	ConfidenceNone Confidence = ""
	ConfidenceHigh Confidence = "high"
	ConfidenceLow  Confidence = "low"
)

// Thresholds of the suggestions. They are the whole policy; tests pin each one.
const (
	// HighMinSupport is the number of transactions that must carry the tag for a high suggestion.
	// One or two examples are only ever low.
	HighMinSupport = 3
	// HighMinShare is the share of the evidence that must carry the tag for a high
	// suggestion (by count for the payee, by weighted score for the description). Conflicting
	// history stays low.
	HighMinShare = 0.8
	// MinSimilarity is the least weighted token similarity (0 to 1) for a past transaction to count
	// as evidence for the description source.
	MinSimilarity = 0.5
	// HighMinSimilarity is the similarity a past transaction needs to count towards the support of a
	// high description suggestion: lookalikes may make a low suggestion, only near-equals a high one.
	HighMinSimilarity = 0.8
	// CommonTokenMinDocs and CommonTokenShare define a common token: one found in more than
	// CommonTokenMinDocs distinct descriptions and in more than CommonTokenShare of them ("pix",
	// "compra"). Common tokens still weigh in the similarity, but do not bring candidates on their
	// own, which keeps a large history fast.
	CommonTokenMinDocs = 50
	CommonTokenShare   = 0.05
)

// HistoryEntry is one tagged Income/Expenses split of a posted transaction, as the suggestions see
// it.
type HistoryEntry struct {
	// Description is the text the description source compares: the cleaned merchant or
	// counterparty name when the description has one (the bank's boilerplate, such as the Pix
	// wording, would otherwise make every transfer look alike), else the description itself.
	Description string
	PayeeID     int64 // 0 for none
	TagIDs      []int64
}

// Suggestion is the tag suggested for a line.
type Suggestion struct {
	TagID      int64 // 0 for none
	Source     SuggestionSource
	Confidence Confidence
	// RuleID is the rule that gave the tag (SuggestRule), else 0.
	RuleID int64
	// Support is the number of past transactions carrying the suggested tag behind the suggestion;
	// Total the number of past transactions considered (the payee's, or the similar ones).
	Support int
	Total   int
}

// Empty reports whether nothing is suggested.
func (s Suggestion) Empty() bool { return s.TagID == 0 }

// tally counts the transactions carrying one tag; last is the position of the newest one in the
// history, used to break ties in favor of the tag used most recently.
type tally struct {
	tag   int64
	count int
	last  int
}

// tallies are the tags of a set of past transactions (entries of them in all).
type tallies struct {
	entries int
	tags    []tally // sorted by tag
}

func (ts *tallies) add(tags []int64, pos int) {
	ts.entries++
	for _, t := range tags {
		ts.tags = addTally(ts.tags, t, pos)
	}
}

type doc struct {
	tokens  []string // sorted, distinct
	weights float64  // sum of the token weights (filled once the index is built)
	tallies
}

// Suggester holds the tagged history, indexed for suggestions. Build it once per plan with
// NewSuggester and ask it for every line.
type Suggester struct {
	byPayee map[int64]*tallies
	docs    []doc
	index   map[string][]int // token -> docs that have it, ascending
	idf     map[string]float64
	common  map[string]bool
}

// NewSuggester indexes the history. Tags missing from refs are ignored, and so are entries left
// without tags. The order of the history matters only for ties: later entries are newer.
func NewSuggester(history []HistoryEntry, refs Refs) *Suggester {
	s := &Suggester{
		byPayee: map[int64]*tallies{}, index: map[string][]int{}, idf: map[string]float64{}, common: map[string]bool{},
	}
	byKey := map[string]int{}
	for pos, h := range history {
		var tags []int64
		for _, t := range h.TagIDs {
			if _, ok := refs.Tags[t]; ok {
				tags = append(tags, t)
			}
		}
		if len(tags) == 0 {
			continue
		}
		if h.PayeeID != 0 {
			pt := s.byPayee[h.PayeeID]
			if pt == nil {
				pt = &tallies{}
				s.byPayee[h.PayeeID] = pt
			}
			pt.add(tags, pos)
		}
		toks := Tokens(h.Description)
		if len(toks) == 0 {
			continue
		}
		key := strings.Join(toks, " ")
		i, ok := byKey[key]
		if !ok {
			i = len(s.docs)
			byKey[key] = i
			s.docs = append(s.docs, doc{tokens: toks})
			for _, t := range toks {
				s.index[t] = append(s.index[t], i)
			}
		}
		s.docs[i].add(tags, pos)
	}
	n := float64(len(s.docs))
	for t, ds := range s.index {
		df := len(ds)
		s.idf[t] = math.Log(1 + n/float64(df))
		s.common[t] = df > CommonTokenMinDocs && float64(df) > CommonTokenShare*n
	}
	for i := range s.docs {
		s.docs[i].weights = s.weightOf(s.docs[i].tokens)
	}
	return s
}

func addTally(ts []tally, tag int64, pos int) []tally {
	i := sort.Search(len(ts), func(i int) bool { return ts[i].tag >= tag })
	if i < len(ts) && ts[i].tag == tag {
		ts[i].count++
		ts[i].last = pos
		return ts
	}
	ts = append(ts, tally{})
	copy(ts[i+1:], ts[i:])
	ts[i] = tally{tag: tag, count: 1, last: pos}
	return ts
}

// weightOf sums the weights of tokens; a token the history never saw weighs as much as the rarest.
func (s *Suggester) weightOf(toks []string) float64 {
	w := 0.0
	for _, t := range toks {
		w += s.weight(t)
	}
	return w
}

func (s *Suggester) weight(t string) float64 {
	if w, ok := s.idf[t]; ok {
		return w
	}
	return math.Log(1 + float64(len(s.docs))) // as rare as a token found once
}

// Suggest picks the tag for a line: the first tag the rules give when they give one, else the
// payee's history, else the description's. rules is what Evaluate gave the same line.
func (s *Suggester) Suggest(rules Result, l Line) Suggestion {
	if len(rules.TagIDs) > 0 {
		return Suggestion{TagID: rules.TagIDs[0], Source: SuggestRule, Confidence: ConfidenceHigh, RuleID: rules.TagRuleIDs[0]}
	}
	if s == nil {
		return Suggestion{}
	}
	if l.PayeeID != 0 {
		if pt := s.byPayee[l.PayeeID]; pt != nil && len(pt.tags) > 0 {
			return s.fromPayee(pt)
		}
	}
	return s.fromDescription(SuggestionText(l))
}

// SuggestionText is the text of a line the description source compares: its first other reading
// (the cleaned name) when there is one, else the raw description. History entries must be read the
// same way.
func SuggestionText(l Line) string {
	for _, t := range l.Texts {
		if t != "" {
			return t
		}
	}
	return l.Description
}

func (s *Suggester) fromPayee(pt *tallies) Suggestion {
	total := pt.entries
	best := pt.tags[0]
	for _, t := range pt.tags {
		if t.count > best.count || (t.count == best.count && t.last > best.last) {
			best = t
		}
	}
	out := Suggestion{TagID: best.tag, Source: SuggestPayee, Support: best.count, Total: total, Confidence: ConfidenceLow}
	if best.count >= HighMinSupport && float64(best.count) >= HighMinShare*float64(total) {
		out.Confidence = ConfidenceHigh
	}
	return out
}

type tagScore struct {
	tag     int64
	score   float64
	support int // transactions with similarity >= MinSimilarity
	strong  int // transactions with similarity >= HighMinSimilarity
	last    int
}

func (s *Suggester) fromDescription(description string) Suggestion {
	toks := Tokens(description)
	if len(toks) == 0 || len(s.docs) == 0 {
		return Suggestion{}
	}
	// Candidates: the descriptions sharing a token that is not common, in ascending order so the
	// floating point sums below always run in the same order.
	seen := map[int]bool{}
	var cands []int
	for _, t := range toks {
		if s.common[t] {
			continue
		}
		for _, d := range s.index[t] {
			if !seen[d] {
				seen[d] = true
				cands = append(cands, d)
			}
		}
	}
	if len(cands) == 0 {
		return Suggestion{}
	}
	sort.Ints(cands)
	lineWeight := s.weightOf(toks)
	scores := map[int64]*tagScore{}
	var order []int64
	total := 0
	sum := 0.0 // the weight of all the evidence: each similar transaction once
	for _, d := range cands {
		sim := s.similarity(toks, lineWeight, s.docs[d])
		if sim < MinSimilarity {
			continue
		}
		total += s.docs[d].entries
		sum += sim * float64(s.docs[d].entries)
		for _, t := range s.docs[d].tags {
			sc, ok := scores[t.tag]
			if !ok {
				sc = &tagScore{tag: t.tag, last: -1}
				scores[t.tag] = sc
				order = append(order, t.tag)
			}
			sc.score += sim * float64(t.count)
			sc.support += t.count
			if sim >= HighMinSimilarity {
				sc.strong += t.count
			}
			if t.last > sc.last {
				sc.last = t.last
			}
		}
	}
	if len(order) == 0 {
		return Suggestion{}
	}
	var best *tagScore
	for _, tag := range order {
		if sc := scores[tag]; best == nil || better(sc, best) {
			best = sc
		}
	}
	out := Suggestion{TagID: best.tag, Source: SuggestHistory, Support: best.support, Total: total, Confidence: ConfidenceLow}
	if best.strong >= HighMinSupport && best.score >= HighMinShare*sum {
		out.Confidence = ConfidenceHigh
	}
	return out
}

// better orders tags: higher score, then more supporting transactions, then the most recently
// used, then the lower tag id.
func better(a, b *tagScore) bool {
	if a.score != b.score {
		return a.score > b.score
	}
	if a.support != b.support {
		return a.support > b.support
	}
	if a.last != b.last {
		return a.last > b.last
	}
	return a.tag < b.tag
}

// similarity is the weighted Jaccard index of two token sets: the weight of the shared tokens over
// the weight of all of them.
func (s *Suggester) similarity(toks []string, lineWeight float64, d doc) float64 {
	shared := 0.0
	i, j := 0, 0
	for i < len(toks) && j < len(d.tokens) {
		switch {
		case toks[i] == d.tokens[j]:
			shared += s.weight(toks[i])
			i++
			j++
		case toks[i] < d.tokens[j]:
			i++
		default:
			j++
		}
	}
	union := lineWeight + d.weights - shared
	if union <= 0 {
		return 0
	}
	return shared / union
}

// stopWords are Portuguese function words that carry nothing about a merchant.
var stopWords = map[string]bool{
	"de": true, "da": true, "do": true, "das": true, "dos": true, "e": true, "em": true, "no": true,
	"na": true, "nos": true, "nas": true, "a": true, "o": true, "as": true, "os": true, "para": true,
	"pelo": true, "pela": true, "por": true, "com": true,
}

// Tokens is how the suggestions read a description: folded (case, accents, spaces), split on
// anything that is not a letter or a digit, without numbers (dates, documents, installments),
// one-letter pieces and Portuguese function words; sorted and distinct. "Café São João - Parcela
// 2/6" reads as [cafe joao parcela sao].
func Tokens(description string) []string {
	folded := textfold.Fold(description)
	parts := strings.FieldsFunc(folded, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	seen := map[string]bool{}
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if len([]rune(p)) < 2 || stopWords[p] || seen[p] || allDigits(p) {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

func allDigits(s string) bool {
	for _, r := range s {
		if !unicode.IsDigit(r) {
			return false
		}
	}
	return true
}
