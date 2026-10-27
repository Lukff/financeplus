package schedule

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"financeplus/internal/textfold"
)

// Txn is a posted transaction the detection looks at: an expense or an income on one real account.
type Txn struct {
	ID   int64
	Date string // YYYY-MM-DD
	// Amount is absolute, in centavos.
	Amount      int64
	PayeeID     int64 // 0 for none
	Description string
	// Kind is "expense" or "income"; FromID and ToID are the accounts as an entry would give them.
	Kind   string
	FromID int64
	ToID   int64
}

// Covered says that a series is already scheduled, so it is not suggested again.
type Covered struct {
	PayeeID     int64
	Description string
	Kind        string
}

// DetectOptions tunes the detection.
type DetectOptions struct {
	// Today is the date the detection works from; it never reads the clock.
	Today string
	// Covered are the series an active schedule already has; Dismissed the suggestion keys the user
	// turned down.
	Covered   []Covered
	Dismissed map[string]bool
	// Tolerance is how many days a date may be off its pattern (the day of the month, the day of the
	// year); 0 means 4.
	Tolerance int
}

// Suggestion is a series of charges that repeats, as a scheduled transaction would describe it.
type Suggestion struct {
	// Key identifies the suggestion to dismiss it: the group and the interval.
	Key         string
	PayeeID     int64
	Description string
	Kind        string
	FromID      int64
	ToID        int64
	// Interval is weekly, monthly or yearly.
	Interval string
	// AmountState is fixed (the amounts agree within 3%) or estimated (they vary: Amount is the
	// average). Amount is in centavos.
	AmountState string
	Amount      int64
	Rule        Rule
	// Adjust is next or previous when the dates move off the nominal day to business days, else none.
	Adjust string
	// Next is the date the rule gives after the last occurrence.
	Next string
	// Confidence is high, medium or low.
	Confidence string
	// TransactionIDs are the past occurrences the suggestion covers.
	TransactionIDs []int64
}

const minOccurrences = 3

type groupKey struct {
	payee int64
	desc  string
	kind  string
}

func (g groupKey) String() string {
	if g.payee != 0 {
		return fmt.Sprintf("p%d|%s", g.payee, g.kind)
	}
	return "d" + g.desc + "|" + g.kind
}

func keyOf(t Txn) groupKey {
	if t.PayeeID != 0 {
		return groupKey{payee: t.PayeeID, kind: t.Kind}
	}
	return groupKey{desc: textfold.Fold(t.Description), kind: t.Kind}
}

func parseISO(s string) time.Time {
	t, _ := time.Parse(dateLayout, s)
	return t
}

func daysInMonthOf(t time.Time) int {
	return time.Date(t.Year(), t.Month()+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

func monthIdx(t time.Time) int { return t.Year()*12 + int(t.Month()) - 1 }

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// lowerMedian is the lower middle value of the ints.
func lowerMedian(v []int) int {
	s := append([]int(nil), v...)
	sort.Ints(s)
	return s[(len(s)-1)/2]
}

// Detect looks for series of posted transactions that repeat: grouped by payee (or the description
// when there is none) and kind, at least 3 occurrences at a regular interval (weekly, monthly or
// yearly, a few days of tolerance) with amounts that agree (or vary, then as an estimate). A series
// whose last occurrence is too old, one an active schedule covers and one the user dismissed are
// left out. The suggestions are ordered by confidence, then by the next date.
func Detect(txns []Txn, opts DetectOptions) []Suggestion {
	tol := opts.Tolerance
	if tol <= 0 {
		tol = 4
	}
	today := parseISO(opts.Today)
	covered := map[string]bool{}
	for _, c := range opts.Covered {
		covered[keyOf(Txn{PayeeID: c.PayeeID, Description: c.Description, Kind: c.Kind}).String()] = true
	}
	groups := map[groupKey][]Txn{}
	for _, t := range txns {
		if t.Date == "" || t.Amount <= 0 || (t.Kind != "expense" && t.Kind != "income") {
			continue
		}
		k := keyOf(t)
		groups[k] = append(groups[k], t)
	}
	var out []Suggestion
	for k, list := range groups {
		if len(list) < minOccurrences || covered[k.String()] {
			continue
		}
		sort.SliceStable(list, func(i, j int) bool {
			if list[i].Date != list[j].Date {
				return list[i].Date < list[j].Date
			}
			return list[i].ID < list[j].ID
		})
		s, ok := classify(k, list, tol, today)
		if !ok || opts.Dismissed[s.Key] {
			continue
		}
		out = append(out, s)
	}
	rank := map[string]int{"high": 0, "medium": 1, "low": 2}
	sort.SliceStable(out, func(i, j int) bool {
		if rank[out[i].Confidence] != rank[out[j].Confidence] {
			return rank[out[i].Confidence] < rank[out[j].Confidence]
		}
		if out[i].Next != out[j].Next {
			return out[i].Next < out[j].Next
		}
		return out[i].Key < out[j].Key
	})
	return out
}

func classify(k groupKey, list []Txn, tol int, today time.Time) (Suggestion, bool) {
	dates := make([]time.Time, len(list))
	for i, t := range list {
		dates[i] = parseISO(t.Date)
	}
	last := list[len(list)-1]
	lastDate := dates[len(dates)-1]
	lag := int(today.Sub(lastDate).Hours() / 24)

	s := Suggestion{PayeeID: k.payee, Kind: k.kind, FromID: last.FromID, ToID: last.ToID, Description: strings.TrimSpace(last.Description)}
	for _, t := range list {
		s.TransactionIDs = append(s.TransactionIDs, t.ID)
	}

	switch {
	case weekly(dates):
		if lag > 14 {
			return Suggestion{}, false
		}
		s.Interval = "weekly"
		counts := map[int]int{}
		for _, d := range dates {
			counts[int(d.Weekday())+1]++
		}
		best, bestN := 0, 0
		for wd, n := range counts {
			if n > bestN || n == bestN && wd < best {
				best, bestN = wd, n
			}
		}
		s.Rule = Rule{Day: DayPart{Kind: DaysWeekdays, Weekdays: []int{best}}, Month: MonthPart{Kind: MonthsAny}}
		s.Adjust = "none"
	case monthly(dates):
		if lag > 45 {
			return Suggestion{}, false
		}
		rule, adjust, ok := monthlyRule(dates, tol)
		if !ok {
			return Suggestion{}, false
		}
		s.Interval, s.Rule, s.Adjust = "monthly", rule, adjust
	case yearly(dates, tol):
		if lag > 400 {
			return Suggestion{}, false
		}
		s.Interval = "yearly"
		days := make([]int, len(dates))
		months := map[int]int{}
		for i, d := range dates {
			days[i] = d.Day()
			months[int(d.Month())]++
		}
		month, n := 0, 0
		for m, c := range months {
			if c > n || c == n && m < month {
				month, n = m, c
			}
		}
		s.Rule = Rule{Day: DayPart{Kind: DaysList, Days: []int{lowerMedian(days)}}, Month: MonthPart{Kind: MonthsList, Months: []int{month}}}
		s.Adjust = "none"
	default:
		return Suggestion{}, false
	}
	if err := s.Rule.Validate(); err != nil {
		return Suggestion{}, false
	}
	// The next occurrence is the first one after about half an interval past the last, so a date that
	// moved a few days (a business-day shift, a year with a leap day) does not repeat the last one.
	half := map[string]int{"weekly": 3, "monthly": 15, "yearly": 180}[s.Interval]
	after := lastDate.AddDate(0, 0, half).Format(dateLayout)
	next, err := s.Rule.Between(after, lastDate.AddDate(2, 0, 0).Format(dateLayout))
	if err != nil || len(next) == 0 {
		return Suggestion{}, false
	}
	s.Next = next[0]
	s.AmountState, s.Amount = amountOf(list)
	switch {
	case len(list) >= 6 && s.AmountState == "fixed":
		s.Confidence = "high"
	case len(list) >= 4:
		s.Confidence = "medium"
	default:
		s.Confidence = "low"
	}
	s.Key = k.String() + "|" + s.Interval
	return s, true
}

func weekly(d []time.Time) bool {
	for i := 1; i < len(d); i++ {
		gap := int(d[i].Sub(d[i-1]).Hours() / 24)
		if gap < 6 || gap > 8 {
			return false
		}
	}
	return true
}

func monthly(d []time.Time) bool {
	for i := 1; i < len(d); i++ {
		if monthIdx(d[i])-monthIdx(d[i-1]) != 1 {
			return false
		}
	}
	return true
}

func yearly(d []time.Time, tol int) bool {
	for i := 1; i < len(d); i++ {
		gap := int(d[i].Sub(d[i-1]).Hours() / 24)
		if abs(gap-365) > tol {
			return false
		}
	}
	return true
}

// monthlyRule finds the day of the month (or the last day, or the nth weekday) a monthly series
// sits on, and whether business-day adjustment explains the dates that moved.
func monthlyRule(d []time.Time, tol int) (Rule, string, bool) {
	allLast := true
	days := make([]int, len(d))
	for i, t := range d {
		days[i] = t.Day()
		if t.Day() != daysInMonthOf(t) {
			allLast = false
		}
	}
	if allLast {
		return Rule{Day: DayPart{Kind: DaysList, Days: []int{-1}}, Month: MonthPart{Kind: MonthsAny}}, "none", true
	}
	nominal := lowerMedian(days)
	fits := true
	forward, backward := 0, 0
	for _, t := range d {
		expected := nominal
		if dim := daysInMonthOf(t); expected > dim {
			expected = dim
		}
		diff := t.Day() - expected
		if abs(diff) > tol {
			fits = false
			break
		}
		if diff > 0 {
			forward++
		} else if diff < 0 {
			backward++
		}
	}
	if fits {
		adjust := "none"
		switch {
		case forward > 0 && backward == 0:
			adjust = "next"
		case backward > 0 && forward == 0:
			adjust = "previous"
		}
		return Rule{Day: DayPart{Kind: DaysList, Days: []int{nominal}}, Month: MonthPart{Kind: MonthsAny}}, adjust, true
	}
	// The same weekday in the same position of the month (every first Monday).
	wd := int(d[0].Weekday()) + 1
	nth := (d[0].Day()-1)/7 + 1
	for _, t := range d {
		if int(t.Weekday())+1 != wd || (t.Day()-1)/7+1 != nth {
			return Rule{}, "", false
		}
	}
	return Rule{Day: DayPart{Kind: DaysNthWeekdays, Weekdays: []int{wd}, Nth: []int{nth}}, Month: MonthPart{Kind: MonthsAny}}, "none", true
}

// amountOf says whether the amounts agree (within 3% of the median) and returns the amount: the
// median when they agree, the average when they vary.
func amountOf(list []Txn) (string, int64) {
	amounts := make([]int, len(list))
	var sum int64
	for i, t := range list {
		amounts[i] = int(t.Amount)
		sum += t.Amount
	}
	median := int64(lowerMedian(amounts))
	stable := true
	for _, t := range list {
		diff := t.Amount - median
		if diff < 0 {
			diff = -diff
		}
		if diff*100 > median*3 {
			stable = false
			break
		}
	}
	if stable {
		return "fixed", median
	}
	n := int64(len(list))
	return "estimated", (sum + n/2) / n
}
