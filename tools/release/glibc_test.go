package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNewestGlibc(t *testing.T) {
	got := newestGlibc([]string{"GLIBC_2.2.5", "", "GLIBC_2.38", "GLIBC_PRIVATE", "GLIBC_2.4", "GTK_4.0"})
	if got != "2.38" {
		t.Errorf("newestGlibc = %q, want 2.38", got)
	}
	if got := newestGlibc(nil); got != "" {
		t.Errorf("newestGlibc(nil) = %q", got)
	}
}

func TestOlderVersion(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{{"2.38", "2.39", true}, {"2.38", "2.38", false}, {"2.4", "2.38", true}, {"2.38", "2.2.5", false}} {
		if got := olderVersion(c.a, c.b); got != c.want {
			t.Errorf("olderVersion(%s, %s) = %v", c.a, c.b, got)
		}
	}
}

func TestCheckGlibcNeedsADeclarationAndABinary(t *testing.T) {
	dir := t.TempDir()
	binary, bare := filepath.Join(dir, "bin"), filepath.Join(dir, "bare.yaml")
	put(t, binary, "not an ELF file")
	put(t, bare, "depends:\n  - libgtk-4-1\n")
	if err := checkGlibc(binary, bare); err == nil {
		t.Error("a package without a libc6 dependency passed")
	}
	// The real configuration declares one, so an unreadable binary is what refuses here.
	config := filepath.Join("..", "..", filepath.FromSlash(debConfig))
	text, err := os.ReadFile(config)
	if err != nil || declaredGlibcLine.FindSubmatch(text) == nil {
		t.Fatalf("%s declares no glibc: %v", config, err)
	}
	if err := checkGlibc(binary, config); err == nil {
		t.Error("a file that is not a binary passed")
	}
}
