package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSettings(t *testing.T) {
	for _, tc := range []struct {
		name  string
		file  string // "" means no file
		want  bool
		fails bool
	}{
		{name: "no file", want: true},
		{name: "turned off", file: `{"checkUpdatesOnOpen":false}`, want: false},
		{name: "turned on", file: `{"checkUpdatesOnOpen":true}`, want: true},
		{name: "silent about it", file: `{}`, want: true},
		{name: "damaged", file: `{"checkUp`, want: false, fails: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if tc.file != "" {
				if err := os.WriteFile(filepath.Join(dir, settingsFile), []byte(tc.file), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			s, err := LoadSettings(dir)
			if (err != nil) != tc.fails || s.CheckUpdatesOnOpen != tc.want {
				t.Fatalf("LoadSettings = %+v, %v", s, err)
			}
		})
	}
}

func TestSaveSettingsReplaces(t *testing.T) {
	dir := t.TempDir()
	for _, on := range []bool{false, true, false} {
		if err := SaveSettings(dir, Settings{CheckUpdatesOnOpen: on}); err != nil {
			t.Fatal(err)
		}
		if s, err := LoadSettings(dir); err != nil || s.CheckUpdatesOnOpen != on {
			t.Fatalf("after saving %v: %+v, %v", on, s, err)
		}
	}
}
