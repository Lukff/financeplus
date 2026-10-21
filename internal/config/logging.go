package config

import (
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
)

const logFileName = "financeplus.log"

// NewLogger returns a slog logger that appends to financeplus.log inside dir. The returned
// closer releases the file; call it on shutdown.
func NewLogger(dir string, level slog.Level) (*slog.Logger, io.Closer, error) {
	f, err := os.OpenFile(filepath.Join(dir, logFileName), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return nil, nil, fmt.Errorf("open log file: %w", err)
	}
	return slog.New(slog.NewTextHandler(f, &slog.HandlerOptions{Level: level})), f, nil
}
