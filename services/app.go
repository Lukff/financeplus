// Package services holds thin adapters that expose the core to the Wails bindings. Business
// logic lives in internal/; nothing here decides anything.
package services

import "financeplus/internal/buildinfo"

type AppService struct {
	build buildinfo.Info
	quit  func()
}

// NewAppService takes a quit callback supplied by the Wails shell so this package stays free of Wails imports.
func NewAppService(build buildinfo.Info, quit func()) *AppService {
	return &AppService{build: build, quit: quit}
}

// Quit is called by the frontend after handling unsent-change prompts, because the shell delegates
// window-close requests to the frontend first.
func (s *AppService) Quit() {
	if s.quit != nil {
		s.quit()
	}
}

// BuildInfo is what the app tells the user about itself: the release version and the date of the
// build.
type BuildInfo struct {
	Version string `json:"version"`
	// Date is an RFC 3339 UTC timestamp, empty for a build without a VCS stamp.
	Date string `json:"date"`
}

func (s *AppService) Build() BuildInfo {
	return BuildInfo{Version: s.build.Version, Date: s.build.Date}
}
