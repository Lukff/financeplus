package bookkeeping

import (
	"context"
	"sort"

	"financeplus/internal/currency"
	"financeplus/internal/dates"
	"financeplus/internal/db"
)

// HomeAccount is a real account on the Home summary, in natural terms (what an asset holds, what
// a liability owes).
type HomeAccount struct {
	ID          int64
	Name        string
	Currency    string
	Group       string // the group it sits in ("Banks"), empty when directly under the root
	Subtype     string
	Balance     int64
	MainBalance *int64
	MissingRate bool
}

// HomeSummary is what the Home screen shows. Every figure counts posted entries only; forecast
// entries never do.
type HomeSummary struct {
	Assets      []HomeAccount
	Liabilities []HomeAccount
	// AssetsTotal and LiabilitiesTotal are natural (liabilities positive when owed); NetWorth is
	// AssetsTotal - LiabilitiesTotal.
	AssetsTotal           int64
	LiabilitiesTotal      int64
	NetWorth              int64
	MissingRateCurrencies []string

	// MonthStart and Today (YYYY-MM-DD) delimit the month to date.
	MonthStart string
	Today      string
	// Income and Expenses are realized centavos from MonthStart through Today; Result is
	// Income - Expenses.
	Income   int64
	Expenses int64
	Result   int64

	// UntaggedCount counts transactions with an Income/Expenses split that has no tags, overall
	// (the to-review list). UntaggedAccountID is the real account with the most untagged splits
	// (0 when none) and UntaggedInAccount how many it has.
	UntaggedCount     int
	UntaggedAccountID int64
	UntaggedInAccount int
}

type rateLookup struct {
	ctx     context.Context
	q       db.Querier
	mainCur string
	date    string
	cache   map[string]*currency.Ratio
}

func newRateLookup(ctx context.Context, q db.Querier, mainCur, date string) *rateLookup {
	return &rateLookup{ctx: ctx, q: q, mainCur: mainCur, date: date, cache: map[string]*currency.Ratio{}}
}

func (rl *rateLookup) convert(amount int64, cur string) (int64, bool, error) {
	if cur == rl.mainCur {
		return amount, true, nil
	}
	ratio, seen := rl.cache[cur]
	if !seen {
		pr, ok, err := db.LatestRateOnOrBefore(rl.ctx, rl.q, rl.mainCur, cur, rl.date)
		if err != nil {
			return 0, false, err
		}
		if ok {
			ratio = &currency.Ratio{Num: pr.Num, Den: pr.Den}
		}
		rl.cache[cur] = ratio
	}
	if ratio == nil {
		return 0, false, nil
	}
	conv, err := currency.Convert(amount, *ratio)
	return conv, true, err
}

// Home computes the Home summary in SQL. today is the machine's local date (YYYY-MM-DD), taken
// as a parameter so the result is testable.
func Home(ctx context.Context, q db.Querier, today string) (HomeSummary, error) {
	if !dates.Valid(today) {
		return HomeSummary{}, ErrInvalidDate.With("date", today)
	}
	s := HomeSummary{Today: today, MonthStart: today[:8] + "01", Assets: []HomeAccount{}, Liabilities: []HomeAccount{}}

	mainCur, err := db.LedgerCurrency(ctx, q)
	if err != nil {
		return HomeSummary{}, err
	}
	rows, err := db.ListHomeBalances(ctx, q)
	if err != nil {
		return HomeSummary{}, err
	}
	rates := newRateLookup(ctx, q, mainCur, today)
	missingSet := map[string]bool{}
	for _, r := range rows {
		bal := r.Raw
		if r.Type == TypeLiability {
			bal = -r.Raw
		}
		a := HomeAccount{ID: r.ID, Name: r.Name, Currency: r.Currency, Group: r.Group, Subtype: r.Subtype, Balance: bal}
		mainVal, counted, err := rates.convert(bal, r.Currency)
		if err != nil {
			return HomeSummary{}, err
		}
		if r.Currency != mainCur {
			if counted {
				a.MainBalance = &mainVal
			} else if bal != 0 {
				a.MissingRate = true
				missingSet[r.Currency] = true
			}
		}
		if r.Type == TypeLiability {
			s.Liabilities = append(s.Liabilities, a)
			if counted {
				s.LiabilitiesTotal += mainVal
			}
		} else {
			s.Assets = append(s.Assets, a)
			if counted {
				s.AssetsTotal += mainVal
			}
		}
	}
	s.NetWorth = s.AssetsTotal - s.LiabilitiesTotal
	for cur := range missingSet {
		s.MissingRateCurrencies = append(s.MissingRateCurrencies, cur)
	}
	sort.Strings(s.MissingRateCurrencies)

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

	if s.UntaggedCount, err = UntaggedCount(ctx, q); err != nil {
		return HomeSummary{}, err
	}
	if s.UntaggedCount > 0 {
		if s.UntaggedAccountID, s.UntaggedInAccount, err = db.TopUntaggedAccount(ctx, q); err != nil {
			return HomeSummary{}, err
		}
	}
	return s, nil
}
