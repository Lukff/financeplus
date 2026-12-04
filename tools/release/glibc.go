package main

import (
	"debug/elf"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var declaredGlibcLine = regexp.MustCompile(`(?m)^\s*- libc6 \(>= ([0-9.]+)\)`)

// checkGlibc refuses a Linux binary that needs a newer glibc than the package declares: it would
// install on a system where it cannot start.
func checkGlibc(binary, config string) error {
	text, err := os.ReadFile(config)
	if err != nil {
		return err
	}
	declared := declaredGlibcLine.FindSubmatch(text)
	if declared == nil {
		return fmt.Errorf("%s: no \"libc6 (>= x.y)\" dependency", config)
	}
	f, err := elf.Open(binary)
	if err != nil {
		return fmt.Errorf("read %s: %w", binary, err)
	}
	defer f.Close()
	symbols, err := f.ImportedSymbols()
	if err != nil {
		return fmt.Errorf("symbols of %s: %w", binary, err)
	}
	var versions []string
	for _, s := range symbols {
		versions = append(versions, s.Version)
	}
	if needed := newestGlibc(versions); olderVersion(string(declared[1]), needed) {
		return fmt.Errorf("%s needs glibc %s, but %s declares %s", binary, needed, config, declared[1])
	}
	return nil
}

// newestGlibc is the highest numbered "GLIBC_x.y" among symbol versions, empty without any.
func newestGlibc(versions []string) string {
	newest := ""
	for _, v := range versions {
		number, ok := strings.CutPrefix(v, "GLIBC_")
		if ok && numbers(number) != nil && olderVersion(newest, number) {
			newest = number
		}
	}
	return newest
}

// olderVersion reports whether dotted version a comes before b.
func olderVersion(a, b string) bool {
	return slices.Compare(numbers(a), numbers(b)) < 0
}

// numbers splits a dotted version, nil when a part is not a number.
func numbers(version string) []int {
	var parts []int
	for _, p := range strings.Split(version, ".") {
		n, err := strconv.Atoi(p)
		if err != nil {
			return nil
		}
		parts = append(parts, n)
	}
	return parts
}
