// Package config holds machine-local settings: where the app keeps its files on this computer.
package config

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

const appDirName = "FinancePlus"

// DataDir returns the machine-local application data folder (not a sync folder), creating it if
// needed: %LocalAppData%\FinancePlus on Windows, ~/Library/Application Support/FinancePlus on
// macOS, $XDG_DATA_HOME/FinancePlus (default ~/.local/share) elsewhere.
func DataDir() (string, error) {
	base, err := dataBase(runtime.GOOS, os.Getenv, os.UserHomeDir)
	if err != nil {
		return "", err
	}
	dir := filepath.Join(base, appDirName)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("create data dir: %w", err)
	}
	return dir, nil
}

// dataBase picks the per-OS parent folder. The environment and home lookups are injected so the
// choice is testable on any host.
func dataBase(goos string, getenv func(string) string, home func() (string, error)) (string, error) {
	switch goos {
	case "windows":
		if dir := getenv("LOCALAPPDATA"); dir != "" {
			return dir, nil
		}
	case "darwin":
		h, err := home()
		if err != nil {
			return "", err
		}
		return filepath.Join(h, "Library", "Application Support"), nil
	default:
		if dir := getenv("XDG_DATA_HOME"); dir != "" {
			return dir, nil
		}
	}
	h, err := home()
	if err != nil {
		return "", fmt.Errorf("find home dir: %w", err)
	}
	if goos == "windows" {
		return filepath.Join(h, "AppData", "Local"), nil
	}
	return filepath.Join(h, ".local", "share"), nil
}
