package services

import (
	"context"
	"log/slog"

	"financeplus/internal/config"
	"financeplus/internal/updates"
)

type UpdateService struct {
	dataDir string
	version string
	checker *updates.Checker
	openURL func(string) error
}

// NewUpdateService takes the callback that opens a web page, supplied by the Wails shell.
func NewUpdateService(dataDir, version string, openURL func(string) error) *UpdateService {
	return &UpdateService{dataDir: dataDir, version: version, checker: updates.NewChecker(), openURL: openURL}
}

type UpdateStatus struct {
	Newer   bool   `json:"newer"`
	Version string `json:"version"`
}

// Check asks for the latest release, because the user did.
func (s *UpdateService) Check(ctx context.Context) (UpdateStatus, error) {
	r, err := s.checker.Check(ctx, s.version)
	if err != nil {
		slog.Warn("could not check for a newer version", "error", err)
		return UpdateStatus{}, err
	}
	return UpdateStatus{Newer: r.Newer, Version: r.Version}, nil
}

// CheckOnOpen is the check of the app opening. It answers only when there is a newer version;
// turned off it makes no request, and a failure is only logged.
func (s *UpdateService) CheckOnOpen(ctx context.Context) *UpdateStatus {
	if !s.OnOpen() {
		return nil
	}
	status, err := s.Check(ctx)
	if err != nil || !status.Newer {
		return nil
	}
	return &status
}

// OnOpen reports whether this computer checks for a newer version when the app opens.
func (s *UpdateService) OnOpen() bool {
	settings, err := config.LoadSettings(s.dataDir)
	if err != nil {
		slog.Warn("settings unreadable, not checking for updates on opening", "error", err)
	}
	return settings.CheckUpdatesOnOpen
}

func (s *UpdateService) SetOnOpen(on bool) error {
	// A damaged file is replaced: the user is choosing again.
	settings, _ := config.LoadSettings(s.dataDir)
	settings.CheckUpdatesOnOpen = on
	return config.SaveSettings(s.dataDir, settings)
}

// OpenRelease opens the web page of a release in the system browser.
func (s *UpdateService) OpenRelease(version string) error {
	page, ok := updates.ReleasePage(version)
	if !ok {
		return updates.ErrUnavailable
	}
	return s.openURL(page)
}
