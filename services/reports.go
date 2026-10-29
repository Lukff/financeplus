package services

import (
	"context"
	"time"

	"financeplus/internal/ledgers"
	"financeplus/internal/reports"
)

// ReportService answers the report screens (spending by month, by tag, tag overlap) over the open
// ledger. It is read-only and asks the session for the database on every call. Errors are domain
// errors ({code, params}); see package reports for the semantics of every figure.
type ReportService struct {
	session *ledgers.Session
	now     func() time.Time
}

// NewReportService returns the service over a session.
func NewReportService(session *ledgers.Session) *ReportService {
	return &ReportService{session: session, now: time.Now}
}

// ReportFilter is what narrows a report. From and To are inclusive YYYY-MM-DD dates; TagIDs match
// any of the tags and their descendants; AccountIDs are real accounts (a transaction matches when
// it has a split on one of them or below); IncludeUntagged adds the entries with no tags.
type ReportFilter struct {
	From            string  `json:"from"`
	To              string  `json:"to"`
	TagIDs          []int64 `json:"tagIds"`
	AccountIDs      []int64 `json:"accountIds"`
	IncludeUntagged bool    `json:"includeUntagged"`
}

func (f ReportFilter) core() reports.Filter {
	return reports.Filter{From: f.From, To: f.To, TagIDs: f.TagIDs, AccountIDs: f.AccountIDs,
		IncludeUntagged: f.IncludeUntagged}
}

// SpendingByMonth adds up kind ("expense" or "income") per calendar month of the range.
func (s *ReportService) SpendingByMonth(filter ReportFilter, kind string) (reports.Monthly, error) {
	conn, err := s.session.DB()
	if err != nil {
		return reports.Monthly{}, err
	}
	return reports.SpendingByMonth(context.Background(), conn, filter.core(), reports.Kind(kind))
}

// SpendingByTag breaks kind down by the tags under parentID (0 = the top of the trees).
func (s *ReportService) SpendingByTag(filter ReportFilter, kind string, parentID int64) (reports.TagBreakdown, error) {
	conn, err := s.session.DB()
	if err != nil {
		return reports.TagBreakdown{}, err
	}
	return reports.SpendingByTag(context.Background(), conn, filter.core(), reports.Kind(kind),
		reports.Grouping{ParentID: parentID})
}

// TagOverlap returns how much of kind falls under tagA, under tagB and under both.
func (s *ReportService) TagOverlap(filter ReportFilter, kind string, tagA, tagB int64) (reports.Overlap, error) {
	conn, err := s.session.DB()
	if err != nil {
		return reports.Overlap{}, err
	}
	return reports.OverlapBetween(context.Background(), conn, filter.core(), reports.Kind(kind), tagA, tagB)
}

// NetWorth returns assets, liabilities and net worth at the end of every month of the range (the
// current month as of today, taken from the machine clock; later months are omitted). The tag
// fields of the filter are ignored; AccountIDs narrow it to those accounts.
func (s *ReportService) NetWorth(filter ReportFilter) (reports.NetWorthSeries, error) {
	conn, err := s.session.DB()
	if err != nil {
		return reports.NetWorthSeries{}, err
	}
	return reports.NetWorth(context.Background(), conn, filter.core(), s.now().Format("2006-01-02"))
}

// SpendingByTagMonthly breaks kind down by the tags under parentID (0 = the top of the trees) and
// by calendar month of the range: the series of a stacked chart for that level.
func (s *ReportService) SpendingByTagMonthly(filter ReportFilter, kind string, parentID int64) (reports.TagMonthly, error) {
	conn, err := s.session.DB()
	if err != nil {
		return reports.TagMonthly{}, err
	}
	return reports.SpendingByTagMonthly(context.Background(), conn, filter.core(), reports.Kind(kind),
		reports.Grouping{ParentID: parentID})
}
