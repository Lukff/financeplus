package importers_test

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/db"
	"financeplus/internal/importers"
	"financeplus/internal/importers/ofx"
)

const paymentFITID = "147a4b66-8611-5a6b-a94f-8720d305efbd" // the card payment, in both samples

type ledger struct {
	t        testing.TB
	ctx      context.Context
	conn     *sql.DB
	checking int64 // asset, subtype bank
	card     int64 // liability, subtype credit_card
	income   int64
	expenses int64
}

// newLedger opens a fresh ledger with a checking account and a card, and checks the ledger's
// integrity when the test ends, whatever path it took.
func newLedger(t *testing.T) *ledger {
	t.Helper()
	ctx := context.Background()
	conn, err := db.Create(ctx, filepath.Join(t.TempDir(), "ledger.db"), "Test")
	if err != nil {
		t.Fatal(err)
	}
	l := &ledger{t: t, ctx: ctx, conn: conn}
	t.Cleanup(func() {
		issues, err := bookkeeping.CheckIntegrity(ctx, conn)
		if err != nil || len(issues) != 0 {
			t.Errorf("integrity: %v %v", issues, err)
		}
		conn.Close()
	})
	l.checking = l.account("Conta", bookkeeping.KindChecking)
	l.card = l.account("Cartão", bookkeeping.KindCreditCard)
	l.income, _ = db.RootAccountID(ctx, conn, bookkeeping.TypeIncome)
	l.expenses, _ = db.RootAccountID(ctx, conn, bookkeeping.TypeExpense)
	return l
}

func (l *ledger) account(name string, kind bookkeeping.Kind) int64 {
	l.t.Helper()
	id, err := bookkeeping.CreateAccount(l.ctx, l.conn, bookkeeping.NewAccount{Name: name, Kind: kind, GroupName: "Grupo " + name})
	if err != nil {
		l.t.Fatal(err)
	}
	return id
}

func sample(t *testing.T, name string) importers.Statement {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "testdata", "importers", "ofx", name))
	if err != nil {
		t.Fatal(err)
	}
	st, err := ofx.Importer{}.Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func (l *ledger) plan(account int64, st importers.Statement) importers.ImportPlan {
	l.t.Helper()
	p, err := importers.Plan(l.ctx, l.conn, importers.PlanInput{AccountID: account, Statement: st, FileName: "f.ofx", FileSHA256: sha(st)})
	if err != nil {
		l.t.Fatal(err)
	}
	return p
}

func (l *ledger) commit(p importers.ImportPlan, d importers.Decisions) importers.CommitResult {
	l.t.Helper()
	r, err := importers.Commit(l.ctx, l.conn, p, d)
	if err != nil {
		l.t.Fatal(err)
	}
	return r
}

func (l *ledger) importAll(account int64, st importers.Statement) importers.CommitResult {
	l.t.Helper()
	return l.commit(l.plan(account, st), nil)
}

func (l *ledger) count(query string, args ...any) int {
	l.t.Helper()
	var n int
	if err := l.conn.QueryRow(query, args...).Scan(&n); err != nil {
		l.t.Fatal(err)
	}
	return n
}

func (l *ledger) counter() int64 {
	l.t.Helper()
	n, err := db.ChangeCounter(l.ctx, l.conn)
	if err != nil {
		l.t.Fatal(err)
	}
	return n
}

// sha is a stand-in file hash that changes with the lines, so batches look like distinct files.
func sha(st importers.Statement) string {
	return importers.Fingerprint(int64(len(st.Lines)), st.Info.PeriodStart, 0, st.Info.PeriodEnd, 0)
}

func statuses(p importers.ImportPlan) map[importers.LineStatus]int {
	out := map[importers.LineStatus]int{}
	for _, l := range p.Lines {
		out[l.Status]++
	}
	return out
}

func bankStatement(lines ...importers.StatementLine) importers.Statement {
	return importers.Statement{
		Info:  importers.StatementInfo{SourceID: "ofx", AccountKind: importers.KindBank, Currency: "BRL"},
		Lines: lines,
	}
}

func line(date string, amount int64, desc, fitid string) importers.StatementLine {
	return importers.StatementLine{Date: date, Amount: amount, Description: desc, ExternalID: fitid}
}

func TestImportSampleThenReimportIsAllDuplicates(t *testing.T) {
	l := newLedger(t)
	st := sample(t, "nubank-account.ofx")
	if len(st.Lines) != 22 {
		t.Fatalf("sample lines = %d", len(st.Lines))
	}

	p := l.plan(l.checking, st)
	if p.Counts.New != 22 || p.KindMismatch || p.SameFileBatchID != 0 {
		t.Fatalf("first plan: %+v", p.Counts)
	}
	if p.PeriodStart != "2026-03-01" || p.PeriodEnd != "2026-03-31" {
		t.Errorf("period %s..%s", p.PeriodStart, p.PeriodEnd)
	}
	var total int64
	for _, x := range st.Lines {
		total += x.Amount
	}
	if p.Balance == nil || p.Balance.LedgerBalance != total || p.Balance.StatementBalance != 123456 ||
		p.Balance.Difference != 123456-total || p.Balance.Date != "2026-03-31" {
		t.Errorf("projected balance: %+v (total %d)", p.Balance, total)
	}
	before := l.counter()
	r := l.commit(p, nil)
	if r.Created != 22 || r.Duplicate != 0 || r.Skipped != 0 || len(r.TransactionIDs) != 22 {
		t.Fatalf("commit: %+v", r)
	}
	if got := l.counter(); got != before+1 {
		t.Errorf("change counter %d -> %d, want one bump", before, got)
	}
	if r.Balance == nil || *r.Balance != *p.Balance {
		t.Errorf("balance after commit %+v, projected %+v", r.Balance, p.Balance)
	}

	// Each transaction: posted, two splits, the account and the Income/Expenses root, no tags,
	// description verbatim, linked to the batch.
	for i, id := range r.TransactionIDs {
		x := st.Lines[i]
		var desc, status string
		var batch int64
		if err := l.conn.QueryRow(`SELECT description, status, import_batch_id FROM transactions WHERE id = ?`, id).
			Scan(&desc, &status, &batch); err != nil {
			t.Fatal(err)
		}
		if desc != x.Description || status != "posted" || batch != r.BatchID {
			t.Errorf("tx %d: %q %s %d", id, desc, status, batch)
		}
		splits, _ := db.ListTransactionSplits(l.ctx, l.conn, id)
		want := l.expenses
		if x.Amount > 0 {
			want = l.income
		}
		if len(splits) != 2 || splits[0].AccountID != l.checking || *splits[0].Amount != x.Amount ||
			splits[1].AccountID != want || *splits[1].Amount != -x.Amount {
			t.Errorf("tx %d splits: %+v", id, splits)
		}
	}
	if n := l.count(`SELECT COUNT(*) FROM split_tags`); n != 0 {
		t.Errorf("%d split tags, want none", n)
	}
	lines, _ := db.ListImportLines(l.ctx, l.conn, r.BatchID)
	if len(lines) != 22 || lines[0].Outcome != db.ImportCreated || lines[0].TransactionID != r.TransactionIDs[0] {
		t.Errorf("import lines: %d %+v", len(lines), lines[0])
	}

	// The external account identifier is remembered and suggested for the next file.
	if id, err := importers.SuggestAccount(l.ctx, l.conn, st.Info); err != nil || id != l.checking {
		t.Errorf("suggested %d %v", id, err)
	}

	// Re-import: zero created, every line a duplicate pointing to its transaction, still recorded.
	p2 := l.plan(l.checking, st)
	if p2.Counts.Duplicate != 22 || p2.SameFileBatchID != r.BatchID {
		t.Fatalf("second plan: %+v same=%d", p2.Counts, p2.SameFileBatchID)
	}
	if p2.Balance.Difference != p.Balance.Difference || p2.Lines[3].MatchTransactionID != r.TransactionIDs[3] {
		t.Errorf("second plan balance %+v match %d", p2.Balance, p2.Lines[3].MatchTransactionID)
	}
	r2 := l.commit(p2, nil)
	if r2.Created != 0 || r2.Duplicate != 22 || len(r2.TransactionIDs) != 0 {
		t.Fatalf("second commit: %+v", r2)
	}
	b, _ := db.GetImportBatch(l.ctx, l.conn, r2.BatchID)
	if b.CreatedCount != 0 || b.DuplicateCount != 22 || b.Source != "ofx" {
		t.Errorf("second batch: %+v", b)
	}
	if n := l.count(`SELECT COUNT(*) FROM transactions WHERE import_batch_id IS NOT NULL`); n != 22 {
		t.Errorf("%d imported transactions", n)
	}
}

func TestIdenticalLinesAreToldApartByOccurrence(t *testing.T) {
	toll := func(fitid string) importers.StatementLine {
		return line("2026-03-07", -540, "Compra no débito - PEDAGIO", fitid)
	}
	other := line("2026-03-08", -1000, "Mercado", "")
	cases := []struct {
		name         string
		first, again []importers.StatementLine
		wantNew      []int // indexes of `again` that are new
	}{
		{"same file, no FITID", []importers.StatementLine{toll(""), toll(""), toll("")},
			[]importers.StatementLine{toll(""), toll(""), toll("")}, nil},
		{"one more, no FITID", []importers.StatementLine{toll(""), toll(""), toll("")},
			[]importers.StatementLine{toll(""), toll(""), other, toll(""), toll("")}, []int{2, 4}},
		{"same file, repeated FITID", []importers.StatementLine{toll("F"), toll("F"), toll("F")},
			[]importers.StatementLine{toll("F"), toll("F"), toll("F")}, nil},
		{"one more, repeated FITID", []importers.StatementLine{toll("F"), toll("F"), toll("F")},
			[]importers.StatementLine{toll("F"), toll("F"), toll("F"), toll("F")}, []int{3}},
		{"FITID is not the key alone", []importers.StatementLine{toll("F")},
			[]importers.StatementLine{toll("F"), line("2026-03-07", -27, "IOF", "F"), line("2026-03-09", 540, "Estorno", "F")},
			[]int{1, 2}},
		{"whitespace and case are normalized", []importers.StatementLine{toll("")},
			[]importers.StatementLine{line("2026-03-07", -540, "  compra NO débito -   pedagio ", "")}, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			l := newLedger(t)
			l.importAll(l.checking, bankStatement(c.first...))
			p := l.plan(l.checking, bankStatement(c.again...))
			var gotNew []int
			for _, x := range p.Lines {
				switch x.Status {
				case importers.StatusNew:
					gotNew = append(gotNew, x.Index)
				case importers.StatusDuplicate:
				default:
					t.Errorf("line %d: %s", x.Index, x.Status)
				}
			}
			if len(gotNew) != len(c.wantNew) {
				t.Fatalf("new %v, want %v", gotNew, c.wantNew)
			}
			for i := range gotNew {
				if gotNew[i] != c.wantNew[i] {
					t.Fatalf("new %v, want %v", gotNew, c.wantNew)
				}
			}
			r := l.commit(p, nil)
			if r.Created != len(c.wantNew) {
				t.Errorf("created %d", r.Created)
			}
			// And again: idempotent.
			if p3 := l.plan(l.checking, bankStatement(c.again...)); p3.Counts.Duplicate != len(c.again) {
				t.Errorf("third plan: %+v", p3.Counts)
			}
		})
	}
}

// TestOverlappingPeriodsGolden imports both samples, then files built from them with a shifted
// period: only the lines outside the overlap are new.
func TestOverlappingPeriodsGolden(t *testing.T) {
	l := newLedger(t)
	acc, card := sample(t, "nubank-account.ofx"), sample(t, "nubank-card.ofx")
	if r := l.importAll(l.checking, acc); r.Created != 22 {
		t.Fatalf("account sample: %+v", r)
	}
	pc := l.plan(l.card, card)
	if len(card.Lines) != 43 || pc.Counts.New != 42 || pc.Counts.TransferPair != 1 {
		t.Fatalf("card sample plan: %+v", pc.Counts)
	}
	if r := l.commit(pc, nil); r.Created != 43 || r.Linked != 0 {
		t.Fatalf("card sample: %+v", r)
	}

	cases := []struct {
		name    string
		account int64
		base    importers.Statement
		keep    func(date string) bool
		extra   []importers.StatementLine
		start   string
		end     string
	}{
		{"account shifted forward", l.checking, acc, func(d string) bool { return d >= "2026-03-15" },
			[]importers.StatementLine{
				line("2026-04-01", -1990, "Compra no débito - EXEMPLO PADARIA", "new-a1"),
				line("2026-04-02", 50000, "Transferência recebida pelo Pix - EXEMPLO", "new-a2"),
				line("2026-04-02", -540, "Compra no débito - EXEMPLO PEDAGIO S.A*ATM TMOB", ""),
			}, "2026-03-15", "2026-04-05"},
		{"card shifted backward", l.card, card, func(d string) bool { return d <= "2026-03-20" },
			[]importers.StatementLine{
				line("2026-03-03", -4590, "EXEMPLO RESTAURANTE", "new-c1"),
				line("2026-03-05", -1200, "EXEMPLO APP TRANSPORTE", "new-c2"),
			}, "2026-03-01", "2026-03-20"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			st := importers.Statement{Info: c.base.Info}
			st.Info.PeriodStart, st.Info.PeriodEnd, st.Info.Balance = c.start, c.end, nil
			kept := 0
			for _, x := range c.base.Lines {
				if c.keep(x.Date) {
					st.Lines = append(st.Lines, x)
					kept++
				}
			}
			if kept == 0 || kept == len(c.base.Lines) {
				t.Fatalf("overlap of %d lines is not a real overlap", kept)
			}
			st.Lines = append(st.Lines, c.extra...)
			p := l.plan(c.account, st)
			for _, x := range p.Lines {
				wantNew := x.Index >= kept
				if (x.Status == importers.StatusNew) != wantNew || (!wantNew && x.Status != importers.StatusDuplicate) {
					t.Errorf("line %d (%s %d %q): %s", x.Index, x.Line.Date, x.Line.Amount, x.Line.Description, x.Status)
				}
			}
			r := l.commit(p, nil)
			if r.Created != len(c.extra) || r.Duplicate != kept {
				t.Errorf("commit: %+v, want %d created and %d duplicates", r, len(c.extra), kept)
			}
		})
	}
	if n := l.count(`SELECT COUNT(*) FROM transactions WHERE import_batch_id IS NOT NULL`); n != 22+43+5 {
		t.Errorf("%d imported transactions", n)
	}
}

func TestPossibleDuplicateOfManualEntry(t *testing.T) {
	cases := []struct {
		name     string
		kind     bookkeeping.EntryKind
		amount   int64
		date     string
		status   string
		wantFlag bool
	}{
		{"same amount, 3 days later", bookkeeping.EntryExpense, 4990, "2026-03-13", "", true},
		{"same amount, 3 days earlier", bookkeeping.EntryExpense, 4990, "2026-03-07", "", true},
		{"same amount, 4 days away", bookkeeping.EntryExpense, 4990, "2026-03-14", "", false},
		{"other amount", bookkeeping.EntryExpense, 4991, "2026-03-10", "", false},
		{"opposite sign", bookkeeping.EntryIncome, 4990, "2026-03-10", "", false},
		{"forecast entry never counts", bookkeeping.EntryExpense, 4990, "2026-03-10", bookkeeping.StatusForecast, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			l := newLedger(t)
			var manual int64
			var err error
			if c.status == bookkeeping.StatusForecast {
				manual, err = bookkeeping.PostTransaction(l.ctx, l.conn, bookkeeping.TransactionInput{
					Date: c.date, Status: c.status, Description: "Previsto",
					Splits: []bookkeeping.SplitInput{
						{AccountID: l.checking, Amount: bookkeeping.Amt(-c.amount)},
						{AccountID: l.expenses, Amount: bookkeeping.Amt(c.amount)},
					}})
			} else {
				in := bookkeeping.EntryInput{Kind: c.kind, Amount: c.amount, Date: c.date, Description: "Mercado"}
				if c.kind == bookkeeping.EntryExpense {
					in.FromID = l.checking
				} else {
					in.ToID = l.checking
				}
				manual, err = bookkeeping.PostEntry(l.ctx, l.conn, in)
			}
			if err != nil {
				t.Fatal(err)
			}
			st := bankStatement(line("2026-03-10", -4990, "Compra no débito - MERCADO", "m1"))
			p := l.plan(l.checking, st)
			x := p.Lines[0]
			if !c.wantFlag {
				if x.Status != importers.StatusNew || x.Default != importers.ActionCreate {
					t.Fatalf("line: %+v", x)
				}
				return
			}
			if x.Status != importers.StatusPossibleDuplicate || x.MatchTransactionID != manual || x.Default != importers.ActionSkip {
				t.Fatalf("line: %+v", x)
			}
			if p.Balance != nil {
				t.Errorf("no statement balance, got %+v", p.Balance)
			}

			// Skipped by default: recorded, linked to the manual entry, nothing created.
			r := l.commit(p, nil)
			if r.Skipped != 1 || r.Created != 0 {
				t.Fatalf("default commit: %+v", r)
			}
			lines, _ := db.ListImportLines(l.ctx, l.conn, r.BatchID)
			if lines[0].Outcome != db.ImportSkipped || lines[0].TransactionID != manual {
				t.Errorf("skipped line: %+v", lines[0])
			}

			// Next time it is still a possible duplicate; the user forces it in.
			p = l.plan(l.checking, st)
			if p.Lines[0].Status != importers.StatusPossibleDuplicate {
				t.Fatalf("after skip: %+v", p.Lines[0])
			}
			r = l.commit(p, importers.Decisions{0: importers.ActionCreate})
			if r.Created != 1 {
				t.Fatalf("forced commit: %+v", r)
			}
			// Then it is an exact duplicate, and the manual entry no longer looks like a candidate.
			if p = l.plan(l.checking, st); p.Lines[0].Status != importers.StatusDuplicate {
				t.Errorf("after force: %+v", p.Lines[0])
			}
		})
	}
}

func TestPossibleDuplicateClaimsEachEntryOnce(t *testing.T) {
	l := newLedger(t)
	manual, err := bookkeeping.PostEntry(l.ctx, l.conn, bookkeeping.EntryInput{
		Kind: bookkeeping.EntryExpense, Amount: 1000, FromID: l.checking, Date: "2026-03-10"})
	if err != nil {
		t.Fatal(err)
	}
	p := l.plan(l.checking, bankStatement(
		line("2026-03-08", -1000, "A", ""), line("2026-03-10", -1000, "B", ""), line("2026-03-11", -1000, "C", "")))
	got := []importers.LineStatus{p.Lines[0].Status, p.Lines[1].Status, p.Lines[2].Status}
	if got[0] != importers.StatusPossibleDuplicate || got[1] != importers.StatusNew || got[2] != importers.StatusNew ||
		p.Lines[0].MatchTransactionID != manual {
		t.Errorf("statuses %v (first match wins in file order)", got)
	}
}

func TestTransferPair(t *testing.T) {
	for _, link := range []bool{true, false} {
		name := map[bool]string{true: "linked", false: "imported as usual"}[link]
		t.Run(name, func(t *testing.T) {
			l := newLedger(t)
			acc, card := sample(t, "nubank-account.ofx"), sample(t, "nubank-card.ofx")
			ra := l.importAll(l.checking, acc)
			var earlier int64
			for i, x := range acc.Lines {
				if x.ExternalID == paymentFITID {
					earlier = ra.TransactionIDs[i]
				}
			}
			p := l.plan(l.card, card)
			idx := -1
			for _, x := range p.Lines {
				if x.Status == importers.StatusTransferPair {
					idx = x.Index
				}
			}
			if idx < 0 || p.Lines[idx].Line.ExternalID != paymentFITID || p.Lines[idx].MatchTransactionID != earlier ||
				p.Lines[idx].MatchAccountID != l.checking || p.Lines[idx].Default != importers.ActionCreate {
				t.Fatalf("pair: %d %+v", idx, p.Counts)
			}
			d := importers.Decisions{}
			if link {
				d[idx] = importers.ActionLink
			}
			r := l.commit(p, d)
			splits, _ := db.ListTransactionSplits(l.ctx, l.conn, earlier)
			if link {
				if r.Created != 43 || r.Linked != 1 || len(r.TransactionIDs) != 42 {
					t.Fatalf("commit: %+v", r)
				}
				if len(splits) != 2 || splits[0].AccountID != l.checking || *splits[0].Amount != -74230 ||
					splits[1].AccountID != l.card || *splits[1].Amount != 74230 {
					t.Errorf("earlier transaction not a transfer: %+v", splits)
				}
				lines, _ := db.ListImportLines(l.ctx, l.conn, r.BatchID)
				if lines[idx].Outcome != db.ImportCreated || lines[idx].TransactionID != earlier {
					t.Errorf("linked line: %+v", lines[idx])
				}
			} else {
				if r.Created != 43 || r.Linked != 0 || len(r.TransactionIDs) != 43 || splits[1].AccountID != l.expenses {
					t.Fatalf("commit: %+v %+v", r, splits)
				}
			}
			// Re-importing the card file finds the payment as an exact duplicate either way.
			if p2 := l.plan(l.card, card); p2.Counts.Duplicate != 43 {
				t.Errorf("re-import: %+v", p2.Counts)
			}
			// And the account file too: the transfer is still the account's own import.
			if p3 := l.plan(l.checking, acc); p3.Counts.Duplicate != 22 {
				t.Errorf("account re-import: %+v", p3.Counts)
			}
		})
	}
}

// A payment the user already turned into a transfer to the card by hand is no longer a pair to
// link; the card line is then a possible duplicate of it (it did not come from an import into the
// card), so the payment is not counted twice.
func TestPaymentAlreadyATransferIsAPossibleDuplicate(t *testing.T) {
	l := newLedger(t)
	acc, card := sample(t, "nubank-account.ofx"), sample(t, "nubank-card.ofx")
	ra := l.importAll(l.checking, acc)
	var earlier int64
	for i, x := range acc.Lines {
		if x.ExternalID == paymentFITID {
			earlier = ra.TransactionIDs[i]
		}
	}
	if err := bookkeeping.UpdateTransaction(l.ctx, l.conn, earlier, bookkeeping.EntryInput{
		Kind: bookkeeping.EntryTransfer, Amount: 74230, FromID: l.checking, ToID: l.card, Date: "2026-03-17",
	}); err != nil {
		t.Fatal(err)
	}
	p := l.plan(l.card, card)
	if p.Counts.TransferPair != 0 || p.Counts.PossibleDuplicate != 1 {
		t.Fatalf("plan: %+v", p.Counts)
	}
	for _, x := range p.Lines {
		if x.Status == importers.StatusPossibleDuplicate && (x.Line.ExternalID != paymentFITID || x.MatchTransactionID != earlier) {
			t.Errorf("possible duplicate: %+v", x)
		}
	}
	if r := l.commit(p, nil); r.Created != 42 || r.Skipped != 1 {
		t.Errorf("commit: %+v", r)
	}
}

func TestTargetAccountRules(t *testing.T) {
	cardFile := importers.Statement{
		Info:  importers.StatementInfo{SourceID: "ofx", AccountKind: importers.KindCreditCard},
		Lines: []importers.StatementLine{line("2026-03-10", -1000, "X", "")},
	}
	cases := []struct {
		name    string
		target  func(l *ledger) int64
		st      importers.Statement
		confirm bool
		want    error
	}{
		{"card file into a bank account", func(l *ledger) int64 { return l.checking }, cardFile, false, importers.ErrKindMismatch},
		{"bank file into a card", func(l *ledger) int64 { return l.card }, bankStatement(cardFile.Lines...), false, importers.ErrKindMismatch},
		{"card file into a cash account", func(l *ledger) int64 { return l.account("Carteira", bookkeeping.KindCash) }, cardFile, false, importers.ErrKindMismatch},
		{"closed account", func(l *ledger) int64 {
			id := l.account("Antiga", bookkeeping.KindChecking)
			if err := bookkeeping.SetAccountClosed(l.ctx, l.conn, id, true); err != nil {
				l.t.Fatal(err)
			}
			return id
		}, bankStatement(cardFile.Lines...), true, importers.ErrAccountClosed},
		{"placeholder account", func(l *ledger) int64 {
			id := l.account("Grupo", bookkeeping.KindChecking)
			if err := bookkeeping.SetAccountPlaceholder(l.ctx, l.conn, id, true); err != nil {
				l.t.Fatal(err)
			}
			return id
		}, bankStatement(cardFile.Lines...), true, importers.ErrAccountPlaceholder},
		{"expenses root", func(l *ledger) int64 { return l.expenses }, bankStatement(cardFile.Lines...), true, importers.ErrAccountNotReal},
		{"missing account", func(l *ledger) int64 { return 9999 }, bankStatement(cardFile.Lines...), true, importers.ErrAccountNotFound},
		{"other currency", func(l *ledger) int64 { return l.checking }, importers.Statement{
			Info: importers.StatementInfo{SourceID: "ofx", AccountKind: importers.KindBank, Currency: "USD"}, Lines: cardFile.Lines,
		}, false, importers.ErrUnsupportedCurrency},
		{"no lines", func(l *ledger) int64 { return l.checking }, bankStatement(), false, importers.ErrNoLines},
		{"invalid date", func(l *ledger) int64 { return l.checking }, bankStatement(line("2026-02-30", 1, "X", "")), false, importers.ErrInvalidLine},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			l := newLedger(t)
			target := c.target(l)
			before := l.counter()
			// confirm is set where confirming the kind must not lift the refusal.
			_, err := importers.Plan(l.ctx, l.conn, importers.PlanInput{AccountID: target, Statement: c.st, FileSHA256: sha(c.st), ConfirmKind: c.confirm})
			if !errors.Is(err, c.want) {
				t.Fatalf("plan: %v, want %v", err, c.want)
			}
			if l.counter() != before {
				t.Error("Plan wrote something")
			}
			if c.want != importers.ErrKindMismatch {
				return
			}
			// Confirming the kind goes ahead and says so.
			in := importers.PlanInput{AccountID: target, Statement: c.st, FileSHA256: sha(c.st), ConfirmKind: true}
			p, err := importers.Plan(l.ctx, l.conn, in)
			if err != nil || !p.KindMismatch {
				t.Fatalf("confirmed plan: %v %+v", err, p.KindMismatch)
			}
			if r, err := importers.Commit(l.ctx, l.conn, p, nil); err != nil || r.Created != 1 {
				t.Fatalf("confirmed commit: %v %+v", err, r)
			}
		})
	}
}

func TestCommitIsAtomic(t *testing.T) {
	l := newLedger(t)
	st := sample(t, "nubank-account.ofx")
	p := l.plan(l.checking, st)
	// Fail the write of the fifth line, after four transactions were already created.
	if _, err := l.conn.Exec(`CREATE TRIGGER fail_line BEFORE INSERT ON import_lines WHEN NEW.line_no = 5
		BEGIN SELECT RAISE(ABORT, 'boom'); END`); err != nil {
		t.Fatal(err)
	}
	before := l.counter()
	if _, err := importers.Commit(l.ctx, l.conn, p, nil); err == nil {
		t.Fatal("commit succeeded")
	}
	for _, table := range []string{"import_batches", "import_lines", "transactions", "splits", "import_account_refs"} {
		if n := l.count(`SELECT COUNT(*) FROM ` + table); n != 0 {
			t.Errorf("%s has %d rows", table, n)
		}
	}
	if l.counter() != before {
		t.Error("change counter moved")
	}
	if _, err := l.conn.Exec(`DROP TRIGGER fail_line`); err != nil {
		t.Fatal(err)
	}
	if r := l.commit(p, nil); r.Created != 22 {
		t.Errorf("retry: %+v", r)
	}
}

func TestDecisionsAndStalePlans(t *testing.T) {
	l := newLedger(t)
	first := bankStatement(line("2026-03-10", -1000, "A", "a"))
	l.importAll(l.checking, first)
	st := bankStatement(line("2026-03-10", -1000, "A", "a"), line("2026-03-11", -2000, "B", "b"))
	p := l.plan(l.checking, st)

	bad := []importers.Decisions{
		{0: importers.ActionCreate}, // a duplicate is never created
		{1: importers.ActionLink},   // only transfer pairs link
		{2: importers.ActionSkip},   // no such line
		{1: "keep"},
	}
	for _, d := range bad {
		if _, err := importers.Commit(l.ctx, l.conn, p, d); !errors.Is(err, importers.ErrInvalidDecision) {
			t.Errorf("decisions %v: %v", d, err)
		}
	}
	// A new line may be skipped.
	r := l.commit(p, importers.Decisions{0: importers.ActionSkip, 1: importers.ActionSkip})
	if r.Duplicate != 1 || r.Skipped != 1 || r.Created != 0 {
		t.Errorf("skip: %+v", r)
	}

	// The ledger changes between Plan and Commit: a manual entry now looks like line B.
	p = l.plan(l.checking, st)
	if _, err := bookkeeping.PostEntry(l.ctx, l.conn, bookkeeping.EntryInput{
		Kind: bookkeeping.EntryExpense, Amount: 2000, FromID: l.checking, Date: "2026-03-12"}); err != nil {
		t.Fatal(err)
	}
	before := l.count(`SELECT COUNT(*) FROM import_batches`)
	if _, err := importers.Commit(l.ctx, l.conn, p, nil); !errors.Is(err, importers.ErrPlanStale) {
		t.Fatalf("stale commit: %v", err)
	}
	if l.count(`SELECT COUNT(*) FROM import_batches`) != before {
		t.Error("stale commit wrote a batch")
	}
}

func TestSuggestAccountSkipsClosedAccounts(t *testing.T) {
	l := newLedger(t)
	st := bankStatement(line("2026-03-10", 1000, "In", ""), line("2026-03-11", -1000, "Out", ""))
	st.Info.ExternalAccountID = "0000001-1"
	l.importAll(l.checking, st)
	if id, _ := importers.SuggestAccount(l.ctx, l.conn, st.Info); id != l.checking {
		t.Fatalf("suggested %d", id)
	}
	other := st.Info
	other.ExternalAccountID = "another"
	if id, _ := importers.SuggestAccount(l.ctx, l.conn, other); id != 0 {
		t.Errorf("unknown identifier suggested %d", id)
	}
	if err := bookkeeping.SetAccountClosed(l.ctx, l.conn, l.checking, true); err != nil {
		t.Fatal(err)
	}
	if id, _ := importers.SuggestAccount(l.ctx, l.conn, st.Info); id != 0 {
		t.Errorf("closed account suggested")
	}
}
