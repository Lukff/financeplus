package importers_test

import (
	"os"
	"path/filepath"
	"testing"

	"financeplus/internal/importers"
	"financeplus/internal/importers/mercadopago"
)

// The Mercado Pago synthetic statement through Plan and Commit: all lines new, then idempotent.
func TestMercadoPagoStatementImportIsIdempotent(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "testdata", "importers", "mercadopago", "account-statement.csv"))
	if err != nil {
		t.Fatal(err)
	}
	st, err := mercadopago.Importer{}.Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	l := newLedger(t)

	p := l.plan(l.checking, st)
	if p.Counts.New != 8 || p.KindMismatch || p.PeriodStart != "2026-03-02" || p.PeriodEnd != "2026-03-21" {
		t.Fatalf("plan: %+v %s..%s", p.Counts, p.PeriodStart, p.PeriodEnd)
	}
	if p.Balance == nil || p.Balance.StatementBalance != 100493 || p.Balance.Date != "2026-03-21" {
		t.Errorf("balance: %+v", p.Balance)
	}
	r := l.commit(p, nil)
	if r.Created != 8 {
		t.Fatalf("commit: %+v", r)
	}

	again := l.plan(l.checking, st)
	if again.Counts.Duplicate != 8 || again.Counts.New != 0 {
		t.Fatalf("second plan: %+v", again.Counts)
	}
	if got := statuses(again)[importers.StatusDuplicate]; got != 8 {
		t.Errorf("duplicates %d", got)
	}
	if n := l.count(`SELECT COUNT(*) FROM transactions`); n != 8 {
		t.Errorf("transactions = %d", n)
	}
}
