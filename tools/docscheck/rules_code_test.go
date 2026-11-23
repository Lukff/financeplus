package main

import (
	"fmt"
	"testing"
)

func TestCheckGofmt(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want int
	}{
		{"formatted", "package p\n\nfunc f() int { return 1 }\n", 0},
		{"unformatted", "package p\nfunc f() int {\nreturn 1\n}\n", 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := checkGofmt(map[string]string{"a.go": tt.src}); len(got) != tt.want {
				t.Fatalf("got %v, want %d issues", got, tt.want)
			}
		})
	}
}

func TestCheckNoFloatMoney(t *testing.T) {
	tests := []struct {
		name string
		file string
		src  string
		want int
	}{
		{"int64 money allowed", "internal/x/a.go", "package x\ntype Entry struct { Amount int64 }\n", 0},
		{"float64 in struct", "internal/x/a.go", "package x\ntype Entry struct { Amount float64 }\n", 1},
		{"float32 in signature", "services/a.go", "package s\nfunc Pay(v float32) {}\n", 1},
		{"tests skipped", "internal/x/a_test.go", "package x\ntype Entry struct { Amount float64 }\n", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := checkNoFloatMoney(map[string]string{tt.file: tt.src}); len(got) != tt.want {
				t.Fatalf("got %v, want %d issues", got, tt.want)
			}
		})
	}
}

func TestCheckNoLedgerMixing(t *testing.T) {
	tests := []struct {
		name string
		code map[string]string
		mig  map[string]string
		want int
	}{
		{
			"clean",
			map[string]string{"internal/db/x.go": "package db\nfunc Open() {}\n"},
			map[string]string{"00001.sql": "-- ledger_id in comment\nCREATE TABLE accounts (id INTEGER);\n"},
			0,
		},
		{
			"global *sql.DB",
			map[string]string{"internal/db/x.go": "package db\nimport \"database/sql\"\nvar globalDB *sql.DB\n"},
			nil,
			1,
		},
		{
			"ledger_id column",
			nil,
			map[string]string{"00002.sql": "ALTER TABLE accounts ADD COLUMN ledger_id TEXT;\n"},
			1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := checkNoLedgerMixing(tt.code, tt.mig); len(got) != tt.want {
				t.Fatalf("got %v, want %d issues", got, tt.want)
			}
		})
	}
}

func TestCheckServiceErrors(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want int
	}{
		{"domain error ok", "package s\nfunc (S) Save() error { return nil }\n", 0},
		{"unexported helper ok", "package s\nimport \"errors\"\nfunc helper() error { return errors.New(\"x\") }\n", 0},
		{"exported errors.New", "package s\nimport \"errors\"\nfunc (S) Save() error { return errors.New(\"bad\") }\n", 1},
		{"exported fmt.Errorf", "package s\nimport \"fmt\"\nfunc (S) Save() error { return fmt.Errorf(\"bad\") }\n", 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := checkServiceErrors(map[string]string{"services/a.go": tt.src}); len(got) != tt.want {
				t.Fatalf("got %v, want %d issues", got, tt.want)
			}
		})
	}
}

func TestCheckSQLRows(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want int
	}{
		{
			"closed and checked",
			"package db\nfunc list(q Q) error {\n  rows, err := q.QueryContext(ctx, \"SELECT 1\")\n  if err != nil { return err }\n  defer rows.Close()\n  return rows.Err()\n}\n",
			0,
		},
		{
			"passed to safe scanner",
			"package db\nimport \"database/sql\"\nfunc list(q Q) error {\n  rows, err := q.QueryContext(ctx, \"SELECT 1\")\n  if err != nil { return err }\n  return scanAll(rows)\n}\nfunc scanAll(rows *sql.Rows) error {\n  defer rows.Close()\n  return rows.Err()\n}\n",
			0,
		},
		{
			"missing Close and Err",
			"package db\nfunc list(q Q) error {\n  rows, _ := q.QueryContext(ctx, \"SELECT 1\")\n  _ = rows\n  return nil\n}\n",
			2,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := checkSQLRows(map[string]string{"internal/db/a.go": tt.src}); len(got) != tt.want {
				t.Fatalf("got %v, want %d issues", got, tt.want)
			}
		})
	}
}

func TestCheckComplexity(t *testing.T) {
	simple := "package p\nfunc f(x int) int {\n if x > 0 { return 1 }\n return 0\n}\n"
	if got := checkComplexity(map[string]string{"internal/x/a.go": simple}); len(got) != 0 {
		t.Fatalf("simple function: %v", got)
	}
	complexSrc := "package p\nfunc f(x int) int {\n"
	for i := 0; i < maxCyclomatic; i++ {
		complexSrc += " if x > 0 { x++ }\n"
	}
	complexSrc += " return x\n}\n"
	if got := checkComplexity(map[string]string{"internal/x/a.go": complexSrc}); len(got) != 1 {
		t.Fatalf("expected 1 complexity issue, got %v", got)
	}
}

func TestCheckSvelteRunes(t *testing.T) {
	tests := []struct {
		name string
		file string
		src  string
		want int
	}{
		{"runes ok", "frontend/src/A.svelte", "<script lang=\"ts\">\nlet { x } = $props();\nlet y = $derived(x + 1);\n</script>", 0},
		{"export let", "frontend/src/A.svelte", "<script>\nexport let x = 1;\n</script>", 1},
		{"legacy reactive", "frontend/src/A.svelte", "<script>\n$: y = x + 1;\n</script>", 1},
		{"createEventDispatcher", "frontend/src/A.svelte", "<script>\nimport { createEventDispatcher } from 'svelte';\n</script>", 1},
		{"svelte/store", "frontend/src/a.ts", "import { writable } from 'svelte/store';", 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := checkSvelteRunes(map[string]string{tt.file: tt.src}); len(got) != tt.want {
				t.Fatalf("got %v, want %d issues", got, tt.want)
			}
		})
	}
}

func TestCheckI18nUnused(t *testing.T) {
	msgs := `{"$schema": "x", "used_key": "Oi", "dead_key": "Tchau"}`
	code := map[string]string{"frontend/src/App.svelte": "<p>{m.used_key()}</p>"}
	got := checkI18nUnused(msgs, code)
	if len(got) != 1 || got[0].Value != "dead_key" {
		t.Fatalf("want dead_key, got %v", got)
	}
}

func TestCheckPlaywrightChannel(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want int
	}{
		{"bundled chromium", "use: { channel: process.env.PW_CHANNEL || undefined }", 0},
		{"hardcoded msedge", "use: { channel: \"msedge\" }", 1},
		{"hardcoded chrome", "use: { channel: 'chrome' }", 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := checkPlaywrightChannel(map[string]string{"frontend/playwright.config.ts": tt.src}); len(got) != tt.want {
				t.Fatalf("got %v, want %d issues", got, tt.want)
			}
		})
	}
}

func TestCheckPrivacyStaged(t *testing.T) {
	tests := []struct {
		name    string
		staged  []string
		content map[string]string
		want    int
	}{
		{"clean testdata", []string{"testdata/importers/ofx/a.ofx", "internal/a.go"}, nil, 0},
		{"db file", []string{"ledger.db"}, nil, 1},
		{"local file", []string{"local/samples/nubank.ofx"}, nil, 1},
		{"real pdf outside testdata", []string{"statement.pdf"}, nil, 1},
		{"private key in source", []string{"internal/key.txt"}, map[string]string{"internal/key.txt": "-----BEGIN OPENSSH " + "PRIVATE KEY-----"}, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			read := func(f string) (string, error) {
				if c, ok := tt.content[f]; ok {
					return c, nil
				}
				return "", fmt.Errorf("not found")
			}
			if got := checkPrivacyStaged(tt.staged, read); len(got) != tt.want {
				t.Fatalf("got %v, want %d issues", got, tt.want)
			}
		})
	}
}
