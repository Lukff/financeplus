package services

import (
	"context"
	"time"

	"financeplus/internal/budget"
)

type BudgetProgressMonth = budget.MonthProgress

type BudgetHistory = budget.History

func budgetToday() string { return time.Now().Format("2006-01-02") }

// Progress returns budget progress for month ("YYYY-MM"); the current month also includes ForecastAhead.
func (s *BudgetService) Progress(month string) (BudgetProgressMonth, error) {
	conn, err := s.session.DB()
	if err != nil {
		return BudgetProgressMonth{}, err
	}
	return budget.Progress(context.Background(), conn, month, budgetToday())
}

// History returns up to months months (0 means 12; valid 1..60), ending at the current month.
func (s *BudgetService) History(budgetID int64, months int) (BudgetHistory, error) {
	conn, err := s.session.DB()
	if err != nil {
		return BudgetHistory{}, err
	}
	return budget.HistoryOf(context.Background(), conn, budgetID, months, budgetToday())
}

type MonthLimit = budget.MonthLimit

// LimitsByMonth returns limits for tagID and the exact accountIDs set (empty = every account) from
// first to last ("YYYY-MM").
func (s *BudgetService) LimitsByMonth(tagID int64, accountIDs []int64, first, last string) ([]MonthLimit, error) {
	conn, err := s.session.DB()
	if err != nil {
		return nil, err
	}
	return budget.LimitsByMonth(context.Background(), conn, tagID, accountIDs, first, last)
}

// OverCount returns how many budgets in the current month exceeded their ceiling.
func (s *BudgetService) OverCount() (int, error) {
	conn, err := s.session.DB()
	if err != nil {
		return 0, err
	}
	return budget.OverCount(context.Background(), conn, budgetToday())
}
