package importers_test

import (
	"context"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/categorize"
	"financeplus/internal/categorize/synth"
	"financeplus/internal/db"
	"financeplus/internal/importers"
)

// past is a tagged transaction of the history the suggestions learn from.
type past struct {
	desc  string
	payee string // name; "" for none
	tag   int64
	n     int
}

// history writes the past transactions into the account through an import batch (oldest first, in
// the order given), with their payee and tag.
func (l *ledger) history(account int64, items ...past) {
	l.t.Helper()
	day := 0
	err := bookkeeping.WriteImport(l.ctx, l.conn, func(w *bookkeeping.ImportWriter) error {
		batch, err := db.InsertImportBatch(l.ctx, w.Tx(), db.ImportBatch{Source: "test", FileName: "history", FileSHA256: strings.Repeat("ab", 32), AccountID: account})
		if err != nil {
			return err
		}
		for _, it := range items {
			var payee *int64
			if it.payee != "" {
				if payee, err = w.ResolvePayee(bookkeeping.PayeeRef{Name: it.payee}); err != nil {
					return err
				}
			}
			for i := 0; i < it.n; i++ {
				day++
				date := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, day).Format("2006-01-02")
				if _, err := w.PostImported(batch, bookkeeping.ImportedLine{
					AccountID: account, Date: date, Amount: -1000 - int64(day), Description: it.desc, PayeeID: payee, TagIDs: []int64{it.tag},
				}); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		l.t.Fatal(err)
	}
}

func (l *ledger) payeeID(name string) int64 {
	l.t.Helper()
	var id int64
	if err := l.conn.QueryRow(`SELECT id FROM payees WHERE name = ?`, name).Scan(&id); err != nil {
		l.t.Fatal(err)
	}
	return id
}

func byDescription(p importers.ImportPlan, desc string) []importers.PlannedLine {
	var out []importers.PlannedLine
	for _, x := range p.Lines {
		if x.Line.Description == desc {
			out = append(out, x)
		}
	}
	return out
}

func TestPlanSuggestsTagsInSourceOrder(t *testing.T) {
	l := newLedger(t)
	food := l.tag("Alimentação")
	health := l.tag("Saúde")
	leisure := l.tag("Lazer")
	l.history(l.checking,
		past{"Padaria da Praca", "Padaria da Praca", food, 3},
		// The same text without the payee says otherwise: the payee comes first.
		past{"PADARIA DA PRACA", "", leisure, 5},
		past{"CAFÉ EXEMPLO", "", food, 1},
		past{"Drogarias Exemplo", "", health, 2},
		past{"Drogarias Exemplo", "", leisure, 1},
		past{"Streaming Exemplo", "", leisure, 3},
	)
	streaming := l.rule(bookkeeping.RuleInput{Name: "Streaming", Conditions: contains("streaming"),
		Actions: categorize.Actions{TagIDs: []int64{health}}})

	p := l.plan(l.card, sample(t, "nubank-card.ofx"))
	check := func(desc string, want categorize.Suggestion) {
		t.Helper()
		lines := byDescription(p, desc)
		if len(lines) == 0 {
			t.Fatalf("no line %q", desc)
		}
		for _, x := range lines {
			if x.Suggestion != want {
				t.Errorf("%q: suggestion %+v, want %+v", desc, x.Suggestion, want)
			}
		}
	}
	// (2) The payee's history, unanimous over three: high.
	check("Padaria da Praca", categorize.Suggestion{TagID: food, Source: categorize.SuggestPayee, Confidence: categorize.ConfidenceHigh, Support: 3, Total: 3})
	// (3) The description, with case and accent folding; a single example is low.
	check("Cafe Exemplo", categorize.Suggestion{TagID: food, Source: categorize.SuggestHistory, Confidence: categorize.ConfidenceLow, Support: 1, Total: 1})
	// Conflicting history: low, the majority first.
	check("Drogarias Exemplo", categorize.Suggestion{TagID: health, Source: categorize.SuggestHistory, Confidence: categorize.ConfidenceLow, Support: 2, Total: 3})
	// (1) A rule beats the history.
	check("Streaming Exemplo", categorize.Suggestion{TagID: health, Source: categorize.SuggestRule, Confidence: categorize.ConfidenceHigh, RuleID: streaming})
	// Nothing similar: nothing suggested.
	check("Telecom Exemplo Flex", categorize.Suggestion{})
}

func TestCommitRecordsSuggestionsAndUndoAcceptsThem(t *testing.T) {
	l := newLedger(t)
	food := l.tag("Alimentação")
	health := l.tag("Saúde")
	leisure := l.tag("Lazer")
	l.history(l.checking,
		past{"Padaria da Praca", "Padaria da Praca", food, 3},
		past{"CAFÉ EXEMPLO", "", food, 1},
		past{"Drogarias Exemplo", "", health, 2},
		past{"Drogarias Exemplo", "", leisure, 1},
	)
	padaria := l.payeeID("Padaria da Praca")

	p := l.plan(l.card, sample(t, "nubank-card.ofx"))
	// The review pre-fills the high suggestions and the user accepts the low one of "Cafe Exemplo".
	tags := importers.TagChoices{}
	payees := importers.PayeeChoices{}
	changed := -1
	for _, x := range p.Lines {
		s := x.Suggestion
		if s.Confidence == categorize.ConfidenceHigh || x.Line.Description == "Cafe Exemplo" {
			tags[x.Index] = []int64{s.TagID}
		}
		if x.Payee.PayeeID != 0 {
			payees[x.Index] = importers.PayeeChoice{PayeeID: x.Payee.PayeeID}
		}
		// One "Drogarias Exemplo" line gets the bakery as payee in the review.
		if x.Line.Description == "Drogarias Exemplo" {
			payees[x.Index] = importers.PayeeChoice{PayeeID: padaria}
			changed = x.Index
		}
	}
	if len(tags) != 3 || changed < 0 {
		t.Fatalf("tags %v changed %d", tags, changed)
	}
	r, err := importers.Commit(l.ctx, l.conn, p, nil, importers.WithTags(tags), importers.WithPayees(payees))
	if err != nil {
		t.Fatal(err)
	}
	rows, err := db.ListImportLines(l.ctx, l.conn, r.BatchID)
	if err != nil {
		t.Fatal(err)
	}
	recorded := 0
	for i, row := range rows {
		x := p.Lines[i]
		want := x.Suggestion
		if i == changed {
			// Recorded for the payee the line really got: the bakery's history.
			want = categorize.Suggestion{TagID: food, Source: categorize.SuggestPayee, Confidence: categorize.ConfidenceHigh}
		}
		if row.SuggestedTagID != want.TagID || row.SuggestionSource != string(want.Source) || row.SuggestionConfidence != string(want.Confidence) {
			t.Errorf("line %d %q: recorded %d %q %q, want %+v", i, x.Line.Description, row.SuggestedTagID, row.SuggestionSource, row.SuggestionConfidence, want)
		}
		if row.SuggestedTagID != 0 {
			recorded++
		}
	}
	if recorded < 4 {
		t.Errorf("recorded = %d", recorded)
	}

	// Suggestions accepted at import count as tags the import gave: the undo does not warn.
	prev, err := bookkeeping.PreviewUndo(l.ctx, l.conn, r.BatchID)
	if err != nil || prev.Retagged != 0 || prev.NeedsConfirmation() {
		t.Fatalf("preview = %+v %v", prev, err)
	}
	// Accepting a low suggestion afterwards is a tag change made after the import.
	var telecom int64
	for i, x := range p.Lines {
		if x.Line.Description == "Telecom Exemplo Flex" {
			telecom = r.TransactionIDs[i]
		}
	}
	l.retag(food, telecom)
	if prev, _ = bookkeeping.PreviewUndo(l.ctx, l.conn, r.BatchID); prev.Retagged != 1 {
		t.Fatalf("retagged = %d, want 1", prev.Retagged)
	}

	// Deleting the suggested tag clears the suggestion on the lines.
	if err := bookkeeping.DeleteTag(l.ctx, l.conn, health, true); err != nil {
		t.Fatal(err)
	}
	if n := l.count(`SELECT COUNT(*) FROM import_lines WHERE suggested_tag_id = ?`, health); n != 0 {
		t.Errorf("lines still suggest the deleted tag: %d", n)
	}
}

func TestCategorizeLineFollowsThePayee(t *testing.T) {
	l := newLedger(t)
	food := l.tag("Alimentação")
	school := l.tag("Educação")
	l.history(l.checking, past{"Padaria da Praca", "Padaria da Praca", food, 3})
	padaria := l.payeeID("Padaria da Praca")
	escola, err := bookkeeping.CreatePayee(l.ctx, l.conn, "Escola do Bairro")
	if err != nil {
		t.Fatal(err)
	}
	rule := l.rule(bookkeeping.RuleInput{Conditions: categorize.Conditions{PayeeID: escola.ID}, Actions: categorize.Actions{TagIDs: []int64{school}}})
	line := importers.StatementLine{Date: "2026-01-10", Amount: -5000, Description: "Pagamento diverso"}

	got, err := importers.CategorizeLine(l.ctx, l.conn, l.card, line, 0, &line.Amount)
	if err != nil || !got.Suggestion.Empty() || !got.Rules.Empty() {
		t.Fatalf("no payee: %+v %v", got, err)
	}
	// The payee's history.
	if got, _ = importers.CategorizeLine(l.ctx, l.conn, l.card, line, padaria, &line.Amount); got.Suggestion.TagID != food || got.Suggestion.Source != categorize.SuggestPayee {
		t.Fatalf("bakery: %+v", got)
	}
	// A rule with a payee condition now matches, and comes first.
	got, _ = importers.CategorizeLine(l.ctx, l.conn, l.card, line, escola.ID, &line.Amount)
	if !reflect.DeepEqual(got.Rules.TagIDs, []int64{school}) || got.Suggestion.Source != categorize.SuggestRule || got.Suggestion.RuleID != rule {
		t.Fatalf("school: %+v", got)
	}
}

// BenchmarkPlanSuggestions measures planning a 500-line statement (classification, payees, rules
// and suggestions, reading the history from SQLite) over a ledger with 50 000 tagged transactions,
// against a one-second target. Not a gate: run it with
//
//	go test -run XXX -bench PlanSuggestions ./internal/importers/
//
// and compare ns/op with one second.
func BenchmarkPlanSuggestions(b *testing.B) {
	l := newBenchLedger(b)
	cats := make([]int64, synth.Categories)
	for i := range cats {
		cats[i] = l.tag(fmt.Sprintf("Categoria %d", i+1))
	}
	hist := synth.History(50_000, 1)
	start := time.Now()
	err := bookkeeping.WriteImport(l.ctx, l.conn, func(w *bookkeeping.ImportWriter) error {
		batch, err := db.InsertImportBatch(l.ctx, w.Tx(), db.ImportBatch{Source: "test", FileName: "history", FileSHA256: strings.Repeat("ab", 32), AccountID: l.card})
		if err != nil {
			return err
		}
		payees := map[int]*int64{}
		for i, h := range hist {
			var payee *int64
			if h.Payee != 0 {
				if payee = payees[h.Payee]; payee == nil {
					if payee, err = w.ResolvePayee(bookkeeping.PayeeRef{Name: synth.MerchantName(h.Payee)}); err != nil {
						return err
					}
					payees[h.Payee] = payee
				}
			}
			date := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, i/30).Format("2006-01-02")
			if _, err := w.PostImported(batch, bookkeeping.ImportedLine{
				AccountID: l.card, Date: date, Amount: -100 - int64(i%5000), Description: h.Description, PayeeID: payee,
				TagIDs: []int64{cats[h.Category]},
			}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		b.Fatal(err)
	}
	b.Logf("history of %d transactions written in %v", len(hist), time.Since(start).Round(time.Millisecond))

	src := synth.Lines(500, 2)
	st := importers.Statement{Info: importers.StatementInfo{SourceID: "ofx", AccountKind: importers.KindBank, Currency: "BRL"}}
	for i, e := range src {
		st.Lines = append(st.Lines, importers.StatementLine{
			Date:   time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, i%28).Format("2006-01-02"),
			Amount: -1000 - int64(i), Description: e.Description, ExternalID: fmt.Sprintf("bench-%d", i),
		})
	}
	b.Run("plan500", func(b *testing.B) {
		var p importers.ImportPlan
		for i := 0; i < b.N; i++ {
			if p, err = importers.Plan(l.ctx, l.conn, importers.PlanInput{AccountID: l.checking, Statement: st, FileName: "bench.ofx"}); err != nil {
				b.Fatal(err)
			}
		}
		b.StopTimer()
		high, low := 0, 0
		for _, x := range p.Lines {
			switch x.Suggestion.Confidence {
			case categorize.ConfidenceHigh:
				high++
			case categorize.ConfidenceLow:
				low++
			}
		}
		b.ReportMetric(float64(high), "high/op")
		b.ReportMetric(float64(low), "low/op")
	})
}

// newBenchLedger is newLedger for a benchmark (the integrity check is not run: it is a test of its own).
func newBenchLedger(b *testing.B) *ledger {
	b.Helper()
	ctx := context.Background()
	conn, err := db.Create(ctx, filepath.Join(b.TempDir(), "ledger.db"), "Bench")
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { conn.Close() })
	l := &ledger{t: b, ctx: ctx, conn: conn}
	l.checking = l.account("Conta", bookkeeping.KindChecking)
	l.card = l.account("Cartão", bookkeeping.KindCreditCard)
	return l
}
