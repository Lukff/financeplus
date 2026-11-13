package services

import (
	"context"
	"time"

	"financeplus/internal/budget"
)

// BudgetProgressMonth is the progress of the budgets of a month: {month, current, items}; each item
// is the budget row plus {planned, realized, remaining (negative = exceeded), percent, state
// ("within" | "near" | "over"), forecastAhead (centavos, or null outside the current month)}.
type BudgetProgressMonth = budget.MonthProgress

// BudgetHistory is the planned vs. realized series of one budget: {tagId, accountIds, points:
// [{month, planned, realized, budgeted}]}, oldest month first.
type BudgetHistory = budget.History

func budgetToday() string { return time.Now().Format("2006-01-02") }

// Progress returns planned, realized, remaining, percent and state of each budget in force in a
// month ("YYYY-MM"), read only. The current month also carries the forecast entries still ahead.
func (s *BudgetService) Progress(month string) (BudgetProgressMonth, error) {
	conn, err := s.session.DB()
	if err != nil {
		return BudgetProgressMonth{}, err
	}
	return budget.Progress(context.Background(), conn, month, budgetToday())
}

// History returns the planned vs. realized series of a budget for the last months months
// (0 means 12; 1 to 60), ending at the current month.
func (s *BudgetService) History(budgetID int64, months int) (BudgetHistory, error) {
	conn, err := s.session.DB()
	if err != nil {
		return BudgetHistory{}, err
	}
	return budget.HistoryOf(context.Background(), conn, budgetID, months, budgetToday())
}

// MonthLimit is the limit of a tag in force in one month: {month, planned, budgeted}.
type MonthLimit = budget.MonthLimit

// LimitsByMonth returns the limit of a tag for exactly the accounts given (empty = every account) in
// force in each month from first to last ("YYYY-MM"), for the limit line of the "Mês a mês" chart.
func (s *BudgetService) LimitsByMonth(tagID int64, accountIDs []int64, first, last string) ([]MonthLimit, error) {
	conn, err := s.session.DB()
	if err != nil {
		return nil, err
	}
	return budget.LimitsByMonth(context.Background(), conn, tagID, accountIDs, first, last)
}

// OverCount is the number of budgets of the current month that exceeded their ceiling (the sidebar
// badge). Without an open ledger it is an error like the other methods.
func (s *BudgetService) OverCount() (int, error) {
	conn, err := s.session.DB()
	if err != nil {
		return 0, err
	}
	return budget.OverCount(context.Background(), conn, budgetToday())
}
