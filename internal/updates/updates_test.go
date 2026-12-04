package updates

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCheck(t *testing.T) {
	release := func(tag string) string { return `{"tag_name":"` + tag + `"}` }
	for _, tc := range []struct {
		name    string
		status  int
		body    string
		current string
		want    Result
		fails   bool
	}{
		{name: "newer patch", body: release("v0.1.1"), current: "0.1.0", want: Result{Newer: true, Version: "0.1.1"}},
		{name: "newer minor", body: release("v0.2.0"), current: "0.1.9", want: Result{Newer: true, Version: "0.2.0"}},
		{name: "numbers, not text", body: release("v0.10.0"), current: "0.9.0", want: Result{Newer: true, Version: "0.10.0"}},
		{name: "same", body: release("v0.1.0"), current: "0.1.0", want: Result{Version: "0.1.0"}},
		{name: "older than running", body: release("v0.1.0"), current: "0.2.0", want: Result{Version: "0.1.0"}},
		{name: "no release", status: http.StatusNotFound, body: `{"message":"Not Found"}`, current: "0.1.0", fails: true},
		{name: "rate limited", status: http.StatusForbidden, body: release("v9.0.0"), current: "0.1.0", fails: true},
		{name: "not JSON", body: "<html>", current: "0.1.0", fails: true},
		{name: "tag without v", body: release("0.2.0"), current: "0.1.0", fails: true},
		{name: "tag with suffix", body: release("v0.2.0-rc1"), current: "0.1.0", fails: true},
		{name: "draft", body: `{"tag_name":"v0.2.0","draft":true}`, current: "0.1.0", fails: true},
		{name: "prerelease", body: `{"tag_name":"v0.2.0","prerelease":true}`, current: "0.1.0", fails: true},
		{name: "unversioned build", body: release("v0.2.0"), current: "dev", fails: true},
		{name: "oversized", body: `{"notes":"` + strings.Repeat("x", maxBody) + `","tag_name":"v0.2.0"}`, current: "0.1.0", fails: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tc.status != 0 {
					w.WriteHeader(tc.status)
				}
				_, _ = w.Write([]byte(tc.body))
			}))
			defer server.Close()
			got, err := (&Checker{Client: server.Client(), URL: server.URL}).Check(context.Background(), tc.current)
			if tc.fails {
				if !errors.Is(err, ErrUnavailable) {
					t.Fatalf("error = %v, want update_unavailable", err)
				}
				return
			}
			if err != nil || got != tc.want {
				t.Fatalf("Check = %+v, %v; want %+v", got, err, tc.want)
			}
		})
	}
}

func TestCheckSendsOnlyTheAppName(t *testing.T) {
	var seen *http.Request
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = r.Clone(context.Background())
		_, _ = w.Write([]byte(`{"tag_name":"v0.1.0"}`))
	}))
	defer server.Close()
	if _, err := (&Checker{Client: server.Client(), URL: server.URL + "/latest"}).Check(context.Background(), "0.1.0"); err != nil {
		t.Fatal(err)
	}
	if seen.Method != http.MethodGet || seen.URL.RawQuery != "" || seen.ContentLength > 0 {
		t.Errorf("request = %s %s with %d bytes, want a bare GET", seen.Method, seen.URL, seen.ContentLength)
	}
	if got := seen.Header.Get("User-Agent"); got != "FinancePlus" {
		t.Errorf("User-Agent = %q", got)
	}
}

func TestCheckOffline(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	server.Close()
	_, err := (&Checker{Client: http.DefaultClient, URL: server.URL}).Check(context.Background(), "0.1.0")
	if !errors.Is(err, ErrUnavailable) {
		t.Fatalf("error = %v, want update_unavailable", err)
	}
}

func TestReleasePage(t *testing.T) {
	if got, ok := ReleasePage("0.2.0"); !ok || got != "https://github.com/Lukff/financeplus/releases/tag/v0.2.0" {
		t.Errorf("ReleasePage = %q, %v", got, ok)
	}
	for _, bad := range []string{"", "v0.2.0", "0.2.0/../../x", "https://example.com"} {
		if got, ok := ReleasePage(bad); ok {
			t.Errorf("ReleasePage(%q) = %q, want refused", bad, got)
		}
	}
}
