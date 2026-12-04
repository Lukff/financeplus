package main

import (
	"archive/zip"
	"os"
	"path/filepath"
	"slices"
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

func TestPackageHoldsTheBinaryAndTheLicenses(t *testing.T) {
	for _, goos := range []string{"windows", "linux"} {
		t.Run(goos, func(t *testing.T) {
			bin, dist := t.TempDir(), t.TempDir()
			for _, name := range []string{binaryName(goos), "private.db"} {
				if err := os.WriteFile(filepath.Join(bin, name), []byte("data"), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			path, err := packageBinary(bin, dist, "1.2.3", goos, "amd64", []byte("license"), "notices")
			if err != nil {
				t.Fatal(err)
			}
			if got := filepath.Base(path); got != archiveName("1.2.3", goos, "amd64") {
				t.Errorf("archive = %s", got)
			}
			got, err := entries(path)
			if err != nil || !slices.Equal(got, []string{binaryName(goos), licenseFile, noticesFile}) {
				t.Errorf("entries = %v, %v", got, err)
			}
			want := []string{filepath.Base(path)}
			if goos == "windows" {
				put(t, filepath.Join(dist, installerName("1.2.3", "amd64")), "setup")
				want = []string{installerName("1.2.3", "amd64"), filepath.Base(path)}
			} else {
				put(t, filepath.Join(dist, debName("1.2.3", "amd64")), "package")
				want = []string{debName("1.2.3", "amd64"), filepath.Base(path)}
			}
			if err := writeChecksums(dist); err != nil {
				t.Fatal(err)
			}
			sums, err := os.ReadFile(filepath.Join(dist, checksumsFile))
			if err != nil {
				t.Fatal(err)
			}
			var listed []string
			for _, line := range strings.Split(strings.TrimSuffix(string(sums), "\n"), "\n") {
				sum, name, ok := strings.Cut(line, "  ")
				if !ok || len(sum) != 64 {
					t.Errorf("SHA256SUMS line %q", line)
				}
				listed = append(listed, name)
			}
			if !slices.Equal(listed, want) {
				t.Errorf("SHA256SUMS lists %q, want %q", listed, want)
			}
		})
	}
}

func TestVerifyRefusesAnythingElse(t *testing.T) {
	dist := t.TempDir()
	if err := verifyDir(dist); err == nil {
		t.Error("an empty dist passed")
	}
	put(t, filepath.Join(dist, installerName("1.0.0", "amd64")), "setup")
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

func TestVerifyRefusesABinaryWithoutNotices(t *testing.T) {
	dist := t.TempDir()
	put(t, filepath.Join(dist, installerName("1.0.0", "amd64")), "setup")
	f, err := os.Create(filepath.Join(dist, "financeplus-1.0.0-windows-amd64.zip"))
	if err != nil {
		t.Fatal(err)
	}
	if err := writeZip(f, []archiveEntry{{"financeplus.exe", 0o755, nil}}); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if err := verifyDir(dist); err == nil || !strings.Contains(err.Error(), noticesFile) {
		t.Errorf("verifyDir = %v, want a refusal naming the missing notices", err)
	}
}

// A release carries each Windows archive with its installer, and no other executable.
func TestVerifyPairsInstallersWithArchives(t *testing.T) {
	zipped := archiveName("1.0.0", "windows", "amd64")
	setup := installerName("1.0.0", "amd64")
	for name, c := range map[string]struct {
		extra []string
		want  string
	}{
		"paired":                  {[]string{setup}, ""},
		"archive alone":           {nil, setup},
		"another executable":      {[]string{setup, "financeplus.exe"}, "financeplus.exe"},
		"installer of no archive": {[]string{setup, installerName("0.9.0", "amd64")}, "0.9.0"},
	} {
		t.Run(name, func(t *testing.T) {
			dist := t.TempDir()
			f, err := os.Create(filepath.Join(dist, zipped))
			if err != nil {
				t.Fatal(err)
			}
			files := []archiveEntry{{"financeplus.exe", 0o755, nil}, {licenseFile, 0o644, nil}, {noticesFile, 0o644, nil}}
			if err := writeZip(f, files); err != nil {
				t.Fatal(err)
			}
			if err := f.Close(); err != nil {
				t.Fatal(err)
			}
			for _, extra := range c.extra {
				put(t, filepath.Join(dist, extra), "setup")
			}
			err = verifyDir(dist)
			if c.want == "" && err != nil || c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)) {
				t.Errorf("verifyDir = %v, want %q", err, c.want)
			}
		})
	}
}

// A release carries each Linux archive with its Debian package, and no other package.
func TestVerifyPairsPackagesWithArchives(t *testing.T) {
	tarred := archiveName("1.0.0", "linux", "amd64")
	deb := debName("1.0.0", "amd64")
	for name, c := range map[string]struct {
		extra []string
		want  string
	}{
		"paired":                {[]string{deb}, ""},
		"archive alone":         {nil, deb},
		"another package":       {[]string{deb, "financeplus.deb"}, "financeplus.deb"},
		"package of no archive": {[]string{deb, debName("0.9.0", "amd64")}, "0.9.0"},
	} {
		t.Run(name, func(t *testing.T) {
			dist := t.TempDir()
			f, err := os.Create(filepath.Join(dist, tarred))
			if err != nil {
				t.Fatal(err)
			}
			files := []archiveEntry{{"financeplus", 0o755, nil}, {licenseFile, 0o644, nil}, {noticesFile, 0o644, nil}}
			if err := writeTarGz(f, files); err != nil {
				t.Fatal(err)
			}
			if err := f.Close(); err != nil {
				t.Fatal(err)
			}
			for _, extra := range c.extra {
				put(t, filepath.Join(dist, extra), "package")
			}
			err = verifyDir(dist)
			if c.want == "" && err != nil || c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)) {
				t.Errorf("verifyDir = %v, want %q", err, c.want)
			}
		})
	}
}

func put(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Code a module copied from elsewhere keeps its license next to it, below the module root.
func TestGoComponentsTakeNestedLicenses(t *testing.T) {
	root, bare := t.TempDir(), t.TempDir()
	put(t, filepath.Join(root, "LICENSE"), "root license")
	put(t, filepath.Join(root, "internal", "copied", "LICENSE.txt"), "copied license")
	put(t, filepath.Join(root, "internal", "copied", "code.go"), "package copied")
	put(t, filepath.Join(root, "unused", "LICENSE"), "not linked")
	line := "v1.0.0|example.com/m|" + filepath.Join(root, "internal", "copied") + "|" + root
	got, err := goComponents(line + "\n")
	if err != nil || len(got) != 1 || !slices.Equal(got[0].texts, []string{"copied license", "root license"}) {
		t.Errorf("components = %+v, %v", got, err)
	}
	if _, err := goComponents("v1.0.0|example.com/bare|" + bare + "|" + bare); err == nil {
		t.Error("a module without a license passed")
	}
}

func TestNpmComponentWithoutALicenseFile(t *testing.T) {
	dir := t.TempDir()
	c, err := npmComponent("tiny", "1.0.0", dir, "MIT", "Some Author")
	if err != nil || !strings.Contains(c.texts[0], "Copyright (c) Some Author") {
		t.Errorf("component = %+v, %v", c, err)
	}
	for _, bad := range [][2]string{{"MIT", ""}, {"ISC", "Some Author"}} {
		if _, err := npmComponent("tiny", "1.0.0", dir, bad[0], bad[1]); err == nil {
			t.Errorf("%v passed without a license file", bad)
		}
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
