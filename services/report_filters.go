package services

import (
	"context"

	"financeplus/internal/ledgers"
	"financeplus/internal/reportsets"
)

type ReportFilterService struct {
	session *ledgers.Session
}

func NewReportFilterService(session *ledgers.Session) *ReportFilterService {
	return &ReportFilterService{session: session}
}

type SavedReportFilter = reportsets.Set

type ReportFilterInput = reportsets.Filter

type ReportFilterSaved = reportsets.Saved

// List returns the sets of a tab: the default first, then by name.
func (s *ReportFilterService) List(tab string) ([]SavedReportFilter, error) {
	conn, err := s.session.DB()
	if err != nil {
		return nil, err
	}
	return reportsets.List(context.Background(), conn, tab)
}

// Save omits custom date ranges (PeriodSaved is false).
func (s *ReportFilterService) Save(tab, name string, filter ReportFilterInput) (ReportFilterSaved, error) {
	conn, err := s.session.DB()
	if err != nil {
		return ReportFilterSaved{}, err
	}
	return reportsets.Save(context.Background(), conn, tab, name, filter)
}

func (s *ReportFilterService) Apply(id int64) (SavedReportFilter, error) {
	conn, err := s.session.DB()
	if err != nil {
		return SavedReportFilter{}, err
	}
	return reportsets.Apply(context.Background(), conn, id)
}

func (s *ReportFilterService) Rename(id int64, name string) error {
	conn, err := s.session.DB()
	if err != nil {
		return err
	}
	return reportsets.Rename(context.Background(), conn, id, name)
}

func (s *ReportFilterService) Update(id int64, filter ReportFilterInput) (ReportFilterSaved, error) {
	conn, err := s.session.DB()
	if err != nil {
		return ReportFilterSaved{}, err
	}
	return reportsets.Update(context.Background(), conn, id, filter)
}

func (s *ReportFilterService) Delete(id int64) error {
	conn, err := s.session.DB()
	if err != nil {
		return err
	}
	return reportsets.Delete(context.Background(), conn, id)
}

// SetDefault marks a set as the tab's default, clearing any previous default.
func (s *ReportFilterService) SetDefault(id int64) error {
	conn, err := s.session.DB()
	if err != nil {
		return err
	}
	return reportsets.SetDefault(context.Background(), conn, id)
}

func (s *ReportFilterService) ClearDefault(id int64) error {
	conn, err := s.session.DB()
	if err != nil {
		return err
	}
	return reportsets.ClearDefault(context.Background(), conn, id)
}
