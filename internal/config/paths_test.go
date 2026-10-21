package config

import (
	"path/filepath"
	"testing"
)

func TestDataBase(t *testing.T) {
	home := func() (string, error) { return filepath.Join("h", "me"), nil }
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

	tests := []struct {
		name string
		goos string
		env  map[string]string
		want string
	}{
		{"windows local app data", "windows", map[string]string{"LOCALAPPDATA": "L"}, "L"},
		{"windows fallback", "windows", nil, filepath.Join("h", "me", "AppData", "Local")},
		{"macos", "darwin", nil, filepath.Join("h", "me", "Library", "Application Support")},
		{"linux xdg", "linux", map[string]string{"XDG_DATA_HOME": "X"}, "X"},
		{"linux fallback", "linux", nil, filepath.Join("h", "me", ".local", "share")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := dataBase(tt.goos, env(tt.env), home)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}
