package services

import "testing"

func TestComputerServiceLocale(t *testing.T) {
	dir := t.TempDir()
	s := NewComputerService(dir)
	if got, err := s.Locale(); err != nil || got != "" {
		t.Fatalf("without a choice: %q, %v", got, err)
	}
	if err := s.SetLocale("fr"); err == nil {
		t.Error("an unknown language was accepted")
	}
	if err := s.SetLocale("en"); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Locale(); err != nil || got != "en" {
		t.Fatalf("after choosing: %q, %v", got, err)
	}
	if !NewUpdateService(dir, "0.1.0", nil).OnOpen() {
		t.Error("choosing a language turned the update check off")
	}
}

func TestComputerServiceTextSize(t *testing.T) {
	s := NewComputerService(t.TempDir())
	if err := s.SetTextSize("huge"); err == nil {
		t.Error("an unknown size was accepted")
	}
	if err := s.SetTextSize("large"); err != nil {
		t.Fatal(err)
	}
	if got, err := s.TextSize(); err != nil || got != "large" {
		t.Fatalf("after choosing: %q, %v", got, err)
	}
}
