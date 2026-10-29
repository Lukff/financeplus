package reports

import (
	"context"
	"time"

	"financeplus/internal/db"
	"financeplus/internal/errs"
)

// ErrTodayInvalid: today is not a YYYY-MM-DD date. Params: date.
var ErrTodayInvalid = errs.New("report_today_invalid")

// NetWorthPoint is the books at the end of one calendar month.
//
// Date is the day the figures are as of: the last day of the month, or today for the current
// month (and the last day of the range when it ends earlier). Assets is what the accounts hold and
// Liabilities what is owed, both natural (liabilities positive when owed); Net is Assets minus
// Liabilities.
type NetWorthPoint struct {
	Month       string `json:"month"` // YYYY-MM
	Date        string `json:"date"`  // YYYY-MM-DD
	Assets      int64  `json:"assets"`
	Liabilities int64  `json:"liabilities"`
	Net         int64  `json:"net"`
}

// NetWorthSeries is the net worth month by month. Points holds one entry per calendar month from
// the one of From to the one of To, in order; months that start after today are left out (the
// future has no balance), so it is empty when the range lies entirely ahead.
type NetWorthSeries struct {
	Points []NetWorthPoint `json:"points"`
}

// NetWorth returns assets, liabilities and net worth at the end of every month of the range.
//
//   - Only posted splits count, on asset and liability accounts, in each account's natural sign.
//     Forecast entries never do. A transfer between two real accounts moves money inside Assets
//     (or settles a liability) and leaves the net unchanged.
//   - Balances accumulate from the beginning of the ledger, so the first point already includes
//     everything before the range. An opening balance counts from its date.
//   - Closed, hidden and placeholder accounts count for the months they had a balance.
//   - An empty From means "since the first posted movement" (the "all" range of the screen).
//   - AccountIDs (assets or liabilities) narrow it to those accounts and their descendants. TagIDs
//     and IncludeUntagged do not apply: net worth is not split by tag.
//   - today (YYYY-MM-DD, the machine's local date) caps the series: the current month is measured
//     as of today and later months are omitted. The last point therefore equals bookkeeping.Home's
//     net worth for that day whenever no posted entry is dated after it.
func NetWorth(ctx context.Context, q db.Querier, f Filter, today string) (NetWorthSeries, error) {
	if !validDate(today) {
		return NetWorthSeries{}, ErrTodayInvalid.With("date", today)
	}
	check := f
	check.TagIDs = nil
	if f.From == "" { // open start: only To has to be a date
		check.From = f.To
	}
	if err := check.Validate(ctx, q); err != nil {
		return NetWorthSeries{}, err
	}
	out := NetWorthSeries{Points: []NetWorthPoint{}}
	end := min(f.To, today)
	if f.From != "" && f.From > end {
		return out, nil
	}
	rows, err := db.NetWorthRunning(ctx, q, end, dedupe(f.AccountIDs))
	if err != nil {
		return NetWorthSeries{}, err
	}
	from := f.From
	if from == "" { // since the first movement; nothing to show before it
		if len(rows) == 0 {
			return out, nil
		}
		from = rows[0].Month + "-01"
	}
	// rows are ordered by month; carry the last known running sum of each side forward.
	var assets, liabilities int64
	next := 0
	for _, month := range monthsBetween(from, end) {
		for next < len(rows) && rows[next].Month <= month {
			if rows[next].Type == "asset" {
				assets = rows[next].Raw
			} else {
				liabilities = -rows[next].Raw
			}
			next++
		}
		date := monthLastDay(month)
		if date > end {
			date = end
		}
		out.Points = append(out.Points, NetWorthPoint{Month: month, Date: date, Assets: assets,
			Liabilities: liabilities, Net: assets - liabilities})
	}
	return out, nil
}

// monthLastDay is the last calendar day (leap years included) of a YYYY-MM month.
func monthLastDay(month string) string {
	d, _ := time.Parse(dateLayout, month+"-01")
	return d.AddDate(0, 1, -1).Format(dateLayout)
}
