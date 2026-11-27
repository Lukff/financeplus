package reports_test

import (
	"context"
	"path/filepath"
	"testing"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/db"
	"financeplus/internal/reports"
	"financeplus/internal/schedule"
)

func TestNetWorthAndCashFlowMultiCurrency(t *testing.T) {
	ctx := context.Background()
	conn, err := db.CreateWithCurrency(ctx, filepath.Join(t.TempDir(), "mc.db"), "id-mc", "MC", "BRL")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	if _, err := bookkeeping.CreateAccount(ctx, conn, bookkeeping.NewAccount{
		Name: "Itau", Kind: bookkeeping.KindChecking, GroupName: "Bancos",
		OpeningBalance: bookkeeping.Amt(100000), OpeningDate: "2026-01-05",
		OpeningDescription: "Saldo", OpeningAccountName: "Saldos iniciais",
	}); err != nil {
		t.Fatal(err)
	}
	wiseUSD, err := bookkeeping.CreateAccount(ctx, conn, bookkeeping.NewAccount{
		Name: "Wise USD", Kind: bookkeeping.KindChecking, GroupName: "Bancos", Currency: "USD",
		OpeningBalance: bookkeeping.Amt(10000), OpeningMainAmount: bookkeeping.Amt(50000), OpeningDate: "2026-01-10",
		OpeningDescription: "Saldo", OpeningAccountName: "Saldos iniciais",
	})
	if err != nil {
		t.Fatal(err)
	}
	// Rate in Feb: 1 USD = 6.00 BRL.
	if _, err := db.InsertPrice(ctx, conn, "2026-02-15", "USD", 6, 1); err != nil {
		t.Fatal(err)
	}

	nw, err := reports.NetWorth(ctx, conn, reports.Filter{From: "2026-01-01", To: "2026-02-28"}, "2026-02-28")
	if err != nil {
		t.Fatal(err)
	}
	if len(nw.Points) != 2 {
		t.Fatalf("NetWorth points = %+v", nw.Points)
	}
	// Jan: 100000 + 10000*5 = 150000 (entry-derived rate 50000/10000 from opening balance).
	// Feb: 100000 + 10000*6 = 160000.
	if nw.Points[0].Net != 150000 || nw.Points[1].Net != 160000 {
		t.Fatalf("NetWorth nets = %d, %d; want 150000, 160000", nw.Points[0].Net, nw.Points[1].Net)
	}

	// Schedule in USD: $10.00/mo starting 2026-03-10 -> dynamically converted at 6.00 = R$ 60,00.
	if _, err := bookkeeping.CreateSchedule(ctx, conn, bookkeeping.ScheduleInput{
		Name:        "Cloud",
		Kind:        bookkeeping.EntryExpense,
		FromID:      wiseUSD,
		AmountState: bookkeeping.AmountFixed,
		Amount:      1000,
		Rule:        schedule.Rule{Day: schedule.DayPart{Kind: schedule.DaysList, Days: []int{10}}, Month: schedule.MonthPart{Kind: schedule.MonthsAny}, Start: "2026-03-10"},
		Today:       "2026-02-28",
	}); err != nil {
		t.Fatal(err)
	}

	cf, err := reports.CashFlow(ctx, conn, reports.Filter{}, 3, "2026-02-28", reports.CashFlowOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if cf.StartBalance != 160000 {
		t.Fatalf("CashFlow StartBalance = %d, want 160000", cf.StartBalance)
	}
	if len(cf.Events) == 0 || cf.Events[0].Amount != -6000 {
		t.Fatalf("CashFlow Events[0] = %+v, want -6000", cf.Events)
	}
}
