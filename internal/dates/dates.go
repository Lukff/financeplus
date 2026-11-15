// Package dates holds the calendar arithmetic shared by the core: days are "YYYY-MM-DD" and months
// "YYYY-MM" strings, always in UTC, as the ledger stores them.
package dates

import "time"

// Layout is the day format of the ledger.
const Layout = "2006-01-02"

// MonthLayout is the month format of the ledger.
const MonthLayout = "2006-01"

// Valid reports whether s is an existing day written as YYYY-MM-DD.
func Valid(s string) bool {
	d, err := time.Parse(Layout, s)
	return err == nil && d.Format(Layout) == s
}

// AddMonths moves a YYYY-MM month by n months. An unreadable month counts as January of year 1.
func AddMonths(month string, n int) string {
	t, _ := time.Parse(MonthLayout, month)
	return time.Date(t.Year(), t.Month()+time.Month(n), 1, 0, 0, 0, 0, time.UTC).Format(MonthLayout)
}

// AddMonthsClamped moves a YYYY-MM-DD day by n months, keeping the day or the last day of a shorter
// month (31 Jan + 1 month = 28/29 Feb).
func AddMonthsClamped(day string, n int) string {
	d, _ := time.Parse(Layout, day)
	first := time.Date(d.Year(), d.Month()+time.Month(n), 1, 0, 0, 0, 0, time.UTC)
	return time.Date(first.Year(), first.Month(), min(d.Day(), DaysIn(first.Year(), first.Month())), 0, 0, 0, 0, time.UTC).Format(Layout)
}

// DaysIn is the number of days of a month.
func DaysIn(year int, month time.Month) int {
	return time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Day()
}
