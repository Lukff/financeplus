package main

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"path"
	"regexp"
	"strings"
)

// checkGofmt reports Go source files whose LF-normalized text is not gofmt-formatted.
func checkGofmt(code map[string]string) []Issue {
	var out []Issue
	for _, name := range sortedKeys(code) {
		if !strings.HasSuffix(name, ".go") {
			continue
		}
		norm := strings.ReplaceAll(code[name], "\r\n", "\n")
		formatted, err := format.Source([]byte(norm))
		if err != nil {
			out = append(out, Issue{"gofmt", name, name, fmt.Sprintf("parse error: %v", err)})
			continue
		}
		if string(formatted) != norm {
			out = append(out, Issue{"gofmt", name, name, "file is not gofmt-formatted (run gofmt -w)"})
		}
	}
	return out
}

// checkNoFloatMoney reports float32/float64 types in structs or function signatures under
// internal/ and services/ (production files only); money must be int64 centavos.
func checkNoFloatMoney(code map[string]string) []Issue {
	var out []Issue
	fset := token.NewFileSet()
	for _, name := range sortedKeys(code) {
		if !isProdGoUnder(name, "internal/", "services/") {
			continue
		}
		f, err := parser.ParseFile(fset, name, code[name], 0)
		if err != nil {
			continue
		}
		var firstLine int
		var firstType string
		ast.Inspect(f, func(n ast.Node) bool {
			if firstLine != 0 {
				return false
			}
			switch x := n.(type) {
			case *ast.StructType:
				if x.Fields != nil {
					for _, fld := range x.Fields.List {
						if t := findFloatIdent(fld.Type); t != "" {
							firstLine = fset.Position(fld.Pos()).Line
							firstType = t
							return false
						}
					}
				}
			case *ast.FuncType:
				for _, list := range []*ast.FieldList{x.Params, x.Results} {
					if list == nil {
						continue
					}
					for _, fld := range list.List {
						if t := findFloatIdent(fld.Type); t != "" {
							firstLine = fset.Position(fld.Pos()).Line
							firstType = t
							return false
						}
					}
				}
			}
			return true
		})
		if firstLine != 0 {
			out = append(out, Issue{
				"no-float-money", name, name,
				fmt.Sprintf("line %d: %s in struct or signature (money must be int64 centavos; allowlist if non-monetary)", firstLine, firstType),
			})
		}
	}
	return out
}

func findFloatIdent(expr ast.Expr) string {
	var found string
	ast.Inspect(expr, func(n ast.Node) bool {
		if found != "" {
			return false
		}
		if id, ok := n.(*ast.Ident); ok && (id.Name == "float32" || id.Name == "float64") {
			found = id.Name
			return false
		}
		return true
	})
	return found
}

var sqlLedgerIDCol = regexp.MustCompile(`(?i)\bledger_id\b`)

// checkNoLedgerMixing reports package-level *sql.DB/*sql.Tx variables in production Go code and
// ledger_id columns in SQL migrations or internal/db/ queries.
func checkNoLedgerMixing(code map[string]string, migrations map[string]string) []Issue {
	var out []Issue
	fset := token.NewFileSet()
	for _, name := range sortedKeys(code) {
		if !isProdGoUnder(name, "internal/", "services/", "main.go") {
			continue
		}
		f, err := parser.ParseFile(fset, name, code[name], 0)
		if err != nil {
			continue
		}
		for _, decl := range f.Decls {
			gd, ok := decl.(*ast.GenDecl)
			if !ok || gd.Tok != token.VAR {
				continue
			}
			for _, spec := range gd.Specs {
				vs, ok := spec.(*ast.ValueSpec)
				if !ok || vs.Type == nil {
					continue
				}
				if isSQLHandleType(vs.Type) {
					out = append(out, Issue{"no-ledger-mixing", name, "global-db", "package-level *sql.DB or *sql.Tx variable is forbidden"})
				}
			}
		}
	}
	for _, name := range sortedKeys(migrations) {
		for i, line := range strings.Split(strings.ReplaceAll(migrations[name], "\r\n", "\n"), "\n") {
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, "--") {
				continue
			}
			if sqlLedgerIDCol.MatchString(trimmed) {
				out = append(out, Issue{"no-ledger-mixing", name, "ledger_id", fmt.Sprintf("line %d: ledger_id is forbidden in schema", i+1)})
			}
		}
	}
	return out
}

func isSQLHandleType(expr ast.Expr) bool {
	star, ok := expr.(*ast.StarExpr)
	if !ok {
		return false
	}
	sel, ok := star.X.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	pkg, ok := sel.X.(*ast.Ident)
	return ok && pkg.Name == "sql" && (sel.Sel.Name == "DB" || sel.Sel.Name == "Tx")
}

// checkServiceErrors reports exported functions/methods in services/ that construct errors with
// errors.New or fmt.Errorf instead of returning typed domain errors (errs.New).
func checkServiceErrors(code map[string]string) []Issue {
	var out []Issue
	fset := token.NewFileSet()
	for _, name := range sortedKeys(code) {
		if !isProdGoUnder(name, "services/") {
			continue
		}
		f, err := parser.ParseFile(fset, name, code[name], 0)
		if err != nil {
			continue
		}
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil || !ast.IsExported(fn.Name.Name) {
				continue
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				pkg, ok := sel.X.(*ast.Ident)
				if !ok {
					return true
				}
				if (pkg.Name == "errors" && sel.Sel.Name == "New") || (pkg.Name == "fmt" && sel.Sel.Name == "Errorf") {
					line := fset.Position(call.Pos()).Line
					out = append(out, Issue{
						"service-errors", name, fmt.Sprintf("%s.%s", pkg.Name, sel.Sel.Name),
						fmt.Sprintf("line %d: exported service %s builds %s.%s (use errs.New or return core error)", line, fn.Name.Name, pkg.Name, sel.Sel.Name),
					})
				}
				return true
			})
		}
	}
	return out
}

// checkSQLRows checks that every Query/QueryContext result variable in internal/db/ is closed
// and has its .Err() checked in the same function (or passed to a scan helper that does both).
func checkSQLRows(code map[string]string) []Issue {
	fset := token.NewFileSet()
	var funcs []*ast.FuncDecl
	fileOf := map[*ast.FuncDecl]string{}
	safeScanners := map[string]bool{}

	for _, name := range sortedKeys(code) {
		if !isProdGoUnder(name, "internal/db/") {
			continue
		}
		f, err := parser.ParseFile(fset, name, code[name], 0)
		if err != nil {
			continue
		}
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			funcs = append(funcs, fn)
			fileOf[fn] = name
			if fn.Recv == nil && fnClosesAndChecksRowsParam(fn) {
				safeScanners[fn.Name.Name] = true
			}
		}
	}

	var out []Issue
	for _, fn := range funcs {
		out = append(out, checkFuncSQLRows(fset, fileOf[fn], fn, safeScanners)...)
	}
	return out
}

func fnClosesAndChecksRowsParam(fn *ast.FuncDecl) bool {
	if fn.Type.Params == nil || len(fn.Type.Params.List) == 0 {
		return false
	}
	var rowsParam string
	for _, fld := range fn.Type.Params.List {
		if star, ok := fld.Type.(*ast.StarExpr); ok {
			if sel, ok := star.X.(*ast.SelectorExpr); ok {
				if pkg, ok := sel.X.(*ast.Ident); ok && pkg.Name == "sql" && sel.Sel.Name == "Rows" {
					if len(fld.Names) > 0 {
						rowsParam = fld.Names[0].Name
					}
				}
			}
		}
	}
	if rowsParam == "" {
		return false
	}
	var closed, checked bool
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok {
			if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
				if id, ok := sel.X.(*ast.Ident); ok && id.Name == rowsParam {
					if sel.Sel.Name == "Close" {
						closed = true
					} else if sel.Sel.Name == "Err" {
						checked = true
					}
				}
			}
		}
		return true
	})
	return closed && checked
}

func checkFuncSQLRows(fset *token.FileSet, file string, fn *ast.FuncDecl, safeScanners map[string]bool) []Issue {
	type querySite struct {
		varName string
		line    int
	}
	var sites []querySite
	closed := map[string]bool{}
	checkedErr := map[string]bool{}

	ast.Inspect(fn.Body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.AssignStmt:
			if len(x.Rhs) == 1 && len(x.Lhs) >= 1 {
				if call, ok := x.Rhs[0].(*ast.CallExpr); ok && isQueryCall(call) {
					if id, ok := x.Lhs[0].(*ast.Ident); ok && id.Name != "_" {
						sites = append(sites, querySite{id.Name, fset.Position(call.Pos()).Line})
					}
				}
			}
		case *ast.CallExpr:
			if sel, ok := x.Fun.(*ast.SelectorExpr); ok {
				if id, ok := sel.X.(*ast.Ident); ok {
					switch sel.Sel.Name {
					case "Close":
						closed[id.Name] = true
					case "Err":
						checkedErr[id.Name] = true
					}
				}
			} else if fnID, ok := x.Fun.(*ast.Ident); ok && safeScanners[fnID.Name] {
				for _, arg := range x.Args {
					if id, ok := arg.(*ast.Ident); ok {
						closed[id.Name] = true
						checkedErr[id.Name] = true
					}
				}
			}
		}
		return true
	})

	var out []Issue
	for _, s := range sites {
		if !closed[s.varName] {
			out = append(out, Issue{"sql-rows", file, s.varName, fmt.Sprintf("line %d: %s not closed (defer %s.Close())", s.line, s.varName, s.varName)})
		}
		if !checkedErr[s.varName] {
			out = append(out, Issue{"sql-rows", file, s.varName, fmt.Sprintf("line %d: %s.Err() not checked", s.line, s.varName)})
		}
	}
	return out
}

func isQueryCall(call *ast.CallExpr) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	return sel.Sel.Name == "Query" || sel.Sel.Name == "QueryContext"
}

// maxCyclomatic caps cyclomatic complexity per Go function. Existing functions above it are
// listed in complexFuncs with their current score and may only shrink.
const maxCyclomatic = 20

var complexFuncs = map[string]int{
	"internal/bookkeeping/batch.go:BatchUpdate":                            58,
	"internal/bookkeeping/details.go:UpdateTransactionSplits":              34,
	"internal/bookkeeping/home_upcoming.go:HomeUpcoming":                   22,
	"internal/bookkeeping/import_forecast.go:ImportWriter.PromoteForecast": 29,
	"internal/bookkeeping/import_undo.go:UndoImport":                       22,
	"internal/bookkeeping/import_undo.go:undoPlan.inspectCreated":          41,
	"internal/bookkeeping/import_undo.go:undoPlan.inspectLink":             22,
	"internal/bookkeeping/installments.go:AnticipateInstallments":          21,
	"internal/bookkeeping/installments.go:ResizeInstallmentPlan":           24,
	"internal/bookkeeping/installments.go:EditInstallments":                30,
	"internal/bookkeeping/installments.go:groupInTx":                       68,
	"internal/bookkeeping/opening.go:SetOpeningBalance":                    26,
	"internal/bookkeeping/preferences.go:normalizePreference":              40,
	"internal/bookkeeping/register.go:UpdateTransaction":                   36,
	"internal/bookkeeping/rules.go:checkRule":                              37,
	"internal/db/all_entries.go:ListAllEntries":                            23,
	"internal/importers/commit.go:Commit":                                  68,
	"internal/importers/forecast_match.go:matchForecasts":                  24,
	"internal/importers/installment_offers.go:offerInstallments":           22,
	"internal/importers/mercadopago/card.go:CardImporter.Parse":            53,
	"internal/importers/mercadopago/mercadopago.go:Importer.Parse":         22,
	"internal/importers/ofx/parse.go:tokenize":                             22,
	"internal/importers/ofx/parse.go:builder.leaf":                         26,
	"internal/importers/pipeline.go:Plan":                                  28,
	"internal/importers/pipeline.go:classify":                              40,
	"internal/ledgers/password.go:verifyPassword":                          21,
	"internal/reports/cashflow.go:CashFlow":                                87,
	"internal/reports/compare.go:SpendingByTags":                           21,
	"internal/reports/tag_monthly.go:SpendingByTagMonthly":                 30,
	"internal/schedule/detect.go:classify":                                 26,
	"internal/schedule/rule.go:Rule.Validate":                              36,
	"internal/sync/add.go:AddFromFolder":                                   22,
	"internal/sync/receive.go:Syncer.receive":                              32,
	"internal/sync/restore.go:Syncer.Restore":                              24,
	"internal/sync/send.go:Syncer.send":                                    52,
	"tools/docscheck/repo.go:checkRepository":                              22,
}

// checkComplexity reports production Go functions above maxCyclomatic (or above their ratchet).
func checkComplexity(code map[string]string) []Issue {
	var out []Issue
	fset := token.NewFileSet()
	for _, name := range sortedKeys(code) {
		if !isProdGoUnder(name, "main.go", "internal/", "services/", "tools/") {
			continue
		}
		f, err := parser.ParseFile(fset, name, code[name], 0)
		if err != nil {
			continue
		}
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			key := name + ":" + funcDeclName(fn)
			c := cyclomatic(fn.Body)
			limit, listed := complexFuncs[key]
			if !listed {
				limit = maxCyclomatic
			}
			if c > limit {
				out = append(out, Issue{
					"complexity", name, key,
					fmt.Sprintf("%s has cyclomatic complexity %d (limit %d)", funcDeclName(fn), c, limit),
				})
			}
		}
	}
	return out
}

func funcDeclName(fn *ast.FuncDecl) string {
	if fn.Recv == nil || len(fn.Recv.List) == 0 {
		return fn.Name.Name
	}
	t := fn.Recv.List[0].Type
	if star, ok := t.(*ast.StarExpr); ok {
		t = star.X
	}
	if id, ok := t.(*ast.Ident); ok {
		return id.Name + "." + fn.Name.Name
	}
	return fn.Name.Name
}

func cyclomatic(body *ast.BlockStmt) int {
	c := 1
	ast.Inspect(body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.IfStmt, *ast.ForStmt, *ast.RangeStmt:
			c++
		case *ast.CaseClause:
			if x.List != nil {
				c++
			}
		case *ast.CommClause:
			if x.Comm != nil {
				c++
			}
		case *ast.BinaryExpr:
			if x.Op == token.LAND || x.Op == token.LOR {
				c++
			}
		}
		return true
	})
	return c
}

var (
	legacyExportLet   = regexp.MustCompile(`(?m)^\s*export\s+let\b`)
	legacyReactiveLbl = regexp.MustCompile(`(?m)^\s*\$:`)
	legacyDispatcher  = regexp.MustCompile(`\bcreateEventDispatcher\b`)
	legacySvelteStore = regexp.MustCompile(`from\s+["']svelte/store["']`)
)

// checkSvelteRunes reports legacy Svelte 3/4 patterns under frontend/src/.
func checkSvelteRunes(code map[string]string) []Issue {
	var out []Issue
	for _, name := range sortedKeys(code) {
		if !strings.HasPrefix(name, "frontend/src/") || strings.Contains(name, ".test.") {
			continue
		}
		if !(strings.HasSuffix(name, ".svelte") || strings.HasSuffix(name, ".ts")) {
			continue
		}
		src := code[name]
		if legacyExportLet.MatchString(src) {
			out = append(out, Issue{"svelte-runes", name, "export let", "legacy `export let` found (use $props())"})
		}
		if strings.HasSuffix(name, ".svelte") && legacyReactiveLbl.MatchString(src) {
			out = append(out, Issue{"svelte-runes", name, "$:", "legacy `$:` reactive statement found (use $derived or $effect)"})
		}
		if legacyDispatcher.MatchString(src) {
			out = append(out, Issue{"svelte-runes", name, "createEventDispatcher", "legacy createEventDispatcher found (use callback props)"})
		}
		if legacySvelteStore.MatchString(src) {
			out = append(out, Issue{"svelte-runes", name, "svelte/store", "legacy svelte/store import found (use runes)"})
		}
	}
	return out
}

// checkI18nUnused reports keys in frontend/messages/pt-br.json that are never referenced in frontend/src/.
func checkI18nUnused(messagesJSON string, code map[string]string) []Issue {
	if strings.TrimSpace(messagesJSON) == "" {
		return nil
	}
	var raw map[string]any
	if err := json.Unmarshal([]byte(messagesJSON), &raw); err != nil {
		return []Issue{{"i18n-unused", "frontend/messages/pt-br.json", "json", err.Error()}}
	}
	var corpus strings.Builder
	for _, name := range sortedKeys(code) {
		if strings.HasPrefix(name, "frontend/src/") {
			corpus.WriteString(code[name])
			corpus.WriteByte('\n')
		}
	}
	allSrc := corpus.String()
	var out []Issue
	for _, k := range sortedKeys(raw) {
		if k == "$schema" {
			continue
		}
		if !strings.Contains(allSrc, "m."+k) && !strings.Contains(allSrc, `m["`+k+`"]`) && !strings.Contains(allSrc, `m['`+k+`']`) {
			out = append(out, Issue{"i18n-unused", "frontend/messages/pt-br.json", k, fmt.Sprintf("unused message key %q", k)})
		}
	}
	return out
}

var hardcodedChannel = regexp.MustCompile(`channel\s*:\s*["'](?:msedge|chrome|chromium)`)

// checkPlaywrightChannel refuses hardcoded branded browser channels in Playwright/Vitest configs.
func checkPlaywrightChannel(configs map[string]string) []Issue {
	var out []Issue
	for _, name := range sortedKeys(configs) {
		if hardcodedChannel.MatchString(configs[name]) {
			out = append(out, Issue{"playwright-channel", name, "channel", "hardcoded browser channel is forbidden (use Playwright bundled Chromium)"})
		}
	}
	return out
}

var privateKeyHeader = regexp.MustCompile(`-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----`)

// checkPrivacyStaged refuses staged files that violate the repository privacy rules or contain private keys.
func checkPrivacyStaged(staged []string, readStaged func(string) (string, error)) []Issue {
	var out []Issue
	for _, f := range staged {
		if isForbiddenStagedPath(f) {
			out = append(out, Issue{"privacy-staged", f, f, "real financial data, local/ or database files must never be committed"})
			continue
		}
		if readStaged == nil {
			continue
		}
		content, err := readStaged(f)
		if err != nil {
			continue
		}
		if privateKeyHeader.MatchString(content) {
			out = append(out, Issue{"privacy-staged", f, "PRIVATE KEY", "private key material must never be committed"})
		}
	}
	return out
}

func isForbiddenStagedPath(f string) bool {
	if strings.HasPrefix(f, "local/") {
		return true
	}
	ext := strings.ToLower(path.Ext(f))
	switch ext {
	case ".db", ".db-wal", ".db-shm", ".age":
		return true
	case ".ofx", ".csv", ".xlsx", ".pdf":
		return !strings.HasPrefix(f, "testdata/")
	}
	return false
}

func isProdGoUnder(name string, prefixes ...string) bool {
	if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
		return false
	}
	for _, p := range prefixes {
		if name == p || strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}
