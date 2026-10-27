package cards_test

import (
	"errors"
	"testing"

	"financeplus/internal/cards"
	"financeplus/internal/errs"
)

func cal(closing, due int, actual map[string]cards.Actual) cards.Calendar {
	return cards.Calendar{Settings: cards.Settings{ClosingDay: closing, DueDay: due}, Actual: actual}
}

func TestClosingDateClampsToTheMonth(t *testing.T) {
	tests := []struct {
		month string
		day   int
		want  string
	}{
		{"2026-03", 10, "2026-03-10"},
		{"2026-02", 29, "2026-02-28"},
		{"2028-02", 29, "2028-02-29"},
		{"2028-02", 31, "2028-02-29"},
		{"2026-04", 31, "2026-04-30"},
		{"2026-01", 31, "2026-01-31"},
		{"2026-12", 1, "2026-12-01"},
	}
	for _, c := range tests {
		if got := cal(c.day, 5, nil).Closing(c.month); got != c.want {
			t.Errorf("Closing(%s) with day %d = %s, want %s", c.month, c.day, got, c.want)
		}
	}
}

func TestStatementOf(t *testing.T) {
	// Closing day 10: a statement holds (previous closing, closing]; the closing day itself is in
	// the statement that closes that day.
	tests := []struct {
		name    string
		closing int
		date    string
		want    string // the statement's closing month
	}{
		{"before the closing day", 10, "2026-03-05", "2026-03"},
		{"on the closing day", 10, "2026-03-10", "2026-03"},
		{"the day after the closing day", 10, "2026-03-11", "2026-04"},
		{"first day of the month", 10, "2026-03-01", "2026-03"},
		{"last day of the month", 10, "2026-03-31", "2026-04"},
		{"year change", 10, "2026-12-20", "2027-01"},
		{"closing day 31 in February", 31, "2026-02-28", "2026-02"},
		{"closing day 31 in February, next day", 31, "2026-03-01", "2026-03"},
		{"closing day 31 in April", 31, "2026-04-30", "2026-04"},
		{"closing day 29 in a leap February", 29, "2028-02-29", "2028-02"},
		{"closing day 29 in a common February", 29, "2026-02-28", "2026-02"},
		{"closing day 1", 1, "2026-03-01", "2026-03"},
		{"closing day 1, second day", 1, "2026-03-02", "2026-04"},
	}
	for _, c := range tests {
		t.Run(c.name, func(t *testing.T) {
			got, err := cal(c.closing, 17, nil).StatementOf(c.date)
			if err != nil || got != c.want {
				t.Fatalf("StatementOf(%s) = %q, %v; want %s", c.date, got, err, c.want)
			}
		})
	}
}

func TestPeriod(t *testing.T) {
	c := cal(10, 17, nil)
	start, end := c.Period("2026-03")
	if start != "2026-02-11" || end != "2026-03-10" {
		t.Fatalf("period of 2026-03 = %s..%s", start, end)
	}
	// January starts after December's closing of the year before.
	start, end = c.Period("2026-01")
	if start != "2025-12-11" || end != "2026-01-10" {
		t.Fatalf("period of 2026-01 = %s..%s", start, end)
	}
	// Closing day 31: February closes on its last day and March starts the next day.
	c31 := cal(31, 10, nil)
	start, end = c31.Period("2026-03")
	if start != "2026-03-01" || end != "2026-03-31" {
		t.Fatalf("period of 2026-03 (day 31) = %s..%s", start, end)
	}
	start, end = c31.Period("2026-02")
	if start != "2026-02-01" || end != "2026-02-28" {
		t.Fatalf("period of 2026-02 (day 31) = %s..%s", start, end)
	}
}

func TestPeriodsTileWithoutGapsOrOverlaps(t *testing.T) {
	for _, closing := range []int{1, 10, 28, 29, 30, 31} {
		c := cal(closing, 5, nil)
		prevEnd := ""
		for _, m := range []string{"2027-12", "2028-01", "2028-02", "2028-03", "2028-04", "2028-05", "2028-12", "2029-01", "2029-02"} {
			// Consecutive months only, so skip the gap between 2028-05 and 2028-12.
			start, end := c.Period(m)
			if start > end {
				t.Fatalf("closing %d, %s: empty period %s..%s", closing, m, start, end)
			}
			if prevEnd != "" && m != "2028-12" && nextDay(t, prevEnd) != start {
				t.Fatalf("closing %d, %s: starts %s after previous end %s", closing, m, start, prevEnd)
			}
			prevEnd = end
		}
	}
}

func TestDue(t *testing.T) {
	tests := []struct {
		name            string
		closing, due    int
		month           string
		want            string
		wantInNextMonth bool
	}{
		{"due after the closing day, same month", 10, 17, "2026-03", "2026-03-17", false},
		{"due before the closing day, next month", 25, 5, "2026-03", "2026-04-05", true},
		{"due on the closing day goes to next month", 10, 10, "2026-03", "2026-04-10", true},
		{"year change", 25, 5, "2026-12", "2027-01-05", true},
		{"due day 31 in a short month", 10, 31, "2026-04", "2026-04-30", false},
		{"due day 31 after closing day 31 in February", 31, 31, "2026-02", "2026-03-31", true},
		{"due day 30 in February with closing 20", 20, 30, "2026-02", "2026-02-28", false},
	}
	for _, c := range tests {
		t.Run(c.name, func(t *testing.T) {
			if got := cal(c.closing, c.due, nil).Due(c.month); got != c.want {
				t.Fatalf("Due(%s) = %s, want %s", c.month, got, c.want)
			}
		})
	}
}

func TestActualDatesWin(t *testing.T) {
	actual := map[string]cards.Actual{"2026-03": {Closing: "2026-03-12", Due: "2026-03-22"}}
	c := cal(10, 17, actual)
	if got := c.Closing("2026-03"); got != "2026-03-12" {
		t.Fatalf("closing = %s", got)
	}
	if got := c.Due("2026-03"); got != "2026-03-22" {
		t.Fatalf("due = %s", got)
	}
	// The neighbors shift: February's period ends where it did, March's starts the day after it
	// and April's starts after March's actual closing.
	if s, e := c.Period("2026-03"); s != "2026-02-11" || e != "2026-03-12" {
		t.Fatalf("march = %s..%s", s, e)
	}
	if s, e := c.Period("2026-04"); s != "2026-03-13" || e != "2026-04-10" {
		t.Fatalf("april = %s..%s", s, e)
	}
	// 11 and 12 March now belong to the March statement.
	for date, want := range map[string]string{"2026-03-11": "2026-03", "2026-03-12": "2026-03", "2026-03-13": "2026-04"} {
		if got, _ := c.StatementOf(date); got != want {
			t.Errorf("StatementOf(%s) = %s, want %s", date, got, want)
		}
	}
	// An actual due date alone keeps the computed closing.
	only := cal(10, 17, map[string]cards.Actual{"2026-05": {Due: "2026-05-20"}})
	if only.Closing("2026-05") != "2026-05-10" || only.Due("2026-05") != "2026-05-20" {
		t.Fatalf("closing %s due %s", only.Closing("2026-05"), only.Due("2026-05"))
	}
}

func TestAddMonths(t *testing.T) {
	for _, c := range []struct {
		month string
		n     int
		want  string
	}{
		{"2026-03", 1, "2026-04"}, {"2026-12", 1, "2027-01"}, {"2026-01", -1, "2025-12"}, {"2026-03", 12, "2027-03"}, {"2026-03", -15, "2024-12"},
	} {
		if got := cards.AddMonths(c.month, c.n); got != c.want {
			t.Errorf("AddMonths(%s, %d) = %s, want %s", c.month, c.n, got, c.want)
		}
	}
}

func TestSettingsValidate(t *testing.T) {
	for _, c := range []struct {
		closing, due int
		ok           bool
	}{
		{10, 17, true}, {1, 31, true}, {31, 1, true}, {0, 10, false}, {10, 0, false}, {32, 10, false}, {10, 32, false}, {-1, 5, false},
	} {
		err := cards.Settings{ClosingDay: c.closing, DueDay: c.due}.Validate()
		if c.ok != (err == nil) {
			t.Errorf("Validate(%d, %d) = %v", c.closing, c.due, err)
		}
		if err != nil {
			var e *errs.Error
			if !errors.As(err, &e) || e.Code != "card_settings_invalid" {
				t.Errorf("Validate(%d, %d) code = %v", c.closing, c.due, err)
			}
		}
	}
	if !(cards.Settings{}).Missing() || (cards.Settings{ClosingDay: 5, DueDay: 10}).Missing() {
		t.Fatal("Missing")
	}
}

func nextDay(t *testing.T, date string) string {
	t.Helper()
	next, err := cards.AddDays(date, 1)
	if err != nil {
		t.Fatal(err)
	}
	return next
}

// The cycle rules agree with what the Mercado Pago invoice fixtures state (periods and due dates as
// printed on the invoices): the period starts the day after the previous closing, a closing day
// ends its own statement and the due date is the first due day after the closing.
func TestCycleMatchesTheInvoiceFixtures(t *testing.T) {
	for _, c := range []struct {
		name         string
		closing, due int
		month        string
		start, end   string
		dueDate      string
	}{
		{"invoice closing 2026-03-27", 27, 6, "2026-03", "2026-02-28", "2026-03-27", "2026-04-06"},
		{"invoice closing 2027-01-08", 8, 17, "2027-01", "2026-12-09", "2027-01-08", "2027-01-17"},
	} {
		cl := cal(c.closing, c.due, nil)
		start, end := cl.Period(c.month)
		if start != c.start || end != c.end || cl.Due(c.month) != c.dueDate {
			t.Errorf("%s: %s..%s due %s", c.name, start, end, cl.Due(c.month))
		}
		if got, _ := cl.StatementOf(c.end); got != c.month {
			t.Errorf("%s: the closing day is in %s", c.name, got)
		}
	}
}

func TestInstallmentDates(t *testing.T) {
	tests := []struct {
		name         string
		closing, due int
		purchase     string
		n            int
		want         []string
	}{
		{"same day each month", 10, 17, "2026-03-05", 4, []string{"2026-03-05", "2026-04-05", "2026-05-05", "2026-06-05"}},
		{"after the closing day it starts in the next statement", 10, 17, "2026-03-11", 3, []string{"2026-03-11", "2026-04-11", "2026-05-11"}},
		{"year change", 10, 17, "2026-11-20", 4, []string{"2026-11-20", "2026-12-20", "2027-01-20", "2027-02-20"}},
		{"day 31 clamps in short months", 31, 10, "2026-01-31", 4, []string{"2026-01-31", "2026-02-28", "2026-03-31", "2026-04-30"}},
		{"closing 30: a day-31 purchase stays one statement per installment", 30, 10, "2026-03-31", 3, []string{"2026-03-31", "2026-05-01", "2026-05-31"}},
		{"leap February", 29, 5, "2028-01-29", 3, []string{"2028-01-29", "2028-02-29", "2028-03-29"}},
	}
	for _, c := range tests {
		t.Run(c.name, func(t *testing.T) {
			cl := cal(c.closing, c.due, nil)
			got, err := cl.InstallmentDates(c.purchase, c.n)
			if err != nil {
				t.Fatal(err)
			}
			first, _ := cl.StatementOf(c.purchase)
			for i, d := range got {
				// One installment per statement, in order.
				if m, _ := cl.StatementOf(d); m != cards.AddMonths(first, i) {
					t.Errorf("installment %d on %s is in statement %s, want %s", i+1, d, m, cards.AddMonths(first, i))
				}
			}
			if len(got) != len(c.want) {
				t.Fatalf("got %v, want %v", got, c.want)
			}
			for i := range got {
				if got[i] != c.want[i] {
					t.Fatalf("got %v, want %v", got, c.want)
				}
			}
		})
	}
	if _, err := cal(0, 0, nil).InstallmentDates("2026-03-05", 3); !errors.Is(err, cards.ErrCycleMissing) {
		t.Fatalf("without settings: %v", err)
	}
}
