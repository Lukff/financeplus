// Package schedule holds the recurrence engine: a structured Rule, the dates it produces and the
// textual "dia mês" format used for tests, logs and debugging. It is pure: no database, no clock
// (callers pass dates as YYYY-MM-DD strings) and no Wails.
//
// The semantics come from the scheduler of the earlier project finances-core:
//
//	day part   * | 5,31,-1 | /30 | (1,2,7) | (3)[1,-1]
//	month part * | 2,4 | /3
//
// Weekdays are numbered 1 = Sunday ... 7 = Saturday. Negative days count from the end of the
// month (-1 is the last day). A day that does not exist in a month (31 in April) is skipped, never
// moved. "Every N days" only combines with "every month". Occurrence numbers are -4..4 (negative
// from the end of the month).
package schedule

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"financeplus/internal/errs"
)

var (
	// ErrRuleInvalid is returned for a malformed rule. Params: field ("day", "month", "end",
	// "format").
	ErrRuleInvalid = errs.New("rule_invalid")
	// ErrUnsupportedCombination is returned for "every N days" with a month restriction.
	ErrUnsupportedCombination = errs.New("rule_unsupported_combination")
)

const dateLayout = "2006-01-02"

// DayKind selects how the day part of a rule picks days inside a month (or, for DaysInterval, in
// the whole timeline).
type DayKind string

const (
	DaysAny         DayKind = "any"          // every day
	DaysList        DayKind = "list"         // days of the month, negative from the end
	DaysInterval    DayKind = "interval"     // every N days
	DaysWeekdays    DayKind = "weekdays"     // every week on these weekdays
	DaysNthWeekdays DayKind = "nth_weekdays" // the nth (or nth from the end) of these weekdays
)

// DayPart is the day half of a rule. Only the fields of its Kind are used.
type DayPart struct {
	Kind     DayKind `json:"kind"`
	Days     []int   `json:"days,omitempty"`     // DaysList: 1..31 or -31..-1
	Every    int     `json:"every,omitempty"`    // DaysInterval: N >= 1
	Weekdays []int   `json:"weekdays,omitempty"` // DaysWeekdays, DaysNthWeekdays: 1..7, 1 = Sunday
	Nth      []int   `json:"nth,omitempty"`      // DaysNthWeekdays: -4..-1, 1..4
	// Anchor is a date the interval hits exactly (the last occurrence); empty means "after the
	// period's start".
	Anchor string `json:"anchor,omitempty"`
}

// MonthKind selects which months a rule applies to.
type MonthKind string

const (
	MonthsAny      MonthKind = "all"      // every month
	MonthsList     MonthKind = "list"     // these months, 1..12
	MonthsInterval MonthKind = "interval" // every N months counted from the anchor's month
)

// MonthPart is the month half of a rule.
type MonthPart struct {
	Kind   MonthKind `json:"kind"`
	Months []int     `json:"months,omitempty"` // MonthsList
	Every  int       `json:"every,omitempty"`  // MonthsInterval: N >= 1
	// Anchor is the reference date of an interval (the last occurrence); its month is on the grid.
	// Empty means the month after which the period starts.
	Anchor string `json:"anchor,omitempty"`
}

// Rule is a recurrence rule with an optional end condition. Start is the first date the rule may
// produce (inclusive); Until the last (inclusive); Count stops after that many occurrences
// counted from Start (it requires Start).
type Rule struct {
	Day   DayPart   `json:"day"`
	Month MonthPart `json:"month"`
	Start string    `json:"start,omitempty"`
	Until string    `json:"until,omitempty"`
	Count int       `json:"count,omitempty"`
}

func invalid(field string) error { return ErrRuleInvalid.With("field", field) }

// ParseRule parses the textual "dia mês" format. Interval parts get no anchor; set one with
// WithAnchor.
func ParseRule(text string) (Rule, error) {
	f := strings.Fields(text)
	switch {
	case len(f) == 0:
		return Rule{}, invalid("day")
	case len(f) == 1:
		if _, err := parseDayPart(f[0]); err != nil {
			return Rule{}, err
		}
		return Rule{}, invalid("month")
	case len(f) > 2:
		return Rule{}, invalid("format")
	}
	day, err := parseDayPart(f[0])
	if err != nil {
		return Rule{}, err
	}
	month, err := parseMonthPart(f[1])
	if err != nil {
		return Rule{}, err
	}
	r := Rule{Day: day, Month: month}
	if err := r.Validate(); err != nil {
		return Rule{}, err
	}
	return r, nil
}

func parseInts(s string) ([]int, bool) {
	if s == "" {
		return nil, false
	}
	parts := strings.Split(s, ",")
	out := make([]int, 0, len(parts))
	for _, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || strings.HasPrefix(p, "+") {
			return nil, false
		}
		out = append(out, n)
	}
	return out, true
}

func parseDayPart(s string) (DayPart, error) {
	switch {
	case s == "*":
		return DayPart{Kind: DaysAny}, nil
	case strings.HasPrefix(s, "/"):
		n, err := strconv.Atoi(s[1:])
		if err != nil {
			return DayPart{}, invalid("day")
		}
		return DayPart{Kind: DaysInterval, Every: n}, nil
	case strings.HasPrefix(s, "("):
		end := strings.Index(s, ")")
		if end < 0 {
			return DayPart{}, invalid("day")
		}
		wd, ok := parseInts(s[1:end])
		if !ok {
			return DayPart{}, invalid("day")
		}
		rest := s[end+1:]
		if rest == "" {
			return DayPart{Kind: DaysWeekdays, Weekdays: wd}, nil
		}
		if !strings.HasPrefix(rest, "[") || !strings.HasSuffix(rest, "]") {
			return DayPart{}, invalid("day")
		}
		nth, ok := parseInts(rest[1 : len(rest)-1])
		if !ok {
			return DayPart{}, invalid("day")
		}
		return DayPart{Kind: DaysNthWeekdays, Weekdays: wd, Nth: nth}, nil
	default:
		days, ok := parseInts(s)
		if !ok {
			return DayPart{}, invalid("day")
		}
		return DayPart{Kind: DaysList, Days: days}, nil
	}
}

func parseMonthPart(s string) (MonthPart, error) {
	switch {
	case s == "*":
		return MonthPart{Kind: MonthsAny}, nil
	case strings.HasPrefix(s, "/"):
		n, err := strconv.Atoi(s[1:])
		if err != nil {
			return MonthPart{}, invalid("month")
		}
		return MonthPart{Kind: MonthsInterval, Every: n}, nil
	default:
		months, ok := parseInts(s)
		if !ok {
			return MonthPart{}, invalid("month")
		}
		return MonthPart{Kind: MonthsList, Months: months}, nil
	}
}

func joinInts(v []int) string {
	s := make([]string, len(v))
	for i, n := range v {
		s[i] = strconv.Itoa(n)
	}
	return strings.Join(s, ",")
}

// String returns the textual "dia mês" form (for tests and logs; the end condition and anchors are
// not part of it).
func (r Rule) String() string {
	var day, month string
	switch r.Day.Kind {
	case DaysAny:
		day = "*"
	case DaysList:
		day = joinInts(r.Day.Days)
	case DaysInterval:
		day = "/" + strconv.Itoa(r.Day.Every)
	case DaysWeekdays:
		day = "(" + joinInts(r.Day.Weekdays) + ")"
	case DaysNthWeekdays:
		day = "(" + joinInts(r.Day.Weekdays) + ")[" + joinInts(r.Day.Nth) + "]"
	}
	switch r.Month.Kind {
	case MonthsAny:
		month = "*"
	case MonthsList:
		month = joinInts(r.Month.Months)
	case MonthsInterval:
		month = "/" + strconv.Itoa(r.Month.Every)
	}
	return day + " " + month
}

// WithAnchor returns a copy whose interval parts hit the given reference date (the last
// occurrence). Parts that are not intervals are unchanged.
func (r Rule) WithAnchor(date string) Rule {
	if r.Day.Kind == DaysInterval {
		r.Day.Anchor = date
	}
	if r.Month.Kind == MonthsInterval {
		r.Month.Anchor = date
	}
	return r
}

func inRange(v []int, lo, hi int) bool {
	if len(v) == 0 {
		return false
	}
	for _, n := range v {
		if n < lo || n > hi {
			return false
		}
	}
	return true
}

func validDate(s string) bool {
	_, err := time.Parse(dateLayout, s)
	return err == nil
}

// Validate checks every field. Errors are ErrRuleInvalid (with the field) or
// ErrUnsupportedCombination.
func (r Rule) Validate() error {
	switch r.Day.Kind {
	case DaysAny:
	case DaysList:
		if !inRange(r.Day.Days, -31, 31) {
			return invalid("day")
		}
		for _, d := range r.Day.Days {
			if d == 0 {
				return invalid("day")
			}
		}
	case DaysInterval:
		if r.Day.Every < 1 {
			return invalid("day")
		}
		if r.Day.Anchor != "" && !validDate(r.Day.Anchor) {
			return invalid("day")
		}
	case DaysWeekdays:
		if !inRange(r.Day.Weekdays, 1, 7) {
			return invalid("day")
		}
	case DaysNthWeekdays:
		if !inRange(r.Day.Weekdays, 1, 7) || !inRange(r.Day.Nth, -4, 4) {
			return invalid("day")
		}
		for _, n := range r.Day.Nth {
			if n == 0 {
				return invalid("day")
			}
		}
	default:
		return invalid("day")
	}
	switch r.Month.Kind {
	case MonthsAny:
	case MonthsList:
		if !inRange(r.Month.Months, 1, 12) {
			return invalid("month")
		}
	case MonthsInterval:
		if r.Month.Every < 1 {
			return invalid("month")
		}
		if r.Month.Anchor != "" && !validDate(r.Month.Anchor) {
			return invalid("month")
		}
	default:
		return invalid("month")
	}
	if r.Day.Kind == DaysInterval && r.Month.Kind != MonthsAny {
		return ErrUnsupportedCombination
	}
	if r.Start != "" && !validDate(r.Start) || r.Until != "" && !validDate(r.Until) {
		return invalid("end")
	}
	if r.Count < 0 || r.Count > 0 && r.Start == "" {
		return invalid("end")
	}
	if r.Start != "" && r.Until != "" && r.Until < r.Start {
		return invalid("end")
	}
	return nil
}

// JSON returns the stored form of the rule after validating it.
func (r Rule) JSON() ([]byte, error) {
	if err := r.Validate(); err != nil {
		return nil, err
	}
	return json.Marshal(r)
}

// ParseJSON reads the stored form, refusing unknown fields and invalid rules.
func ParseJSON(data []byte) (Rule, error) {
	var r Rule
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&r); err != nil {
		return Rule{}, ErrRuleInvalid.With("field", "format").Wrap(err)
	}
	if err := r.Validate(); err != nil {
		return Rule{}, err
	}
	return r, nil
}
