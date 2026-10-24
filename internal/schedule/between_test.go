package schedule_test

import (
	"reflect"
	"testing"
	"time"

	"financeplus/internal/schedule"
)

// Weekdays are numbered 1 = Sunday ... 7 = Saturday, as in finances-core ("(3)" is Tuesday).

func mustRule(t *testing.T, text, anchor string) schedule.Rule {
	t.Helper()
	r, err := schedule.ParseRule(text)
	if err != nil {
		t.Fatalf("ParseRule(%q): %v", text, err)
	}
	if anchor != "" {
		r = r.WithAnchor(anchor)
	}
	return r
}

func addDays(t *testing.T, date string, n int) string {
	t.Helper()
	d, err := time.Parse("2006-01-02", date)
	if err != nil {
		t.Fatal(err)
	}
	return d.AddDate(0, 0, n).Format("2006-01-02")
}

// The finances-core scheduler catalog, ported case by case. Cases that used "today" there use a
// fixed date here. Dates are strictly after `after` and up to `through` (inclusive).
func TestBetweenCatalog(t *testing.T) {
	tests := []struct {
		name    string
		rule    string
		anchor  string // reference date (the last occurrence) for "every N" parts; empty = none
		after   string
		through string
		want    []string
	}{
		// a set of dates for every month
		{"every 5th, 6th and 31st", "31,5,6 *", "", "2026-01-07", "2026-03-05",
			[]string{"2026-01-31", "2026-02-05", "2026-02-06", "2026-03-05"}},
		{"every 5th, 31st and second to last", "31,5,-2 *", "", "2026-01-07", "2026-03-05",
			[]string{"2026-01-30", "2026-01-31", "2026-02-05", "2026-02-27", "2026-03-05"}},
		{"second to last in a leap February", "-2 *", "", "2028-01-31", "2028-02-29",
			[]string{"2028-02-28"}},
		// every day after each interval of days (anchored at the start when no reference is given)
		{"every 30 days", "/30 *", "", "2026-03-01", "2026-06-29",
			[]string{"2026-03-31", "2026-04-30", "2026-05-30", "2026-06-29"}},
		// a set of weekdays every week
		{"every Tuesday", "(3) *", "", "2023-10-22", "2023-11-21",
			[]string{"2023-10-24", "2023-10-31", "2023-11-07", "2023-11-14", "2023-11-21"}},
		{"every Sunday, Monday and Saturday", "(1,2,7) *", "", "2023-11-19", "2024-01-10", []string{
			"2023-11-20", "2023-11-25", "2023-11-26", "2023-11-27",
			"2023-12-02", "2023-12-03", "2023-12-04", "2023-12-09",
			"2023-12-10", "2023-12-11", "2023-12-16", "2023-12-17",
			"2023-12-18", "2023-12-23", "2023-12-24", "2023-12-25",
			"2023-12-30", "2023-12-31", "2024-01-01", "2024-01-06",
			"2024-01-07", "2024-01-08",
		}},
		// occurrences of some weekdays in each month
		{"every first Tuesday", "(3)[1] *", "", "2023-09-12", "2023-12-03",
			[]string{"2023-10-03", "2023-11-07"}},
		{"every last Tuesday", "(3)[-1] *", "", "2023-09-12", "2023-12-03",
			[]string{"2023-09-26", "2023-10-31", "2023-11-28"}},
		{"every second and last Tuesdays", "(3)[-1,2] *", "", "2023-09-12", "2023-12-12", []string{
			"2023-09-26", "2023-10-10", "2023-10-31", "2023-11-14", "2023-11-28", "2023-12-12"}},
		{"every first and last Sundays and Saturdays", "(1,7)[1,-1] *", "", "2023-09-12", "2023-12-12", []string{
			"2023-09-24", "2023-09-30", "2023-10-01", "2023-10-07", "2023-10-28", "2023-10-29",
			"2023-11-04", "2023-11-05", "2023-11-25", "2023-11-26", "2023-12-02", "2023-12-03"}},
		// a set of dates for a list of months
		{"every first day of March", "1 3", "", "2022-03-03", "2024-04-03",
			[]string{"2023-03-01", "2024-03-01"}},
		{"every first day of March and April", "1 3,4", "", "2022-03-03", "2024-04-03", []string{
			"2022-04-01", "2023-03-01", "2023-04-01", "2024-03-01", "2024-04-01"}},
		{"every first and third day of March", "1,3 3", "", "2022-03-02", "2024-04-03", []string{
			"2022-03-03", "2023-03-01", "2023-03-03", "2024-03-01", "2024-03-03"}},
		{"every first and last day of March", "1,-1 3", "", "2022-03-02", "2024-04-03", []string{
			"2022-03-31", "2023-03-01", "2023-03-31", "2024-03-01", "2024-03-31"}},
		{"every first and last day of March and October", "1,-1 3,10", "", "2022-04-01", "2024-04-01", []string{
			"2022-10-01", "2022-10-31", "2023-03-01", "2023-03-31",
			"2023-10-01", "2023-10-31", "2024-03-01", "2024-03-31"}},
		// a set of weekdays for a list of months
		{"every Monday of July", "(2) 7", "", "2022-07-10", "2023-07-11", []string{
			"2022-07-11", "2022-07-18", "2022-07-25", "2023-07-03", "2023-07-10"}},
		{"every Monday of March and July", "(2) 3,7", "", "2022-07-10", "2023-07-11", []string{
			"2022-07-11", "2022-07-18", "2022-07-25", "2023-03-06", "2023-03-13", "2023-03-20",
			"2023-03-27", "2023-07-03", "2023-07-10"}},
		{"every Sunday and Wednesday of July", "(1,4) 7", "", "2022-07-10", "2023-07-11", []string{
			"2022-07-13", "2022-07-17", "2022-07-20", "2022-07-24", "2022-07-27", "2022-07-31",
			"2023-07-02", "2023-07-05", "2023-07-09"}},
		{"every Sunday and Wednesday of March and July", "(1,4) 3,7", "", "2022-07-10", "2023-07-11", []string{
			"2022-07-13", "2022-07-17", "2022-07-20", "2022-07-24", "2022-07-27", "2022-07-31",
			"2023-03-01", "2023-03-05", "2023-03-08", "2023-03-12", "2023-03-15", "2023-03-19",
			"2023-03-22", "2023-03-26", "2023-03-29",
			"2023-07-02", "2023-07-05", "2023-07-09"}},
		// occurrences of some weekdays within a list of months
		{"every first Thursday of May", "(5)[1] 5", "", "2022-04-10", "2023-06-11",
			[]string{"2022-05-05", "2023-05-04"}},
		{"every last Sunday of April", "(1)[-1] 4", "", "2022-04-10", "2024-04-20",
			[]string{"2022-04-24", "2023-04-30"}},
		{"every last Sunday of January and April", "(1)[-1] 1,4", "", "2022-04-10", "2024-04-20",
			[]string{"2022-04-24", "2023-01-29", "2023-04-30", "2024-01-28"}},
		{"every first and last Sunday of January and April", "(1)[1,-1] 1,4", "", "2022-04-10", "2024-04-20", []string{
			"2022-04-24", "2023-01-01", "2023-01-29", "2023-04-02", "2023-04-30", "2024-01-07", "2024-01-28", "2024-04-07"}},
		// a set of dates within a month after each interval of months
		{"every second day, every 3 months, referencing 2022-08-02", "2 /3", "2022-08-02", "2022-08-10", "2023-08-01",
			[]string{"2022-11-02", "2023-02-02", "2023-05-02"}},
		{"every second and last day, every 3 months, referencing 2022-08-01", "2,-1 /3", "2022-08-01", "2022-08-10", "2023-08-05", []string{
			"2022-08-31", "2022-11-02", "2022-11-30", "2023-02-02", "2023-02-28", "2023-05-02", "2023-05-31", "2023-08-02"}},
		// the cases that were todo in finances-core, now specified (values checked by hand)
		{"every Sunday of a month every 5 months", "(1) /5", "2026-01-15", "2026-10-31", "2027-04-30", []string{
			"2026-11-01", "2026-11-08", "2026-11-15", "2026-11-22", "2026-11-29",
			"2027-04-04", "2027-04-11", "2027-04-18", "2027-04-25"}},
		{"the first Thursday of the month every 5 months", "(5)[1] /5", "2026-01-15", "2026-10-31", "2027-04-30",
			[]string{"2026-11-05", "2027-04-01"}},
		{"the last Sunday of the month every 4 months", "(1)[-1] /4", "2026-01-15", "2026-04-30", "2027-01-31",
			[]string{"2026-05-31", "2026-09-27", "2027-01-31"}},
		{"the first and last Sunday of the month every 4 months", "(1)[1,-1] /4", "2026-01-15", "2026-04-30", "2027-01-31", []string{
			"2026-05-03", "2026-05-31", "2026-09-06", "2026-09-27", "2027-01-03", "2027-01-31"}},
		// duplicates
		{"30th and 31st described several ways", "31,30,30,-1,-2 *", "", "2026-01-01", "2026-02-01",
			[]string{"2026-01-30", "2026-01-31"}},
		// nonexistent days are skipped, never moved
		{"31st skips short months", "31 *", "", "2026-03-31", "2026-08-31",
			[]string{"2026-05-31", "2026-07-31", "2026-08-31"}},
		// beyond the catalog
		{"29 February across leap and common years", "29 2", "", "2027-12-31", "2032-12-31",
			[]string{"2028-02-29", "2032-02-29"}},
		{"last day of every month", "-1 *", "", "2026-10-31", "2027-03-31",
			[]string{"2026-11-30", "2026-12-31", "2027-01-31", "2027-02-28", "2027-03-31"}},
		{"last Friday in a month with five Fridays", "(6)[-1] 1", "", "2026-12-31", "2027-01-31",
			[]string{"2027-01-29"}},
		{"fourth Friday in a month with five Fridays", "(6)[4] 1", "", "2026-12-31", "2027-01-31",
			[]string{"2027-01-22"}},
		{"fourth Friday of a four-Friday month", "(6)[4] 2", "", "2027-01-31", "2027-02-28",
			[]string{"2027-02-26"}},
		{"every 2 months anchored in the future", "5 /2", "2027-03-05", "2026-12-31", "2027-12-31", []string{
			"2027-01-05", "2027-03-05", "2027-05-05", "2027-07-05", "2027-09-05", "2027-11-05"}},
		{"every 10 days anchored in the future", "/10 *", "2026-03-20", "2026-02-28", "2026-03-31",
			[]string{"2026-03-10", "2026-03-20", "2026-03-30"}},
		{"every 10 days anchored in the past includes later hits only", "/10 *", "2026-03-01", "2026-03-11", "2026-03-31",
			[]string{"2026-03-21", "2026-03-31"}},
		{"empty period", "5 *", "", "2026-03-05", "2026-03-05", nil},
		{"through before after", "5 *", "", "2026-03-05", "2026-01-01", nil},
	}
	for _, c := range tests {
		t.Run(c.name, func(t *testing.T) {
			got, err := mustRule(t, c.rule, c.anchor).Between(c.after, c.through)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, c.want) {
				t.Fatalf("got  %v\nwant %v", got, c.want)
			}
		})
	}
}

func TestBetweenCounts(t *testing.T) {
	tests := []struct {
		name        string
		rule        string
		after       string
		through     string
		wantCount   int
		first, last string
	}{
		{"every day for 30 days", "* *", "2026-03-01", "2026-03-31", 30, "2026-03-02", "2026-03-31"},
		{"every 5th over a year", "5 *", "2026-03-10", "2027-03-10", 12, "2026-04-05", "2027-03-05"},
		{"every day of February over two years", "* 2", "2020-02-12", "2022-02-12", 57, "2020-02-13", "2022-02-12"},
		{"every day of February and April", "* 2,4", "2020-02-12", "2021-05-02", 105, "2020-02-13", "2021-04-30"},
	}
	for _, c := range tests {
		t.Run(c.name, func(t *testing.T) {
			got, err := mustRule(t, c.rule, "").Between(c.after, c.through)
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != c.wantCount || got[0] != c.first || got[len(got)-1] != c.last {
				t.Fatalf("count=%d first=%s last=%s", len(got), got[0], got[len(got)-1])
			}
		})
	}
}

func TestEveryDayOfAMonthEveryThreeMonths(t *testing.T) {
	// Was "todo" in finances-core: every day of the grid months Feb, May, Aug, Nov. The reference
	// month counts as part of the grid; the period starts after the end of February.
	r := mustRule(t, "* /3", "2026-02-01")
	got, err := r.Between("2026-02-28", "2026-11-05")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 31+31+5 || got[0] != "2026-05-01" || got[len(got)-1] != "2026-11-05" {
		t.Fatalf("count=%d first=%s last=%s", len(got), got[0], got[len(got)-1])
	}
}

func TestEndConditions(t *testing.T) {
	tests := []struct {
		name  string
		rule  schedule.Rule
		after string
		thru  string
		want  []string
	}{
		{"until a date, inclusive",
			withEnd(mustRule(t, "5 *", ""), "2026-01-01", "2026-04-05", 0),
			"2025-12-31", "2027-12-31", []string{"2026-01-05", "2026-02-05", "2026-03-05", "2026-04-05"}},
		{"after N occurrences across a year change",
			withEnd(mustRule(t, "-1 *", ""), "2026-11-01", "", 4),
			"2026-01-01", "2027-12-31", []string{"2026-11-30", "2026-12-31", "2027-01-31", "2027-02-28"}},
		{"N counts from the start, not from the period",
			withEnd(mustRule(t, "-1 *", ""), "2026-11-01", "", 4),
			"2026-12-31", "2027-12-31", []string{"2027-01-31", "2027-02-28"}},
		{"N already reached before the period",
			withEnd(mustRule(t, "-1 *", ""), "2026-11-01", "", 2),
			"2027-03-01", "2027-12-31", nil},
		{"start is inclusive",
			withEnd(mustRule(t, "5 *", ""), "2026-03-05", "", 0),
			"2026-01-01", "2026-05-31", []string{"2026-03-05", "2026-04-05", "2026-05-05"}},
		{"N with an until before the Nth",
			withEnd(mustRule(t, "5 *", ""), "2026-01-01", "2026-02-28", 10),
			"2025-12-31", "2027-12-31", []string{"2026-01-05", "2026-02-05"}},
	}
	for _, c := range tests {
		t.Run(c.name, func(t *testing.T) {
			got, err := c.rule.Between(c.after, c.thru)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, c.want) {
				t.Fatalf("got  %v\nwant %v", got, c.want)
			}
		})
	}
}

func withEnd(r schedule.Rule, start, until string, count int) schedule.Rule {
	r.Start, r.Until, r.Count = start, until, count
	return r
}

func TestNext(t *testing.T) {
	r := mustRule(t, "5 *", "")
	got, ok, err := r.Next("2026-03-05")
	if err != nil || !ok || got != "2026-04-05" {
		t.Fatalf("got %q %v %v", got, ok, err)
	}
	// Skips impossible days without looking beyond what the rule allows.
	got, ok, err = mustRule(t, "29 2", "").Next("2026-03-01")
	if err != nil || !ok || got != "2028-02-29" {
		t.Fatalf("got %q %v %v", got, ok, err)
	}
	// A finished rule has no next date.
	done := withEnd(mustRule(t, "5 *", ""), "2026-01-01", "2026-02-28", 0)
	if _, ok, err := done.Next("2026-02-05"); err != nil || ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	// A rule that can never fire (31 of February-only) has no next date either.
	if _, ok, err := mustRule(t, "30 2", "").Next("2026-01-01"); err != nil || ok {
		t.Fatalf("30 February: ok=%v err=%v", ok, err)
	}
}

func TestBetweenIsFastForADecadeOfDays(t *testing.T) {
	r := mustRule(t, "* *", "")
	start := time.Now()
	got, err := r.Between("2026-01-01", "2038-01-01")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 4383 {
		t.Fatalf("got %d dates", len(got))
	}
	if d := time.Since(start); d > 50*time.Millisecond {
		t.Fatalf("12 years of daily dates took %v", d)
	}
}

func TestBetweenRefusesBadDates(t *testing.T) {
	r := mustRule(t, "5 *", "")
	if _, err := r.Between("26/03/2026", "2026-04-01"); err == nil {
		t.Fatal("expected an error for a malformed date")
	}
	if _, err := r.Between("2026-03-01", ""); err == nil {
		t.Fatal("expected an error for an empty date")
	}
}
