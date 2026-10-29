package services

import (
	"context"

	"financeplus/internal/ledgers"
	"financeplus/internal/reportsets"
)

// ReportFilterService keeps the saved filters of the report tabs (M5-S10) in the open ledger. The
// writes count as a change of the ledger (one change_counter bump each). Errors are domain errors
// ({code, params}); see package reportsets for the rules.
type ReportFilterService struct {
	session *ledgers.Session
}

// NewReportFilterService returns the service over a session.
func NewReportFilterService(session *ledgers.Session) *ReportFilterService {
	return &ReportFilterService{session: session}
}

// SavedReportFilter is what a filter set looks like on screen.
type SavedReportFilter = reportsets.Set

// ReportFilterInput is the filter on screen at the time of a save or an update.
type ReportFilterInput = reportsets.Filter

// ReportFilterSaved is the result of a save or an update.
type ReportFilterSaved = reportsets.Saved

// List returns the sets of a tab: the default first, then by name.
func (s *ReportFilterService) List(tab string) ([]SavedReportFilter, error) {
	conn, err := s.session.DB()
	if err != nil {
		return nil, err
	}
	return reportsets.List(context.Background(), conn, tab)
}

// Save stores the filter as a new set of the tab. A custom period is not stored (PeriodSaved false).
func (s *ReportFilterService) Save(tab, name string, filter ReportFilterInput) (ReportFilterSaved, error) {
	conn, err := s.session.DB()
	if err != nil {
		return ReportFilterSaved{}, err
	}
	return reportsets.Save(context.Background(), conn, tab, name, filter)
}

// Apply returns a set as the filter to put on the bar (period shortcut, tag and account ids).
func (s *ReportFilterService) Apply(id int64) (SavedReportFilter, error) {
	conn, err := s.session.DB()
	if err != nil {
		return SavedReportFilter{}, err
	}
	return reportsets.Apply(context.Background(), conn, id)
}

// Rename changes the name of a set.
func (s *ReportFilterService) Rename(id int64, name string) error {
	conn, err := s.session.DB()
	if err != nil {
		return err
	}
	return reportsets.Rename(context.Background(), conn, id, name)
}

// Update overwrites a set with the current filter.
func (s *ReportFilterService) Update(id int64, filter ReportFilterInput) (ReportFilterSaved, error) {
	conn, err := s.session.DB()
	if err != nil {
		return ReportFilterSaved{}, err
	}
	return reportsets.Update(context.Background(), conn, id, filter)
}

// Delete removes a set.
func (s *ReportFilterService) Delete(id int64) error {
	conn, err := s.session.DB()
	if err != nil {
		return err
	}
	return reportsets.Delete(context.Background(), conn, id)
}

// SetDefault makes a set the default of its tab (the previous default is cleared).
func (s *ReportFilterService) SetDefault(id int64) error {
	conn, err := s.session.DB()
	if err != nil {
		return err
	}
	return reportsets.SetDefault(context.Background(), conn, id)
}

// ClearDefault unmarks a set that is the default of its tab.
func (s *ReportFilterService) ClearDefault(id int64) error {
	conn, err := s.session.DB()
	if err != nil {
		return err
	}
	return reportsets.ClearDefault(context.Background(), conn, id)
}
