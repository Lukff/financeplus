package services

import (
	"context"
	"testing"

	"financeplus/internal/ledgers"
)

// The Pix the user sent from one of their banks to the other: imported from the Nubank sample with
// the other account chosen on the line, it is a transfer; the other bank's file then finds the same
// movement as a possible duplicate and leaves it out, and undoing the first import needs no
// confirmation.
func TestImportServiceCounterpartAcrossBothBanks(t *testing.T) {
	ctx := context.Background()
	session := ledgers.NewSession(ledgers.NewManager(t.TempDir()))
	t.Cleanup(func() { session.Close() })
	entry, _ := session.Manager().Create(ctx, "Ana")
	if _, err := session.Open(ctx, entry.ID, ""); err != nil {
		t.Fatal(err)
	}
	accounts := NewAccountService(session)
	nubank, err := accounts.Create(NewAccountInput{Name: "Nubank", Kind: "checking", GroupName: "Bancos"})
	if err != nil {
		t.Fatal(err)
	}
	other, err := accounts.Create(NewAccountInput{Name: "Banco Exemplo", Kind: "checking", GroupName: "Bancos"})
	if err != nil {
		t.Fatal(err)
	}
	svc := NewImportService(session)
	req := ImportRequest{Data: readSample(t, "nubank-account.ofx"), FileName: "nubank.ofx", AccountID: nubank}
	plan, err := svc.Plan(req)
	if err != nil {
		t.Fatal(err)
	}
	pix := -1
	for _, l := range plan.Lines {
		if l.Date == "2026-03-04" && l.Amount == 320000 {
			pix = l.Index
		}
	}
	if pix < 0 {
		t.Fatal("the incoming Pix is not in the sample")
	}

	// Refusals come back as codes with the line and the account.
	bad := ImportCommitRequest{ImportRequest: req, Counterparts: []ImportLineCounterpart{{Index: pix, AccountID: nubank}}}
	if p := ToPayload(oneErr(svc.Commit(bad))); p.Code != "import_counterpart_same_account" || p.Params["line"] != pix+1 {
		t.Errorf("same account: %+v", p)
	}
	bad.Counterparts[0].AccountID = other
	bad.Payees = []ImportLinePayee{{Index: pix, PayeeName: "Maria"}}
	if p := ToPayload(oneErr(svc.Commit(bad))); p.Code != "import_counterpart_with_payee_or_tags" {
		t.Errorf("with a payee: %+v", p)
	}

	res, err := svc.Commit(ImportCommitRequest{ImportRequest: req, Counterparts: []ImportLineCounterpart{{Index: pix, AccountID: other}}})
	if err != nil || res.Created != 22 {
		t.Fatalf("commit: %v %+v", err, res)
	}
	page, err := NewRegisterService(session).List(RegisterQuery{AccountID: other, Limit: 10})
	if err != nil || len(page.Entries) != 1 || page.Entries[0].Amount != -320000 || page.Entries[0].CounterpartID != nubank {
		t.Fatalf("other account's register: %v %+v", err, page)
	}

	otherReq := ImportRequest{Data: readSample(t, "other-bank-account.ofx"), FileName: "exemplo.ofx", AccountID: other}
	p2, err := svc.Plan(otherReq)
	if err != nil {
		t.Fatal(err)
	}
	if p2.Lines[0].Status != "possible_duplicate" || p2.Lines[0].DefaultAction != "skip" || p2.Counts.New != 2 {
		t.Fatalf("other bank's plan: %+v %+v", p2.Counts, p2.Lines[0])
	}
	r2, err := svc.Commit(ImportCommitRequest{ImportRequest: otherReq})
	if err != nil || r2.Created != 2 || r2.Skipped != 1 {
		t.Fatalf("other bank's commit: %v %+v", err, r2)
	}

	pv, err := svc.UndoPreview(res.BatchID)
	if err != nil || pv.NeedsConfirmation || pv.Transferred != 0 || pv.Delete != 22 {
		t.Fatalf("undo preview: %v %+v", err, pv)
	}
}

func oneErr[T any](_ T, err error) error { return err }
