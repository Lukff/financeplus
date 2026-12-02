package main

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckTag(t *testing.T) {
	for tag, ok := range map[string]bool{"v0.1.0": true, "0.1.0": false, "v0.1.1": false, "": false, "v0.1.0-rc1": false} {
		if err := checkTag(tag, "0.1.0"); (err == nil) != ok {
			t.Errorf("checkTag(%q) = %v, want ok=%v", tag, err, ok)
		}
	}
}

func TestPackageHoldsOnlyTheBinary(t *testing.T) {
	for _, goos := range []string{"windows", "linux"} {
		t.Run(goos, func(t *testing.T) {
			bin, dist := t.TempDir(), t.TempDir()
			for _, name := range []string{binaryName(goos), "private.db"} {
				if err := os.WriteFile(filepath.Join(bin, name), []byte("data"), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			path, err := packageBinary(bin, dist, "1.2.3", goos, "amd64")
			if err != nil {
				t.Fatal(err)
			}
			if got := filepath.Base(path); got != archiveName("1.2.3", goos, "amd64") {
				t.Errorf("archive = %s", got)
			}
			got, err := entries(path)
			if err != nil || len(got) != 1 || got[0] != binaryName(goos) {
				t.Errorf("entries = %v, %v", got, err)
			}
			if err := writeChecksums(dist); err != nil {
				t.Fatal(err)
			}
			sums, err := os.ReadFile(filepath.Join(dist, checksumsFile))
			if err != nil || !strings.HasSuffix(string(sums), "  "+filepath.Base(path)+"\n") || len(strings.Fields(string(sums))[0]) != 64 {
				t.Errorf("SHA256SUMS = %q, %v", sums, err)
			}
		})
	}
}

func TestVerifyRefusesAnythingElse(t *testing.T) {
	dist := t.TempDir()
	if err := verifyDir(dist); err == nil {
		t.Error("an empty dist passed")
	}
	f, err := os.Create(filepath.Join(dist, "financeplus-1.0.0-windows-amd64.zip"))
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	for _, name := range []string{"financeplus.exe", "local/ledger.db"} {
		if _, err := z.Create(name); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if err := verifyDir(dist); err == nil || !strings.Contains(err.Error(), "local/ledger.db") {
		t.Errorf("verifyDir = %v, want a refusal naming the extra file", err)
	}
}

func TestPreviousTag(t *testing.T) {
	tags := []string{"v0.3.0", "v0.2.0", "v0.1.0"}
	for tag, want := range map[string]string{"v0.3.0": "v0.2.0", "v0.2.0": "v0.1.0", "v0.1.0": "", "v9.9.9": ""} {
		if got := previousTag(tags, tag); got != want {
			t.Errorf("previousTag(%s) = %q, want %q", tag, got, want)
		}
	}
}

func TestRenderNotes(t *testing.T) {
	first := renderNotes("0.1.0", "", nil)
	if !strings.Contains(first, "First release.") || !strings.Contains(first, "Unsigned executables") {
		t.Errorf("first release notes:\n%s", first)
	}
	next := renderNotes("0.2.0", "v0.1.0", []string{"feat: add x", "docs: y", "fix: repair z", "chore: w"})
	for _, want := range []string{"### New\n\n- add x", "### Fixed\n\n- repair z"} {
		if !strings.Contains(next, want) {
			t.Errorf("notes lack %q:\n%s", want, next)
		}
	}
	if strings.Contains(next, "- y") || strings.Contains(next, "- w") {
		t.Errorf("notes list non-app changes:\n%s", next)
	}
	if none := renderNotes("0.2.1", "v0.2.0", []string{"docs: y"}); !strings.Contains(none, "No changes to the app since v0.2.0.") {
		t.Errorf("empty notes:\n%s", none)
	}
}
