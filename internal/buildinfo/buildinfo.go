// Package buildinfo describes the running binary: the release version, and the commit and time the
// Go toolchain stamped into it. A binary built outside a Git checkout, or by `go run`, has no commit.
package buildinfo

import (
	"regexp"
	"runtime/debug"
	"strings"
)

// Info is what the About screen and a bug report need to name a build.
type Info struct {
	Version string
	// Commit is the short hash, empty when the build carries no VCS stamp.
	Commit string
	// Date is the commit time as an RFC 3339 UTC timestamp, empty without a VCS stamp.
	Date string
	// Modified is true when the working tree had uncommitted changes at build time.
	Modified bool
}

const shortCommit = 7

var versionPattern = regexp.MustCompile(`^\d+\.\d+\.\d+$`)

// ValidVersion reports whether v is MAJOR.MINOR.PATCH, the only form the version files accept
// (Windows and macOS version resources cannot carry a pre-release suffix).
func ValidVersion(v string) bool { return versionPattern.MatchString(v) }

// Read builds the Info of this binary from the embedded VERSION file text.
func Read(versionFile string) Info {
	var settings []debug.BuildSetting
	if bi, ok := debug.ReadBuildInfo(); ok {
		settings = bi.Settings
	}
	return FromSettings(versionFile, settings)
}

// FromSettings is Read with the build settings given, so tests need no real build.
func FromSettings(versionFile string, settings []debug.BuildSetting) Info {
	info := Info{Version: strings.TrimSpace(versionFile)}
	if info.Version == "" {
		info.Version = "dev"
	}
	for _, s := range settings {
		switch s.Key {
		case "vcs.revision":
			info.Commit = s.Value
			if len(info.Commit) > shortCommit {
				info.Commit = info.Commit[:shortCommit]
			}
		case "vcs.time":
			info.Date = s.Value
		case "vcs.modified":
			info.Modified = s.Value == "true"
		}
	}
	return info
}
