// Package services holds thin adapters that expose the core to the Wails bindings. Business
// logic lives in internal/; nothing here decides anything.
package services

type AppService struct {
	version string
	quit    func()
}

// NewAppService takes a quit callback supplied by the Wails shell so this package stays free of Wails imports.
func NewAppService(version string, quit func()) *AppService {
	return &AppService{version: version, quit: quit}
}

// Quit is called by the frontend after handling unsent-change prompts, because the shell delegates
// window-close requests to the frontend first.
func (s *AppService) Quit() {
	if s.quit != nil {
		s.quit()
	}
}

func (s *AppService) Version() string {
	return s.version
}
