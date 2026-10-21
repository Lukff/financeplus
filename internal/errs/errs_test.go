package errs

import (
	"errors"
	"fmt"
	"testing"
)

var errSample = New("sample")

func TestIsMatchesByCodeAcrossParamsAndWrapping(t *testing.T) {
	err := fmt.Errorf("context: %w", errSample.With("n", 3))
	if !errors.Is(err, errSample) {
		t.Fatal("errors.Is should match by code")
	}
	if errors.Is(err, New("other")) {
		t.Fatal("different codes must not match")
	}
}

func TestWithDoesNotMutateSentinel(t *testing.T) {
	_ = errSample.With("n", 1)
	if len(errSample.Params) != 0 {
		t.Fatalf("sentinel mutated: %v", errSample.Params)
	}
}

func TestWithIgnoresDanglingKey(t *testing.T) {
	e := errSample.With("a", 1, "dangling")
	if len(e.Params) != 1 || e.Params["a"] != 1 {
		t.Fatalf("params = %v", e.Params)
	}
}

func TestAsAndWrap(t *testing.T) {
	cause := errors.New("disk full")
	err := fmt.Errorf("ctx: %w", errSample.With("k", "v").Wrap(cause))
	got, ok := As(err)
	if !ok || got.Code != "sample" || got.Params["k"] != "v" {
		t.Fatalf("As = %v, %v", got, ok)
	}
	if !errors.Is(err, cause) {
		t.Fatal("cause should stay reachable")
	}
	if _, ok := As(cause); ok {
		t.Fatal("plain error is not a domain error")
	}
}

func TestErrorStringIsDeterministic(t *testing.T) {
	e := errSample.With("b", 2, "a", 1)
	if got, want := e.Error(), "sample a=1 b=2"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}
