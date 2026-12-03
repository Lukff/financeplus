package main

import (
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

// Issue is one finding of a rule. Value is what the allowlist matches on.
type Issue struct {
	Rule    string
	File    string
	Value   string
	Message string
}

func (i Issue) String() string {
	if i.File == "" {
		return fmt.Sprintf("%s: %s", i.Rule, i.Message)
	}
	return fmt.Sprintf("%s: %s: %s", i.Rule, i.File, i.Message)
}

var mdLink = regexp.MustCompile(`\]\(([^)\s]+)\)`)

// checkLinks reports relative Markdown links that do not resolve. files maps a slash path
// (relative to the repository root) to its content; exists answers for any slash path.
func checkLinks(files map[string]string, exists func(string) bool) []Issue {
	var out []Issue
	for _, name := range sortedKeys(files) {
		for _, m := range mdLink.FindAllStringSubmatch(stripCodeFences(files[name]), -1) {
			target := m[1]
			if strings.Contains(target, "://") || strings.HasPrefix(target, "mailto:") || strings.HasPrefix(target, "#") {
				continue
			}
			target, _, _ = strings.Cut(target, "#")
			resolved := path.Clean(path.Join(path.Dir(name), target))
			if !exists(resolved) {
				out = append(out, Issue{"links", name, target, fmt.Sprintf("link %q does not resolve", target)})
			}
		}
	}
	return out
}

var codePath = regexp.MustCompile("`((?:docs|internal|services|frontend)/[^`\\s]*)`")

// generatedPaths are git-ignored outputs the docs may name: a clean checkout does not have them.
var generatedPaths = []string{
	"frontend/bindings", "frontend/src/lib/paraglide", "frontend/node_modules",
	"frontend/.e2e-dist", "frontend/.vitest", "frontend/test-results", "frontend/playwright-report",
}

func isGenerated(path string) bool {
	for _, g := range generatedPaths {
		if path == g || strings.HasPrefix(path, g+"/") {
			return true
		}
	}
	return false
}

// checkPaths reports repository paths named in backticks in the living docs that do not exist.
// Paths with glob or placeholder characters and generated outputs are skipped.
func checkPaths(files map[string]string, exists func(string) bool) []Issue {
	var out []Issue
	for _, name := range sortedKeys(files) {
		for _, m := range codePath.FindAllStringSubmatch(files[name], -1) {
			p := m[1]
			if strings.ContainsAny(p, "*<>{}…") {
				continue
			}
			clean, _, _ := strings.Cut(strings.TrimSuffix(p, "/"), ":")
			if !isGenerated(clean) && !exists(clean) {
				out = append(out, Issue{"paths", name, p, fmt.Sprintf("path %q does not exist", p)})
			}
		}
	}
	return out
}

var treeLine = regexp.MustCompile(`(?m)^internal/([a-z0-9_]+)/`)

// checkPackageMap compares the internal/ tree in AGENTS.md with the directories under internal/.
func checkPackageMap(agents string, dirs []string) []Issue {
	listed := map[string]bool{}
	for _, m := range treeLine.FindAllStringSubmatch(agents, -1) {
		listed[m[1]] = true
	}
	actual := map[string]bool{}
	for _, d := range dirs {
		actual[d] = true
	}
	var out []Issue
	for _, d := range dirs {
		if !listed[d] {
			out = append(out, Issue{"package-map", "AGENTS.md", d, fmt.Sprintf("internal/%s/ is missing from the package map", d)})
		}
	}
	for _, d := range sortedKeys(listed) {
		if !actual[d] {
			out = append(out, Issue{"package-map", "AGENTS.md", d, fmt.Sprintf("internal/%s/ is in the package map but does not exist", d)})
		}
	}
	return out
}

// checkIndexed reports files of a folder that its index file never links to.
func checkIndexed(indexName, index string, folder string, names []string) []Issue {
	linked := map[string]bool{}
	for _, m := range mdLink.FindAllStringSubmatch(index, -1) {
		target, _, _ := strings.Cut(m[1], "#")
		linked[path.Clean(path.Join(path.Dir(indexName), target))] = true
	}
	var out []Issue
	for _, n := range names {
		full := folder + "/" + n
		if !linked[full] {
			out = append(out, Issue{"index", indexName, full, fmt.Sprintf("%s is not linked from the index", full)})
		}
	}
	return out
}

// checkSize reports a file over its budget.
func checkSize(name string, size, limit int) []Issue {
	if size <= limit {
		return nil
	}
	return []Issue{{"size", name, name, fmt.Sprintf("%d bytes, budget %d: archive finished parts or split it by area", size, limit)}}
}

var changelogRow = regexp.MustCompile(`(?m)^\| (\d{2}/\d{2}/\d{4}) \|.*$`)

// changelogShortSince is the first date whose rows must stay short (rows before it are history).
var changelogShortSince = time.Date(2026, 11, 14, 0, 0, 0, 0, time.UTC)

const changelogRowMax = 600

// checkChangelog reports rows out of date order and new rows that are too long.
func checkChangelog(name, content string) []Issue {
	var out []Issue
	var prev time.Time
	for _, m := range changelogRow.FindAllStringSubmatch(content, -1) {
		d, err := time.Parse("02/01/2006", m[1])
		if err != nil {
			out = append(out, Issue{"changelog", name, m[1], fmt.Sprintf("bad date %q", m[1])})
			continue
		}
		if d.Before(prev) {
			out = append(out, Issue{"changelog", name, m[1], fmt.Sprintf("row of %s comes after a later date", m[1])})
		}
		prev = d
		if !d.Before(changelogShortSince) && utf8.RuneCountInString(m[0]) > changelogRowMax {
			out = append(out, Issue{"changelog", name, m[1], fmt.Sprintf("row of %s has %d characters (at most %d: what changed, why, which section)", m[1], utf8.RuneCountInString(m[0]), changelogRowMax)})
		}
	}
	return out
}

// checkOpenChecks reports checked items left in the "Open checks" section of the backlog.
func checkOpenChecks(name, content string) []Issue {
	start := strings.Index(content, "\n## Open checks\n")
	if start < 0 {
		return []Issue{{"open-checks", name, "", "no \"## Open checks\" section"}}
	}
	section := content[start+1:]
	if end := strings.Index(section[3:], "\n## "); end >= 0 {
		section = section[:end+3]
	}
	var out []Issue
	for _, line := range strings.Split(section, "\n") {
		if strings.HasPrefix(line, "- [x]") || strings.HasPrefix(line, "- [X]") {
			out = append(out, Issue{"open-checks", name, line, fmt.Sprintf("checked item still listed: %q (remove it once verified)", truncate(line, 80))})
		}
	}
	return out
}

// checkNoWails reports Go files under the core or the services that import Wails.
func checkNoWails(imports map[string][]string) []Issue {
	var out []Issue
	for _, name := range sortedKeys(imports) {
		for _, imp := range imports[name] {
			if strings.HasPrefix(imp, "github.com/wailsapp/") {
				out = append(out, Issue{"no-wails", name, imp, fmt.Sprintf("imports %s (Wails stays in the shell)", imp)})
			}
		}
	}
	return out
}

// writeHelper is the one Go file allowed to open a database transaction on a ledger.
const writeHelper = "internal/db/write.go"

// checkOneWritePath reports Go code outside tests that opens a transaction itself instead of
// going through db.Write, which bumps meta.change_counter (sync reads that counter).
func checkOneWritePath(code map[string]string) []Issue {
	var out []Issue
	for _, name := range sortedKeys(code) {
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") || name == writeHelper {
			continue
		}
		if strings.Contains(code[name], "."+"BeginTx(") {
			out = append(out, Issue{"one-write-path", name, "BeginTx", "opens a transaction itself; use db.Write or db.WriteIf (they bump the change counter)"})
		}
	}
	return out
}

// errorsFile is where the frontend turns domain error codes into text.
const errorsFile = "frontend/src/lib/errors.ts"

var (
	goErrorCode = regexp.MustCompile(`errs\.New\("([a-z0-9_]+)"\)`)
	tsErrorCode = regexp.MustCompile(`(?m)^\s+([a-z0-9_]+):\s*\(`)
)

// checkErrorCodes reports domain error codes created in Go (errs.New) that the frontend does not
// translate: the user would see the generic message instead of what went wrong.
func checkErrorCodes(code map[string]string) []Issue {
	translated := map[string]bool{}
	for _, m := range tsErrorCode.FindAllStringSubmatch(code[errorsFile], -1) {
		translated[m[1]] = true
	}
	seen := map[string]bool{}
	var out []Issue
	for _, name := range sortedKeys(code) {
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") ||
			!(strings.HasPrefix(name, "internal/") || strings.HasPrefix(name, "services/")) {
			continue
		}
		for _, m := range goErrorCode.FindAllStringSubmatch(code[name], -1) {
			if c := m[1]; !translated[c] && !seen[c] {
				seen[c] = true
				out = append(out, Issue{"error-codes", name, c, fmt.Sprintf("error code %q has no text in %s", c, errorsFile)})
			}
		}
	}
	return out
}

// maxFileLines caps a source file (tests and E2E specs aside). Files already above it are listed in
// oversizedFiles with their size when the cap came in: they may shrink, never grow. Lower an entry
// when a file shrinks and drop it once the file is under the cap.
const maxFileLines = 800

var oversizedFiles = map[string]int{
	"frontend/src/mocks/accounts.ts":         2050,
	"frontend/src/screens/ImportFlow.svelte": 1594,
	"frontend/src/screens/Register.svelte":   1510,
	"frontend/src/mocks/imports.ts":          1429,
	"internal/bookkeeping/installments.go":   1019,
}

// checkFileSize reports source files above maxFileLines, or above their oversizedFiles entry.
func checkFileSize(code map[string]string) []Issue {
	var out []Issue
	for _, name := range sortedKeys(code) {
		if strings.HasSuffix(name, "_test.go") || strings.Contains(name, ".test.") || strings.HasPrefix(name, "frontend/e2e/") {
			continue
		}
		lines := strings.Count(code[name], "\n")
		limit, listed := oversizedFiles[name]
		if !listed {
			limit = maxFileLines
		}
		if lines > limit {
			out = append(out, Issue{"file-size", name, fmt.Sprint(lines), fmt.Sprintf("%d lines, limit %d (split it instead of raising the limit)", lines, limit)})
		}
	}
	return out
}

var storyID = regexp.MustCompile(`\b(?:M[1-9]\d*-S[1-9]\d*|UX[1-9]\d*-S[1-9]\d*|T[1-9]\d*)\b`)

// checkStoryIDs reports story or task IDs inside code comments; history belongs in docs/ and git.
func checkStoryIDs(files map[string]string) []Issue {
	var out []Issue
	for _, name := range sortedKeys(files) {
		inBlock, inHTML := false, false
		norm := strings.ReplaceAll(files[name], "\r\n", "\n")
		for i, line := range strings.Split(norm, "\n") {
			comment := lineComments(line, &inBlock, &inHTML)
			for _, id := range storyID.FindAllString(comment, -1) {
				out = append(out, Issue{
					"story-id", name, id,
					fmt.Sprintf("line %d: story or task id %s in comment (keep history in docs/ and git)", i+1, id),
				})
			}
		}
	}
	return out
}

// lineComments extracts comment text on line, tracking multi-line /* */ and <!-- --> blocks.
// Delimiters only start after start-of-line or whitespace so URLs (https://) and globs (*.ts) are ignored.
func lineComments(line string, inBlock, inHTML *bool) string {
	var out strings.Builder
	for i := 0; i < len(line); {
		if *inBlock {
			if end := strings.Index(line[i:], "*/"); end >= 0 {
				out.WriteString(line[i : i+end])
				out.WriteByte(' ')
				*inBlock = false
				i += end + 2
				continue
			}
			out.WriteString(line[i:])
			break
		}
		if *inHTML {
			if end := strings.Index(line[i:], "-->"); end >= 0 {
				out.WriteString(line[i : i+end])
				out.WriteByte(' ')
				*inHTML = false
				i += end + 3
				continue
			}
			out.WriteString(line[i:])
			break
		}
		atBoundary := i == 0 || line[i-1] == ' ' || line[i-1] == '\t'
		if atBoundary && strings.HasPrefix(line[i:], "//") {
			out.WriteString(line[i+2:])
			break
		}
		if atBoundary && strings.HasPrefix(line[i:], "/*") {
			*inBlock = true
			i += 2
			continue
		}
		if atBoundary && strings.HasPrefix(line[i:], "<!--") {
			*inHTML = true
			i += 4
			continue
		}
		i++
	}
	return out.String()
}

var commitSubject = regexp.MustCompile(`^(feat|fix|docs|refactor|test|chore|perf|build|ci|style)(\([^)]+\))?!?: \S`)

var attribution = regexp.MustCompile(`(?i)co-authored-by|generated with`)

// checkCommitMessage applies the commit rules of AGENTS.md to a message as git writes it
// (comment lines start with '#').
func checkCommitMessage(msg string) []Issue {
	var lines []string
	for _, l := range strings.Split(strings.ReplaceAll(msg, "\r\n", "\n"), "\n") {
		if strings.HasPrefix(l, "#") {
			continue
		}
		lines = append(lines, l)
	}
	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}
	if len(lines) == 0 {
		return []Issue{{"commit-msg", "", "", "empty message"}}
	}
	var out []Issue
	if attribution.MatchString(strings.Join(lines, "\n")) {
		out = append(out, Issue{"commit-msg", "", "", "no Co-Authored-By or other attribution line"})
	}
	if len(lines) > 1 {
		out = append(out, Issue{"commit-msg", "", "", "one line only (type: description)"})
	}
	subject := lines[0]
	generated := strings.HasPrefix(subject, "Merge ") || strings.HasPrefix(subject, "Revert \"") ||
		strings.HasPrefix(subject, "fixup! ") || strings.HasPrefix(subject, "squash! ")
	if !generated && !commitSubject.MatchString(subject) {
		out = append(out, Issue{"commit-msg", "", subject, fmt.Sprintf("%q is not \"type: description\" (feat, fix, docs, refactor, test, chore...)", truncate(subject, 80))})
	}
	return out
}

// stagedResult is what the pre-commit hook decides from the staged file names.
type stagedResult struct {
	Errors   []Issue
	Warnings []Issue
}

// checkStaged applies the docs rules to the staged files: a decisions change needs a changelog
// row, and a code change with nothing under docs/ gets a warning (internal refactors need none).
func checkStaged(files []string, skipChangelog bool) stagedResult {
	var r stagedResult
	var decisions, changelog, docs, code bool
	for _, f := range files {
		switch {
		case f == "docs/decisions/changelog.md":
			changelog = true
		case f == "docs/technical-decisions.md" || (strings.HasPrefix(f, "docs/decisions/") && strings.HasSuffix(f, ".md")):
			decisions = true
		}
		if strings.HasPrefix(f, "docs/") {
			docs = true
		}
		if isCode(f) {
			code = true
		}
	}
	if decisions && !changelog && !skipChangelog {
		r.Errors = append(r.Errors, Issue{"pre-commit", "docs/decisions/changelog.md", "",
			"technical decisions changed without a row in docs/decisions/changelog.md"})
	}
	if code && !docs {
		r.Warnings = append(r.Warnings, Issue{"pre-commit", "", "",
			"code changed with nothing under docs/: fine for an internal refactor, otherwise update the story, Open checks or decisions"})
	}
	return r
}

func isCode(f string) bool {
	if strings.HasSuffix(f, "_test.go") || strings.Contains(f, ".test.") || strings.HasPrefix(f, "frontend/e2e/") {
		return false
	}
	return f == "main.go" || strings.HasPrefix(f, "internal/") || strings.HasPrefix(f, "services/") ||
		strings.HasPrefix(f, "frontend/src/")
}

func stripCodeFences(s string) string {
	var b strings.Builder
	in := false
	for _, l := range strings.Split(s, "\n") {
		if strings.HasPrefix(strings.TrimSpace(l), "```") {
			in = !in
			continue
		}
		if !in {
			b.WriteString(l)
			b.WriteByte('\n')
		}
	}
	return b.String()
}

func truncate(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n]) + "…"
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
