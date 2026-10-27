// Package cards holds the credit card rules: statement (fatura) cycles, which statement a date
// belongs to, due dates, and the totals of a statement. The cycle math is pure; the queries take
// the same querier as the rest of the core. Dates are YYYY-MM-DD strings; a statement is named by
// its closing month, "YYYY-MM".
package cards

import (
	"time"

	"financeplus/internal/errs"
)

var (
	// ErrSettingsInvalid is returned when a closing or due day is not a day of the month.
	ErrSettingsInvalid = errs.New("card_settings_invalid")
	// ErrCycleMissing is returned where a statement is needed but the card has no closing or due
	// day.
	ErrCycleMissing = errs.New("card_cycle_missing")
	// ErrNotACard is returned for an account that is not a credit card.
	ErrNotACard = errs.New("card_not_a_card")
	// ErrStatementNotFound is returned for a statement the card does not have.
	ErrStatementNotFound = errs.New("statement_not_found")
)

const (
	dateLayout  = "2006-01-02"
	monthLayout = "2006-01"
)

// Settings are the two days a card cycle is made of (1 to 31; 29 to 31 mean the last day of
// shorter months).
type Settings struct {
	ClosingDay int
	DueDay     int
}

// Missing reports that the card has no cycle settings yet.
func (s Settings) Missing() bool { return s.ClosingDay == 0 || s.DueDay == 0 }

// Validate checks both days.
func (s Settings) Validate() error {
	if s.ClosingDay < 1 || s.ClosingDay > 31 || s.DueDay < 1 || s.DueDay > 31 {
		return ErrSettingsInvalid.With("closing_day", s.ClosingDay, "due_day", s.DueDay)
	}
	return nil
}

// Actual holds the dates an imported invoice stated for one statement. Either may be empty; what
// is stated wins over what the settings compute.
type Actual struct {
	Closing string
	Due     string
}

// Calendar answers the cycle questions for one card: its settings plus the actual dates known per
// closing month.
type Calendar struct {
	Settings Settings
	Actual   map[string]Actual
}

func parseMonth(m string) (year int, month time.Month) {
	t, err := time.Parse(monthLayout, m)
	if err != nil {
		return 0, 1
	}
	return t.Year(), t.Month()
}

func dayIn(year int, month time.Month, day int) string {
	last := time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Day()
	if day > last {
		day = last
	}
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC).Format(dateLayout)
}

// AddMonths moves a "YYYY-MM" month by n months.
func AddMonths(month string, n int) string {
	y, m := parseMonth(month)
	return time.Date(y, m+time.Month(n), 1, 0, 0, 0, 0, time.UTC).Format(monthLayout)
}

// AddDays moves a date by n days.
func AddDays(date string, n int) (string, error) {
	t, err := time.Parse(dateLayout, date)
	if err != nil {
		return "", err
	}
	return t.AddDate(0, 0, n).Format(dateLayout), nil
}

// MonthOf returns the "YYYY-MM" of a date.
func MonthOf(date string) string {
	if len(date) < 7 {
		return ""
	}
	return date[:7]
}

func (c Calendar) computedClosing(month string) string {
	y, m := parseMonth(month)
	return dayIn(y, m, c.Settings.ClosingDay)
}

// Closing returns the closing date of the statement that closes in the given month: the stated one
// when an invoice gave it, else the closing day clamped to the month.
func (c Calendar) Closing(month string) string {
	if a, ok := c.Actual[month]; ok && a.Closing != "" {
		return a.Closing
	}
	return c.computedClosing(month)
}

// Due returns the due date of the statement that closes in the given month: the stated one, else
// the first due day after the computed closing date (so a due day before the closing day falls in
// the next month).
func (c Calendar) Due(month string) string {
	if a, ok := c.Actual[month]; ok && a.Due != "" {
		return a.Due
	}
	y, m := parseMonth(month)
	closing := c.computedClosing(month)
	due := dayIn(y, m, c.Settings.DueDay)
	if due <= closing {
		ny, nm := parseMonth(AddMonths(month, 1))
		due = dayIn(ny, nm, c.Settings.DueDay)
	}
	return due
}

// Period returns the first and last date of a statement: the day after the previous closing up to
// and including its own closing.
func (c Calendar) Period(month string) (start, end string) {
	prev := c.Closing(AddMonths(month, -1))
	start, _ = AddDays(prev, 1)
	return start, c.Closing(month)
}

// StatementOf returns the closing month of the statement a date belongs to. A purchase on the
// closing day goes in the statement that closes that day.
func (c Calendar) StatementOf(date string) (string, error) {
	if _, err := time.Parse(dateLayout, date); err != nil {
		return "", err
	}
	if c.Settings.Missing() {
		return "", ErrCycleMissing
	}
	m := MonthOf(date)
	for _, k := range []int{0, 1, -1} {
		key := AddMonths(m, k)
		if date <= c.Closing(key) && date > c.Closing(AddMonths(key, -1)) {
			return key, nil
		}
	}
	// Stated dates that overlap or leave a gap cannot be placed; fall back to the computed cycle.
	if date <= c.computedClosing(m) {
		return m, nil
	}
	return AddMonths(m, 1), nil
}

// InstallmentDates returns the dates of the n installments of a purchase, one per statement: the
// first on the purchase date, the others on the same day of the following months (clamped to the
// month), moved into the statement they belong to when the closing day would put them elsewhere.
// It needs the card's cycle (ErrCycleMissing otherwise).
func (c Calendar) InstallmentDates(purchase string, n int) ([]string, error) {
	first, err := c.StatementOf(purchase)
	if err != nil {
		return nil, err
	}
	t, err := time.Parse(dateLayout, purchase)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, n)
	for k := 0; k < n; k++ {
		target := AddMonths(first, k)
		cand := dayIn(t.Year(), t.Month()+time.Month(k), t.Day())
		if k == 0 {
			cand = purchase
		}
		if got, _ := c.StatementOf(cand); got != target {
			start, end := c.Period(target)
			if cand > end {
				cand = end
			} else {
				cand = start
			}
		}
		out = append(out, cand)
	}
	return out, nil
}
