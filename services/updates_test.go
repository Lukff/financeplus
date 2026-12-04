package services

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"financeplus/internal/updates"
)

func updateService(t *testing.T, tag string, requests *int, opened *[]string) *UpdateService {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		*requests++
		_, _ = w.Write([]byte(`{"tag_name":"` + tag + `"}`))
	}))
	t.Cleanup(server.Close)
	s := NewUpdateService(t.TempDir(), "0.1.0", func(u string) error {
		*opened = append(*opened, u)
		return nil
	})
	s.checker = &updates.Checker{Client: server.Client(), URL: server.URL}
	return s
}

func TestUpdateServiceCheckOnOpen(t *testing.T) {
	ctx := context.Background()
	var requests int
	var opened []string

	s := updateService(t, "v0.2.0", &requests, &opened)
	if got := s.CheckOnOpen(ctx); got == nil || got.Version != "0.2.0" || requests != 1 {
		t.Fatalf("on by default: %+v after %d requests", got, requests)
	}

	if err := s.SetOnOpen(false); err != nil {
		t.Fatal(err)
	}
	if got := s.CheckOnOpen(ctx); got != nil || requests != 1 || s.OnOpen() {
		t.Fatalf("turned off: %+v after %d requests", got, requests)
	}
	// Asking still works with the check on opening off.
	if got, err := s.Check(ctx); err != nil || !got.Newer || requests != 2 {
		t.Fatalf("Check = %+v, %v after %d requests", got, err, requests)
	}

	if err := os.WriteFile(filepath.Join(s.dataDir, "settings.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := s.CheckOnOpen(ctx); got != nil || requests != 2 {
		t.Fatalf("damaged settings: %+v after %d requests", got, requests)
	}
	if err := s.SetOnOpen(true); err != nil || !s.OnOpen() {
		t.Fatalf("choosing again: %v", err)
	}
}

func TestUpdateServiceSaysNothingWhenUpToDate(t *testing.T) {
	var requests int
	var opened []string
	s := updateService(t, "v0.1.0", &requests, &opened)
	if got := s.CheckOnOpen(context.Background()); got != nil || requests != 1 {
		t.Fatalf("up to date: %+v after %d requests", got, requests)
	}
}

func TestUpdateServiceOpenRelease(t *testing.T) {
	var requests int
	var opened []string
	s := updateService(t, "v0.2.0", &requests, &opened)
	if err := s.OpenRelease("0.2.0"); err != nil {
		t.Fatal(err)
	}
	if err := s.OpenRelease("https://example.com"); err == nil {
		t.Error("an arbitrary address was accepted")
	}
	if len(opened) != 1 || opened[0] != "https://github.com/Lukff/financeplus/releases/tag/v0.2.0" {
		t.Errorf("opened = %v", opened)
	}
}
