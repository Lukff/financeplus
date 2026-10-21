package services

import (
	"context"
	"testing"

	"financeplus/internal/ledgers"
)

func TestReconcileServiceEndToEnd(t *testing.T) {
	ctx := context.Background()
	session := ledgers.NewSession(ledgers.NewManager(t.TempDir()))
	t.Cleanup(func() { session.Close() })
	rec := NewReconcileService(session)

	if _, err := rec.Start(1, "2026-10-31", 0); ToPayload(err).Code != "no_ledger_open" {
		t.Fatalf("without a ledger: %v", err)
	}
	entry, _ := session.Manager().Create(ctx, "Ana")
	if _, err := session.Open(ctx, entry.ID, ""); err != nil {
		t.Fatal(err)
	}
	bank, err := NewAccountService(session).Create(NewAccountInput{
		Name: "Nubank", Kind: "checking", GroupName: "Bancos",
		OpeningBalance: 100000, OpeningDate: "2026-10-01", OpeningAccountName: "Saldos iniciais",
	})
	if err != nil {
		t.Fatal(err)
	}
	tx, err := NewEntryService(session).Create(EntryInput{Kind: "expense", Amount: 2850, FromID: bank, Date: "2026-10-20", Time: "12:30", Description: "Almoço"})
	if err != nil {
		t.Fatal(err)
	}
	reg := NewRegisterService(session)

	if n, err := rec.SetCleared(bank, []int64{tx}, true, false); err != nil || n != 1 {
		t.Fatalf("set cleared: %d %v", n, err)
	}
	page, _ := reg.List(RegisterQuery{AccountID: bank, Limit: 10, Reconcile: "cleared"})
	if page.Total != 1 || page.Entries[0].ReconcileState != "cleared" {
		t.Fatalf("filtered register: %+v", page)
	}

	s, err := rec.Start(bank, "2026-10-31", 100000-2850)
	if err != nil || len(s.Candidates) != 2 || s.ClearedTotal != -2850 || s.Candidates[1].Time != "12:30" {
		t.Fatalf("start: %v %+v", err, s)
	}
	if s.Difference != 100000-2850-(-2850) {
		t.Errorf("difference = %d", s.Difference)
	}
	_, err = rec.Finish(bank, "2026-10-31", 100000-2850, []int64{s.Candidates[1].SplitID})
	if p := ToPayload(err); p.Code != "reconcile_difference" || p.Params["difference"] != int64(100000) {
		t.Fatalf("finish with difference: %+v", p)
	}
	res, err := rec.Finish(bank, "2026-10-31", 100000-2850, []int64{s.Candidates[0].SplitID, s.Candidates[1].SplitID})
	if err != nil || res.Reconciled != 2 || res.ReconciledBalance != 100000-2850 {
		t.Fatalf("finish: %v %+v", err, res)
	}

	page, _ = reg.List(RegisterQuery{AccountID: bank, Limit: 10})
	if e := page.Entries[0]; e.ReconcileState != "reconciled" || e.ReconcileDate != "2026-10-31" {
		t.Errorf("entry: %+v", e)
	}
	if p := ToPayload(reg.Update(tx, EntryInput{Kind: "expense", Amount: 100, FromID: bank, Date: "2026-10-20"})); p.Code != "reconciled_split" {
		t.Errorf("update reconciled: %+v", p)
	}
	if err := reg.Update(tx, EntryInput{Kind: "expense", Amount: 100, FromID: bank, Date: "2026-10-20", ConfirmReconciled: true}); err != nil {
		t.Errorf("confirmed update: %v", err)
	}
	// The confirmed edit un-reconciled the split, so a plain delete is allowed now.
	if err := reg.Delete(tx, false); err != nil {
		t.Errorf("delete: %v", err)
	}
}
