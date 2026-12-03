package services

import (
	"testing"

	"financeplus/internal/buildinfo"
)

func TestAppServiceQuitCallsTheShell(t *testing.T) {
	quit := 0
	s := NewAppService(buildinfo.Info{}, func() { quit++ })
	s.Quit()
	NewAppService(buildinfo.Info{}, nil).Quit()
	if quit != 1 {
		t.Errorf("quit called %d times", quit)
	}
}

func TestAppServiceBuild(t *testing.T) {
	in := buildinfo.Info{Version: "1.2.3", Commit: "abc1234", Date: "2026-12-02T15:04:05Z", Modified: true}
	want := BuildInfo{Version: "1.2.3", Date: "2026-12-02T15:04:05Z"}
	if got := NewAppService(in, nil).Build(); got != want {
		t.Errorf("Build() = %+v, want %+v", got, want)
	}
}
