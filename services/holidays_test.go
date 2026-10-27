package services

import (
	"context"
	"testing"
	"time"

	"financeplus/internal/ledgers"
)

func TestHolidayServiceEndToEnd(t *testing.T) {
	ctx := context.Background()
	session := ledgers.NewSession(ledgers.NewManager(t.TempDir()))
	t.Cleanup(func() { session.Close() })
	entry, err := session.Manager().Create(ctx, "Ana")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := session.Open(ctx, entry.ID, ""); err != nil {
		t.Fatal(err)
	}
	svc := NewHolidayService(session)
	svc.now = func() time.Time { return time.Date(2026, 4, 5, 9, 0, 0, 0, time.UTC) }

	v, err := svc.Year(0)
	if err != nil || v.Year != 2026 || v.Carnival {
		t.Fatalf("year: %+v %v", v, err)
	}
	var national, optional int
	for _, h := range v.Items {
		if h.National {
			national++
		}
		if h.Optional {
			optional++
		}
	}
	if national != 13 || optional != 2 {
		t.Fatalf("national %d optional %d", national, optional)
	}

	id, err := svc.Create(HolidayInput{Date: "2026-03-19", Name: "  São   José ", Yearly: true})
	if err != nil {
		t.Fatal(err)
	}
	once, err := svc.Create(HolidayInput{Date: "2026-06-24", Name: "Aniversário da cidade"})
	if err != nil {
		t.Fatal(err)
	}
	// The yearly one shows in every year, the one-off in its own only.
	v, _ = svc.Year(2027)
	var yearly, single int
	for _, h := range v.Items {
		if h.ID == id {
			yearly++
			if h.Date != "2027-03-19" || h.Name != "São José" || !h.Yearly {
				t.Fatalf("yearly: %+v", h)
			}
		}
		if h.ID == once {
			single++
		}
	}
	if yearly != 1 || single != 0 {
		t.Fatalf("2027: yearly %d once %d", yearly, single)
	}

	// Duplicates, bad dates and bad names are refused with stable codes.
	for _, c := range []struct {
		in   HolidayInput
		code string
	}{
		{HolidayInput{Date: "2026-03-19", Name: "De novo"}, "holiday_duplicate"},
		{HolidayInput{Date: "2030-03-19", Name: "Coberto pelo anual"}, "holiday_duplicate"},
		{HolidayInput{Date: "2026-06-24", Name: "Outra vez"}, "holiday_duplicate"},
		{HolidayInput{Date: "19/03/2026", Name: "x"}, "holiday_date_invalid"},
		{HolidayInput{Date: "2026-08-01", Name: "   "}, "holiday_name_invalid"},
	} {
		if _, err := svc.Create(c.in); ToPayload(err).Code != c.code {
			t.Errorf("%+v: got %v, want %s", c.in, err, c.code)
		}
	}

	if err := svc.SetCarnival(true); err != nil {
		t.Fatal(err)
	}
	if v, _ = svc.Year(2026); !v.Carnival {
		t.Fatal("the setting did not stick")
	}
	if err := svc.Delete(id); err != nil {
		t.Fatal(err)
	}
	if err := svc.Delete(id); ToPayload(err).Code != "holiday_not_found" {
		t.Fatalf("delete twice: %v", err)
	}
}
