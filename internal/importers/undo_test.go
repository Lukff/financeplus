package importers_test

import (
	"errors"
	"testing"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/db"
	"financeplus/internal/errs"
	"financeplus/internal/importers"
)

func (l *ledger) balance(account int64) int64 {
	l.t.Helper()
	b, err := db.AccountBalanceOn(l.ctx, l.conn, account, "9999-12-31")
	if err != nil {
		l.t.Fatal(err)
	}
	return b
}

// tag creates a top-level tag (a tree of its own).
func (l *ledger) tag(name string) int64 {
	l.t.Helper()
	return l.childTag(0, name)
}

func (l *ledger) childTag(parent int64, name string) int64 {
	l.t.Helper()
	id, err := bookkeeping.CreateTag(l.ctx, l.conn, bookkeeping.NewTag{ParentID: parent, Name: name})
	if err != nil {
		l.t.Fatal(err)
	}
	return id
}

// retag makes tag the only tag of the Income/Expenses splits of the transactions.
func (l *ledger) retag(tag int64, ids ...int64) {
	l.t.Helper()
	for _, id := range ids {
		rows, err := l.conn.Query(`SELECT s.id FROM splits s JOIN accounts a ON a.id = s.account_id
			WHERE s.transaction_id = ? AND a.type IN ('income', 'expense')`, id)
		if err != nil {
			l.t.Fatal(err)
		}
		var splits []int64
		for rows.Next() {
			var s int64
			rows.Scan(&s)
			splits = append(splits, s)
		}
		rows.Close()
		if len(splits) == 0 {
			l.t.Fatalf("transaction %d has no Income/Expenses split", id)
		}
		for _, s := range splits {
			if err := bookkeeping.ReplaceSplitTags(l.ctx, l.conn, s, []int64{tag}); err != nil {
				l.t.Fatal(err)
			}
		}
	}
}

func paymentIndex(st importers.Statement) int {
	for i, x := range st.Lines {
		if x.ExternalID == paymentFITID {
			return i
		}
	}
	return -1
}

func errParam(err error, key string) any {
	if e, ok := errs.As(err); ok {
		return e.Params[key]
	}
	return nil
}

// Undo deletes what the batch created, restores the balances, bumps the change counter once, keeps
// the batch and its lines as an undone record, can happen only once, and lets the same file be
// imported again.
func TestUndoRestoresTheLedger(t *testing.T) {
	l := newLedger(t)
	if _, err := bookkeeping.PostEntry(l.ctx, l.conn, bookkeeping.EntryInput{
		Kind: bookkeeping.EntryExpense, Amount: 1234, FromID: l.checking, Date: "2026-03-01", Description: "Manual",
	}); err != nil {
		t.Fatal(err)
	}
	before := map[int64]int64{l.checking: l.balance(l.checking), l.expenses: l.balance(l.expenses), l.income: l.balance(l.income)}
	acc := sample(t, "nubank-account.ofx")
	r := l.importAll(l.checking, acc)
	if l.balance(l.checking) == before[l.checking] {
		t.Fatal("the import changed nothing")
	}

	p, err := bookkeeping.PreviewUndo(l.ctx, l.conn, r.BatchID)
	if err != nil || p.Delete != 22 || p.Unlink != 0 || p.NeedsConfirmation() || p.Reconciled != 0 {
		t.Fatalf("preview: %v %+v", err, p)
	}
	c0 := l.counter()
	res, err := bookkeeping.UndoImport(l.ctx, l.conn, r.BatchID, false)
	if err != nil || res.Deleted != 22 || res.Unlinked != 0 {
		t.Fatalf("undo: %v %+v", err, res)
	}
	if c := l.counter(); c != c0+1 {
		t.Errorf("change counter %d, want %d", c, c0+1)
	}
	for id, want := range before {
		if got := l.balance(id); got != want {
			t.Errorf("account %d balance %d, want %d", id, got, want)
		}
	}
	if n := l.count(`SELECT COUNT(*) FROM transactions WHERE import_batch_id = ?`, r.BatchID); n != 0 {
		t.Errorf("%d transactions left", n)
	}
	if n := l.count(`SELECT COUNT(*) FROM transactions`); n != 1 {
		t.Errorf("manual entry gone: %d transactions", n)
	}
	b, _ := db.GetImportBatch(l.ctx, l.conn, r.BatchID)
	if b.UndoneAt == "" || b.CreatedCount != 22 {
		t.Errorf("batch: %+v", b)
	}
	lines, _ := db.ListImportLines(l.ctx, l.conn, r.BatchID)
	for _, x := range lines {
		if x.Outcome != db.ImportCreated || x.TransactionID != 0 {
			t.Fatalf("line after undo: %+v", x)
		}
	}
	if len(lines) != 22 {
		t.Errorf("%d lines kept", len(lines))
	}

	// Once only, and a refusal writes nothing.
	c1 := l.counter()
	if _, err := bookkeeping.UndoImport(l.ctx, l.conn, r.BatchID, true); !errors.Is(err, bookkeeping.ErrImportBatchUndone) {
		t.Errorf("second undo: %v", err)
	}
	if _, err := bookkeeping.PreviewUndo(l.ctx, l.conn, r.BatchID); !errors.Is(err, bookkeeping.ErrImportBatchUndone) {
		t.Errorf("preview of undone: %v", err)
	}
	if _, err := bookkeeping.UndoImport(l.ctx, l.conn, 999, true); !errors.Is(err, bookkeeping.ErrImportBatchNotFound) {
		t.Errorf("missing batch: %v", err)
	}
	if l.counter() != c1 {
		t.Error("a refused undo bumped the change counter")
	}

	// Deduplication treats the undone lines as new again: the same file imports again.
	p2 := l.plan(l.checking, acc)
	if p2.Counts.New != 22 || p2.SameFileBatchID != 0 {
		t.Fatalf("plan after undo: %+v same=%d", p2.Counts, p2.SameFileBatchID)
	}
	if r2 := l.commit(p2, nil); r2.Created != 22 {
		t.Errorf("re-import: %+v", r2)
	}
	if p3 := l.plan(l.checking, acc); p3.Counts.Duplicate != 22 {
		t.Errorf("third plan: %+v", p3.Counts)
	}
}

func TestUndoIsRefusedWhenReconciled(t *testing.T) {
	l := newLedger(t)
	r := l.importAll(l.checking, sample(t, "nubank-account.ofx"))
	var split int64
	if err := l.conn.QueryRow(`SELECT id FROM splits WHERE transaction_id = ? AND account_id = ?`,
		r.TransactionIDs[3], l.checking).Scan(&split); err != nil {
		t.Fatal(err)
	}
	date := "2026-03-31"
	if err := db.SetSplitsReconcile(l.ctx, l.conn, []int64{split}, "reconciled", &date); err != nil {
		t.Fatal(err)
	}
	c0 := l.counter()
	p, err := bookkeeping.PreviewUndo(l.ctx, l.conn, r.BatchID)
	if err != nil || p.Reconciled != 1 {
		t.Fatalf("preview: %v %+v", err, p)
	}
	for _, confirm := range []bool{false, true} {
		_, err := bookkeeping.UndoImport(l.ctx, l.conn, r.BatchID, confirm)
		if !errors.Is(err, bookkeeping.ErrUndoReconciled) || errParam(err, "count") != 1 {
			t.Errorf("confirm=%v: %v", confirm, err)
		}
		if err := bookkeeping.CheckUndo(l.ctx, l.conn, r.BatchID, confirm); !errors.Is(err, bookkeeping.ErrUndoReconciled) {
			t.Errorf("check confirm=%v: %v", confirm, err)
		}
	}
	if l.counter() != c0 || l.count(`SELECT COUNT(*) FROM transactions`) != 22 {
		t.Error("a refused undo wrote something")
	}
}

// Edited, retagged and transferred transactions are counted, need confirmation, and tags
// created meanwhile stay.
func TestUndoWarnsAboutChangesAfterTheImport(t *testing.T) {
	l := newLedger(t)
	acc := sample(t, "nubank-account.ofx")
	r := l.importAll(l.checking, acc)
	ids := r.TransactionIDs
	tag := l.tag("Mercado")
	l.retag(tag, ids[0], ids[1])
	desc := "Renamed"
	if _, err := bookkeeping.BatchUpdate(l.ctx, l.conn, []int64{ids[2]}, bookkeeping.BatchChanges{Description: &desc}); err != nil {
		t.Fatal(err)
	}
	pay := paymentIndex(acc)
	x := acc.Lines[pay]
	if err := bookkeeping.UpdateTransaction(l.ctx, l.conn, ids[pay], bookkeeping.EntryInput{
		Kind: bookkeeping.EntryTransfer, Amount: -x.Amount, FromID: l.checking, ToID: l.card,
		Date: x.Date, Description: x.Description,
	}); err != nil {
		t.Fatal(err)
	}

	p, err := bookkeeping.PreviewUndo(l.ctx, l.conn, r.BatchID)
	if err != nil || p.Retagged != 2 || p.Edited != 1 || p.Transferred != 1 || !p.NeedsConfirmation() || p.Delete != 22 {
		t.Fatalf("preview: %v %+v", err, p)
	}
	c0 := l.counter()
	_, err = bookkeeping.UndoImport(l.ctx, l.conn, r.BatchID, false)
	if !errors.Is(err, bookkeeping.ErrUndoNeedsConfirmation) || errParam(err, "retagged") != 2 ||
		errParam(err, "edited") != 1 || errParam(err, "transferred") != 1 {
		t.Fatalf("without confirmation: %v", err)
	}
	if l.counter() != c0 {
		t.Error("refusal wrote")
	}
	if _, err := bookkeeping.UndoImport(l.ctx, l.conn, r.BatchID, true); err != nil {
		t.Fatal(err)
	}
	if l.count(`SELECT COUNT(*) FROM transactions`) != 0 || l.balance(l.card) != 0 {
		t.Error("transactions left")
	}
	if l.count(`SELECT COUNT(*) FROM tags WHERE id = ?`, tag) != 1 {
		t.Error("the tag created after the import was removed")
	}
}

// A line linked as a transfer reverts the earlier transaction (account and tags of the moved
// split) instead of deleting it; the earlier import cannot be undone while the link stands.
func TestUndoRevertsATransferLink(t *testing.T) {
	for _, recorded := range []bool{true, false} {
		name := map[bool]string{true: "recorded link", false: "link without a record"}[recorded]
		t.Run(name, func(t *testing.T) {
			l := newLedger(t)
			acc, card := sample(t, "nubank-account.ofx"), sample(t, "nubank-card.ofx")
			ra := l.importAll(l.checking, acc)
			earlier := ra.TransactionIDs[paymentIndex(acc)]
			tag := l.tag("Cartão")
			l.retag(tag, earlier)

			p := l.plan(l.card, card)
			d := importers.Decisions{}
			for _, x := range p.Lines {
				if x.Status == importers.StatusTransferPair {
					d[x.Index] = importers.ActionLink
				}
			}
			rc := l.commit(p, d)
			if rc.Linked != 1 {
				t.Fatalf("link: %+v", rc)
			}
			if !recorded {
				if _, err := l.conn.Exec(`DELETE FROM import_line_links`); err != nil {
					t.Fatal(err)
				}
			}

			// The checking import cannot go first: the card import linked one of its transactions.
			_, err := bookkeeping.UndoImport(l.ctx, l.conn, ra.BatchID, true)
			if !errors.Is(err, bookkeeping.ErrUndoLinkedLater) || errParam(err, "batch_id") != rc.BatchID {
				t.Fatalf("undo earlier: %v", err)
			}

			pv, err := bookkeeping.PreviewUndo(l.ctx, l.conn, rc.BatchID)
			if err != nil || pv.Delete != 42 || pv.Unlink != 1 || pv.NeedsConfirmation() {
				t.Fatalf("preview: %v %+v", err, pv)
			}
			res, err := bookkeeping.UndoImport(l.ctx, l.conn, rc.BatchID, false)
			if err != nil || res.Deleted != 42 || res.Unlinked != 1 {
				t.Fatalf("undo: %v %+v", err, res)
			}
			splits, _ := db.ListTransactionSplits(l.ctx, l.conn, earlier)
			if len(splits) != 2 || splits[0].AccountID != l.checking || *splits[0].Amount != -74230 ||
				splits[1].AccountID != l.expenses || *splits[1].Amount != 74230 {
				t.Fatalf("earlier transaction not restored: %+v", splits)
			}
			tags, _ := db.SplitTagIDs(l.ctx, l.conn, splits[1].ID)
			if recorded && (len(tags) != 1 || tags[0] != tag) {
				t.Errorf("tags not restored: %v", tags)
			}
			if !recorded && len(tags) != 0 {
				t.Errorf("tags without a record: %v", tags)
			}
			if l.balance(l.card) != 0 {
				t.Errorf("card balance %d", l.balance(l.card))
			}

			// The card file is a transfer pair again; the account file is still all duplicates.
			if p2 := l.plan(l.card, card); p2.Counts.TransferPair != 1 || p2.Counts.New != 42 {
				t.Errorf("card plan after undo: %+v", p2.Counts)
			}
			if p3 := l.plan(l.checking, acc); p3.Counts.Duplicate != 22 {
				t.Errorf("account plan: %+v", p3.Counts)
			}
			// Now the checking import can be undone.
			if _, err := bookkeeping.UndoImport(l.ctx, l.conn, ra.BatchID, true); err != nil {
				t.Fatalf("undo checking: %v", err)
			}
			if n := l.count(`SELECT COUNT(*) FROM transactions`); n != 0 {
				t.Errorf("%d transactions left", n)
			}
		})
	}
}

// A linked transfer changed after the link is left as it is (and counted for confirmation); a
// reconciled one blocks the undo.
func TestUndoOfAChangedOrReconciledLink(t *testing.T) {
	setup := func(t *testing.T) (*ledger, int64, int64) {
		l := newLedger(t)
		acc, card := sample(t, "nubank-account.ofx"), sample(t, "nubank-card.ofx")
		ra := l.importAll(l.checking, acc)
		earlier := ra.TransactionIDs[paymentIndex(acc)]
		p := l.plan(l.card, card)
		d := importers.Decisions{}
		for _, x := range p.Lines {
			if x.Status == importers.StatusTransferPair {
				d[x.Index] = importers.ActionLink
			}
		}
		return l, earlier, l.commit(p, d).BatchID
	}
	t.Run("changed", func(t *testing.T) {
		l, earlier, batch := setup(t)
		savings := l.account("Poupança", bookkeeping.KindSavings)
		if _, err := l.conn.Exec(`UPDATE splits SET account_id = ? WHERE transaction_id = ? AND account_id = ?`,
			savings, earlier, l.card); err != nil {
			t.Fatal(err)
		}
		_, err := bookkeeping.UndoImport(l.ctx, l.conn, batch, false)
		if !errors.Is(err, bookkeeping.ErrUndoNeedsConfirmation) || errParam(err, "link_changed") != 1 {
			t.Fatalf("undo: %v", err)
		}
		res, err := bookkeeping.UndoImport(l.ctx, l.conn, batch, true)
		if err != nil || res.LeftAsIs != 1 || res.Unlinked != 0 {
			t.Fatalf("confirmed: %v %+v", err, res)
		}
		if l.balance(savings) != 74230 {
			t.Error("the changed transfer was touched")
		}
	})
	t.Run("reconciled", func(t *testing.T) {
		l, earlier, batch := setup(t)
		date := "2026-03-31"
		if _, err := l.conn.Exec(`UPDATE splits SET reconcile_state = 'reconciled', reconcile_date = ?
			WHERE transaction_id = ? AND account_id = ?`, date, earlier, l.card); err != nil {
			t.Fatal(err)
		}
		if _, err := bookkeeping.UndoImport(l.ctx, l.conn, batch, true); !errors.Is(err, bookkeeping.ErrUndoReconciled) {
			t.Fatalf("undo: %v", err)
		}
	})
}
