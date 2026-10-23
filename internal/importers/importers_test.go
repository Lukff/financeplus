package importers

import (
	"errors"
	"regexp"
	"testing"
)

type stub struct {
	id         string
	confidence Confidence
	exts       []string
}

func (s stub) ID() string                      { return s.id }
func (s stub) DisplayName() string             { return s.id }
func (s stub) AccountKinds() []AccountKind     { return []AccountKind{KindBank} }
func (s stub) Extensions() []string            { return s.exts }
func (s stub) Detect([]byte) Confidence        { return s.confidence }
func (s stub) Parse([]byte) (Statement, error) { return Statement{}, nil }

func TestRegistryRefusesDuplicateAndEmptyIDs(t *testing.T) {
	r := NewRegistry()
	if err := r.Register(stub{id: "ofx"}); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		id   string
		want error
	}{
		{"duplicate", "ofx", ErrDuplicateImporter},
		{"empty", "", ErrInvalidImporter},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := r.Register(stub{id: tt.id}); !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
		})
	}
	if got := len(r.List()); got != 1 {
		t.Errorf("list has %d importers, want 1", got)
	}
}

func TestRegistryListIsOrderedByID(t *testing.T) {
	orders := [][]string{{"c", "a", "b"}, {"b", "c", "a"}, {"a", "b", "c"}}
	for _, ids := range orders {
		r := NewRegistry()
		for _, id := range ids {
			if err := r.Register(stub{id: id}); err != nil {
				t.Fatal(err)
			}
		}
		var got string
		for _, imp := range r.List() {
			got += imp.ID()
		}
		if got != "abc" {
			t.Errorf("registered %v: list = %q, want abc", ids, got)
		}
	}
}

func TestRegistryGetAndDetect(t *testing.T) {
	r := NewRegistry()
	for _, s := range []stub{{id: "low", confidence: 20}, {id: "none"}, {id: "high", confidence: 90}, {id: "also-low", confidence: 20}} {
		if err := r.Register(s); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := r.Get("nope"); !errors.Is(err, ErrUnknownImporter) {
		t.Errorf("Get unknown: err = %v", err)
	}
	if imp, err := r.Get("high"); err != nil || imp.ID() != "high" {
		t.Errorf("Get high = %v, %v", imp, err)
	}
	var got []string
	for _, m := range r.Detect([]byte("x")) {
		got = append(got, m.Importer.ID())
	}
	want := []string{"high", "also-low", "low"}
	if len(got) != len(want) {
		t.Fatalf("detect = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("detect = %v, want %v", got, want)
		}
	}
}

func TestDefaultRegisterPanicsOnDuplicate(t *testing.T) {
	Register(stub{id: "test-default"})
	defer func() {
		if recover() == nil {
			t.Error("second Register of the same ID did not panic")
		}
	}()
	Register(stub{id: "test-default"})
}

func TestNormalizeDescription(t *testing.T) {
	tests := []struct{ name, in, want string }{
		{"already normal", "padaria", "padaria"},
		{"trim", "  Padaria  ", "padaria"},
		{"collapse spaces", "Compra   no   débito", "compra no débito"},
		{"tabs and newlines", "A\t\tB\n C", "a b c"},
		{"case fold", "PIX Enviado", "pix enviado"},
		{"non-breaking space", "a b", "a b"},
		{"accents kept", "Açaí", "açaí"},
		{"only spaces", "   ", ""},
		{"empty", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := NormalizeDescription(tt.in); got != tt.want {
				t.Errorf("NormalizeDescription(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestFingerprintFields(t *testing.T) {
	base := Fingerprint(1, "2026-10-20", -1500, "Padaria", 0)
	if !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(base) {
		t.Fatalf("fingerprint %q is not 64 hex chars", base)
	}
	// Pinned: the fingerprint is stored, so changing its definition breaks deduplication.
	if want := "49732b0f1004077f465675138d625a28f99e6a9d34aa1cb476e5fe9895831ac2"; base != want {
		t.Errorf("fingerprint = %s, want pinned %s", base, want)
	}
	same := []struct {
		name string
		got  string
	}{
		{"whitespace and case", Fingerprint(1, "2026-10-20", -1500, "  PADARIA ", 0)},
	}
	for _, tt := range same {
		if tt.got != base {
			t.Errorf("%s: fingerprint changed", tt.name)
		}
	}
	different := []struct {
		name string
		got  string
	}{
		{"account", Fingerprint(2, "2026-10-20", -1500, "Padaria", 0)},
		{"date", Fingerprint(1, "2026-10-21", -1500, "Padaria", 0)},
		{"amount", Fingerprint(1, "2026-10-20", -1501, "Padaria", 0)},
		{"description", Fingerprint(1, "2026-10-20", -1500, "Padaria 2", 0)},
		{"occurrence", Fingerprint(1, "2026-10-20", -1500, "Padaria", 1)},
	}
	for _, tt := range different {
		if tt.got == base {
			t.Errorf("%s: fingerprint did not change", tt.name)
		}
	}
}

func TestFingerprintsOccurrenceIndex(t *testing.T) {
	line := func(date string, amount int64, desc string) StatementLine {
		return StatementLine{Date: date, Amount: amount, Description: desc}
	}
	lines := []StatementLine{
		line("2026-10-20", -500, "Café"),
		line("2026-10-20", -500, "café "), // identical after normalization
		line("2026-10-21", -500, "Café"),  // other day
		line("2026-10-20", -500, "Café"),  // third of the first day
		line("2026-10-20", -501, "Café"),  // other amount
	}
	got := Fingerprints(7, lines)
	wantIdx := []int{0, 1, 0, 2, 0}
	for i, l := range lines {
		if want := Fingerprint(7, l.Date, l.Amount, l.Description, wantIdx[i]); got[i] != want {
			t.Errorf("line %d: occurrence index is not %d", i, wantIdx[i])
		}
	}
	seen := map[string]int{}
	for i, fp := range got {
		if j, ok := seen[fp]; ok {
			t.Errorf("lines %d and %d share a fingerprint", j, i)
		}
		seen[fp] = i
	}
	// Stable across runs and independent of other files' lines.
	again := Fingerprints(7, lines)
	for i := range got {
		if got[i] != again[i] {
			t.Errorf("line %d: fingerprint differs between runs", i)
		}
	}
	// A different account never collides.
	if other := Fingerprints(8, lines); other[0] == got[0] {
		t.Error("same fingerprint for another account")
	}
}

func TestRegistrySourcesNormalizesExtensionsAndOrdersByID(t *testing.T) {
	r := NewRegistry()
	for _, s := range []stub{
		{id: "b", exts: []string{".CSV", "csv", " pdf ", ""}},
		{id: "a", exts: []string{"OFX", "qfx"}},
	} {
		if err := r.Register(s); err != nil {
			t.Fatal(err)
		}
	}
	got := r.Sources()
	if len(got) != 2 || got[0].ID != "a" || got[1].ID != "b" {
		t.Fatalf("sources = %+v, want a then b", got)
	}
	if want := []string{"ofx", "qfx"}; !equalStrings(got[0].Extensions, want) {
		t.Errorf("a extensions = %v, want %v", got[0].Extensions, want)
	}
	if want := []string{"csv", "pdf"}; !equalStrings(got[1].Extensions, want) {
		t.Errorf("b extensions = %v, want %v (lower case, no dot, no repeats, no empty)", got[1].Extensions, want)
	}
	if len(got[0].AccountKinds) != 1 || got[0].AccountKinds[0] != KindBank {
		t.Errorf("account kinds = %v", got[0].AccountKinds)
	}
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
