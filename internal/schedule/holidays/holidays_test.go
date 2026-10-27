package holidays_test

import (
	"reflect"
	"testing"

	"financeplus/internal/schedule/holidays"
)

// Easter Sunday of 2020 to 2035 (the Western date, from the published ecclesiastical tables).
var easters = map[int]string{
	2020: "2020-04-12", 2021: "2021-04-04", 2022: "2022-04-17", 2023: "2023-04-09", 2024: "2024-03-31",
	2025: "2025-04-20", 2026: "2026-04-05", 2027: "2027-03-28", 2028: "2028-04-16", 2029: "2029-04-01",
	2030: "2030-04-21", 2031: "2031-04-13", 2032: "2032-03-28", 2033: "2033-04-17", 2034: "2034-04-09",
	2035: "2035-03-25",
}

func TestEaster(t *testing.T) {
	for year, want := range easters {
		if got := holidays.Easter(year); got != want {
			t.Errorf("Easter(%d) = %s, want %s", year, got, want)
		}
	}
}

func dates(hs []holidays.Holiday) []string {
	out := make([]string, len(hs))
	for i, h := range hs {
		out[i] = h.Date
	}
	return out
}

func TestNationalHolidays2026(t *testing.T) {
	// Without Carnival: fixed dates plus Good Friday and Corpus Christi.
	got := holidays.National(2026, false)
	want := []string{
		"2026-01-01", "2026-04-03", "2026-04-21", "2026-05-01", "2026-06-04", "2026-09-07",
		"2026-10-12", "2026-11-02", "2026-11-15", "2026-11-20", "2026-12-25",
	}
	if !reflect.DeepEqual(dates(got), want) {
		t.Fatalf("got  %v\nwant %v", dates(got), want)
	}
	// With Carnival Monday and Tuesday (Easter - 48 and - 47 days).
	got = holidays.National(2026, true)
	want = []string{
		"2026-01-01", "2026-02-16", "2026-02-17", "2026-04-03", "2026-04-21", "2026-05-01", "2026-06-04", "2026-09-07",
		"2026-10-12", "2026-11-02", "2026-11-15", "2026-11-20", "2026-12-25",
	}
	if !reflect.DeepEqual(dates(got), want) {
		t.Fatalf("with carnival:\ngot  %v\nwant %v", dates(got), want)
	}
}

func TestEachEasterBasedHoliday(t *testing.T) {
	// 2024: Easter is March 31st.
	byName := map[string]string{}
	for _, h := range holidays.National(2024, true) {
		byName[h.Key] = h.Date
	}
	for key, want := range map[string]string{
		"carnival_monday": "2024-02-12", "carnival_tuesday": "2024-02-13", "good_friday": "2024-03-29", "corpus_christi": "2024-05-30",
		"new_year": "2024-01-01", "tiradentes": "2024-04-21", "labor_day": "2024-05-01", "independence": "2024-09-07",
		"our_lady": "2024-10-12", "all_souls": "2024-11-02", "republic": "2024-11-15", "black_awareness": "2024-11-20", "christmas": "2024-12-25",
	} {
		if byName[key] != want {
			t.Errorf("%s = %q, want %s", key, byName[key], want)
		}
	}
}

func TestBlackAwarenessIsNationalFrom2024(t *testing.T) {
	has := func(year int) bool {
		for _, h := range holidays.National(year, false) {
			if h.Key == "black_awareness" {
				return true
			}
		}
		return false
	}
	if has(2023) || !has(2024) || !has(2030) {
		t.Fatal("Consciência Negra must be national from 2024 on only")
	}
}

func TestBusinessDays(t *testing.T) {
	c := holidays.Calendar{}
	for date, want := range map[string]bool{
		"2026-04-03": false, // Good Friday
		"2026-04-04": false, // Saturday
		"2026-04-05": false, // Sunday
		"2026-04-06": true,  // Monday
		"2026-02-16": true,  // Carnival Monday: not a holiday while the setting is off
		"2026-12-25": false,
	} {
		if got := c.IsBusinessDay(date); got != want {
			t.Errorf("IsBusinessDay(%s) = %v, want %v", date, got, want)
		}
	}
	on := holidays.Calendar{Carnival: true}
	if on.IsBusinessDay("2026-02-16") || on.IsBusinessDay("2026-02-17") || !on.IsBusinessDay("2026-02-18") {
		t.Fatal("Carnival Monday and Tuesday are not business days when the setting is on")
	}
}

func TestUserHolidays(t *testing.T) {
	c := holidays.Calendar{User: []holidays.User{
		{Date: "2026-03-19", Name: "São José"},                        // once
		{Date: "2020-07-09", Name: "Revolução de 1932", Yearly: true}, // every year
	}}
	for date, want := range map[string]bool{
		"2026-03-19": false, "2027-03-19": true, // the one-off holds for its year only
		"2026-07-09": false, "2031-07-09": false, "2031-07-10": true, // the yearly one holds every year
	} {
		got := c.IsBusinessDay(date)
		// 2027-03-19 is a Friday, 2031-07-10 a Thursday: weekdays all.
		if got != want {
			t.Errorf("IsBusinessDay(%s) = %v, want %v", date, got, want)
		}
	}
}

func TestAdjust(t *testing.T) {
	c := holidays.Calendar{}
	tests := []struct {
		name    string
		nominal string
		mode    holidays.Mode
		want    string
	}{
		{"a business day is kept", "2026-04-06", holidays.Next, "2026-04-06"},
		{"none keeps the date", "2026-04-04", holidays.None, "2026-04-04"},
		{"Saturday to the next business day", "2026-04-04", holidays.Next, "2026-04-06"},
		{"Saturday to the previous business day", "2026-04-04", holidays.Previous, "2026-04-02"},
		{"Good Friday and the weekend: a chain", "2026-04-03", holidays.Next, "2026-04-06"},
		{"the chain backwards", "2026-04-05", holidays.Previous, "2026-04-02"},
		{"Dec 31 2028 (Sunday) to January", "2028-12-31", holidays.Next, "2029-01-02"}, // Jan 1st is a holiday
		{"Jan 1 2029 backwards across the year", "2029-01-01", holidays.Previous, "2028-12-29"},
	}
	for _, tc := range tests {
		got, err := c.Adjust(tc.nominal, tc.mode)
		if err != nil || got != tc.want {
			t.Errorf("%s: Adjust(%s, %s) = %q, %v; want %s", tc.name, tc.nominal, tc.mode, got, err, tc.want)
		}
	}
	if _, err := c.Adjust("2026-04-04", holidays.Mode("sideways")); err == nil {
		t.Error("an unknown mode must be refused")
	}
	if _, err := c.Adjust("04/04/2026", holidays.Next); err == nil {
		t.Error("a malformed date must be refused")
	}
}

func TestCarnivalSettingAndUserHolidayChange(t *testing.T) {
	c := holidays.Calendar{Carnival: true, User: []holidays.User{{Date: "2026-02-18", Name: "Quarta de Cinzas"}}}
	got, _ := c.Adjust("2026-02-16", holidays.Next)
	if got != "2026-02-19" {
		t.Fatalf("Carnival Monday with the user's Ash Wednesday: %s", got)
	}
}
