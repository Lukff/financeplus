package budget

import (
	"context"
	"time"

	"financeplus/internal/db"
	"financeplus/internal/errs"
)

// Progress states of a budget (M5-S4). The thresholds are constants, not settings.
const (
	StateWithin = "within" // under NearPercent of the ceiling
	StateNear   = "near"   // from NearPercent up to and including 100%
	StateOver   = "over"   // above 100%

	// NearPercent is where "perto do limite" starts (inclusive).
	NearPercent = 80
)

// ErrHistoryMonths: the history length is not between 1 and MaxHistoryMonths. Params: months.
var ErrHistoryMonths = errs.New("budget_history_months_invalid")

// Default and largest history lengths.
const (
	DefaultHistoryMonths = 12
	MaxHistoryMonths     = 60
)

// Item is a budget of the month with its progress. Planned equals Amount; Remaining is negative
// when the ceiling was exceeded; Percent is realized over planned, rounded down, never below 0 (the
// State is decided on exact integers, so 100.4% is "over" even though Percent reads 100).
// ForecastAhead is set only for the current month: the forecast entries of the tag's subtree dated
// after today in that month (same account narrowing). It never enters Realized.
type Item struct {
	Row
	Planned       int64  `json:"planned"`
	Realized      int64  `json:"realized"`
	Remaining     int64  `json:"remaining"`
	Percent       int64  `json:"percent"`
	State         string `json:"state"`
	ForecastAhead *int64 `json:"forecastAhead"`
}

// MonthProgress is the result of Progress. Current is true when the month is the one of today.
type MonthProgress struct {
	Month   string `json:"month"`
	Current bool   `json:"current"`
	Items   []Item `json:"items"`
}

// StateOf returns the state for a realized figure against a planned ceiling (planned > 0), on exact
// integers: exactly NearPercent is "near", exactly 100% is still "near".
func StateOf(realized, planned int64) string {
	switch {
	case realized*100 > planned*100:
		return StateOver
	case realized*100 >= planned*NearPercent:
		return StateNear
	default:
		return StateWithin
	}
}

// PercentOf is realized over planned in whole percent, rounded down and not below zero.
func PercentOf(realized, planned int64) int64 {
	if planned <= 0 || realized <= 0 {
		return 0
	}
	return realized * 100 / planned
}

// monthBounds returns the first and last day strings of a month. The last is month-31: dates are
// compared as strings, so every day of a shorter month is still inside and no calendar math (or
// timezone) is needed.
func monthBounds(month string) (string, string) { return month + "-01", month + "-31" }

func nextDay(date string) (string, error) {
	t, err := time.Parse("2006-01-02", date)
	if err != nil {
		return "", err
	}
	return t.AddDate(0, 0, 1).Format("2006-01-02"), nil
}

func progress(ctx context.Context, q db.Querier, month, today string, withForecast bool) (MonthProgress, error) {
	if !ValidMonth(month) {
		return MonthProgress{}, ErrMonthInvalid.With("month", month)
	}
	rows, err := ListForMonth(ctx, q, month)
	if err != nil {
		return MonthProgress{}, err
	}
	res := MonthProgress{Month: month, Current: len(today) >= 7 && today[:7] == month, Items: []Item{}}
	from, to := monthBounds(month)
	var after string
	if res.Current && withForecast {
		if after, err = nextDay(today); err != nil {
			return MonthProgress{}, err
		}
	}
	// One realized query per budget of the month: the count is the number of budgets (a handful, a
	// few dozen at most), each query is an indexed aggregate. Grouping them in one statement would
	// need a join over the account sets and gains nothing measurable (see the 10,000 entry test).
	for _, r := range rows {
		scope := db.BudgetScope{TagID: r.TagID, AccountIDs: r.AccountIDs, From: from, To: to}
		realized, err := db.BudgetRealized(ctx, q, scope)
		if err != nil {
			return MonthProgress{}, err
		}
		it := Item{Row: r, Planned: r.Amount, Realized: realized, Remaining: r.Amount - realized,
			Percent: PercentOf(realized, r.Amount), State: StateOf(realized, r.Amount)}
		if after != "" && after <= to {
			scope.From = after
			ahead, err := db.BudgetForecast(ctx, q, scope)
			if err != nil {
				return MonthProgress{}, err
			}
			it.ForecastAhead = &ahead
		}
		res.Items = append(res.Items, it)
	}
	return res, nil
}

// Progress returns, for each budget in force in month ("YYYY-MM"), planned, realized, remaining,
// percent and state. Realized is the posted Expenses splits of the tag's subtree in the month in
// natural sign (a refund lowers it), narrowed to the budget's accounts; forecast entries never
// count. For the current month (the month of today, "YYYY-MM-DD") each item also carries
// ForecastAhead. It reads only and never bumps the change counter.
func Progress(ctx context.Context, q db.Querier, month, today string) (MonthProgress, error) {
	return progress(ctx, q, month, today, true)
}

// OverCount is the number of budgets of the month of today in the "over" state: the figure of the
// sidebar badge and of the Home.
func OverCount(ctx context.Context, q db.Querier, today string) (int, error) {
	if len(today) < 7 {
		return 0, ErrMonthInvalid.With("month", today)
	}
	p, err := progress(ctx, q, today[:7], today, false)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, it := range p.Items {
		if it.State == StateOver {
			n++
		}
	}
	return n, nil
}

// HistoryPoint is one month of a budget's history. Budgeted is false when no budget with the same
// tag and accounts was in force in that month (Planned is then 0).
type HistoryPoint struct {
	Month    string `json:"month"`
	Planned  int64  `json:"planned"`
	Realized int64  `json:"realized"`
	Budgeted bool   `json:"budgeted"`
}

// History is the planned vs. realized series of one budget, oldest month first, ending at the
// month of today.
type History struct {
	TagID      int64          `json:"tagId"`
	AccountIDs []int64        `json:"accountIds"`
	Points     []HistoryPoint `json:"points"`
}

func addMonths(month string, delta int) string {
	t, _ := time.Parse("2006-01", month)
	return t.AddDate(0, delta, 0).Format("2006-01")
}

func sameSet(a, b []int64) bool {
	a, b = uniqueSorted(a), uniqueSorted(b)
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// HistoryFor returns the last months months (0 means DefaultHistoryMonths; 1 to MaxHistoryMonths)
// of the tag with the account narrowing, ending at the month of today. Planned is the amount of the
// budget in force in each month with the same tag and the same account set: a month without an
// exception uses the default, an exception replaces it; a month with neither is not Budgeted.
// Realized is one grouped query over the whole range. Months with no spending are zero-filled.
func HistoryFor(ctx context.Context, q db.Querier, tagID int64, accountIDs []int64, months int, today string) (History, error) {
	if months == 0 {
		months = DefaultHistoryMonths
	}
	if months < 1 || months > MaxHistoryMonths {
		return History{}, ErrHistoryMonths.With("months", months)
	}
	if len(today) < 7 || !ValidMonth(today[:7]) {
		return History{}, ErrMonthInvalid.With("month", today)
	}
	accountIDs = uniqueSorted(accountIDs)
	last := today[:7]
	first := addMonths(last, -(months - 1))
	all, err := db.ListBudgets(ctx, q)
	if err != nil {
		return History{}, err
	}
	from, _ := monthBounds(first)
	_, to := monthBounds(last)
	realized, err := db.BudgetRealizedMonthly(ctx, q, db.BudgetScope{TagID: tagID, AccountIDs: accountIDs, From: from, To: to})
	if err != nil {
		return History{}, err
	}
	h := History{TagID: tagID, AccountIDs: accountIDs, Points: make([]HistoryPoint, 0, months)}
	for i := 0; i < months; i++ {
		m := addMonths(first, i)
		p := HistoryPoint{Month: m, Realized: realized[m]}
		for _, r := range Effective(all, m) {
			if r.TagID == tagID && sameSet(r.AccountIDs, accountIDs) {
				p.Planned, p.Budgeted = r.Amount, true
				break
			}
		}
		h.Points = append(h.Points, p)
	}
	return h, nil
}

// HistoryOf is HistoryFor for the tag and accounts of a stored budget (default or exception).
func HistoryOf(ctx context.Context, q db.Querier, budgetID int64, months int, today string) (History, error) {
	b, err := Get(ctx, q, budgetID)
	if err != nil {
		return History{}, err
	}
	return HistoryFor(ctx, q, b.TagID, b.AccountIDs, months, today)
}

// MonthLimit is the limit of a tag in force in one month (UX3-S3): Budgeted is false in a month
// with neither a default nor an exception for the tag.
type MonthLimit struct {
	Month    string `json:"month"`
	Planned  int64  `json:"planned"`
	Budgeted bool   `json:"budgeted"`
}

// LimitsByMonth returns, for each month from first to last ("YYYY-MM", at most MaxHistoryMonths),
// the limit of the tag for exactly the accounts given (none = every account) in force that month:
// the exception when there is one, else the default. A budget over another account set is left out,
// since the spending it limits is not the one the caller shows.
func LimitsByMonth(ctx context.Context, q db.Querier, tagID int64, accountIDs []int64, first, last string) ([]MonthLimit, error) {
	if !ValidMonth(first) {
		return nil, ErrMonthInvalid.With("month", first)
	}
	if !ValidMonth(last) {
		return nil, ErrMonthInvalid.With("month", last)
	}
	count := 0
	for m := first; m <= last; m = addMonths(m, 1) {
		count++
		if count > MaxHistoryMonths {
			return nil, ErrHistoryMonths.With("months", count)
		}
	}
	all, err := db.ListBudgets(ctx, q)
	if err != nil {
		return nil, err
	}
	out := make([]MonthLimit, 0, count)
	for i := 0; i < count; i++ {
		m := addMonths(first, i)
		p := MonthLimit{Month: m}
		for _, r := range Effective(all, m) {
			if r.TagID == tagID && sameSet(r.AccountIDs, accountIDs) {
				p.Planned, p.Budgeted = r.Amount, true
				break
			}
		}
		out = append(out, p)
	}
	return out, nil
}
