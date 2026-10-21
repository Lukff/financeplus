package config

import (
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNewLoggerWritesToFile(t *testing.T) {
	dir := t.TempDir()
	logger, closer, err := NewLogger(dir, slog.LevelInfo)
	if err != nil {
		t.Fatal(err)
	}
	logger.Debug("hidden")
	logger.Info("started", "version", "test")
	if err := closer.Close(); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(filepath.Join(dir, logFileName))
	if err != nil {
		t.Fatal(err)
	}
	got := string(data)
	if !strings.Contains(got, "msg=started") || !strings.Contains(got, "version=test") {
		t.Errorf("log line missing, got %q", got)
	}
	if strings.Contains(got, "hidden") {
		t.Errorf("debug line should be filtered at info level, got %q", got)
	}
}
