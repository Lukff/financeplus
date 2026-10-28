package businessday

import "testing"

func TestAdjust(t *testing.T) {
	// 2026-04-04 is a Saturday, 04-05 a Sunday, 04-06 a Monday, 04-03 a Friday.
	for _, c := range []struct {
		nominal string
		mode    Mode
		want    string
	}{
		{"2026-04-03", Next, "2026-04-03"},     // a business day stays
		{"2026-04-03", Previous, "2026-04-03"}, // in both modes
		{"2026-04-04", Next, "2026-04-06"},     // Saturday to Monday
		{"2026-04-05", Next, "2026-04-06"},     // Sunday to Monday
		{"2026-04-04", Previous, "2026-04-03"}, // Saturday to Friday
		{"2026-04-05", Previous, "2026-04-03"}, // Sunday to Friday
		{"2026-04-05", None, "2026-04-05"},     // kept as it is
		{"2026-05-01", Next, "2026-05-01"},     // a Friday that is a national holiday: holidays do not count
		{"2026-11-01", Previous, "2026-10-30"}, // across a month end
		{"2026-02-28", Next, "2026-03-02"},     // a Saturday at the end of February
	} {
		got, err := Adjust(c.nominal, c.mode)
		if err != nil || got != c.want {
			t.Errorf("Adjust(%s, %s) = %s, %v; want %s", c.nominal, c.mode, got, err, c.want)
		}
	}
}

func TestAdjustRefusesWhatItDoesNotKnow(t *testing.T) {
	if _, err := Adjust("2026-04-05", Mode("later")); err == nil {
		t.Error("an unknown mode should be refused")
	}
	if _, err := Adjust("05/04/2026", Next); err == nil {
		t.Error("a malformed date should be refused")
	}
	if IsBusinessDay("nope") {
		t.Error("a malformed date is no business day")
	}
}
