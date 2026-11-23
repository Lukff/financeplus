package main

import "testing"

func TestCoverageFloor(t *testing.T) {
	sample := "ok  \tfinanceplus/internal/a\t0.5s\tcoverage: 81.4% of statements\n" +
		"\tfinanceplus/internal/migrations\t\tcoverage: 0.0% of statements\n"
	got := parseCoverageOutput(sample)
	if len(got) != 1 || got["financeplus/internal/a"] != 81.4 {
		t.Fatalf("unexpected parse: %v", got)
	}
	if issues := checkCoverageFloor(got, map[string]float64{"financeplus/internal/a": 81.0}); len(issues) != 0 {
		t.Fatalf("meeting floor: %v", issues)
	}
	if issues := checkCoverageFloor(got, map[string]float64{"financeplus/internal/a": 85.0}); len(issues) != 1 {
		t.Fatalf("below floor: %v", issues)
	}
	if issues := checkCoverageFloor(got, map[string]float64{"financeplus/internal/a": 81.0, "financeplus/internal/b": 50.0}); len(issues) != 1 {
		t.Fatalf("missing pkg: %v", issues)
	}
}
