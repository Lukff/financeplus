// Package services holds thin adapters that expose the core to the Wails bindings. Business
// logic lives in internal/; nothing here decides anything.
package services

// AppService answers questions about the running application.
type AppService struct {
	version string
}

// NewAppService returns the service reporting the given build version.
func NewAppService(version string) *AppService {
	return &AppService{version: version}
}

// Version returns the application version.
func (s *AppService) Version() string {
	return s.version
}
