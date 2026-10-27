package services

import (
	"context"
	"testing"
	"time"

	"financeplus/internal/ledgers"
	"financeplus/internal/schedule"
)

func TestScheduleServiceEndToEnd(t *testing.T) {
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
	accounts, svc := NewAccountService(session), NewScheduleService(session)
	svc.now = func() time.Time { return time.Date(2026, 4, 5, 9, 0, 0, 0, time.UTC) }
	bank, _ := accounts.Create(NewAccountInput{Name: "Banco", Kind: "checking", GroupName: "Bancos"})

	rule, err := schedule.ParseRule("5 *")
	if err != nil {
		t.Fatal(err)
	}
	in := ScheduleInput{
		Name: "Aluguel", Kind: "expense", FromID: bank, AmountState: "fixed", Amount: 150000, Rule: rule, Adjust: "next",
		PayeeName: "Imobiliária Exemplo",
	}
	dates, err := svc.Preview(in.Rule, in.Adjust, 3)
	if err != nil || len(dates) != 3 || dates[0].Nominal != "2026-04-05" || dates[0].Date != "2026-04-06" || !dates[0].Adjusted || dates[1].Adjusted {
		t.Fatalf("preview: %+v %v", dates, err)
	}
	id, err := svc.Create(in)
	if err != nil {
		t.Fatal(err)
	}
	list, err := svc.List()
	if err != nil || len(list) != 1 || list[0].ID != id || list[0].NextDate != "2026-04-06" || list[0].PayeeName != "Imobiliária Exemplo" || list[0].Rule.String() != "5 *" {
		t.Fatalf("list: %+v %v", list, err)
	}

	due, err := svc.Due(30)
	if err != nil || len(due) != 2 || due[0].Date != "2026-04-06" || due[0].Overdue || due[0].Amount != 150000 {
		t.Fatalf("due: %+v %v", due, err)
	}
	if err := svc.Realize(RealizeInput{TransactionID: due[0].TransactionID, Date: "2026-04-06", Amount: 151000}); err != nil {
		t.Fatal(err)
	}
	if err := svc.Skip(due[1].TransactionID); err != nil {
		t.Fatal(err)
	}
	if err := svc.Skip(due[1].TransactionID); ToPayload(err).Code != "forecast_not_found" {
		t.Fatalf("skip twice: %v", err)
	}

	in.Amount = 160000
	if err := svc.Update(id, in, "next"); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetPaused(id, true); err != nil {
		t.Fatal(err)
	}
	got, _ := svc.Get(id)
	if !got.Paused || got.NextDate != "" || got.Estimate != 151000 {
		t.Fatalf("paused: %+v", got)
	}
	if n, err := svc.TopUp(); err != nil || n != 0 {
		t.Fatalf("top-up while paused: %d %v", n, err)
	}
	if err := svc.Delete(id); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Get(id); ToPayload(err).Code != "schedule_not_found" {
		t.Fatalf("after delete: %v", err)
	}
	bad := in
	bad.Name = ""
	if _, err := svc.Create(bad); ToPayload(err).Code != "schedule_name_invalid" {
		t.Fatalf("empty name: %v", err)
	}
}
