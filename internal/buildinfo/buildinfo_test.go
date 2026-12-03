package buildinfo

import (
	"runtime/debug"
	"testing"
)

func TestFromSettings(t *testing.T) {
	tests := []struct {
		name     string
		file     string
		settings []debug.BuildSetting
		want     Info
	}{
		{"no stamp", "0.1.0\n", nil, Info{Version: "0.1.0"}},
		{"empty file", "  \n", nil, Info{Version: "dev"}},
		{"stamped", "1.2.3", []debug.BuildSetting{
			{Key: "vcs.revision", Value: "0123456789abcdef"},
			{Key: "vcs.time", Value: "2026-12-02T15:04:05Z"},
			{Key: "vcs.modified", Value: "true"},
			{Key: "GOARCH", Value: "amd64"},
		}, Info{Version: "1.2.3", Commit: "0123456", Date: "2026-12-02T15:04:05Z", Modified: true}},
		{"short revision kept", "1.2.3", []debug.BuildSetting{{Key: "vcs.revision", Value: "abc"}}, Info{Version: "1.2.3", Commit: "abc"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := FromSettings(tt.file, tt.settings); got != tt.want {
				t.Errorf("FromSettings() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestValidVersion(t *testing.T) {
	for v, want := range map[string]bool{
		"0.1.0": true, "10.20.30": true, "1.2": false, "1.2.3.4": false, "v1.2.3": false,
		"1.2.3-rc.1": false, "": false, "1.2.x": false,
	} {
		if got := ValidVersion(v); got != want {
			t.Errorf("ValidVersion(%q) = %v, want %v", v, got, want)
		}
	}
}
