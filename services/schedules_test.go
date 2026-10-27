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

func TestScheduleServiceSuggestionsEndToEnd(t *testing.T) {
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
	accounts, entries, svc := NewAccountService(session), NewEntryService(session), NewScheduleService(session)
	svc.now = func() time.Time { return time.Date(2026, 4, 20, 9, 0, 0, 0, time.UTC) }
	bank, _ := accounts.Create(NewAccountInput{Name: "Banco", Kind: "checking", GroupName: "Bancos"})
	for _, d := range []string{"2026-01-12", "2026-02-12", "2026-03-12", "2026-04-12"} {
		if _, err := entries.Create(EntryInput{Kind: "expense", Amount: 3990, FromID: bank, Date: d, Description: "Streaming Exemplo", PayeeName: "Streaming Exemplo"}); err != nil {
			t.Fatal(err)
		}
	}
	found, err := svc.Suggestions()
	if err != nil || len(found) != 1 || found[0].Count != 4 || found[0].PayeeName != "Streaming Exemplo" || found[0].Interval != "monthly" {
		t.Fatalf("%+v %v", found, err)
	}
	if err := svc.Dismiss(found[0].Key, "Streaming Exemplo"); err != nil {
		t.Fatal(err)
	}
	if again, _ := svc.Suggestions(); len(again) != 0 {
		t.Fatalf("dismissed: %+v", again)
	}
	if d, _ := svc.Dismissed(); len(d) != 1 || d[0].Label != "Streaming Exemplo" {
		t.Fatalf("dismissed list: %+v", d)
	}
	if err := svc.Restore(found[0].Key); err != nil {
		t.Fatal(err)
	}
	if err := svc.Restore(found[0].Key); ToPayload(err).Code != "suggestion_not_dismissed" {
		t.Fatalf("restore twice: %v", err)
	}

	f := found[0]
	rule := f.Rule
	rule.Start = f.Next
	res, err := svc.CreateFromSuggestion(ScheduleInput{
		Name: "Streaming", Kind: f.Kind, FromID: f.FromID, ToID: f.ToID, AmountState: f.AmountState, Amount: f.Amount,
		PayeeID: &f.PayeeID, Rule: rule, Adjust: f.Adjust,
	}, f.TransactionIDs)
	if err != nil || res.Linked != 4 || res.ScheduleID == 0 {
		t.Fatalf("create: %+v %v", res, err)
	}
	if again, _ := svc.Suggestions(); len(again) != 0 {
		t.Fatalf("after creating: %+v", again)
	}
}
