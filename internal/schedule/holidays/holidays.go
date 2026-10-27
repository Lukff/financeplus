// Package holidays knows the Brazilian national holidays and answers whether a date is a business
// day. The national ones are computed for any year (fixed dates plus those that move with Easter),
// the local ones are given by the user. It is pure: no database, no clock.
package holidays

import (
	"sort"
	"time"

	"financeplus/internal/errs"
)

// ErrAdjustInvalid is returned for an unknown adjustment mode or a malformed date.
var ErrAdjustInvalid = errs.New("rule_invalid")

const layout = "2006-01-02"

// Holiday is one holiday of a year.
type Holiday struct {
	Date string // YYYY-MM-DD
	// Key is a stable identifier ("christmas", "good_friday"); the frontend translates it.
	Key string
	// Optional marks the days that are not holidays by law but that many people take off
	// (Carnival); they count as non-business days only when the setting says so.
	Optional bool
}

// Easter returns Easter Sunday of the year (Gregorian calendar, the anonymous algorithm of Meeus,
// Jones and Butcher), as YYYY-MM-DD.
func Easter(year int) string {
	a := year % 19
	b, c := year/100, year%100
	d, e := b/4, b%4
	f := (b + 8) / 25
	g := (b - f + 1) / 3
	h := (19*a + b - d - g + 15) % 30
	i, k := c/4, c%4
	l := (32 + 2*e + 2*i - h - k) % 7
	m := (a + 11*h + 22*l) / 451
	month := (h + l - 7*m + 114) / 31
	day := (h+l-7*m+114)%31 + 1
	return time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC).Format(layout)
}

func shift(date string, days int) string {
	t, _ := time.Parse(layout, date)
	return t.AddDate(0, 0, days).Format(layout)
}

func fixed(year, month, day int) string {
	return time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC).Format(layout)
}

// National returns the national holidays of a year, ascending by date: the fixed ones, Good Friday
// and Corpus Christi, and Consciência Negra from 2024. With carnival, Carnival Monday and Tuesday
// are listed too (marked Optional).
func National(year int, carnival bool) []Holiday {
	easter := Easter(year)
	list := []Holiday{
		{Date: fixed(year, 1, 1), Key: "new_year"},
		{Date: shift(easter, -2), Key: "good_friday"},
		{Date: fixed(year, 4, 21), Key: "tiradentes"},
		{Date: fixed(year, 5, 1), Key: "labor_day"},
		{Date: shift(easter, 60), Key: "corpus_christi"},
		{Date: fixed(year, 9, 7), Key: "independence"},
		{Date: fixed(year, 10, 12), Key: "our_lady"},
		{Date: fixed(year, 11, 2), Key: "all_souls"},
		{Date: fixed(year, 11, 15), Key: "republic"},
		{Date: fixed(year, 12, 25), Key: "christmas"},
	}
	if year >= 2024 {
		list = append(list, Holiday{Date: fixed(year, 11, 20), Key: "black_awareness"})
	}
	if carnival {
		list = append(list,
			Holiday{Date: shift(easter, -48), Key: "carnival_monday", Optional: true},
			Holiday{Date: shift(easter, -47), Key: "carnival_tuesday", Optional: true})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Date < list[j].Date })
	return list
}

// User is a holiday the user added: local, state or company ones.
type User struct {
	// Date is the day; for a yearly holiday only its month and day count.
	Date   string
	Name   string
	Yearly bool
}

// Calendar answers business-day questions: the national holidays (Carnival when the setting is on)
// plus the user's own.
type Calendar struct {
	Carnival bool
	User     []User
}

// IsHoliday reports whether the date is a holiday (a weekend alone is not).
func (c Calendar) IsHoliday(date string) bool {
	if len(date) != len(layout) {
		return false
	}
	year := 0
	for _, r := range date[:4] {
		year = year*10 + int(r-'0')
	}
	for _, h := range National(year, c.Carnival) {
		if h.Date == date {
			return true
		}
	}
	for _, u := range c.User {
		if u.Date == date || u.Yearly && len(u.Date) == len(layout) && u.Date[5:] == date[5:] {
			return true
		}
	}
	return false
}

// IsBusinessDay is true for a date that is neither a weekend nor a holiday.
func (c Calendar) IsBusinessDay(date string) bool {
	t, err := time.Parse(layout, date)
	if err != nil {
		return false
	}
	if wd := t.Weekday(); wd == time.Saturday || wd == time.Sunday {
		return false
	}
	return !c.IsHoliday(date)
}

// Mode says what to do when a nominal date is not a business day.
type Mode string

// The adjustment modes of a scheduled transaction.
const (
	None     Mode = "none"     // keep the date
	Previous Mode = "previous" // the business day before
	Next     Mode = "next"     // the business day after
)

// Adjust returns the date a nominal date lands on: itself when it is a business day or the mode is
// None, else the nearest business day before or after it. The caller keeps the nominal date, so
// the next occurrence still comes from the rule and not from the adjusted date.
func (c Calendar) Adjust(nominal string, mode Mode) (string, error) {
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
	// No chain of non-business days is anywhere near this long; the bound only guards a bad calendar.
	for i := 0; i < 60 && !c.IsBusinessDay(date); i++ {
		date = shift(date, step)
	}
	return date, nil
}
