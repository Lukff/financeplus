package services

import (
	"context"

	"financeplus/internal/reports"
)

// CashFlowPayer chooses the asset account a card's statements are paid from, for a card that never
// had a payment. The screen asks once per card and remembers it for the session.
type CashFlowPayer struct {
	CardAccountID int64 `json:"cardAccountId"`
	AccountID     int64 `json:"accountId"`
}

// CashFlow projects the balance of the cash accounts over the next horizonMonths (3, 6 or 12) as
// of today, taken from the machine clock. Only AccountIDs of the filter apply (asset accounts and
// their descendants; none means every cash account). payers maps cards to the account they are
// paid from when they have no payment yet. The answer is a projection and writes nothing.
func (s *ReportService) CashFlow(filter ReportFilter, horizonMonths int, payers []CashFlowPayer) (reports.CashFlowResult, error) {
	conn, err := s.session.DB()
	if err != nil {
		return reports.CashFlowResult{}, err
	}
	opts := reports.CashFlowOptions{Payers: make(map[int64]int64, len(payers))}
	for _, p := range payers {
		opts.Payers[p.CardAccountID] = p.AccountID
	}
	return reports.CashFlow(context.Background(), conn, filter.core(), horizonMonths, s.now().Format("2006-01-02"), opts)
}
