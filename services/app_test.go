package services

import "testing"

func TestAppServiceQuitCallsTheShell(t *testing.T) {
	quit := 0
	s := NewAppService("1", func() { quit++ })
	s.Quit()
	NewAppService("1", nil).Quit() // no shell: nothing happens
	if quit != 1 {
		t.Errorf("quit called %d times", quit)
	}
}

func TestAppServiceVersion(t *testing.T) {
	if got := NewAppService("1.2.3", nil).Version(); got != "1.2.3" {
		t.Errorf("Version() = %q, want 1.2.3", got)
	}
}
