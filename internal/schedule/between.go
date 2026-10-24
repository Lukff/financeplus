package schedule

import (
	"sort"
	"time"
)

func parseDate(s string) (time.Time, error) {
	d, err := time.Parse(dateLayout, s)
	if err != nil {
		return time.Time{}, ErrRuleInvalid.With("field", "date", "value", s).Wrap(err)
	}
	return d, nil
}

func daysIn(year int, month time.Month) int {
	return time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

func monthIndex(y int, m time.Month) int { return y*12 + int(m) - 1 }

func floorDiv(a, b int) int {
	q := a / b
	if a%b != 0 && (a < 0) != (b < 0) {
		q--
	}
	return q
}

// Between returns the dates the rule produces that are strictly after `after` and not after
// `through`, ascending and without duplicates. The end condition (Start, Until, Count) applies.
func (r Rule) Between(after, through string) ([]string, error) {
	if err := r.Validate(); err != nil {
		return nil, err
	}
	lo, err := parseDate(after)
	if err != nil {
		return nil, err
	}
	hi, err := parseDate(through)
	if err != nil {
		return nil, err
	}
	if r.Until != "" {
		if u, _ := parseDate(r.Until); u.Before(hi) {
			hi = u
		}
	}
	if r.Start != "" {
		s, _ := parseDate(r.Start)
		// Without a reference date the intervals count from the start.
		if r.Day.Kind == DaysInterval && r.Day.Anchor == "" {
			r.Day.Anchor = r.Start
		}
		if r.Month.Kind == MonthsInterval && r.Month.Anchor == "" {
			r.Month.Anchor = r.Start
		}
		first := s.AddDate(0, 0, -1) // the exclusive lower bound that lets Start itself in
		if r.Count > 0 {
			// Occurrences are always numbered from Start, whatever the period asked for.
			dates := r.generate(first, hi)
			if len(dates) > r.Count {
				dates = dates[:r.Count]
			}
			return formatAfter(dates, lo), nil
		}
		if first.After(lo) {
			return formatAfter(r.generate(first, hi), lo), nil
		}
	}
	return formatAfter(r.generate(lo, hi), lo), nil
}

func formatAfter(dates []time.Time, after time.Time) []string {
	var out []string
	for _, d := range dates {
		if d.After(after) {
			out = append(out, d.Format(dateLayout))
		}
	}
	return out
}

// Next returns the first date after `after` the rule produces. ok is false when the rule has no
// more dates (its end was reached, or the rule never fires, like day 30 of February).
func (r Rule) Next(after string) (next string, ok bool, err error) {
	if err := r.Validate(); err != nil {
		return "", false, err
	}
	lo, err := parseDate(after)
	if err != nil {
		return "", false, err
	}
	// Look ahead in growing windows; the longest legitimate gap is a leap day (8 years) or a
	// yearly nth weekday, so 30 years settles "never".
	for years := 1; years <= 32; years *= 2 {
		hi := lo.AddDate(years, 0, 0)
		dates, err := r.Between(after, hi.Format(dateLayout))
		if err != nil {
			return "", false, err
		}
		if len(dates) > 0 {
			return dates[0], true, nil
		}
		if r.Until != "" && r.Until <= hi.Format(dateLayout) {
			return "", false, nil
		}
	}
	return "", false, nil
}

// generate lists every date d with lo < d <= hi the day/month parts allow, ignoring the end
// condition, ascending and unique.
func (r Rule) generate(lo, hi time.Time) []time.Time {
	if !hi.After(lo) {
		return nil
	}
	if r.Day.Kind == DaysInterval {
		return r.intervalDays(lo, hi)
	}
	// Month grid for "every N months": the anchor's month (or the period's) is on it.
	var gridStart int
	if r.Month.Kind == MonthsInterval {
		anchor := lo
		if r.Month.Anchor != "" {
			anchor, _ = parseDate(r.Month.Anchor)
		}
		gridStart = monthIndex(anchor.Year(), anchor.Month())
	}
	months := map[int]bool{}
	for _, m := range r.Month.Months {
		months[m] = true
	}

	var dates []time.Time
	y, m := lo.Year(), lo.Month()
	endIdx := monthIndex(hi.Year(), hi.Month())
	for idx := monthIndex(y, m); idx <= endIdx; idx++ {
		year, month := idx/12, time.Month(idx%12+1)
		switch r.Month.Kind {
		case MonthsList:
			if !months[int(month)] {
				continue
			}
		case MonthsInterval:
			if (idx-gridStart)%r.Month.Every != 0 {
				continue
			}
		}
		for _, d := range r.daysOfMonth(year, month) {
			date := time.Date(year, month, d, 0, 0, 0, 0, time.UTC)
			if date.After(lo) && !date.After(hi) {
				dates = append(dates, date)
			}
		}
	}
	sort.Slice(dates, func(i, j int) bool { return dates[i].Before(dates[j]) })
	out := dates[:0]
	for i, d := range dates {
		if i == 0 || !d.Equal(dates[i-1]) {
			out = append(out, d)
		}
	}
	return out
}

func (r Rule) intervalDays(lo, hi time.Time) []time.Time {
	anchor := lo
	if r.Day.Anchor != "" {
		anchor, _ = parseDate(r.Day.Anchor)
	}
	n := r.Day.Every
	diff := int(lo.Sub(anchor).Hours() / 24)
	k := floorDiv(diff, n) + 1
	var out []time.Time
	for d := anchor.AddDate(0, 0, k*n); !d.After(hi); d = d.AddDate(0, 0, n) {
		out = append(out, d)
	}
	return out
}

// daysOfMonth returns the days (1..31) of the month the day part selects, possibly with repeats.
func (r Rule) daysOfMonth(year int, month time.Month) []int {
	dim := daysIn(year, month)
	var days []int
	switch r.Day.Kind {
	case DaysAny:
		for d := 1; d <= dim; d++ {
			days = append(days, d)
		}
	case DaysList:
		for _, d := range r.Day.Days {
			if d < 0 {
				d = dim + 1 + d
			}
			if d >= 1 && d <= dim {
				days = append(days, d)
			}
		}
	case DaysWeekdays:
		want := weekdaySet(r.Day.Weekdays)
		for d := 1; d <= dim; d++ {
			if want[weekdayNumber(year, month, d)] {
				days = append(days, d)
			}
		}
	case DaysNthWeekdays:
		for _, wd := range r.Day.Weekdays {
			var occ []int
			for d := 1; d <= dim; d++ {
				if weekdayNumber(year, month, d) == wd {
					occ = append(occ, d)
				}
			}
			for _, n := range r.Day.Nth {
				i := n - 1
				if n < 0 {
					i = len(occ) + n
				}
				if i >= 0 && i < len(occ) {
					days = append(days, occ[i])
				}
			}
		}
	}
	return days
}

func weekdaySet(v []int) map[int]bool {
	s := make(map[int]bool, len(v))
	for _, n := range v {
		s[n] = true
	}
	return s
}

// weekdayNumber is 1 = Sunday ... 7 = Saturday.
func weekdayNumber(year int, month time.Month, day int) int {
	return int(time.Date(year, month, day, 0, 0, 0, 0, time.UTC).Weekday()) + 1
}
