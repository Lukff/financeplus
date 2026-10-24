// Package services holds thin adapters that expose the core to the Wails bindings. Business
// logic lives in internal/; nothing here decides anything.
package services

// AppService answers questions about the running application.
type AppService struct {
	version string
	quit    func()
}

// NewAppService returns the service reporting the given build version. quit ends the application;
// the Wails shell supplies it, so this package stays free of Wails imports.
func NewAppService(version string, quit func()) *AppService {
	return &AppService{version: version, quit: quit}
}

// Quit ends the application. The frontend calls it once the user has decided what to do about
// unsent changes (the shell hands every window-close request to the frontend first).
func (s *AppService) Quit() {
	if s.quit != nil {
		s.quit()
	}
}

// Version returns the application version.
func (s *AppService) Version() string {
	return s.version
}
