package importers_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/db"
	"financeplus/internal/importers"
	"financeplus/internal/importers/mercadopago"
)

func mercadoPagoFile(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "testdata", "importers", "mercadopago", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func mercadoPagoStatement(t *testing.T) importers.Statement {
	t.Helper()
	st, err := mercadopago.Importer{}.Parse(mercadoPagoFile(t, "account-statement.csv"))
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func mercadoPagoInvoice(t *testing.T) importers.Statement {
	t.Helper()
	st, err := mercadopago.CardImporter{}.Parse(mercadoPagoFile(t, "card-invoice.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	return st
}

const (
	csvPaymentIndex     = 5 // "Pagamento de fatura do cartao", -650,00 on 15/03 in the account statement
	invoicePaymentIndex = 0 // "Pagamento da fatura de fevereiro/2026", 650,00 on 15/03 in the invoice
	invoiceLines        = 13
)

// The synthetic invoice through Plan and Commit into a card account: every line new (the two
// identical purchases on one day included), the statement balance is minus the invoice total on
// the closing date, and a re-import is all duplicates.
func TestMercadoPagoInvoiceImportIsIdempotent(t *testing.T) {
	st := mercadoPagoInvoice(t)
	l := newLedger(t)

	p := l.plan(l.card, st)
	if p.Counts.New != invoiceLines || p.KindMismatch || p.PeriodStart != "2026-02-28" || p.PeriodEnd != "2026-03-27" {
		t.Fatalf("plan: %+v %s..%s", p.Counts, p.PeriodStart, p.PeriodEnd)
	}
	if p.Balance == nil || p.Balance.StatementBalance != -182750 || p.Balance.Date != "2026-03-27" {
		t.Errorf("balance: %+v", p.Balance)
	}
	r := l.commit(p, nil)
	if r.Created != invoiceLines {
		t.Fatalf("commit: %+v", r)
	}
	// The ledger misses the previous invoice (never imported here) and the interest printed only in
	// the summary, which is not a line.
	if r.Balance == nil || r.Balance.Difference != -65000-325 {
		t.Errorf("balance after import: %+v", r.Balance)
	}

	again := l.plan(l.card, st)
	if again.Counts.Duplicate != invoiceLines || again.Counts.New != 0 {
		t.Fatalf("second plan: %+v", again.Counts)
	}
	if n := l.count(`SELECT COUNT(*) FROM transactions`); n != invoiceLines {
		t.Errorf("transactions = %d", n)
	}
}

// Wrong-kind check applies as is: the invoice does not go into a bank account unconfirmed.
func TestMercadoPagoInvoiceWrongKind(t *testing.T) {
	st := mercadoPagoInvoice(t)
	l := newLedger(t)
	_, err := importers.Plan(l.ctx, l.conn, importers.PlanInput{AccountID: l.checking, Statement: st, FileName: "f.pdf", FileSHA256: sha(st)})
	if !errors.Is(err, importers.ErrKindMismatch) {
		t.Fatalf("plan into checking: %v", err)
	}
	p, err := importers.Plan(l.ctx, l.conn, importers.PlanInput{AccountID: l.checking, Statement: st, FileName: "f.pdf", FileSHA256: sha(st), ConfirmKind: true})
	if err != nil || !p.KindMismatch {
		t.Fatalf("confirmed: %v %+v", err, p.KindMismatch)
	}
}

// The invoice payment pairs with the account statement's card payment through the transfer-pair
// logic, although the files share no FITID: linked, not linked, undone, and in both import orders.
func TestMercadoPagoInvoicePaymentPair(t *testing.T) {
	for _, link := range []bool{true, false} {
		name := map[bool]string{true: "linked", false: "imported as usual"}[link]
		t.Run(name, func(t *testing.T) {
			l := newLedger(t)
			acc, inv := mercadoPagoStatement(t), mercadoPagoInvoice(t)
			ra := l.importAll(l.checking, acc)
			earlier := ra.TransactionIDs[csvPaymentIndex]

			p := l.plan(l.card, inv)
			x := p.Lines[invoicePaymentIndex]
			if p.Counts.TransferPair != 1 || x.Status != importers.StatusTransferPair || x.MatchTransactionID != earlier ||
				x.MatchAccountID != l.checking || x.Default != importers.ActionCreate {
				t.Fatalf("pair: %+v %+v", p.Counts, x)
			}
			d := importers.Decisions{}
			if link {
				d[invoicePaymentIndex] = importers.ActionLink
			}
			r := l.commit(p, d)
			splits, _ := db.ListTransactionSplits(l.ctx, l.conn, earlier)
			if !link {
				if r.Created != invoiceLines || r.Linked != 0 || splits[1].AccountID != l.expenses {
					t.Fatalf("commit: %+v %+v", r, splits)
				}
				return
			}
			if r.Created != invoiceLines-1 || r.Linked != 1 || len(r.TransactionIDs) != invoiceLines-1 {
				t.Fatalf("commit: %+v", r)
			}
			if len(splits) != 2 || splits[0].AccountID != l.checking || *splits[0].Amount != -65000 ||
				splits[1].AccountID != l.card || *splits[1].Amount != 65000 {
				t.Fatalf("earlier transaction not a transfer: %+v", splits)
			}
			// Re-importing either file finds everything as duplicates.
			if p2 := l.plan(l.card, inv); p2.Counts.Duplicate != invoiceLines {
				t.Errorf("invoice re-import: %+v", p2.Counts)
			}
			if p3 := l.plan(l.checking, acc); p3.Counts.Duplicate != len(acc.Lines) {
				t.Errorf("statement re-import: %+v", p3.Counts)
			}

			// Undo the invoice: the payment goes back to an expense of the account, the card is empty,
			// and the invoice payment is a pair again.
			res, err := bookkeeping.UndoImport(l.ctx, l.conn, r.BatchID, false)
			if err != nil || res.Deleted != invoiceLines-1 || res.Unlinked != 1 {
				t.Fatalf("undo: %v %+v", err, res)
			}
			splits, _ = db.ListTransactionSplits(l.ctx, l.conn, earlier)
			if len(splits) != 2 || splits[0].AccountID != l.checking || splits[1].AccountID != l.expenses {
				t.Fatalf("earlier transaction not restored: %+v", splits)
			}
			if l.balance(l.card) != 0 {
				t.Errorf("card balance %d", l.balance(l.card))
			}
			if p4 := l.plan(l.card, inv); p4.Counts.TransferPair != 1 || p4.Counts.New != invoiceLines-1 {
				t.Errorf("plan after undo: %+v", p4.Counts)
			}
		})
	}

	t.Run("invoice first", func(t *testing.T) {
		l := newLedger(t)
		acc, inv := mercadoPagoStatement(t), mercadoPagoInvoice(t)
		rc := l.importAll(l.card, inv)
		p := l.plan(l.checking, acc)
		x := p.Lines[csvPaymentIndex]
		if p.Counts.TransferPair != 1 || x.Status != importers.StatusTransferPair ||
			x.MatchTransactionID != rc.TransactionIDs[invoicePaymentIndex] || x.MatchAccountID != l.card {
			t.Fatalf("pair: %+v %+v", p.Counts, x)
		}
		r := l.commit(p, importers.Decisions{csvPaymentIndex: importers.ActionLink})
		if r.Linked != 1 {
			t.Fatalf("commit: %+v", r)
		}
		if l.balance(l.card) != -190825+73400 {
			t.Errorf("card balance %d", l.balance(l.card))
		}
	})

	t.Run("not paired beyond the date window or with a non-payment line", func(t *testing.T) {
		l := newLedger(t)
		acc, inv := mercadoPagoStatement(t), mercadoPagoInvoice(t)
		acc.Lines[csvPaymentIndex].Date = "2026-03-19" // four days after the invoice line
		l.importAll(l.checking, acc)
		if p := l.plan(l.card, inv); p.Counts.TransferPair != 0 {
			t.Fatalf("paired across %d days: %+v", 4, p.Counts)
		}

		l = newLedger(t)
		acc = mercadoPagoStatement(t)
		acc.Lines[csvPaymentIndex].Description = "Pagamento de boleto efetuado - Loja Exemplo"
		l.importAll(l.checking, acc)
		if p := l.plan(l.card, inv); p.Counts.TransferPair != 0 {
			t.Fatalf("paired with a boleto: %+v", p.Counts)
		}
	})
}
