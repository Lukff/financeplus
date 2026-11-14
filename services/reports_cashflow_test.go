package services

import (
	"context"
	"testing"
	"time"

	"financeplus/internal/ledgers"
	"financeplus/internal/schedule"
)

func TestReportServiceCashFlowProjectsLowestPoint(t *testing.T) {
	ctx := context.Background()
	session := ledgers.NewSession(ledgers.NewManager(t.TempDir()))
	t.Cleanup(func() { session.Close() })
	reports := NewReportService(session)
	reports.now = func() time.Time { return time.Date(2026, 4, 5, 9, 0, 0, 0, time.UTC) }
	if _, err := reports.CashFlow(ReportFilter{}, 3, nil); ToPayload(err).Code != "no_ledger_open" {
		t.Fatalf("without a ledger: %v", err)
	}
	entry, err := session.Manager().Create(ctx, "Ana")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := session.Open(ctx, entry.ID, ""); err != nil {
		t.Fatal(err)
	}
	bank, err := NewAccountService(session).Create(NewAccountInput{
		Name: "Banco", Kind: "checking", GroupName: "Bancos",
		OpeningBalance: 100000, OpeningDate: "2026-04-01", OpeningAccountName: "Saldos iniciais",
	})
	if err != nil {
		t.Fatal(err)
	}
	schedules := NewScheduleService(session)
	schedules.now = reports.now
	rule, err := schedule.ParseRule("20 *")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := schedules.Create(ScheduleInput{Name: "Aluguel", Kind: "expense", FromID: bank, AmountState: "fixed", Amount: 150000, Rule: rule, Adjust: "none"}); err != nil {
		t.Fatal(err)
	}

	got, err := reports.CashFlow(ReportFilter{}, 3, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got.Today != "2026-04-05" || got.StartBalance != 100000 {
		t.Fatalf("today %s, start %d", got.Today, got.StartBalance)
	}
	if len(got.Points) < 2 || got.Points[0].Kind != "start" || got.Points[0].Balance != 100000 {
		t.Fatalf("points = %+v", got.Points)
	}
	if got.FirstNegativeDate != "2026-04-20" {
		t.Errorf("first negative = %q", got.FirstNegativeDate)
	}
	if got.Lowest.Date != "2026-06-20" || got.Lowest.Balance != 100000-3*150000 {
		t.Errorf("lowest = %+v", got.Lowest)
	}
	found := false
	for _, p := range got.Points {
		found = found || (p.Date == got.Lowest.Date && p.Balance == got.Lowest.Balance)
	}
	if !found {
		t.Errorf("no point of %+v sits at the lowest %+v", got.Points, got.Lowest)
	}
}
