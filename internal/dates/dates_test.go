package dates

import "testing"

func TestValid(t *testing.T) {
	for s, want := range map[string]bool{
		"2026-02-28": true, "2024-02-29": true, "2026-02-29": false, "2026-13-01": false,
		"2026-1-01": false, "": false, "2026-02-28T00:00": false,
	} {
		if got := Valid(s); got != want {
			t.Errorf("Valid(%q) = %v, want %v", s, got, want)
		}
	}
}

func TestAddMonths(t *testing.T) {
	for _, c := range []struct {
		month string
		n     int
		want  string
	}{{"2026-11", 1, "2026-12"}, {"2026-12", 1, "2027-01"}, {"2026-01", -1, "2025-12"}, {"2026-03", -14, "2025-01"}} {
		if got := AddMonths(c.month, c.n); got != c.want {
			t.Errorf("AddMonths(%s, %d) = %s, want %s", c.month, c.n, got, c.want)
		}
	}
}

func TestAddMonthsClamped(t *testing.T) {
	for _, c := range []struct {
		day  string
		n    int
		want string
	}{
		{"2026-01-31", 1, "2026-02-28"}, {"2024-01-31", 1, "2024-02-29"}, {"2026-03-31", -1, "2026-02-28"},
		{"2026-05-15", 12, "2027-05-15"}, {"2026-12-31", 2, "2027-02-28"},
	} {
		if got := AddMonthsClamped(c.day, c.n); got != c.want {
			t.Errorf("AddMonthsClamped(%s, %d) = %s, want %s", c.day, c.n, got, c.want)
		}
	}
}
