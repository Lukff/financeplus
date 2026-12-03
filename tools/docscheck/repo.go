package main

import (
	_ "embed"
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

//go:embed allowlist.txt
var allowlistText string

// Size budgets in bytes (LF line endings). Exceeding one means: archive finished parts or split.
var sizeBudgets = map[string]int{
	"AGENTS.md":                   14 * 1024,
	"docs/technical-decisions.md": 25 * 1024,
	"docs/backlog.md":             60 * 1024,
}

const decisionsFileBudget = 40 * 1024

// Directories never scanned for Markdown or code.
var skipDirs = map[string]bool{
	".git": true, "node_modules": true, "local": true, "bin": true, "build": true, "dist": true,
	".e2e-dist": true, "test-results": true, "bindings": true, "worktrees": true,
}

var skipCodeDirs = map[string]bool{
	"internal/db/migrations":     true,
	"frontend/src/lib/design":    true,
	"frontend/src/lib/paraglide": true,
	"frontend/bindings":          true,
}

var codeRoots = []string{
	"main.go", "internal", "services", "tools",
	"frontend/src", "frontend/e2e",
	"frontend/vite.config.ts", "frontend/vitest.config.ts", "frontend/playwright.config.ts",
}

type repo struct{ root string }

func findRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("go.mod not found above the working directory")
		}
		dir = parent
	}
}

// exists matches every name exactly, case included, so a path that only resolves on a
// case-insensitive disk (Windows) fails here too and not first on Linux.
func (r repo) exists(slash string) bool {
	clean := path.Clean(slash)
	if clean == "." || strings.HasPrefix(clean, "..") {
		_, err := os.Stat(filepath.Join(r.root, filepath.FromSlash(clean)))
		return err == nil
	}
	dir := r.root
	for _, name := range strings.Split(clean, "/") {
		entries, err := os.ReadDir(dir)
		if err != nil || !slices.ContainsFunc(entries, func(e os.DirEntry) bool { return e.Name() == name }) {
			return false
		}
		dir = filepath.Join(dir, name)
	}
	return true
}

func (r repo) read(slash string) (string, error) {
	b, err := os.ReadFile(filepath.Join(r.root, filepath.FromSlash(slash)))
	return strings.ReplaceAll(string(b), "\r\n", "\n"), err
}

func (r repo) markdown() (map[string]string, error) {
	files := map[string]string{}
	err := filepath.WalkDir(r.root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p != r.root && skipDirs[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(d.Name(), ".md") {
			return nil
		}
		rel, _ := filepath.Rel(r.root, p)
		rel = filepath.ToSlash(rel)
		c, err := r.read(rel)
		files[rel] = c
		return err
	})
	return files, err
}

func (r repo) listDir(slash string, wantDirs bool, suffix string) ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(r.root, filepath.FromSlash(slash)))
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() == wantDirs && strings.HasSuffix(e.Name(), suffix) {
			out = append(out, e.Name())
		}
	}
	return out, nil
}

func (r repo) goImports(dirs ...string) (map[string][]string, error) {
	out := map[string][]string{}
	fset := token.NewFileSet()
	for _, d := range dirs {
		err := filepath.WalkDir(filepath.Join(r.root, d), func(p string, e fs.DirEntry, err error) error {
			if err != nil || e.IsDir() || !strings.HasSuffix(p, ".go") {
				return err
			}
			f, err := parser.ParseFile(fset, p, nil, parser.ImportsOnly)
			if err != nil {
				return err
			}
			rel, _ := filepath.Rel(r.root, p)
			for _, imp := range f.Imports {
				v, _ := strconv.Unquote(imp.Path.Value)
				out[filepath.ToSlash(rel)] = append(out[filepath.ToSlash(rel)], v)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

func isCodeFile(name string) bool {
	return strings.HasSuffix(name, ".go") || strings.HasSuffix(name, ".ts") ||
		strings.HasSuffix(name, ".svelte") || strings.HasSuffix(name, ".css")
}

func (r repo) codeFiles() (map[string]string, error) {
	files := map[string]string{}
	for _, root := range codeRoots {
		err := filepath.WalkDir(filepath.Join(r.root, filepath.FromSlash(root)), func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			rel, _ := filepath.Rel(r.root, p)
			rel = filepath.ToSlash(rel)
			if d.IsDir() {
				if (p != r.root && skipDirs[d.Name()]) || skipCodeDirs[rel] {
					return filepath.SkipDir
				}
				return nil
			}
			if !isCodeFile(d.Name()) {
				return nil
			}
			c, err := r.read(rel)
			files[rel] = c
			return err
		})
		if err != nil {
			return nil, err
		}
	}
	return files, nil
}

// checkRepository runs every docs and code-layout rule on the repository and filters the
// allowlist. Allowlist entries that match nothing are reported too.
func checkRepository(r repo) ([]Issue, error) {
	md, err := r.markdown()
	if err != nil {
		return nil, err
	}
	var issues []Issue
	issues = append(issues, checkLinks(md, r.exists)...)

	living := map[string]string{}
	for name, c := range md {
		if name == "AGENTS.md" || name == "docs/technical-decisions.md" || name == "docs/backlog.md" ||
			(strings.HasPrefix(name, "docs/decisions/") && name != "docs/decisions/changelog.md") {
			living[name] = c
		}
	}
	issues = append(issues, checkPaths(living, r.exists)...)

	dirs, err := r.listDir("internal", true, "")
	if err != nil {
		return nil, err
	}
	issues = append(issues, checkPackageMap(md["AGENTS.md"], dirs)...)

	for index, folder := range map[string]string{"docs/backlog.md": "docs/backlog", "docs/technical-decisions.md": "docs/decisions"} {
		names, err := r.listDir(folder, false, ".md")
		if err != nil {
			return nil, err
		}
		issues = append(issues, checkIndexed(index, md[index], folder, names)...)
	}

	for name, limit := range sizeBudgets {
		issues = append(issues, checkSize(name, len(md[name]), limit)...)
	}
	for name, c := range md {
		if strings.HasPrefix(name, "docs/decisions/") && path.Base(name) != "changelog.md" {
			issues = append(issues, checkSize(name, len(c), decisionsFileBudget)...)
		}
	}

	issues = append(issues, checkChangelog("docs/decisions/changelog.md", md["docs/decisions/changelog.md"])...)
	issues = append(issues, checkOpenChecks("docs/backlog.md", md["docs/backlog.md"])...)

	imports, err := r.goImports("internal", "services")
	if err != nil {
		return nil, err
	}
	issues = append(issues, checkNoWails(imports)...)

	code, err := r.codeFiles()
	if err != nil {
		return nil, err
	}
	issues = append(issues, checkStoryIDs(code)...)
	issues = append(issues, checkOneWritePath(code)...)
	issues = append(issues, checkFileSize(code)...)
	issues = append(issues, checkErrorCodes(code)...)
	issues = append(issues, checkGofmt(code)...)
	issues = append(issues, checkNoFloatMoney(code)...)
	issues = append(issues, checkServiceErrors(code)...)
	issues = append(issues, checkSQLRows(code)...)
	issues = append(issues, checkComplexity(code)...)
	issues = append(issues, checkSvelteRunes(code)...)

	migrations, err := r.readGlob("internal/db/migrations", ".sql")
	if err != nil {
		return nil, err
	}
	issues = append(issues, checkNoLedgerMixing(code, migrations)...)

	ptBR, err := r.read("frontend/messages/pt-BR.json")
	if err != nil {
		return nil, err
	}
	issues = append(issues, checkI18nUnused(ptBR, code)...)

	configs := map[string]string{}
	for _, cfg := range []string{"frontend/playwright.config.ts", "frontend/vitest.config.ts"} {
		if c, ok := code[cfg]; ok {
			configs[cfg] = c
		}
	}
	issues = append(issues, checkPlaywrightChannel(configs)...)
	issues = append(issues, checkVersionFiles(r.read)...)
	issues = append(issues, checkVCSStamp(r.read)...)

	return applyAllowlist(issues, parseAllowlist(allowlistText)), nil
}

func (r repo) readGlob(dir, suffix string) (map[string]string, error) {
	names, err := r.listDir(dir, false, suffix)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(names))
	for _, n := range names {
		rel := dir + "/" + n
		c, err := r.read(rel)
		if err != nil {
			return nil, err
		}
		out[rel] = c
	}
	return out, nil
}

type allowEntry struct{ rule, file, value string }

func parseAllowlist(text string) []allowEntry {
	var out []allowEntry
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.SplitN(line, " | ", 3)
		if len(parts) != 3 {
			out = append(out, allowEntry{rule: "malformed", value: line})
			continue
		}
		out = append(out, allowEntry{parts[0], parts[1], parts[2]})
	}
	return out
}

// applyAllowlist drops the issues an entry covers and reports entries that cover nothing,
// so the list never keeps a stale exception.
func applyAllowlist(issues []Issue, allow []allowEntry) []Issue {
	used := make([]bool, len(allow))
	var out []Issue
	for _, is := range issues {
		covered := false
		for i, a := range allow {
			if a.rule == is.Rule && a.file == is.File && a.value == is.Value {
				used[i] = true
				covered = true
			}
		}
		if !covered {
			out = append(out, is)
		}
	}
	for i, a := range allow {
		if !used[i] {
			out = append(out, Issue{"allowlist", "tools/docscheck/allowlist.txt", a.value,
				fmt.Sprintf("entry %q | %q | %q matches nothing: remove it", a.rule, a.file, a.value)})
		}
	}
	return out
}
