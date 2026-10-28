// Package businessday decides where a scheduled date lands when it falls on a weekend: it stays,
// moves to the business day before or to the one after. Business days are Monday to Friday; holidays
// are not considered (they vary by city and state, and no list could stay right). It is pure: no
// database, no clock.
package businessday

import (
	"time"

	"financeplus/internal/errs"
)

// ErrAdjustInvalid is returned for an unknown adjustment mode or a malformed date.
var ErrAdjustInvalid = errs.New("rule_invalid")

const layout = "2006-01-02"

// Mode says what to do when a nominal date is not a business day.
type Mode string

// The adjustment modes of a scheduled transaction.
const (
	None     Mode = "none"     // keep the date
	Previous Mode = "previous" // the business day before
	Next     Mode = "next"     // the business day after
)

// IsBusinessDay is true for a date that is not a Saturday or a Sunday.
func IsBusinessDay(date string) bool {
	t, err := time.Parse(layout, date)
	if err != nil {
		return false
	}
	wd := t.Weekday()
	return wd != time.Saturday && wd != time.Sunday
}

func shift(date string, days int) string {
	t, _ := time.Parse(layout, date)
	return t.AddDate(0, 0, days).Format(layout)
}

// Adjust returns the date a nominal date lands on: itself when it is a business day or the mode is
// None, else the nearest business day before or after it. The caller keeps the nominal date, so
// the next occurrence still comes from the rule and not from the adjusted date.
func Adjust(nominal string, mode Mode) (string, error) {
	if _, err := time.Parse(layout, nominal); err != nil {
		return "", ErrAdjustInvalid.With("field", "date", "value", nominal).Wrap(err)
	}
	step := 0
	switch mode {
	case None:
		return nominal, nil
	case Previous:
		step = -1
	case Next:
		step = 1
	default:
		return "", ErrAdjustInvalid.With("field", "adjust", "value", string(mode))
	}
	date := nominal
	for !IsBusinessDay(date) { // a weekend is two days at most
		date = shift(date, step)
	}
	return date, nil
}
