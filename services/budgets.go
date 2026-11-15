package services

import (
	"context"
	"time"

	"financeplus/internal/budget"
	"financeplus/internal/ledgers"
)

type BudgetService struct {
	session *ledgers.Session
	now     func() time.Time
}

func NewBudgetService(session *ledgers.Session) *BudgetService {
	return &BudgetService{session: session, now: time.Now}
}

type BudgetRow = budget.Row

type BudgetInput = budget.Input

type BudgetChange = budget.Change

type BudgetException = budget.Exception

// ListMonth returns the budgets in force in a month ("YYYY-MM"); any exception replaces the tag's
// default as a whole.
func (s *BudgetService) ListMonth(month string) ([]BudgetRow, error) {
	conn, err := s.session.DB()
	if err != nil {
		return nil, err
	}
	return budget.ListForMonth(context.Background(), conn, month)
}

func (s *BudgetService) ListDefaults() ([]BudgetRow, error) {
	conn, err := s.session.DB()
	if err != nil {
		return nil, err
	}
	return budget.ListDefaults(context.Background(), conn)
}

func (s *BudgetService) Create(input BudgetInput) (int64, error) {
	conn, err := s.session.DB()
	if err != nil {
		return 0, err
	}
	return budget.Create(context.Background(), conn, input)
}

// Update preserves the budget's month scope.
func (s *BudgetService) Update(id int64, change BudgetChange) error {
	conn, err := s.session.DB()
	if err != nil {
		return err
	}
	return budget.Update(context.Background(), conn, id, change)
}

func (s *BudgetService) Delete(id int64) error {
	conn, err := s.session.DB()
	if err != nil {
		return err
	}
	return budget.Delete(context.Background(), conn, id)
}

// CreateException copies every default row of the budget's tag into the month and returns the
// requested copy's ID plus all created IDs.
func (s *BudgetService) CreateException(defaultID int64, month string) (BudgetException, error) {
	conn, err := s.session.DB()
	if err != nil {
		return BudgetException{}, err
	}
	return budget.CreateException(context.Background(), conn, defaultID, month)
}
