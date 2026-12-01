package importers_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"financeplus/internal/db"
	"financeplus/internal/importers"
	"financeplus/internal/importers/csvmap"
)

func csvSample(t *testing.T, name string, tweak func(*csvmap.Settings)) importers.Statement {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "testdata", "importers", "csv", name))
	if err != nil {
		t.Fatal(err)
	}
	return csvStatement(t, string(b), tweak)
}

func csvStatement(t *testing.T, text string, tweak func(*csvmap.Settings)) importers.Statement {
	t.Helper()
	s, ok := csvmap.Sniff([]byte(text))
	if !ok {
		t.Fatal("not a table")
	}
	if tweak != nil {
		tweak(&s)
	}
	st, err := csvmap.Parse([]byte(text), s)
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func cardMapping(s *csvmap.Settings) { s.Kind, s.Invert = "credit_card", true }

// The account CSV of a period and its OFX are the same lines: the identifier is the FITID, so
// whichever is imported second gives only duplicates, and nothing is counted twice.
func TestAccountCSVAndOFXDeduplicateInBothOrders(t *testing.T) {
	for _, csvFirst := range []bool{false, true} {
		l := newLedger(t)
		ofx, csv := sample(t, "nubank-account.ofx"), csvSample(t, "nubank-account.csv", nil)
		first, second := ofx, csv
		if csvFirst {
			first, second = csv, ofx
		}
		if r := l.importAll(l.checking, first); r.Created != 22 {
			t.Fatalf("csvFirst=%v first import: %+v", csvFirst, r)
		}
		p := l.plan(l.checking, second)
		if p.Counts.Duplicate != 22 || p.Counts.New != 0 || p.Counts.PossibleDuplicate != 0 {
			t.Fatalf("csvFirst=%v second plan: %+v", csvFirst, p.Counts)
		}
		l.commit(p, nil)
		if n := l.count(`SELECT COUNT(*) FROM transactions`); n != 22 {
			t.Errorf("csvFirst=%v transactions = %d", csvFirst, n)
		}
	}
}

// The card CSV has no identifier: the fingerprint finds the OFX lines again when the text is the
// same, and a line whose text differs between the files is a possible duplicate, not a new entry.
func TestCardCSVAfterOFXDeduplicatesByFingerprint(t *testing.T) {
	l := newLedger(t)
	ofx := sample(t, "nubank-card.ofx")
	if r := l.importAll(l.card, ofx); r.Created != len(ofx.Lines) {
		t.Fatalf("ofx import: %+v", r)
	}
	csv := csvSample(t, "nubank-card.csv", cardMapping)
	if len(csv.Lines) != len(ofx.Lines) {
		t.Fatalf("lines %d vs %d", len(csv.Lines), len(ofx.Lines))
	}
	p := l.plan(l.card, csv)
	if p.KindMismatch || p.Counts.Duplicate != len(csv.Lines) {
		t.Fatalf("same text: %+v", p.Counts)
	}

	// The other order: the CSV first, then the OFX, whose lines carry identifiers the CSV lacks.
	r := newLedger(t)
	r.importAll(r.card, csv)
	if p := r.plan(r.card, ofx); p.Counts.Duplicate != len(ofx.Lines) || p.Counts.New+p.Counts.PossibleDuplicate != 0 {
		t.Fatalf("ofx after csv: %+v", p.Counts)
	}

	// The same file with one title written differently.
	changed := csv
	changed.Lines = append([]importers.StatementLine(nil), csv.Lines...)
	changed.Lines[5].Description = strings.ToUpper(changed.Lines[5].Description) + " SP"
	p = l.plan(l.card, changed)
	if p.Counts.Duplicate != len(csv.Lines)-1 || p.Counts.PossibleDuplicate != 1 || p.Counts.New != 0 {
		t.Fatalf("one title differs: %+v", p.Counts)
	}
	pl := p.Lines[5]
	if pl.Status != importers.StatusPossibleDuplicate || pl.Default != importers.ActionSkip || pl.MatchTransactionID == 0 {
		t.Fatalf("line 5 = %+v", pl)
	}
	l.commit(p, nil)
	if n := l.count(`SELECT COUNT(*) FROM transactions`); n != len(ofx.Lines) {
		t.Errorf("transactions = %d, want %d", n, len(ofx.Lines))
	}
}

// Two CSV profiles are two sources: the same period in two layouts offers the entries of the other
// as possible duplicates, while lines of one profile never flag each other.
func TestPossibleDuplicateAcrossSourcesAndProfiles(t *testing.T) {
	l := newLedger(t)
	for _, name := range []string{"Perfil A", "Perfil B"} {
		if _, err := importers.SaveProfile(l.ctx, l.conn, db.ImportProfile{Name: name, Settings: `{}`, LayoutKey: "k"}); err != nil {
			t.Fatal(err)
		}
	}
	text := "date,title,amount\n2026-03-10,Padaria do bairro,\"12,00\"\n2026-03-11,Padaria do bairro,\"12,00\"\n"
	asProfile := func(id int64, text string) importers.Statement {
		st := csvStatement(t, text, cardMapping)
		st.Info.AccountKind, st.Info.ProfileID = importers.KindBank, id
		return st
	}
	if r := l.importAll(l.checking, asProfile(1, text)); r.Created != 2 {
		t.Fatalf("profile A: %+v", r)
	}
	if got := l.count(`SELECT profile_id FROM import_batches`); got != 1 {
		t.Errorf("batch profile = %d", got)
	}

	// Profile A again with another description for the same amounts: both its lines were imported by
	// profile A itself, so the 3-day rule does not apply to them; only exact duplicates do.
	other := "date,title,amount\n2026-03-12,Outra padaria,\"12,00\"\n"
	if p := l.plan(l.checking, asProfile(1, other)); p.Counts.New != 1 || p.Counts.PossibleDuplicate != 0 {
		t.Fatalf("same profile: %+v", p.Counts)
	}
	// Profile B, or the OFX source, sees what profile A imported.
	p := l.plan(l.checking, asProfile(2, other))
	if p.Counts.PossibleDuplicate != 1 || p.Lines[0].Default != importers.ActionSkip || p.Lines[0].MatchDescription != "Padaria do bairro" {
		t.Fatalf("other profile: %+v %+v", p.Counts, p.Lines[0])
	}
	ofx := bankStatement(line("2026-03-12", -1200, "PADARIA", ""))
	if p := l.plan(l.checking, ofx); p.Counts.PossibleDuplicate != 1 {
		t.Fatalf("ofx after csv: %+v", p.Counts)
	}
	// An OFX line can be matched to the CSV entry, which is then no longer offered to the same source.
	p = l.plan(l.checking, ofx)
	l.commit(p, importers.Decisions{0: importers.ActionMatch})
	if p := l.plan(l.checking, bankStatement(line("2026-03-12", -1200, "PADARIA 2", ""))); p.Counts.PossibleDuplicate != 1 {
		// The second entry (the 11th) is still free for the same source.
		t.Fatalf("second ofx line: %+v", p.Counts)
	}

	// Committing with profile B records it and the account it imported into.
	l.commit(l.plan(l.checking, asProfile(2, other)), importers.Decisions{0: importers.ActionCreate})
	if got := l.count(`SELECT COUNT(*) FROM import_batches WHERE profile_id = 2`); got != 1 {
		t.Errorf("profile B batches = %d", got)
	}
	if got := l.count(`SELECT last_account_id FROM import_profiles WHERE id = 2`); int64(got) != l.checking {
		t.Errorf("last account = %d", got)
	}
}

func TestProfilesAreNamedUniquelyAndSurviveDeletedAccounts(t *testing.T) {
	l := newLedger(t)
	id, err := importers.SaveProfile(l.ctx, l.conn, db.ImportProfile{Name: " Meu banco ", Settings: `{"a":1}`, LayoutKey: "x"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := importers.SaveProfile(l.ctx, l.conn, db.ImportProfile{Name: "MEU BANCO", Settings: `{}`, LayoutKey: "y"}); err == nil ||
		!strings.Contains(err.Error(), "import_profile_name_taken") {
		t.Fatalf("duplicate name: %v", err)
	}
	if _, err := importers.SaveProfile(l.ctx, l.conn, db.ImportProfile{Name: "  ", Settings: `{}`}); err == nil ||
		!strings.Contains(err.Error(), "import_profile_name_empty") {
		t.Fatalf("empty name: %v", err)
	}
	if err := importers.RenameProfile(l.ctx, l.conn, id, "Outro nome"); err != nil {
		t.Fatal(err)
	}
	if _, err := importers.SaveProfile(l.ctx, l.conn, db.ImportProfile{ID: id, Name: "Outro nome", Settings: `{"b":2}`, LayoutKey: "z"}); err != nil {
		t.Fatal(err)
	}
	p, err := db.GetImportProfile(l.ctx, l.conn, id)
	if err != nil || p.Settings != `{"b":2}` || p.LayoutKey != "z" || p.Name != "Outro nome" {
		t.Fatalf("profile = %+v %v", p, err)
	}
	if err := importers.RenameProfile(l.ctx, l.conn, 999, "x"); err == nil || !strings.Contains(err.Error(), "import_profile_not_found") {
		t.Fatalf("missing: %v", err)
	}
	if err := importers.DeleteProfile(l.ctx, l.conn, id); err != nil {
		t.Fatal(err)
	}
	if list, _ := db.ListImportProfiles(l.ctx, l.conn); len(list) != 0 {
		t.Fatalf("after delete: %+v", list)
	}
}
