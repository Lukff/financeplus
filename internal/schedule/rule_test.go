package schedule_test

import (
	"errors"
	"reflect"
	"testing"

	"financeplus/internal/errs"
	"financeplus/internal/schedule"
)

func TestParseRuleRoundTrip(t *testing.T) {
	for _, text := range []string{
		"* *", "5 *", "31,5,6 *", "31,5,-2 *", "/30 *", "(3) *", "(1,2,7) *", "(3)[1] *", "(3)[-1,2] *",
		"(1,7)[1,-1] *", "* 2", "* 2,4", "1,-1 3,10", "(2) 3,7", "(5)[1] 5", "2 /3", "2,-1 /3", "(1) /5",
		"(1)[1,-1] /4", "* /3",
	} {
		r, err := schedule.ParseRule(text)
		if err != nil {
			t.Fatalf("%q: %v", text, err)
		}
		if got := r.String(); got != text {
			t.Errorf("String() = %q, want %q", got, text)
		}
		again, err := schedule.ParseRule(r.String())
		if err != nil || !reflect.DeepEqual(r, again) {
			t.Errorf("%q does not round-trip: %v", text, err)
		}
	}
}

func TestParseRuleExtraSpaces(t *testing.T) {
	r, err := schedule.ParseRule("  5   2,4 ")
	if err != nil || r.String() != "5 2,4" {
		t.Fatalf("got %q, %v", r.String(), err)
	}
}

func TestParseRuleInvalid(t *testing.T) {
	tests := []struct {
		text  string
		code  string
		field string
	}{
		{"", "rule_invalid", "day"},
		{"x *", "rule_invalid", "day"},
		{"0 *", "rule_invalid", "day"},
		{"32 *", "rule_invalid", "day"},
		{"-32 *", "rule_invalid", "day"},
		{"5,0 *", "rule_invalid", "day"},
		{"/0 *", "rule_invalid", "day"},
		{"(0) *", "rule_invalid", "day"},
		{"(8) *", "rule_invalid", "day"},
		{"(3)[0] *", "rule_invalid", "day"},
		{"(3)[5] *", "rule_invalid", "day"},
		{"(3)[-5] *", "rule_invalid", "day"},
		{"(3)[] *", "rule_invalid", "day"},
		{"5", "rule_invalid", "month"},
		{"5 0", "rule_invalid", "month"},
		{"5 13", "rule_invalid", "month"},
		{"5 2,13", "rule_invalid", "month"},
		{"5 /0", "rule_invalid", "month"},
		{"5 x", "rule_invalid", "month"},
		{"5 * *", "rule_invalid", "format"},
		{"/30 2", "rule_unsupported_combination", ""},
		{"/30 2,4", "rule_unsupported_combination", ""},
		{"/30 /3", "rule_unsupported_combination", ""},
	}
	for _, c := range tests {
		_, err := schedule.ParseRule(c.text)
		var e *errs.Error
		if !errors.As(err, &e) || e.Code != c.code {
			t.Errorf("%q: got %v, want code %s", c.text, err, c.code)
			continue
		}
		if c.field != "" && e.Params["field"] != c.field {
			t.Errorf("%q: field = %v, want %s", c.text, e.Params["field"], c.field)
		}
	}
}

func TestRuleJSONRoundTrip(t *testing.T) {
	r := mustRule(t, "(3)[-1,2] 1,4", "")
	r.Start, r.Until, r.Count = "2026-01-01", "2030-12-31", 0
	data, err := r.JSON()
	if err != nil {
		t.Fatal(err)
	}
	back, err := schedule.ParseJSON(data)
	if err != nil || !reflect.DeepEqual(r, back) {
		t.Fatalf("round trip: %v\n%s", err, data)
	}
	// The anchor of an interval part travels with the rule.
	iv := mustRule(t, "2 /3", "2022-08-02")
	data, _ = iv.JSON()
	back, err = schedule.ParseJSON(data)
	if err != nil || !reflect.DeepEqual(iv, back) {
		t.Fatalf("anchor round trip: %v\n%s", err, data)
	}
}

func TestParseJSONValidates(t *testing.T) {
	tests := []struct {
		name string
		json string
		code string
	}{
		{"unknown day kind", `{"day":{"kind":"sometimes"},"month":{"kind":"all"}}`, "rule_invalid"},
		{"missing parts", `{}`, "rule_invalid"},
		{"day out of range", `{"day":{"kind":"list","days":[40]},"month":{"kind":"all"}}`, "rule_invalid"},
		{"month out of range", `{"day":{"kind":"all"},"month":{"kind":"list","months":[13]}}`, "rule_invalid"},
		{"every zero", `{"day":{"kind":"interval","every":0},"month":{"kind":"all"}}`, "rule_invalid"},
		{"interval days with months", `{"day":{"kind":"interval","every":5},"month":{"kind":"list","months":[2]}}`, "rule_unsupported_combination"},
		{"unknown field", `{"day":{"kind":"all"},"month":{"kind":"all"},"cron":"* * *"}`, "rule_invalid"},
		{"bad until", `{"day":{"kind":"all"},"month":{"kind":"all"},"until":"31/12/2026"}`, "rule_invalid"},
		{"count without start", `{"day":{"kind":"all"},"month":{"kind":"all"},"count":3}`, "rule_invalid"},
		{"negative count", `{"day":{"kind":"all"},"month":{"kind":"all"},"start":"2026-01-01","count":-1}`, "rule_invalid"},
		{"until before start", `{"day":{"kind":"all"},"month":{"kind":"all"},"start":"2026-05-01","until":"2026-04-01"}`, "rule_invalid"},
		{"not json", `{`, "rule_invalid"},
	}
	for _, c := range tests {
		t.Run(c.name, func(t *testing.T) {
			_, err := schedule.ParseJSON([]byte(c.json))
			var e *errs.Error
			if !errors.As(err, &e) || e.Code != c.code {
				t.Fatalf("got %v, want %s", err, c.code)
			}
		})
	}
}

func TestBetweenValidatesTheRule(t *testing.T) {
	var zero schedule.Rule
	if _, err := zero.Between("2026-01-01", "2026-02-01"); !errors.Is(err, schedule.ErrRuleInvalid) {
		t.Fatalf("got %v", err)
	}
}
