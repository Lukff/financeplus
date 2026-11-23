package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
)

//go:embed coverage-baseline.json
var coverageBaselineJSON string

var coverLine = regexp.MustCompile(`(?m)^ok\s+(\S+)\s+\S+\s+coverage:\s+([0-9.]+)% of statements`)

func parseCoverageOutput(out string) map[string]float64 {
	got := map[string]float64{}
	for _, m := range coverLine.FindAllStringSubmatch(out, -1) {
		v, err := strconv.ParseFloat(m[2], 64)
		if err == nil {
			got[m[1]] = v
		}
	}
	return got
}

func checkCoverageFloor(got, floor map[string]float64) []Issue {
	var out []Issue
	for _, pkg := range sortedKeys(floor) {
		actual, ok := got[pkg]
		if !ok {
			out = append(out, Issue{"coverage", pkg, pkg, "package missing from go test -cover output"})
			continue
		}
		if actual < floor[pkg] {
			out = append(out, Issue{
				"coverage", pkg, fmt.Sprintf("%.1f%%", actual),
				fmt.Sprintf("coverage %.1f%% dropped below floor %.1f%%", actual, floor[pkg]),
			})
		}
	}
	for _, pkg := range sortedKeys(got) {
		if _, ok := floor[pkg]; !ok {
			out = append(out, Issue{
				"coverage", pkg, fmt.Sprintf("%.1f%%", got[pkg]),
				"new internal package has no floor in coverage-baseline.json (run COVERAGE_WRITE=1 go run ./tools/docscheck coverage)",
			})
		}
	}
	return out
}

func runCoverage(root string, update bool) int {
	cmd := exec.Command("go", "test", "-cover", "./internal/...")
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	if err != nil {
		fmt.Fprintln(os.Stderr, string(out))
		fmt.Fprintf(os.Stderr, "docscheck coverage: go test failed: %v\n", err)
		return 1
	}

	got := parseCoverageOutput(string(out))
	var floor map[string]float64
	if err := json.Unmarshal([]byte(coverageBaselineJSON), &floor); err != nil {
		fail("parse coverage-baseline.json: " + err.Error())
	}

	if update {
		next := map[string]float64{}
		for k, v := range floor {
			next[k] = v
		}
		for pkg, actual := range got {
			rounded := math.Floor(actual)
			if rounded > next[pkg] {
				next[pkg] = rounded
			}
		}
		b, _ := json.MarshalIndent(next, "", "  ")
		p := filepath.Join(root, "tools", "docscheck", "coverage-baseline.json")
		if err := os.WriteFile(p, append(b, '\n'), 0o644); err != nil {
			fail("write coverage-baseline.json: " + err.Error())
		}
		return 0
	}

	if issues := checkCoverageFloor(got, floor); len(issues) > 0 {
		printIssues("coverage floor check failed", issues)
		return 1
	}
	fmt.Printf("docscheck coverage: all %d internal packages meet their floor.\n", len(floor))
	return 0
}
