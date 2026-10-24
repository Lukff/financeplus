package importers_test

import (
	"testing"

	"financeplus/internal/db"
	"financeplus/internal/importers"
)

// A card invoice that states its closing and due dates records them for the card's statement
// (M4-S1); a file without a summary, or one imported into a bank account, records nothing.
func TestCommitRecordsTheDatesAnInvoiceStates(t *testing.T) {
	l := newLedger(t)
	st := sample(t, "nubank-card.ofx")
	withInvoice := st
	withInvoice.Info.CardInvoice = &importers.CardInvoice{ClosingDate: "2026-03-12", DueDate: "2026-03-22"}

	l.commit(l.plan(l.card, withInvoice), nil)
	rows, err := db.ListCardStatements(l.ctx, l.conn, l.card)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := rows["2026-03"]
	if !ok || got.ClosingDate != "2026-03-12" || got.DueDate != "2026-03-22" || len(rows) != 1 {
		t.Fatalf("rows: %+v", rows)
	}

	// A bank account never gets a card statement, whatever the file says.
	acc := sample(t, "nubank-account.ofx")
	acc.Info.CardInvoice = &importers.CardInvoice{ClosingDate: "2026-03-12"}
	l.commit(l.plan(l.checking, acc), nil)
	if rows, _ := db.ListCardStatements(l.ctx, l.conn, l.checking); len(rows) != 0 {
		t.Fatalf("bank account rows: %+v", rows)
	}
}
