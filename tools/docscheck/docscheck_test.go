package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestRepository runs every rule on the real repository: `go test ./...` fails when the docs drift.
func TestRepository(t *testing.T) {
	root, err := findRoot()
	if err != nil {
		t.Fatal(err)
	}
	issues, err := checkRepository(repo{root})
	if err != nil {
		t.Fatal(err)
	}
	for _, is := range issues {
		t.Error(is.String())
	}
}

func existsIn(paths ...string) func(string) bool {
	set := map[string]bool{}
	for _, p := range paths {
		set[p] = true
	}
	return func(p string) bool { return set[p] }
}

func TestCheckLinks(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    int
	}{
		{"resolves relative to the file", "see [b](../b.md) and [c](c.md#anchor)", 0},
		{"external and anchors skipped", "[x](https://x.y/z) [m](mailto:a@b) [s](#top)", 0},
		{"missing target", "see [gone](gone.md)", 1},
		{"links in code fences skipped", "```\n[gone](gone.md)\n```", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := checkLinks(map[string]string{"docs/a.md": tt.content}, existsIn("b.md", "docs/c.md"))
			if len(got) != tt.want {
				t.Fatalf("got %v, want %d issues", got, tt.want)
			}
		})
	}
}

func TestCheckPaths(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    int
	}{
		{"existing file, dir and line suffix", "`internal/db/` `docs/x.md` `internal/db/db.go:12`", 0},
		{"globs and placeholders skipped", "`docs/decisions/*.md` `internal/importers/<source>/` `frontend/…`", 0},
		{"missing path", "`docs/progress-log.md`", 1},
		{"generated outputs may be absent", "`frontend/bindings/` `frontend/.e2e-dist` `frontend/src/lib/paraglide/messages.js`", 0},
		{"a name that only starts like one is checked", "`frontend/bindings-old/`", 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := checkPaths(map[string]string{"AGENTS.md": tt.content}, existsIn("internal/db", "docs/x.md", "internal/db/db.go"))
			if len(got) != tt.want {
				t.Fatalf("got %v, want %d issues", got, tt.want)
			}
		})
	}
}

func TestCheckPackageMap(t *testing.T) {
	agents := "```\ninternal/db/          # sql\ninternal/sync/        # sync\n```"
	if got := checkPackageMap(agents, []string{"db", "sync"}); len(got) != 0 {
		t.Fatalf("matching map: %v", got)
	}
	got := checkPackageMap(agents, []string{"db", "cards"})
	if len(got) != 2 {
		t.Fatalf("want one missing and one stale entry, got %v", got)
	}
}

func TestCheckIndexed(t *testing.T) {
	index := "- [M1](backlog/M1.md)\n- [done](backlog/done.md)"
	if got := checkIndexed("docs/backlog.md", index, "docs/backlog", []string{"M1.md", "done.md"}); len(got) != 0 {
		t.Fatalf("all linked: %v", got)
	}
	if got := checkIndexed("docs/backlog.md", index, "docs/backlog", []string{"M1.md", "UX9.md"}); len(got) != 1 {
		t.Fatalf("want UX9.md reported, got %v", got)
	}
}

func TestCheckSize(t *testing.T) {
	if got := checkSize("AGENTS.md", 100, 100); len(got) != 0 {
		t.Fatalf("at the budget: %v", got)
	}
	if got := checkSize("AGENTS.md", 101, 100); len(got) != 1 {
		t.Fatalf("over the budget: %v", got)
	}
}

func TestCheckChangelog(t *testing.T) {
	long := strings.Repeat("x", changelogRowMax)
	tests := []struct {
		name    string
		content string
		want    int
	}{
		{"in order, old long row allowed", "| 12/11/2026 | " + long + " |\n| 13/11/2026 | short |", 0},
		{"out of order", "| 13/11/2026 | a |\n| 12/11/2026 | b |", 1},
		{"new row too long", "| 14/11/2026 | " + long + " |", 1},
		{"new short row", "| 14/11/2026 | what, why, which section |", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := checkChangelog("c.md", tt.content); len(got) != tt.want {
				t.Fatalf("got %v, want %d issues", got, tt.want)
			}
		})
	}
}

func TestCheckOpenChecks(t *testing.T) {
	base := "# Backlog\n\n## Open checks\n\n- [ ] one\n%s\n---\n\n## UX3\n\n- [x] done elsewhere\n"
	if got := checkOpenChecks("b.md", strings.Replace(base, "%s", "- [ ] two", 1)); len(got) != 0 {
		t.Fatalf("only open items: %v", got)
	}
	if got := checkOpenChecks("b.md", strings.Replace(base, "%s", "- [x] verified", 1)); len(got) != 1 {
		t.Fatalf("checked item left: %v", got)
	}
	if got := checkOpenChecks("b.md", "# Backlog\n"); len(got) != 1 {
		t.Fatalf("missing section: %v", got)
	}
}

func TestCheckNoWails(t *testing.T) {
	ok := map[string][]string{"internal/db/db.go": {"database/sql"}}
	if got := checkNoWails(ok); len(got) != 0 {
		t.Fatalf("no Wails: %v", got)
	}
	bad := map[string][]string{"services/x.go": {"github.com/wailsapp/wails/v3/pkg/application"}}
	if got := checkNoWails(bad); len(got) != 1 {
		t.Fatalf("Wails import: %v", got)
	}
}

func TestCheckOneWritePath(t *testing.T) {
	begin := "tx, err := conn." + "BeginTx(ctx, nil)"
	code := map[string]string{
		writeHelper:                   begin,
		"internal/db/db_test.go":      begin,
		"frontend/src/x.ts":           begin,
		"internal/budget/budget.go":   "return db.Write(ctx, conn, fn)",
		"internal/ledgers/ledgers.go": begin,
	}
	got := checkOneWritePath(code)
	if len(got) != 1 || got[0].File != "internal/ledgers/ledgers.go" {
		t.Fatalf("got %v, want only internal/ledgers/ledgers.go", got)
	}
}

func TestCheckErrorCodes(t *testing.T) {
	code := map[string]string{
		errorsFile:                 "const translators = {\n  known_code: () => m.x(),\n};",
		"internal/a/a.go":          `var A = errs.New("known_code"); var B = errs.New("new_code")`,
		"internal/a/a_test.go":     `var C = errs.New("test_only")`,
		"tools/docscheck/rules.go": `errs.New("not_core")`,
	}
	got := checkErrorCodes(code)
	if len(got) != 1 || got[0].Value != "new_code" {
		t.Fatalf("got %v, want only new_code", got)
	}
}

func TestCheckFileSize(t *testing.T) {
	line := "x\n"
	long := strings.Repeat(line, maxFileLines+1)
	code := map[string]string{
		"internal/a/a.go":                      long,
		"internal/a/a_test.go":                 long,
		"internal/b/b.go":                      line,
		"frontend/src/screens/Register.svelte": strings.Repeat(line, oversizedFiles["frontend/src/screens/Register.svelte"]+1),
	}
	got := checkFileSize(code)
	if len(got) != 2 || got[0].File != "frontend/src/screens/Register.svelte" || got[1].File != "internal/a/a.go" {
		t.Fatalf("got %v", got)
	}
}

func TestCheckStoryIDs(t *testing.T) {
	// Split story IDs in test strings so TestRepository does not treat them as comment matches.
	m2s14 := "M" + "2-S14"
	ux3s2 := "UX" + "3-S2"
	ux4s5 := "UX" + "4-S5"
	t13 := "T" + "13"
	t1 := "T" + "1"

	tests := []struct {
		name    string
		content string
		want    int
	}{
		{"clean comment", "// normal comment without story ids\n/* block comment */", 0},
		{"story id in line comment", "// added in " + m2s14, 1},
		{"ux id in line comment", "// page head (" + ux4s5 + ")", 1},
		{"task id in block comment", "/* " + t13 + " preference migration */", 1},
		{"trailing comment", "const x = 1 // (" + ux3s2 + ")", 1},
		{"multi-line html comment", "<!--\n  " + ux3s2 + "\n-->", 1},
		{"string literal ignored", `const x = "` + t1 + `"; const url = "https://example.com/` + m2s14 + `";`, 0},
		{"code after closed block comment ignored", "/* ok */ const x = \"" + t1 + "\";", 0},
		{"glob ignored", `include: ["src/**/*.ts"], // ok`, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := checkStoryIDs(map[string]string{"a.ts": tt.content}); len(got) != tt.want {
				t.Fatalf("got %v, want %d issues", got, tt.want)
			}
		})
	}
}

func TestCheckCommitMessage(t *testing.T) {
	tests := []struct {
		name string
		msg  string
		ok   bool
	}{
		{"semantic one line", "docs: archive UX1 and UX2\n", true},
		{"scope and editor comments", "fix(sync): keep the passphrase\n\n# Please enter the commit message\n", true},
		{"git generated", "Merge branch 'x'\n", true},
		{"no type", "archive UX1\n", false},
		{"unknown type", "update: archive UX1\n", false},
		{"two lines", "feat: add x\n\nbody text\n", false},
		{"attribution", "feat: add x\n\nCo-Authored-By: Someone <a@b>\n", false},
		{"attribution in the subject", "feat: add x, generated with a tool\n", false},
		{"empty", "\n# only comments\n", false},
		{"CRLF", "docs: x\r\n", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := checkCommitMessage(tt.msg)
			if (len(got) == 0) != tt.ok {
				t.Fatalf("got %v, want ok=%v", got, tt.ok)
			}
		})
	}
}

func TestCheckStaged(t *testing.T) {
	tests := []struct {
		name     string
		files    []string
		skip     bool
		errors   int
		warnings int
	}{
		{"decision with changelog", []string{"docs/decisions/sync-backups.md", "docs/decisions/changelog.md"}, false, 0, 0},
		{"index without changelog", []string{"docs/technical-decisions.md"}, false, 1, 0},
		{"area file without changelog", []string{"docs/decisions/testing.md"}, false, 1, 0},
		{"typo fix allowed by the user", []string{"docs/decisions/testing.md"}, true, 0, 0},
		{"code with docs", []string{"internal/sync/send.go", "docs/backlog.md"}, false, 0, 0},
		{"code without docs warns only", []string{"internal/sync/send.go"}, false, 0, 1},
		{"frontend code without docs", []string{"frontend/src/lib/x.ts"}, false, 0, 1},
		{"tests only", []string{"internal/sync/send_test.go", "frontend/src/lib/x.test.ts", "frontend/e2e/a.spec.ts"}, false, 0, 0},
		{"backlog only", []string{"docs/backlog.md"}, false, 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := checkStaged(tt.files, tt.skip)
			if len(got.Errors) != tt.errors || len(got.Warnings) != tt.warnings {
				t.Fatalf("got %+v, want %d errors and %d warnings", got, tt.errors, tt.warnings)
			}
		})
	}
}

func TestApplyAllowlist(t *testing.T) {
	issues := []Issue{{Rule: "links", File: "a.md", Value: "x.md"}, {Rule: "links", File: "a.md", Value: "y.md"}}
	allow := parseAllowlist("# comment\nlinks | a.md | x.md\nlinks | a.md | gone.md\n")
	got := applyAllowlist(issues, allow)
	if len(got) != 2 || got[0].Value != "y.md" || got[1].Rule != "allowlist" {
		t.Fatalf("want y.md kept and the unused entry reported, got %v", got)
	}
}

func TestExistsMatchesCase(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "docs", "messages"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "docs", "messages", "pt-BR.json"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	r := repo{root}
	for p, want := range map[string]bool{
		"docs/messages/pt-BR.json": true, "docs/messages": true, "docs/messages/": true,
		"docs/messages/pt-br.json": false, "Docs/messages": false, "docs/missing": false,
	} {
		if got := r.exists(p); got != want {
			t.Errorf("exists(%q) = %v, want %v", p, got, want)
		}
	}
}
