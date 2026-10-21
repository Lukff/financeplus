package services

import "testing"

func TestAppServiceVersion(t *testing.T) {
	if got := NewAppService("1.2.3").Version(); got != "1.2.3" {
		t.Errorf("Version() = %q, want 1.2.3", got)
	}
}
