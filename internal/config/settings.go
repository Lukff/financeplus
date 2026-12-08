package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

const settingsFile = "settings.json"

// Settings are the choices that belong to this computer rather than to a ledger.
type Settings struct {
	CheckUpdatesOnOpen bool `json:"checkUpdatesOnOpen"`
	// Locale is the interface language of this computer; empty until one is chosen.
	Locale string `json:"locale,omitempty"`
	// TextSize is "small", "medium" or "large"; empty means the default, medium.
	TextSize string `json:"textSize,omitempty"`
}

func defaultSettings() Settings { return Settings{CheckUpdatesOnOpen: true} }

// LoadSettings reads the settings under dataDir; without a file they are the defaults. A file
// that cannot be read is an error and comes with everything off, so a choice not to use the
// network is never lost to damage.
func LoadSettings(dataDir string) (Settings, error) {
	data, err := os.ReadFile(filepath.Join(dataDir, settingsFile))
	if errors.Is(err, fs.ErrNotExist) {
		return defaultSettings(), nil
	}
	if err != nil {
		return Settings{}, fmt.Errorf("read settings: %w", err)
	}
	s := defaultSettings()
	if err := json.Unmarshal(data, &s); err != nil {
		return Settings{}, fmt.Errorf("read settings: %w", err)
	}
	return s, nil
}

// SaveSettings replaces the settings file under dataDir (temp file, then rename).
func SaveSettings(dataDir string, s Settings) error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	path := filepath.Join(dataDir, settingsFile)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return fmt.Errorf("write settings: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("replace settings: %w", err)
	}
	return nil
}
