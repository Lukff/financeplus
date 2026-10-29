package db

import (
	"context"
	"fmt"
)

// BudgetScope selects the splits a budget counts: Expenses splits of the tag's subtree, in the
// natural sign, narrowed to some real accounts (empty means every account), dated in [From, To]
// (inclusive YYYY-MM-DD strings). It reuses the report semantics (see ReportScope).
type BudgetScope struct {
	TagID      int64
	AccountIDs []int64
	From, To   string
}

func (s BudgetScope) report() ReportScope {
	return ReportScope{From: s.From, To: s.To, AccountType: "expense", Sign: 1,
		TagIDs: []int64{s.TagID}, AccountIDs: s.AccountIDs}
}

// BudgetRealized sums the posted splits of the scope (a split with a tag in the subtree counts
// once). One query.
func BudgetRealized(ctx context.Context, q Querier, s BudgetScope) (int64, error) {
	amount, _, err := ReportTotal(ctx, q, s.report(), false)
	return amount, err
}

// BudgetForecast sums the forecast entries of the scope, in the same terms as BudgetRealized. The
// figure is informational: it never enters realized figures. One query.
func BudgetForecast(ctx context.Context, q Querier, s BudgetScope) (int64, error) {
	rs := s.report()
	with, where, args := rs.build("", nil)
	var amount int64
	err := q.QueryRowContext(ctx, with+` SELECT COALESCE(SUM(x.amount), 0)
		FROM splits x
		JOIN transactions t ON t.id = x.transaction_id AND t.status = 'forecast'
		JOIN accounts a ON a.id = x.account_id
		WHERE `+where, args...).Scan(&amount)
	if err != nil {
		return 0, fmt.Errorf("budget forecast: %w", err)
	}
	return amount, nil
}

// BudgetRealizedMonthly sums the scope per calendar month in one grouped query. Months without
// splits are absent.
func BudgetRealizedMonthly(ctx context.Context, q Querier, s BudgetScope) (map[string]int64, error) {
	rows, err := ReportMonthly(ctx, q, s.report())
	if err != nil {
		return nil, err
	}
	out := make(map[string]int64, len(rows))
	for _, r := range rows {
		out[r.Month] = r.Amount
	}
	return out, nil
}
