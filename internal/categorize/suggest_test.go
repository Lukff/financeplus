package categorize

import (
	"fmt"
	"reflect"
	"testing"

	"financeplus/internal/categorize/synth"
)

// Tags of the suggestion tests: 1-4 and 9 are top-level tags (each its own tree); 5 is a child of
// food.
const (
	food      = int64(1)
	transport = int64(2)
	health    = int64(3)
	leisure   = int64(4)
	market    = int64(5)
	trip      = int64(9)
)

func suggestRefs() Refs {
	return Refs{Tags: map[int64]TagFact{
		food: {RootID: food}, transport: {RootID: transport}, health: {RootID: health},
		leisure: {RootID: leisure}, market: {RootID: food}, trip: {RootID: trip},
	}}
}

func entries(desc string, payee, tag int64, n int) []HistoryEntry {
	return tagged(desc, payee, n, tag)
}

// tagged is n history entries carrying all the given tags.
func tagged(desc string, payee int64, n int, tags ...int64) []HistoryEntry {
	out := make([]HistoryEntry, n)
	for i := range out {
		out[i] = HistoryEntry{Description: desc, PayeeID: payee, TagIDs: append([]int64(nil), tags...)}
	}
	return out
}

func h1(desc string, payee, tag int64) HistoryEntry {
	return HistoryEntry{Description: desc, PayeeID: payee, TagIDs: []int64{tag}}
}

func join(parts ...[]HistoryEntry) []HistoryEntry {
	var out []HistoryEntry
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

func TestTokens(t *testing.T) {
	tests := []struct {
		in   string
		want []string
	}{
		{"Café São João - Parcela 2/6", []string{"cafe", "joao", "parcela", "sao"}},
		{"CAFÉ   do  PONTO", []string{"cafe", "ponto"}},
		{"Transferência enviada pelo Pix - JOAO - •••.123.456-•• - BANCO X (0260)", []string{"banco", "enviada", "joao", "pix", "transferencia"}},
		{"uber*trip uber", []string{"trip", "uber"}},
		{"12/05 123", []string{}},
		{"", []string{}},
	}
	for _, tt := range tests {
		if got := Tokens(tt.in); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("Tokens(%q) = %v, want %v", tt.in, got, tt.want)
		}
	}
}

func TestSuggestSourceOrder(t *testing.T) {
	refs := suggestRefs()
	// The payee 7 is always food; the description "POSTO SHELL" is always transport.
	s := NewSuggester(join(entries("MERCADO BOM", 7, food, 4), entries("POSTO SHELL", 0, transport, 4)), refs)
	line := Line{Description: "POSTO SHELL", PayeeID: 7}

	// (1) A rule that gives tags wins over everything: its first tag is the suggestion.
	got := s.Suggest(Result{TagIDs: []int64{health, trip}, TagRuleIDs: []int64{42, 43}}, line)
	want := Suggestion{TagID: health, Source: SuggestRule, Confidence: ConfidenceHigh, RuleID: 42}
	if got != want {
		t.Fatalf("rule: got %+v, want %+v", got, want)
	}
	// A rule that only sets the payee does not stop the history.
	got = s.Suggest(Result{PayeeID: 7, PayeeRuleID: 5}, line)
	if got.Source != SuggestPayee || got.TagID != food {
		t.Fatalf("rule without tags: got %+v, want the payee's food", got)
	}

	// (2) The payee's history comes before the description.
	got = s.Suggest(Result{}, line)
	if got.Source != SuggestPayee || got.TagID != food || got.Confidence != ConfidenceHigh || got.Support != 4 || got.Total != 4 {
		t.Fatalf("payee: got %+v", got)
	}

	// (3) Without a payee, or with a payee that has no history, the description decides.
	for _, payee := range []int64{0, 99} {
		got = s.Suggest(Result{}, Line{Description: "Posto Shell", PayeeID: payee})
		if got.Source != SuggestHistory || got.TagID != transport || got.Confidence != ConfidenceHigh {
			t.Fatalf("payee %d: got %+v, want transport from the history", payee, got)
		}
	}

	// Nothing similar: no suggestion.
	if got = s.Suggest(Result{}, Line{Description: "FARMACIA CENTRAL"}); !got.Empty() || got.Source != SuggestNone {
		t.Fatalf("unrelated: got %+v, want none", got)
	}
}

func TestSuggestPayeeThresholds(t *testing.T) {
	refs := suggestRefs()
	tests := []struct {
		name    string
		history []HistoryEntry
		tag     int64
		conf    Confidence
		support int
		total   int
	}{
		{"one example is low", entries("X", 7, food, 1), food, ConfidenceLow, 1, 1},
		{"two agreeing are still low", entries("X", 7, food, 2), food, ConfidenceLow, 2, 2},
		{"three agreeing are high", entries("X", 7, food, HighMinSupport), food, ConfidenceHigh, 3, 3},
		{"80% agreement is high", join(entries("X", 7, food, 4), entries("X", 7, leisure, 1)), food, ConfidenceHigh, 4, 5},
		{"conflicting history is low", join(entries("X", 7, food, 3), entries("X", 7, leisure, 2)), food, ConfidenceLow, 3, 5},
		{"three-way split is low", join(entries("X", 7, food, 3), entries("X", 7, leisure, 3), entries("X", 7, health, 3)), health, ConfidenceLow, 3, 9},
	}
	for _, tt := range tests {
		got := NewSuggester(tt.history, refs).Suggest(Result{}, Line{Description: "unrelated", PayeeID: 7})
		if got.TagID != tt.tag || got.Confidence != tt.conf || got.Support != tt.support || got.Total != tt.total || got.Source != SuggestPayee {
			t.Errorf("%s: got %+v, want tag %d %s %d/%d", tt.name, got, tt.tag, tt.conf, tt.support, tt.total)
		}
	}
}

func TestSuggestFromTransactionsWithManyTags(t *testing.T) {
	refs := suggestRefs()
	// Every transaction of payee 7 carries market; some also carry trip. Shares are taken over
	// transactions, not over tag occurrences: market is on 4 of 4 (high), whatever the other tags.
	h := join(tagged("HOTEL BOM", 7, 2, market, trip), tagged("HOTEL BOM", 7, 2, market))
	s := NewSuggester(h, refs)
	got := s.Suggest(Result{}, Line{Description: "x", PayeeID: 7})
	if got.TagID != market || got.Support != 4 || got.Total != 4 || got.Confidence != ConfidenceHigh {
		t.Fatalf("payee: got %+v, want market 4/4 high", got)
	}
	got = s.Suggest(Result{}, Line{Description: "Hotel Bom"})
	if got.TagID != market || got.Support != 4 || got.Total != 4 || got.Confidence != ConfidenceHigh || got.Source != SuggestHistory {
		t.Fatalf("description: got %+v, want market 4/4 high", got)
	}
	// Two tags on every transaction: equal counts and equally recent, so the lower tag id wins.
	s = NewSuggester(tagged("POUSADA", 8, 3, trip, food), refs)
	if got := s.Suggest(Result{}, Line{Description: "Pousada"}); got.TagID != food || got.Total != 3 {
		t.Fatalf("tie: got %+v, want food (lower id) of 3", got)
	}
}

func TestSuggestTies(t *testing.T) {
	refs := suggestRefs()
	// Payee: two tags with two transactions each; the one used last wins, whatever its id.
	h := []HistoryEntry{h1("a", 7, leisure), h1("a", 7, food), h1("a", 7, food), h1("a", 7, leisure)}
	if got := NewSuggester(h, refs).Suggest(Result{}, Line{PayeeID: 7}); got.TagID != leisure || got.Confidence != ConfidenceLow {
		t.Fatalf("payee tie: got %+v, want leisure (newest), low", got)
	}
	h[3].TagIDs, h[0].TagIDs = []int64{food}, []int64{leisure}
	h[1].TagIDs = []int64{leisure}
	if got := NewSuggester(h, refs).Suggest(Result{}, Line{PayeeID: 7}); got.TagID != food {
		t.Fatalf("payee tie reversed: got %+v, want food (newest)", got)
	}

	// Description: the same text under two tags, once each: equal score and support, so the
	// newest wins.
	h = []HistoryEntry{h1("LOJA CENTRO", 0, health), h1("LOJA CENTRO", 0, food)}
	got := NewSuggester(h, refs).Suggest(Result{}, Line{Description: "loja centro"})
	if got.TagID != food || got.Confidence != ConfidenceLow || got.Support != 1 || got.Total != 2 {
		t.Fatalf("description tie: got %+v, want food (newest), low 1/2", got)
	}
	// More similar transactions outweigh a closer single one.
	h = join(entries("LOJA CENTRO SUL", 0, leisure, 3), entries("LOJA CENTRO", 0, food, 1))
	got = NewSuggester(h, refs).Suggest(Result{}, Line{Description: "loja centro"})
	if got.TagID != leisure {
		t.Fatalf("frequency weighting: got %+v, want leisure", got)
	}
}

func TestSuggestFoldsCaseAndAccents(t *testing.T) {
	refs := suggestRefs()
	s := NewSuggester(entries("CAFÉ DO PONTO", 0, food, 3), refs)
	for _, desc := range []string{"Cafe do Ponto", "café   DO ponto", "CAFE PONTO"} {
		got := s.Suggest(Result{}, Line{Description: desc})
		if got.TagID != food || got.Confidence != ConfidenceHigh || got.Source != SuggestHistory {
			t.Errorf("%q: got %+v, want food high", desc, got)
		}
	}
}

func TestSuggestDescriptionThresholds(t *testing.T) {
	refs := suggestRefs()
	// A single example is low even when it is the very same text.
	if got := NewSuggester(entries("PADARIA PAO QUENTE LTDA", 0, food, 1), refs).Suggest(Result{}, Line{Description: "PADARIA PAO QUENTE LTDA"}); got.Confidence != ConfidenceLow || got.TagID != food {
		t.Fatalf("one example: got %+v, want food low", got)
	}
	// Many lookalikes (similarity between MinSimilarity and HighMinSimilarity) make only a low one.
	s := NewSuggester(entries("PADARIA PAO QUENTE LTDA", 0, food, 5), refs)
	if got := s.Suggest(Result{}, Line{Description: "Padaria Pao Quente"}); got.Confidence != ConfidenceLow || got.TagID != food || got.Support != 5 {
		t.Fatalf("lookalike: got %+v, want food low 5", got)
	}
	if got := s.Suggest(Result{}, Line{Description: "Padaria Pao Quente Ltda"}); got.Confidence != ConfidenceHigh {
		t.Fatalf("same text: got %+v, want high", got)
	}
	// Conflicting history of the same text is low.
	s = NewSuggester(join(entries("POSTO X", 0, transport, 3), entries("POSTO X", 0, food, 2)), refs)
	if got := s.Suggest(Result{}, Line{Description: "POSTO X"}); got.Confidence != ConfidenceLow || got.TagID != transport || got.Total != 5 {
		t.Fatalf("conflict: got %+v, want transport low of 5", got)
	}
	// A shared token below MinSimilarity is no evidence.
	s = NewSuggester(join(entries("UBER TRIP", 0, transport, 10), entries("IFOOD", 0, food, 1)), refs)
	if got := s.Suggest(Result{}, Line{Description: "UBER EATS"}); !got.Empty() {
		t.Fatalf("weak similarity: got %+v, want none", got)
	}
}

func TestSuggestCommonTokensDoNotBringCandidates(t *testing.T) {
	refs := suggestRefs()
	var h []HistoryEntry
	for i := 0; i < 200; i++ {
		h = append(h, h1(fmt.Sprintf("PIX ENVIADO %s", name(i)), 0, leisure))
	}
	s := NewSuggester(h, refs)
	if got := s.Suggest(Result{}, Line{Description: "PIX ENVIADO DESCONHECIDO"}); !got.Empty() {
		t.Fatalf("only common tokens shared: got %+v, want none", got)
	}
	if got := s.Suggest(Result{}, Line{Description: "PIX ENVIADO " + name(3)}); got.TagID != leisure {
		t.Fatalf("rare token shared: got %+v, want leisure", got)
	}
}

// name gives a distinct letters-only word per i (digits are not tokens).
func name(i int) string {
	b := []byte{}
	for {
		b = append(b, byte('a'+i%26))
		i /= 26
		if i == 0 {
			break
		}
	}
	return "nome" + string(b) + "x"
}

func TestSuggestIgnoresDeletedTags(t *testing.T) {
	refs := suggestRefs()
	// A tag that no longer exists never comes out of the history, and an entry left without tags
	// does not count in the totals.
	h := join(entries("LOJA", 7, 77, 5), entries("LOJA", 7, food, 1))
	got := NewSuggester(h, refs).Suggest(Result{}, Line{Description: "LOJA", PayeeID: 7})
	if got.TagID != food || got.Total != 1 {
		t.Fatalf("got %+v, want food from the only entry with an existing tag", got)
	}
	// With a rule's tags the suggestion is the rule's first tag.
	got = NewSuggester(h, refs).Suggest(Result{TagIDs: []int64{transport, trip}, TagRuleIDs: []int64{3, 3}}, Line{Description: "LOJA", PayeeID: 7})
	if got.TagID != transport || got.Source != SuggestRule || got.RuleID != 3 {
		t.Fatalf("got %+v, want the rule's transport", got)
	}
	// An empty history, or none at all, suggests nothing.
	if got := NewSuggester(nil, refs).Suggest(Result{}, Line{Description: "LOJA", PayeeID: 7}); !got.Empty() {
		t.Fatalf("empty history: got %+v", got)
	}
	var none *Suggester
	if got := none.Suggest(Result{}, Line{Description: "LOJA"}); !got.Empty() {
		t.Fatalf("nil suggester: got %+v", got)
	}
}

func TestSuggestIsDeterministic(t *testing.T) {
	refs := suggestRefs()
	h := SyntheticHistory(3000, 1)
	want := NewSuggester(h, refs)
	lines := SyntheticLines(200, 2)
	for run := 0; run < 3; run++ {
		s := NewSuggester(h, refs)
		for _, l := range lines {
			if a, b := s.Suggest(Result{}, l), want.Suggest(Result{}, l); a != b {
				t.Fatalf("run %d %q: %+v != %+v", run, l.Description, a, b)
			}
		}
	}
}

func TestSyntheticHistorySuggestsMostLines(t *testing.T) {
	s := NewSuggester(SyntheticHistory(5000, 1), suggestRefs())
	lines := SyntheticLines(500, 2)
	found := 0
	for _, l := range lines {
		if !s.Suggest(Result{}, l).Empty() {
			found++
		}
	}
	if found < len(lines)/2 {
		t.Fatalf("only %d of %d synthetic lines got a suggestion", found, len(lines))
	}
}

// BenchmarkSuggest500Over50k measures the pure part of the M2-S8 performance criterion: indexing a
// 50 000-transaction history and suggesting for a 500-line file. The end-to-end figure, with the
// database, is BenchmarkPlanSuggestions in internal/importers.
func BenchmarkSuggest500Over50k(b *testing.B) {
	refs := suggestRefs()
	h := SyntheticHistory(50_000, 1)
	lines := SyntheticLines(500, 2)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s := NewSuggester(h, refs)
		for _, l := range lines {
			s.Suggest(Result{}, l)
		}
	}
}

var synthTags = [synth.Categories]int64{food, transport, health, leisure}

// SyntheticHistory and SyntheticLines turn the synth package's entries into the suggestion types.
func SyntheticHistory(n int, seed uint64) []HistoryEntry {
	src := synth.History(n, seed)
	out := make([]HistoryEntry, len(src))
	for i, e := range src {
		out[i] = HistoryEntry{Description: e.Description, PayeeID: int64(e.Payee), TagIDs: []int64{synthTags[e.Category]}}
	}
	return out
}

func SyntheticLines(n int, seed uint64) []Line {
	src := synth.Lines(n, seed)
	out := make([]Line, len(src))
	for i, e := range src {
		out[i] = Line{Description: e.Description, PayeeID: int64(e.Payee), Amount: -1000}
	}
	return out
}

func TestSuggestComparesTheCleanedName(t *testing.T) {
	refs := suggestRefs()
	// The history is read by its cleaned names; the Pix wording around them is not compared, so two
	// transfers to different people do not look alike.
	s := NewSuggester(entries("Ana Exemplo Costa", 0, leisure, 3), refs)
	pix := func(name string) string {
		return "Transferência enviada pelo Pix - " + name + " - •••.333.333-•• - NU PAGAMENTOS - IP (0260) Agência: 1 Conta: 2222222-2"
	}
	if got := s.Suggest(Result{}, Line{Description: pix("JOAO EXEMPLO PEREIRA"), Texts: []string{"Joao Exemplo Pereira"}}); !got.Empty() {
		t.Fatalf("another person: got %+v, want none", got)
	}
	if got := s.Suggest(Result{}, Line{Description: pix("ANA EXEMPLO COSTA"), Texts: []string{"Ana Exemplo Costa"}}); got.TagID != leisure || got.Confidence != ConfidenceHigh {
		t.Fatalf("same person: got %+v, want leisure high", got)
	}
	if got := SuggestionText(Line{Description: "Resgate RDB", Texts: []string{""}}); got != "Resgate RDB" {
		t.Fatalf("no cleaned name: %q", got)
	}
}
