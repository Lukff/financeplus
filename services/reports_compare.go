package services

import (
	"context"

	"financeplus/internal/reports"
)

// SpendingByTags compares 2 to 8 tags (each with its descendants) side by side: a monthly series
// per tag, what each pair has in common and the distinct total of the selection. The tag fields of
// the filter are ignored; the chosen tagIDs replace them.
func (s *ReportService) SpendingByTags(filter ReportFilter, kind string, tagIDs []int64) (reports.TagComparison, error) {
	conn, err := s.session.DB()
	if err != nil {
		return reports.TagComparison{}, err
	}
	return reports.SpendingByTags(context.Background(), conn, filter.core(), reports.Kind(kind), tagIDs)
}
