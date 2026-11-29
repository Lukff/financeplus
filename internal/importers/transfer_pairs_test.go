package importers_test

import (
	"errors"
	"testing"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/db"
	"financeplus/internal/importers"
)

// Synthetic wording of one Pix between two of the user's own banks, as each statement says it.
const (
	sent     = "Pix enviado FULANO DE TAL"
	received = "Transferência recebida pelo Pix - FULANO DE TAL - •••.123.456-•• - BANCO EXEMPLO (0999) Agência: 1 Conta: 12345-6"
)

// otherBank adds a second bank account to the ledger.
func (l *ledger) otherBank() int64 {
	l.t.Helper()
	return l.account("Outro banco", bookkeeping.KindChecking)
}

// posted imports one line into an account and returns its transaction.
func (l *ledger) posted(account int64, x importers.StatementLine) int64 {
	l.t.Helper()
	return l.importAll(account, bankStatement(x)).TransactionIDs[0]
}

func sideIDs(x importers.PlannedLine) []int64 {
	out := []int64{}
	for _, s := range x.TransferSides {
		out = append(out, s.TransactionID)
	}
	return out
}

func TestPixPairInBothImportOrders(t *testing.T) {
	cases := []struct {
		name          string
		first, second importers.StatementLine
	}{
		{"outgoing first", line("2026-03-04", -320000, sent, "A1"), line("2026-03-05", 320000, received, "B1")},
		{"incoming first", line("2026-03-05", 320000, received, "A1"), line("2026-03-04", -320000, sent, "B1")},
		{"own-money movement and Pix", line("2026-03-04", -5000, "Aplicação RDB", ""), line("2026-03-04", 5000, "Pix recebido FULANO DE TAL", "")},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			l := newLedger(t)
			other := l.otherBank()
			earlier := l.posted(l.checking, c.first)

			p := l.plan(other, bankStatement(c.second))
			x := p.Lines[0]
			want := importers.TransferSide{TransactionID: earlier, AccountID: l.checking, Date: c.first.Date, Description: c.first.Description}
			if x.Status != importers.StatusTransferPair || x.Default != importers.ActionCreate ||
				x.MatchTransactionID != earlier || x.MatchAccountID != l.checking ||
				len(x.TransferSides) != 1 || x.TransferSides[0] != want {
				t.Fatalf("pair: %+v", x)
			}
			r := l.commit(p, importers.Decisions{0: importers.ActionLink})
			if r.Linked != 1 || len(r.TransactionIDs) != 0 || l.count(`SELECT COUNT(*) FROM transactions`) != 1 {
				t.Fatalf("commit: %+v", r)
			}
			splits := l.splitsOf(earlier)
			if splits[l.checking] != c.first.Amount || splits[other] != c.second.Amount {
				t.Errorf("splits: %v", splits)
			}
		})
	}
}

func TestPairNeedsBothDescriptionsToReadAsAMovement(t *testing.T) {
	cases := []struct {
		name               string
		outgoing, incoming string
	}{
		{"incoming worded as sent", sent, "Pix enviado BELTRANO"},
		{"outgoing worded as received", "Pix recebido FULANO", received},
		{"refund", sent, "Reembolso recebido pelo Pix - FULANO DE TAL"},
		{"Pix refund", sent, "Devolução de Pix enviado FULANO"},
		{"purchase", "Compra no débito - LOJA EXEMPLO", received},
		{"boleto", "Pagamento de boleto efetuado - LOJA EXEMPLO", received},
		{"merchant", sent, "LOJA EXEMPLO"},
	}
	for _, c := range cases {
		for _, order := range []string{"outgoing first", "incoming first"} {
			t.Run(c.name+", "+order, func(t *testing.T) {
				l := newLedger(t)
				other := l.otherBank()
				first, second := line("2026-03-04", -1000, c.outgoing, ""), line("2026-03-04", 1000, c.incoming, "")
				if order == "incoming first" {
					first, second = second, first
				}
				earlier := l.posted(l.checking, first)
				x := l.plan(other, bankStatement(second)).Lines[0]
				if x.Status != importers.StatusNew || x.MatchTransactionID != 0 {
					t.Fatalf("suggested: %+v", x)
				}
				// Choosing the other account still offers the link, whatever the wording.
				if got := sideIDs(x); len(got) != 1 || got[0] != earlier {
					t.Errorf("sides: %v", got)
				}
			})
		}
	}
}

func TestLinesInTheSameDirectionNeverPair(t *testing.T) {
	l := newLedger(t)
	l.posted(l.checking, line("2026-03-04", -1000, sent, ""))
	x := l.plan(l.otherBank(), bankStatement(line("2026-03-04", -1000, sent, ""))).Lines[0]
	if x.Status != importers.StatusNew || len(x.TransferSides) != 0 {
		t.Errorf("line: %+v", x)
	}
}

func TestPairPrefersTheClosestDateThenTheOldestLine(t *testing.T) {
	l := newLedger(t)
	other := l.otherBank()
	far := l.posted(l.checking, line("2026-03-01", -1000, sent, "far"))
	near := l.posted(l.checking, line("2026-03-05", -1000, sent, "near"))
	twin := l.posted(l.checking, line("2026-03-05", -1000, sent, "twin"))

	// The first line of the file is farther from the closest candidates than the second one.
	p := l.plan(other, bankStatement(
		line("2026-03-03", 1000, received, "B1"),
		line("2026-03-05", 1000, received, "B2"),
		line("2026-03-05", 1000, received, "B3"),
		line("2026-03-05", 1000, received, "B4"),
	))
	got := []int64{}
	for _, x := range p.Lines {
		got = append(got, x.MatchTransactionID)
	}
	if got[0] != far || got[1] != near || got[2] != twin || got[3] != 0 {
		t.Fatalf("matches %v, want [%d %d %d 0]", got, far, near, twin)
	}
	if p.Lines[3].Status != importers.StatusNew || len(p.Lines[3].TransferSides) != 0 {
		t.Errorf("a claimed transaction was offered again: %+v", p.Lines[3])
	}
}

func TestOneSideIsOfferedPerAccount(t *testing.T) {
	l := newLedger(t)
	other, third := l.otherBank(), l.account("Terceiro banco", bookkeeping.KindChecking)
	paired := l.posted(l.checking, line("2026-03-04", -1000, sent, ""))
	l.posted(l.checking, line("2026-03-02", -1000, "LOJA EXEMPLO", ""))
	shop := l.posted(third, line("2026-03-03", -1000, "OUTRA LOJA", ""))

	x := l.plan(other, bankStatement(line("2026-03-04", 1000, received, ""))).Lines[0]
	if got := sideIDs(x); len(got) != 2 || got[0] != paired || got[1] != shop {
		t.Fatalf("sides %v, want [%d %d]", got, paired, shop)
	}
}

func TestLinkTheSideOfAChosenAccount(t *testing.T) {
	l := newLedger(t)
	other := l.otherBank()
	earlier := l.posted(l.checking, line("2026-03-04", -1000, "TED PARA FULANO", ""))
	p := l.plan(other, bankStatement(line("2026-03-05", 1000, "CREDITO RECEBIDO", ""), line("2026-03-05", -500, "MERCADO", "")))
	if p.Lines[0].Status != importers.StatusNew || p.Lines[1].TransferSides != nil {
		t.Fatalf("plan: %+v", p.Lines)
	}
	link := importers.Decisions{0: importers.ActionLink}

	// A link of a line that is not a pair has to name a transaction offered to that line.
	for name, c := range map[string]struct {
		d     importers.Decisions
		links map[int]int64
		want  error
	}{
		"no transaction":   {link, nil, importers.ErrInvalidDecision},
		"not offered":      {link, map[int]int64{0: earlier + 999}, bookkeeping.ErrTransferNotEligible},
		"line has no side": {importers.Decisions{1: importers.ActionLink}, map[int]int64{1: earlier}, importers.ErrInvalidDecision},
		"no such line":     {link, map[int]int64{9: earlier}, importers.ErrInvalidDecision},
	} {
		counter := l.counter()
		if _, err := importers.Commit(l.ctx, l.conn, p, c.d, importers.WithLinks(c.links)); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
		if l.counter() != counter || l.splitsOf(earlier)[l.expenses] != 1000 {
			t.Errorf("%s: a refused commit wrote", name)
		}
	}

	r, err := importers.Commit(l.ctx, l.conn, p, link, importers.WithLinks(map[int]int64{0: earlier}))
	if err != nil || r.Linked != 1 || r.Created != 1 {
		t.Fatalf("commit: %v %+v", err, r)
	}
	if s := l.splitsOf(earlier); s[l.checking] != -1000 || s[other] != 1000 {
		t.Errorf("splits: %v", s)
	}
	// Both files are all duplicates afterwards.
	if p2 := l.plan(other, p.Input.Statement); p2.Counts.Duplicate != 2 {
		t.Errorf("re-import: %+v", p2.Counts)
	}
}

// The user may still create the transfer instead of linking it.
func TestCounterpartCanStillCreateWhenASideExists(t *testing.T) {
	l := newLedger(t)
	other := l.otherBank()
	earlier := l.posted(l.checking, line("2026-03-04", -1000, sent, ""))
	p := l.plan(other, bankStatement(line("2026-03-04", 1000, received, "")))
	r, err := l.commitWith(p, importers.WithCounterparts(importers.CounterpartChoices{0: l.checking}))
	if err != nil || r.Linked != 0 || len(r.TransactionIDs) != 1 {
		t.Fatalf("commit: %v %+v", err, r)
	}
	if l.splitsOf(earlier)[l.expenses] != 1000 {
		t.Error("the earlier transaction changed")
	}
}

func TestOnlyPlainEntriesCanBeLinked(t *testing.T) {
	cases := []struct {
		name   string
		change func(l *ledger, tx int64)
	}{
		{"already a transfer", func(l *ledger, tx int64) {
			if err := bookkeeping.UpdateTransaction(l.ctx, l.conn, tx, bookkeeping.EntryInput{
				Kind: bookkeeping.EntryTransfer, Amount: 1000, FromID: l.checking, ToID: l.card, Date: "2026-03-04",
			}); err != nil {
				l.t.Fatal(err)
			}
		}},
		{"amount edited", func(l *ledger, tx int64) {
			if err := bookkeeping.UpdateTransaction(l.ctx, l.conn, tx, bookkeeping.EntryInput{
				Kind: bookkeeping.EntryExpense, Amount: 1100, FromID: l.checking, Date: "2026-03-04",
			}); err != nil {
				l.t.Fatal(err)
			}
		}},
		{"moved to another account", func(l *ledger, tx int64) {
			if err := bookkeeping.UpdateTransaction(l.ctx, l.conn, tx, bookkeeping.EntryInput{
				Kind: bookkeeping.EntryExpense, Amount: 1000, FromID: l.card, Date: "2026-03-04",
			}); err != nil {
				l.t.Fatal(err)
			}
		}},
		{"installment of a plan", func(l *ledger, tx int64) {
			if err := bookkeeping.SetCardSettings(l.ctx, l.conn, l.card, 10, 17); err != nil {
				l.t.Fatal(err)
			}
			plan := l.cardPlan("PLANO", 3, 3000, "2026-01-10", "2026-03-01")
			if _, err := l.conn.Exec(`UPDATE transactions SET installment_plan_id = ? WHERE id = ?`, plan, tx); err != nil {
				l.t.Fatal(err)
			}
		}},
		{"forecast", func(l *ledger, tx int64) {
			if _, err := l.conn.Exec(`UPDATE transactions SET status = 'forecast' WHERE id = ?`, tx); err != nil {
				l.t.Fatal(err)
			}
		}},
		{"deleted", func(l *ledger, tx int64) {
			if _, err := db.DeleteTransaction(l.ctx, l.conn, tx); err != nil {
				l.t.Fatal(err)
			}
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			l := newLedger(t)
			other := l.otherBank()
			earlier := l.posted(l.checking, line("2026-03-04", -1000, sent, ""))
			c.change(l, earlier)
			x := l.plan(other, bankStatement(line("2026-03-04", 1000, received, ""))).Lines[0]
			if x.Status == importers.StatusTransferPair || len(x.TransferSides) != 0 {
				t.Errorf("line: %+v", x)
			}
		})
	}
}

func TestNoPairAcrossCurrencies(t *testing.T) {
	l := newLedger(t)
	usd := l.usdAccount("Conta em dólar")
	l.setRate("2026-03-01", "5.00")
	l.posted(l.checking, line("2026-03-04", -1000, sent, ""))
	x := l.plan(usd, ofxStatement("USD", "B1", "20260304", "10.00", "Pix recebido FULANO", "")).Lines[0]
	if x.Status != importers.StatusNew || len(x.TransferSides) != 0 {
		t.Errorf("line: %+v", x)
	}
}

// An entry of the account that already records the movement wins over the pair, so the default does
// not record it twice; the user may still pick the link.
func TestPossibleDuplicateWinsOverAPairByDate(t *testing.T) {
	l := newLedger(t)
	other := l.otherBank()
	earlier := l.posted(l.checking, line("2026-03-04", -1000, sent, ""))
	manual, err := bookkeeping.PostEntry(l.ctx, l.conn, bookkeeping.EntryInput{
		Kind: bookkeeping.EntryIncome, Amount: 1000, ToID: other, Date: "2026-03-04",
	})
	if err != nil {
		t.Fatal(err)
	}
	p := l.plan(other, bankStatement(line("2026-03-04", 1000, received, "")))
	x := p.Lines[0]
	if x.Status != importers.StatusPossibleDuplicate || x.MatchTransactionID != manual || x.Default != importers.ActionSkip {
		t.Fatalf("line: %+v", x)
	}
	if got := sideIDs(x); len(got) != 1 || got[0] != earlier {
		t.Fatalf("sides: %v", got)
	}
	r, err := importers.Commit(l.ctx, l.conn, p, importers.Decisions{0: importers.ActionLink},
		importers.WithLinks(map[int]int64{0: earlier}))
	if err != nil || r.Linked != 1 || l.splitsOf(earlier)[other] != 1000 {
		t.Fatalf("link: %v %+v", err, r)
	}
}

// A linked transfer has no tags and no payee; the undo restores both, unless the user gave the
// transaction a payee in between, and then the earlier import has nothing to warn about.
func TestUndoRestoresThePayeeAndTags(t *testing.T) {
	setup := func(t *testing.T) (l *ledger, earlier, tag int64, first, second importers.CommitResult) {
		l = newLedger(t)
		other := l.otherBank()
		p := l.plan(l.checking, bankStatement(line("2026-03-04", -1000, sent, "")))
		first = l.commitWithPayees(p, importers.PayeeChoices{0: {Name: "Fulano"}})
		earlier = first.TransactionIDs[0]
		tag = l.tag("Casa")
		l.retag(tag, earlier)
		p = l.plan(other, bankStatement(line("2026-03-04", 1000, received, "")))
		second = l.commit(p, importers.Decisions{0: importers.ActionLink})
		if l.payeeOf(earlier) != "" || l.count(`SELECT COUNT(*) FROM split_tags`) != 0 {
			t.Fatalf("linked transfer kept payee %q or tags", l.payeeOf(earlier))
		}
		return l, earlier, tag, first, second
	}
	undo := func(l *ledger, batch int64) {
		l.t.Helper()
		res, err := bookkeeping.UndoImport(l.ctx, l.conn, batch, false)
		if err != nil || res.Unlinked != 1 {
			l.t.Fatalf("undo: %v %+v", err, res)
		}
	}
	t.Run("restored", func(t *testing.T) {
		l, earlier, tag, first, second := setup(t)
		undo(l, second.BatchID)
		if l.payeeOf(earlier) != "Fulano" || l.splitsOf(earlier)[l.expenses] != 1000 {
			t.Errorf("payee %q, splits %v", l.payeeOf(earlier), l.splitsOf(earlier))
		}
		if got := l.splitTags(earlier); len(got) != 1 || got[0] != tag {
			t.Errorf("tags: %v", got)
		}
		pv, err := bookkeeping.PreviewUndo(l.ctx, l.conn, first.BatchID)
		if err != nil || pv.Edited != 0 {
			t.Errorf("earlier batch: %v %+v", err, pv)
		}
	})
	t.Run("payee given after the link stays", func(t *testing.T) {
		l, earlier, _, _, second := setup(t)
		p, err := bookkeeping.CreatePayee(l.ctx, l.conn, "Outro")
		if err != nil {
			t.Fatal(err)
		}
		if err := db.SetTransactionPayee(l.ctx, l.conn, earlier, &p.ID); err != nil {
			t.Fatal(err)
		}
		undo(l, second.BatchID)
		if l.payeeOf(earlier) != "Outro" {
			t.Errorf("payee %q", l.payeeOf(earlier))
		}
	})
	t.Run("deleted payee stays gone", func(t *testing.T) {
		l, earlier, _, _, second := setup(t)
		if err := bookkeeping.DeletePayee(l.ctx, l.conn, l.payeeID("Fulano")); err != nil {
			t.Fatal(err)
		}
		undo(l, second.BatchID)
		if l.payeeOf(earlier) != "" {
			t.Errorf("payee %q", l.payeeOf(earlier))
		}
	})
	t.Run("merged payee comes back as the survivor", func(t *testing.T) {
		l, earlier, _, _, second := setup(t)
		into, err := bookkeeping.CreatePayee(l.ctx, l.conn, "Fulano de Tal")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := bookkeeping.MergePayees(l.ctx, l.conn, l.payeeID("Fulano"), into.ID); err != nil {
			t.Fatal(err)
		}
		undo(l, second.BatchID)
		if l.payeeOf(earlier) != "Fulano de Tal" {
			t.Errorf("payee %q", l.payeeOf(earlier))
		}
	})
	// Links recorded before the payee was kept left it on the transaction.
	t.Run("record without a payee", func(t *testing.T) {
		l, earlier, _, _, second := setup(t)
		id := l.payeeID("Fulano")
		if err := db.SetTransactionPayee(l.ctx, l.conn, earlier, &id); err != nil {
			t.Fatal(err)
		}
		if _, err := l.conn.Exec(`UPDATE import_line_links SET previous_payee_id = NULL`); err != nil {
			t.Fatal(err)
		}
		undo(l, second.BatchID)
		if l.payeeOf(earlier) != "Fulano" {
			t.Errorf("payee %q", l.payeeOf(earlier))
		}
	})
}
