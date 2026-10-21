package bookkeeping

import (
	"context"

	"financeplus/internal/db"
)

// HomeAccount is a real account on the Home summary, in natural terms (what an asset holds, what
// a liability owes).
type HomeAccount struct {
	ID      int64
	Name    string
	Group   string // the group it sits in ("Banks"), empty when directly under the root
	Subtype string
	Balance int64
}

// HomeSummary is what the Home screen shows. Every figure counts posted entries only; forecast
// entries never do.
type HomeSummary struct {
	Assets      []HomeAccount
	Liabilities []HomeAccount
	// AssetsTotal and LiabilitiesTotal are natural (liabilities positive when owed); NetWorth is
	// AssetsTotal - LiabilitiesTotal.
	AssetsTotal      int64
	LiabilitiesTotal int64
	NetWorth         int64

	// MonthStart and Today (YYYY-MM-DD) delimit the month to date.
	MonthStart string
	Today      string
	// Income and Expenses are realized centavos from MonthStart through Today; Result is
	// Income - Expenses.
	Income   int64
	Expenses int64
	Result   int64

	// UncategorizedCount counts Income/Expenses entries without a category, overall.
	// UncategorizedAccountID is the real account with the most of them (0 when none) and
	// UncategorizedInAccount how many it has.
	UncategorizedCount     int
	UncategorizedAccountID int64
	UncategorizedInAccount int
}

// Home computes the Home summary in SQL. today is the machine's local date (YYYY-MM-DD), taken
// as a parameter so the result is testable.
func Home(ctx context.Context, q db.Querier, today string) (HomeSummary, error) {
	if !validDate(today) {
		return HomeSummary{}, ErrInvalidDate.With("date", today)
	}
	s := HomeSummary{Today: today, MonthStart: today[:8] + "01", Assets: []HomeAccount{}, Liabilities: []HomeAccount{}}

	rows, err := db.ListHomeBalances(ctx, q)
	if err != nil {
		return HomeSummary{}, err
	}
	for _, r := range rows {
		a := HomeAccount{ID: r.ID, Name: r.Name, Group: r.Group, Subtype: r.Subtype, Balance: r.Raw}
		if r.Type == TypeLiability {
			a.Balance = -r.Raw
			s.Liabilities = append(s.Liabilities, a)
		} else {
			s.Assets = append(s.Assets, a)
		}
	}

	assets, err := db.RawTotalByType(ctx, q, TypeAsset)
	if err != nil {
		return HomeSummary{}, err
	}
	liabilities, err := db.RawTotalByType(ctx, q, TypeLiability)
	if err != nil {
		return HomeSummary{}, err
	}
	s.AssetsTotal, s.LiabilitiesTotal = assets, -liabilities
	s.NetWorth = s.AssetsTotal - s.LiabilitiesTotal

	income, err := db.RawTotalByTypeBetween(ctx, q, TypeIncome, s.MonthStart, today)
	if err != nil {
		return HomeSummary{}, err
	}
	expenses, err := db.RawTotalByTypeBetween(ctx, q, TypeExpense, s.MonthStart, today)
	if err != nil {
		return HomeSummary{}, err
	}
	s.Income, s.Expenses = -income, expenses
	s.Result = s.Income - s.Expenses

	if s.UncategorizedCount, err = UncategorizedCount(ctx, q); err != nil {
		return HomeSummary{}, err
	}
	if s.UncategorizedCount > 0 {
		if s.UncategorizedAccountID, s.UncategorizedInAccount, err = db.TopUncategorizedAccount(ctx, q); err != nil {
			return HomeSummary{}, err
		}
	}
	return s, nil
}
