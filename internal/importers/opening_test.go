package importers_test

import (
	"testing"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/importers"
)

func (l *ledger) setOpening(account, amount int64, date string) bookkeeping.OpeningBalanceResult {
	l.t.Helper()
	r, err := bookkeeping.SetOpeningBalance(l.ctx, l.conn, bookkeeping.OpeningBalanceInput{
		AccountID: account, Amount: amount, Date: date, Description: "Saldo inicial", OpeningAccountName: "Saldos iniciais",
	})
	if err != nil {
		l.t.Fatal(err)
	}
	return r
}

func withBalance(st importers.Statement, balance int64, date string) importers.Statement {
	st.Info.Balance = &balance
	st.Info.BalanceDate = date
	return st
}

// The review compares the statement balance with the account balance on the file's date; after
// the opening balance is adjusted, the comparison uses the new value (M2-S3, M2-S14).
func TestImportBalanceCheckFollowsTheOpeningBalance(t *testing.T) {
	l := newLedger(t)
	st := withBalance(bankStatement(
		line("2026-05-10", -3000, "Padaria", "A1"),
		line("2026-05-12", 10000, "Pix recebido", "A2"),
	), 107000, "2026-05-31")

	p := l.plan(l.checking, st)
	if p.Balance == nil || p.Balance.LedgerBalance != 7000 || p.Balance.Difference != 100000 {
		t.Fatalf("without an opening balance: %+v", p.Balance)
	}
	l.setOpening(l.checking, 50000, "2026-05-01")
	if p = l.plan(l.checking, st); p.Balance.LedgerBalance != 57000 || p.Balance.Difference != 50000 {
		t.Fatalf("after setting it: %+v", p.Balance)
	}
	l.setOpening(l.checking, 100000, "2026-05-01")
	if p = l.plan(l.checking, st); p.Balance.Difference != 0 {
		t.Fatalf("after adjusting it: %+v", p.Balance)
	}
	// An opening balance dated after the statement balance date does not count on that date.
	l.setOpening(l.checking, 100000, "2026-06-01")
	if p = l.plan(l.checking, st); p.Balance.LedgerBalance != 7000 {
		t.Fatalf("dated after the file: %+v", p.Balance)
	}
	l.setOpening(l.checking, 100000, "2026-05-01")
	r := l.commit(l.plan(l.checking, st), nil)
	if r.Balance == nil || r.Balance.Difference != 0 {
		t.Errorf("commit: %+v", r.Balance)
	}
}

// An opening balance is never taken for a possible duplicate of a statement line, and undoing an
// import leaves it (adjusted after the import or not) in place.
func TestUndoAndDuplicatesLeaveTheOpeningBalanceAlone(t *testing.T) {
	l := newLedger(t)
	open := l.setOpening(l.checking, 5000, "2026-05-10")
	st := bankStatement(
		line("2026-05-10", 5000, "Pix recebido", "B1"), // same date and amount as the opening balance
		line("2026-05-11", -1200, "Padaria", "B2"),
	)
	p := l.plan(l.checking, st)
	if s := statuses(p); s[importers.StatusNew] != 2 {
		t.Fatalf("statuses %v", s)
	}
	r := l.commit(p, nil)

	// Adjusted after the import: the undo neither warns nor touches it.
	l.setOpening(l.checking, 8000, "2026-05-01")
	prev, err := bookkeeping.PreviewUndo(l.ctx, l.conn, r.BatchID)
	if err != nil || prev.NeedsConfirmation() || prev.Delete != 2 {
		t.Fatalf("preview %+v %v", prev, err)
	}
	if _, err := bookkeeping.UndoImport(l.ctx, l.conn, r.BatchID, false); err != nil {
		t.Fatal(err)
	}
	if b := l.balance(l.checking); b != 8000 {
		t.Errorf("balance after undo %d, want the opening balance 8000", b)
	}
	o, err := bookkeeping.GetOpeningBalance(l.ctx, l.conn, l.checking)
	if err != nil || !o.Exists || o.TransactionID != open.TransactionID || o.Amount != 8000 || o.Date != "2026-05-01" {
		t.Errorf("opening after undo: %+v %v", o, err)
	}
	// And it can still be changed and removed.
	l.setOpening(l.checking, 0, "")
	if b := l.balance(l.checking); b != 0 {
		t.Errorf("balance %d", b)
	}
}

// An overdrawn opening balance (negative) takes part in the comparison like any other.
func TestImportBalanceCheckWithANegativeOpeningBalance(t *testing.T) {
	l := newLedger(t)
	st := withBalance(bankStatement(
		line("2026-05-10", -3000, "Padaria", "N1"),
		line("2026-05-12", 10000, "Pix recebido", "N2"),
	), -13000, "2026-05-31")
	l.setOpening(l.checking, -20000, "2026-05-01")
	p := l.plan(l.checking, st)
	if p.Balance == nil || p.Balance.LedgerBalance != -20000+7000 || p.Balance.Difference != 0 {
		t.Fatalf("negative opening: %+v", p.Balance)
	}
	l.setOpening(l.checking, -10000, "2026-05-01")
	if p = l.plan(l.checking, st); p.Balance.LedgerBalance != -3000 || p.Balance.Difference != -10000 {
		t.Fatalf("adjusted: %+v", p.Balance)
	}
}
