package schedule_test

import (
	"fmt"
	"testing"

	"financeplus/internal/schedule"
)

func seriesMonthly(payee int64, kind string, day int, amounts []int64, startMonth string) []schedule.Txn {
	out := make([]schedule.Txn, len(amounts))
	y, m := 0, 0
	fmt.Sscanf(startMonth, "%d-%d", &y, &m)
	for i, a := range amounts {
		mm, yy := (m-1+i)%12+1, y+(m-1+i)/12
		out[i] = schedule.Txn{
			ID: int64(payee*100) + int64(i), Date: fmt.Sprintf("%04d-%02d-%02d", yy, mm, day), Amount: a,
			PayeeID: payee, Kind: kind, FromID: 1, ToID: 9,
		}
	}
	return out
}

func find(t *testing.T, got []schedule.Suggestion, payee int64) schedule.Suggestion {
	t.Helper()
	for _, s := range got {
		if s.PayeeID == payee {
			return s
		}
	}
	t.Fatalf("no suggestion for payee %d in %+v", payee, got)
	return schedule.Suggestion{}
}

func TestStableMonthlySubscription(t *testing.T) {
	txns := seriesMonthly(1, "expense", 12, []int64{3990, 3990, 3990, 3990}, "2026-01")
	got := schedule.Detect(txns, schedule.DetectOptions{Today: "2026-04-20"})
	if len(got) != 1 {
		t.Fatalf("%+v", got)
	}
	s := got[0]
	if s.Rule.String() != "12 *" || s.AmountState != "fixed" || s.Amount != 3990 || s.Interval != "monthly" || s.Next != "2026-05-12" {
		t.Fatalf("%+v", s)
	}
	if len(s.TransactionIDs) != 4 || s.Confidence == "" || s.Kind != "expense" || s.FromID != 1 || s.ToID != 9 {
		t.Fatalf("%+v", s)
	}
	if s.Key == "" {
		t.Fatal("a suggestion needs a key to be dismissed by")
	}
}

func TestVariableBillIsSuggestedAsEstimated(t *testing.T) {
	txns := seriesMonthly(2, "expense", 10, []int64{9870, 11230, 8450, 10110, 12090}, "2026-01")
	s := find(t, schedule.Detect(txns, schedule.DetectOptions{Today: "2026-06-12"}), 2)
	if s.AmountState != "estimated" || s.Amount != (9870+11230+8450+10110+12090)/5 {
		t.Fatalf("%+v", s)
	}
}

func TestSalaryOnVaryingBusinessDays(t *testing.T) {
	// The 5th, moved to the next business day when it falls on a weekend: 5, 6 (Sun 5), 5, 7 (Sat 5).
	txns := []schedule.Txn{
		{ID: 1, Date: "2026-01-05", Amount: 500000, PayeeID: 3, Kind: "income", FromID: 7, ToID: 1},
		{ID: 2, Date: "2026-02-06", Amount: 500000, PayeeID: 3, Kind: "income", FromID: 7, ToID: 1},
		{ID: 3, Date: "2026-03-05", Amount: 500000, PayeeID: 3, Kind: "income", FromID: 7, ToID: 1},
		{ID: 4, Date: "2026-04-06", Amount: 500000, PayeeID: 3, Kind: "income", FromID: 7, ToID: 1},
	}
	s := find(t, schedule.Detect(txns, schedule.DetectOptions{Today: "2026-04-20"}), 3)
	if s.Rule.String() != "5 *" || s.Adjust != "next" || s.Kind != "income" || s.AmountState != "fixed" {
		t.Fatalf("%+v", s)
	}
}

func TestWeeklyAndYearly(t *testing.T) {
	weekly := []schedule.Txn{
		{ID: 1, Date: "2026-03-03", Amount: 20000, PayeeID: 4, Kind: "expense", FromID: 1, ToID: 9},
		{ID: 2, Date: "2026-03-10", Amount: 20000, PayeeID: 4, Kind: "expense", FromID: 1, ToID: 9},
		{ID: 3, Date: "2026-03-17", Amount: 20000, PayeeID: 4, Kind: "expense", FromID: 1, ToID: 9},
		{ID: 4, Date: "2026-03-24", Amount: 20000, PayeeID: 4, Kind: "expense", FromID: 1, ToID: 9},
	}
	s := find(t, schedule.Detect(weekly, schedule.DetectOptions{Today: "2026-03-28"}), 4)
	if s.Interval != "weekly" || s.Rule.String() != "(3) *" || s.Next != "2026-03-31" {
		t.Fatalf("weekly: %+v", s)
	}
	yearly := []schedule.Txn{
		{ID: 1, Date: "2023-08-14", Amount: 45000, PayeeID: 5, Kind: "expense", FromID: 1, ToID: 9},
		{ID: 2, Date: "2024-08-15", Amount: 45000, PayeeID: 5, Kind: "expense", FromID: 1, ToID: 9},
		{ID: 3, Date: "2025-08-13", Amount: 45000, PayeeID: 5, Kind: "expense", FromID: 1, ToID: 9},
	}
	y := find(t, schedule.Detect(yearly, schedule.DetectOptions{Today: "2026-03-01"}), 5)
	if y.Interval != "yearly" || y.Rule.Month.Months[0] != 8 || y.Next != "2026-08-14" {
		t.Fatalf("yearly: %+v", y)
	}
}

func TestErraticPurchasesAreNotSuggested(t *testing.T) {
	txns := []schedule.Txn{
		{ID: 1, Date: "2026-01-03", Amount: 4500, PayeeID: 6, Kind: "expense", FromID: 1, ToID: 9},
		{ID: 2, Date: "2026-01-19", Amount: 1890, PayeeID: 6, Kind: "expense", FromID: 1, ToID: 9},
		{ID: 3, Date: "2026-03-02", Amount: 7200, PayeeID: 6, Kind: "expense", FromID: 1, ToID: 9},
		{ID: 4, Date: "2026-03-05", Amount: 3100, PayeeID: 6, Kind: "expense", FromID: 1, ToID: 9},
	}
	if got := schedule.Detect(txns, schedule.DetectOptions{Today: "2026-04-01"}); len(got) != 0 {
		t.Fatalf("%+v", got)
	}
}

func TestTwoChargesPerMonthAreNotAMonthlySeries(t *testing.T) {
	var txns []schedule.Txn
	for i, d := range []string{"2026-01-05", "2026-01-20", "2026-02-05", "2026-02-20", "2026-03-05", "2026-03-20"} {
		txns = append(txns, schedule.Txn{ID: int64(i + 1), Date: d, Amount: 5000, PayeeID: 7, Kind: "expense", FromID: 1, ToID: 9})
	}
	if got := schedule.Detect(txns, schedule.DetectOptions{Today: "2026-04-01"}); len(got) != 0 {
		t.Fatalf("%+v", got)
	}
}

func TestASeriesThatEndedIsNotSuggested(t *testing.T) {
	txns := seriesMonthly(8, "expense", 12, []int64{3990, 3990, 3990}, "2025-01")
	if got := schedule.Detect(txns, schedule.DetectOptions{Today: "2026-04-20"}); len(got) != 0 {
		t.Fatalf("an ended series came back: %+v", got)
	}
}

func TestNeedsThreeOccurrences(t *testing.T) {
	txns := seriesMonthly(9, "expense", 12, []int64{3990, 3990}, "2026-01")
	if got := schedule.Detect(txns, schedule.DetectOptions{Today: "2026-03-20"}); len(got) != 0 {
		t.Fatalf("%+v", got)
	}
}

func TestCoveredAndDismissedAreLeftOut(t *testing.T) {
	txns := append(seriesMonthly(1, "expense", 12, []int64{3990, 3990, 3990, 3990}, "2026-01"),
		seriesMonthly(2, "expense", 10, []int64{1000, 1000, 1000}, "2026-02")...)
	opts := schedule.DetectOptions{Today: "2026-04-20", Covered: []schedule.Covered{{PayeeID: 1, Kind: "expense"}}}
	got := schedule.Detect(txns, opts)
	if len(got) != 1 || got[0].PayeeID != 2 {
		t.Fatalf("covered: %+v", got)
	}
	opts = schedule.DetectOptions{Today: "2026-04-20", Dismissed: map[string]bool{got[0].Key: true}}
	got = schedule.Detect(txns, opts)
	if len(got) != 1 || got[0].PayeeID != 1 {
		t.Fatalf("dismissed: %+v", got)
	}
}

func TestGroupsByDescriptionWhenThereIsNoPayee(t *testing.T) {
	var txns []schedule.Txn
	for i, d := range []string{"2026-01-08", "2026-02-08", "2026-03-08"} {
		txns = append(txns, schedule.Txn{ID: int64(i + 1), Date: d, Amount: 2990, Description: "Assinatura Exemplo", Kind: "expense", FromID: 1, ToID: 9})
	}
	got := schedule.Detect(txns, schedule.DetectOptions{Today: "2026-03-20"})
	if len(got) != 1 || got[0].Description != "Assinatura Exemplo" || got[0].PayeeID != 0 {
		t.Fatalf("%+v", got)
	}
	// Different directions never mix.
	mixed := append([]schedule.Txn{}, txns...)
	mixed[1].Kind = "income"
	if got := schedule.Detect(mixed, schedule.DetectOptions{Today: "2026-03-20"}); len(got) != 0 {
		t.Fatalf("mixed: %+v", got)
	}
}

func TestMonthEndDayBecomesTheLastDay(t *testing.T) {
	txns := []schedule.Txn{
		{ID: 1, Date: "2026-01-31", Amount: 100000, PayeeID: 10, Kind: "income", FromID: 7, ToID: 1},
		{ID: 2, Date: "2026-02-28", Amount: 100000, PayeeID: 10, Kind: "income", FromID: 7, ToID: 1},
		{ID: 3, Date: "2026-03-31", Amount: 100000, PayeeID: 10, Kind: "income", FromID: 7, ToID: 1},
	}
	s := find(t, schedule.Detect(txns, schedule.DetectOptions{Today: "2026-04-10"}), 10)
	if s.Rule.String() != "-1 *" || s.Next != "2026-04-30" {
		t.Fatalf("%+v", s)
	}
}

func TestSuggestedRuleReproducesTheSeries(t *testing.T) {
	txns := seriesMonthly(1, "expense", 12, []int64{3990, 3990, 3990, 3990}, "2026-01")
	s := schedule.Detect(txns, schedule.DetectOptions{Today: "2026-04-20"})[0]
	dates, err := s.Rule.Between("2026-01-01", "2026-04-30")
	if err != nil || len(dates) != 4 || dates[0] != "2026-01-12" || dates[3] != "2026-04-12" {
		t.Fatalf("%v %v", dates, err)
	}
}
