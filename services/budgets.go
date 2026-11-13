package services

import (
	"context"

	"financeplus/internal/budget"
	"financeplus/internal/ledgers"
)

// BudgetService keeps the monthly budgets by tag (M5-S3) of the open ledger. Each write counts as a
// change of the ledger (one change_counter bump). Errors are domain errors ({code, params}); see
// package budget for the rules. Realized spending is M5-S4.
type BudgetService struct {
	session *ledgers.Session
}

// NewBudgetService returns the service over a session.
func NewBudgetService(session *ledgers.Session) *BudgetService {
	return &BudgetService{session: session}
}

// BudgetRow is a budget in force in a month: {id, month ("" = default), tagId, amount (centavos),
// accountIds ([] = every account), fromDefault}.
type BudgetRow = budget.Row

// BudgetInput is what a create takes: {month ("" = default), tagId, amount, accountIds}.
type BudgetInput = budget.Input

// BudgetChange is what an update takes: {tagId, amount, accountIds}.
type BudgetChange = budget.Change

// BudgetException is the result of CreateException: {id, ids}.
type BudgetException = budget.Exception

// ListMonth returns the budgets in force in a month ("YYYY-MM"): exceptions replace the default of
// the same tag as a whole.
func (s *BudgetService) ListMonth(month string) ([]BudgetRow, error) {
	conn, err := s.session.DB()
	if err != nil {
		return nil, err
	}
	return budget.ListForMonth(context.Background(), conn, month)
}

// ListDefaults returns the default budgets ("todo mês"), whatever the month's exceptions.
func (s *BudgetService) ListDefaults() ([]BudgetRow, error) {
	conn, err := s.session.DB()
	if err != nil {
		return nil, err
	}
	return budget.ListDefaults(context.Background(), conn)
}

// Create stores a budget (the default when month is "") and returns its id.
func (s *BudgetService) Create(input BudgetInput) (int64, error) {
	conn, err := s.session.DB()
	if err != nil {
		return 0, err
	}
	return budget.Create(context.Background(), conn, input)
}

// Update changes the tag, amount and accounts of a budget; its month scope stays.
func (s *BudgetService) Update(id int64, change BudgetChange) error {
	conn, err := s.session.DB()
	if err != nil {
		return err
	}
	return budget.Update(context.Background(), conn, id, change)
}

// Delete removes a budget.
func (s *BudgetService) Delete(id int64) error {
	conn, err := s.session.DB()
	if err != nil {
		return err
	}
	return budget.Delete(context.Background(), conn, id)
}

// CreateException copies the default rows of the budget's tag into the month ("Mudar só neste mês")
// and returns the copy of the given one plus all copies.
func (s *BudgetService) CreateException(defaultID int64, month string) (BudgetException, error) {
	conn, err := s.session.DB()
	if err != nil {
		return BudgetException{}, err
	}
	return budget.CreateException(context.Background(), conn, defaultID, month)
}
