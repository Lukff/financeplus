package currency

import (
	"errors"
	"math"
	"testing"
)

func TestKnownAndDecimals(t *testing.T) {
	cases := []struct {
		code     string
		known    bool
		decimals int
	}{
		{"BRL", true, 2},
		{"USD", true, 2},
		{"EUR", true, 2},
		{"JPY", true, 0},
		{"CLP", true, 0},
		{"BHD", true, 3},
		{"brl", false, 0},
		{"XYZ", false, 0},
		{"", false, 0},
	}
	for _, tc := range cases {
		if got := Known(tc.code); got != tc.known {
			t.Errorf("Known(%q) = %v, want %v", tc.code, got, tc.known)
		}
		dec, ok := Decimals(tc.code)
		if ok != tc.known || dec != tc.decimals {
			t.Errorf("Decimals(%q) = (%d, %v), want (%d, %v)", tc.code, dec, ok, tc.decimals, tc.known)
		}
		info, ok := Lookup(tc.code)
		if ok != tc.known || (ok && (info.Code != tc.code || info.Decimals != tc.decimals)) {
			t.Errorf("Lookup(%q) = (%+v, %v)", tc.code, info, ok)
		}
	}
}

func TestNewRatioAndConvert(t *testing.T) {
	r, err := NewRatio(55000, 10000)
	if err != nil {
		t.Fatalf("NewRatio: %v", err)
	}
	if r.Num != 11 || r.Den != 2 {
		t.Fatalf("NewRatio(55000, 10000) = %+v, want {11 2}", r)
	}

	if _, err := NewRatio(0, 1); !errors.Is(err, ErrInvalidRate) {
		t.Errorf("zero num err = %v, want ErrInvalidRate", err)
	}
	if _, err := NewRatio(1, -2); !errors.Is(err, ErrInvalidRate) {
		t.Errorf("neg den err = %v, want ErrInvalidRate", err)
	}

	cases := []struct {
		name    string
		foreign int64
		ratio   Ratio
		want    int64
	}{
		{"zero", 0, Ratio{11, 2}, 0},
		{"exact", 10000, Ratio{11, 2}, 55000},
		{"negative_exact", -10000, Ratio{11, 2}, -55000},
		{"half_away_pos", 1, Ratio{1, 2}, 1},
		{"half_away_neg", -1, Ratio{1, 2}, -1},
		{"round_down_pos", 1, Ratio{1, 3}, 0},
		{"round_up_pos", 2, Ratio{2, 3}, 1},
		// Large MaxAmount (1e15) * large Num without int64 overflow
		{"large_no_overflow", 1_000_000_000_000_000, Ratio{550_000_000_000_000, 1_000_000_000_000_000}, 550_000_000_000_000},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Convert(tc.foreign, tc.ratio)
			if err != nil {
				t.Fatalf("Convert: %v", err)
			}
			if got != tc.want {
				t.Errorf("Convert(%d, %+v) = %d, want %d", tc.foreign, tc.ratio, got, tc.want)
			}
		})
	}

	if _, err := Convert(math.MaxInt64, Ratio{2, 1}); !errors.Is(err, ErrInvalidRate) {
		t.Errorf("overflow err = %v, want ErrInvalidRate", err)
	}
	if _, err := Convert(10, Ratio{0, 1}); !errors.Is(err, ErrInvalidRate) {
		t.Errorf("invalid ratio err = %v, want ErrInvalidRate", err)
	}
}

func TestMinorRatioFromDecimal(t *testing.T) {
	cases := []struct {
		rate, main, foreign string
		want                Ratio
		wantErr             error
	}{
		{"5.50", "BRL", "USD", Ratio{11, 2}, nil},
		{"5,25", "BRL", "USD", Ratio{21, 4}, nil},
		// 1 JPY = 0.036 BRL -> 1 JPY (0 dec) = 3.6 centavos (2 dec) -> 18/5
		{"0.036", "BRL", "JPY", Ratio{18, 5}, nil},
		// 1 BHD = 13.50 BRL -> 1 BHD (1000 fils) = 1350 centavos -> 27/20
		{"13.50", "BRL", "BHD", Ratio{27, 20}, nil},
		// 1 BRL = 27.5 JPY -> 100 centavos = 27.5 JPY -> 11/40
		{"27.5", "JPY", "BRL", Ratio{11, 40}, nil},
		{"0", "BRL", "USD", Ratio{}, ErrInvalidRate},
		{"-5.5", "BRL", "USD", Ratio{}, ErrInvalidRate},
		{"abc", "BRL", "USD", Ratio{}, ErrInvalidRate},
		{"5.5", "XYZ", "USD", Ratio{}, ErrUnknownCurrency},
		{"5.5", "BRL", "XYZ", Ratio{}, ErrUnknownCurrency},
	}
	for _, tc := range cases {
		got, err := MinorRatioFromDecimal(tc.rate, tc.main, tc.foreign)
		if !errors.Is(err, tc.wantErr) {
			t.Errorf("MinorRatioFromDecimal(%q, %s, %s) err = %v, want %v", tc.rate, tc.main, tc.foreign, err, tc.wantErr)
			continue
		}
		if err == nil && got != tc.want {
			t.Errorf("MinorRatioFromDecimal(%q, %s, %s) = %+v, want %+v", tc.rate, tc.main, tc.foreign, got, tc.want)
		}
	}
}

func TestParseMinor(t *testing.T) {
	cases := []struct {
		in       string
		decimals int
		want     int64
		ok       bool
	}{
		{"100.50", 2, 10050, true},
		{"-100,5", 2, -10050, true},
		{"+42", 2, 4200, true},
		{"100.500", 2, 10050, true},
		{"100.505", 2, 0, false},
		// 0-decimal (JPY, CLP)
		{"1500", 0, 1500, true},
		{"1500.00", 0, 1500, true},
		{"1500.5", 0, 0, false},
		{"-250", 0, -250, true},
		// 3-decimal (BHD)
		{"12.345", 3, 12345, true},
		{"12.3", 3, 12300, true},
		{"12.3450", 3, 12345, true},
		{"12.3456", 3, 0, false},
		{"", 2, 0, false},
		{".", 2, 0, false},
		{"9999999999999999999", 2, 0, false},
	}
	for _, tc := range cases {
		got, ok := ParseMinor(tc.in, tc.decimals)
		if ok != tc.ok || got != tc.want {
			t.Errorf("ParseMinor(%q, %d) = (%d, %v), want (%d, %v)", tc.in, tc.decimals, got, ok, tc.want, tc.ok)
		}
	}
}
