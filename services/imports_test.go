package services

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/ledgers"
)

func readSample(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "testdata", "importers", "ofx", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestImportServiceEndToEnd(t *testing.T) {
	ctx := context.Background()
	session := ledgers.NewSession(ledgers.NewManager(t.TempDir()))
	t.Cleanup(func() { session.Close() })
	svc := NewImportService(session)
	accData, cardData := readSample(t, "nubank-account.ofx"), readSample(t, "nubank-card.ofx")

	if _, err := svc.Read(accData, "conta.ofx"); ToPayload(err).Code != "no_ledger_open" {
		t.Fatalf("without a ledger: %v", err)
	}
	entry, _ := session.Manager().Create(ctx, "Ana")
	if _, err := session.Open(ctx, entry.ID, ""); err != nil {
		t.Fatal(err)
	}
	accounts := NewAccountService(session)
	checking, err := accounts.Create(NewAccountInput{Name: "Nubank", Kind: "checking", GroupName: "Bancos"})
	if err != nil {
		t.Fatal(err)
	}
	card, err := accounts.Create(NewAccountInput{Name: "Nubank cartão", Kind: "credit_card", GroupName: "Cartões"})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := svc.Read([]byte("not a statement"), "x.txt"); ToPayload(err).Code != "import_unknown_format" {
		t.Errorf("unknown format: %v", err)
	}
	f, err := svc.Read(accData, "conta.ofx")
	if err != nil || f.Statement.Source != "ofx" || f.Statement.AccountKind != "bank" || f.Statement.LineCount != 22 ||
		f.SuggestedAccountID != 0 || len(f.FileSHA256) != 64 {
		t.Fatalf("read: %v %+v", err, f)
	}

	// Wrong kind: refused with a code the frontend translates, accepted once confirmed.
	_, err = svc.Plan(ImportRequest{Data: cardData, FileName: "cartao.ofx", AccountID: checking})
	if p := ToPayload(err); p.Code != "import_account_kind_mismatch" || p.Params["statement_kind"] != "credit_card" {
		t.Errorf("kind mismatch: %+v", p)
	}

	req := ImportRequest{Data: accData, FileName: "conta.ofx", AccountID: checking}
	plan, err := svc.Plan(req)
	if err != nil || plan.Counts.New != 22 || len(plan.Lines) != 22 || plan.Balance == nil ||
		plan.Lines[0].DefaultAction != "create" || len(plan.Lines[0].AllowedActions) != 2 {
		t.Fatalf("plan: %v %+v", err, plan.Counts)
	}
	res, err := svc.Commit(ImportCommitRequest{ImportRequest: req})
	if err != nil || res.Created != 22 || len(res.TransactionIDs) != 22 {
		t.Fatalf("commit: %v %+v", err, res)
	}
	if f, _ := svc.Read(accData, "conta.ofx"); f.SuggestedAccountID != checking {
		t.Errorf("suggested %d", f.SuggestedAccountID)
	}
	res, err = svc.Commit(ImportCommitRequest{ImportRequest: req})
	if err != nil || res.Created != 0 || res.Duplicate != 22 || res.TransactionIDs == nil {
		t.Fatalf("re-import: %v %+v", err, res)
	}

	// The card file: link the payment as a transfer.
	creq := ImportRequest{Data: cardData, FileName: "cartao.ofx", AccountID: card}
	plan, err = svc.Plan(creq)
	if err != nil || plan.Counts.TransferPair != 1 {
		t.Fatalf("card plan: %v %+v", err, plan.Counts)
	}
	var pair ImportPlanLine
	for _, l := range plan.Lines {
		if l.Status == "transfer_pair" {
			pair = l
		}
	}
	_, err = svc.Commit(ImportCommitRequest{ImportRequest: creq, Decisions: []ImportLineDecision{{Index: 0, Action: "link"}}})
	if p := ToPayload(err); pair.Index != 0 && p.Code != "import_invalid_decision" {
		t.Errorf("link on a plain line: %+v", p)
	}
	res, err = svc.Commit(ImportCommitRequest{ImportRequest: creq, Decisions: []ImportLineDecision{{Index: pair.Index, Action: "link"}}})
	if err != nil || res.Created != 43 || res.Linked != 1 || res.Balance == nil {
		t.Fatalf("card commit: %v %+v", err, res)
	}

	// The register can be narrowed to one batch: the card batch holds its 42 new lines (the linked
	// payment belongs to the earlier batch) and the account batch its 22.
	register := NewRegisterService(session)
	for _, c := range []struct {
		batch int64
		acct  int64
		want  int
	}{{res.BatchID, card, 42}, {1, checking, 22}} {
		page, err := register.List(RegisterQuery{AccountID: c.acct, ImportBatchID: &c.batch, Limit: 100})
		if err != nil || page.Total != c.want {
			t.Errorf("register of batch %d: %v total %d, want %d", c.batch, err, page.Total, c.want)
		}
	}

	conn, _ := session.DB()
	if issues, err := bookkeeping.CheckIntegrity(ctx, conn); err != nil || len(issues) != 0 {
		t.Errorf("integrity: %v %v", issues, err)
	}
}

// Payees through the service: the review proposes them, the commit applies the user's choices and
// remembers an alias, the next review proposes from it, and the alias can be managed afterwards.
func TestImportServicePayeesAndAliases(t *testing.T) {
	ctx := context.Background()
	session := ledgers.NewSession(ledgers.NewManager(t.TempDir()))
	t.Cleanup(func() { session.Close() })
	entry, _ := session.Manager().Create(ctx, "Ana")
	if _, err := session.Open(ctx, entry.ID, ""); err != nil {
		t.Fatal(err)
	}
	checking, err := NewAccountService(session).Create(NewAccountInput{Name: "Nubank", Kind: "checking", GroupName: "Bancos"})
	if err != nil {
		t.Fatal(err)
	}
	svc, payees := NewImportService(session), NewPayeeService(session)
	data := readSample(t, "nubank-account.ofx")
	req := ImportRequest{Data: data, FileName: "conta.ofx", AccountID: checking}

	plan, err := svc.Plan(req)
	if err != nil {
		t.Fatal(err)
	}
	var choices []ImportLinePayee
	proposed := 0
	for _, l := range plan.Lines {
		if l.Payee.Source == "new" {
			proposed++
			choices = append(choices, ImportLinePayee{Index: l.Index, PayeeName: l.Payee.Name, Remember: true})
		} else if l.Payee.Source != "" {
			t.Errorf("line %d: unexpected source %q", l.Index, l.Payee.Source)
		}
	}
	if proposed == 0 || proposed == len(plan.Lines) {
		t.Fatalf("proposed %d of %d", proposed, len(plan.Lines))
	}
	if _, err := svc.Commit(ImportCommitRequest{ImportRequest: req, Payees: []ImportLinePayee{{Index: 99, PayeeName: "X"}}}); ToPayload(err).Code != "import_invalid_decision" {
		t.Errorf("out of range payee: %v", err)
	}
	if _, err := svc.Commit(ImportCommitRequest{ImportRequest: req, Payees: choices}); err != nil {
		t.Fatal(err)
	}

	aliases, err := payees.ListAliases()
	if err != nil || len(aliases) == 0 || aliases[0].MatchType != "equals" || aliases[0].CreatedFromBatchID == 0 || aliases[0].PayeeName == "" {
		t.Fatalf("aliases = %+v %v", aliases, err)
	}
	// The same file again: every line proposes from its alias.
	again, err := svc.Plan(req)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range again.Lines {
		if l.Payee.Source == "new" {
			t.Errorf("line %d still proposes a new payee", l.Index)
		}
	}

	// Manage: change the match type, refuse a clash, delete without touching transactions.
	a := aliases[0]
	up, err := payees.UpdateAlias(a.ID, PayeeAliasInput{Pattern: a.Pattern, MatchType: "contains", PayeeID: a.PayeeID})
	if err != nil || up.MatchType != "contains" {
		t.Fatalf("update = %+v %v", up, err)
	}
	if _, err := payees.CreateAlias(PayeeAliasInput{Pattern: a.Pattern, MatchType: "contains", PayeeID: a.PayeeID}); ToPayload(err).Code != "payee_alias_exists" {
		t.Errorf("clash: %v", err)
	}
	if _, err := payees.CreateAlias(PayeeAliasInput{Pattern: " ", MatchType: "contains", PayeeID: a.PayeeID}); ToPayload(err).Code != "payee_alias_pattern_empty" {
		t.Errorf("empty: %v", err)
	}
	conn, _ := session.DB()
	var used int
	_ = conn.QueryRow(`SELECT COUNT(*) FROM transactions WHERE payee_id = ?`, a.PayeeID).Scan(&used)
	if err := payees.DeleteAlias(a.ID); err != nil {
		t.Fatal(err)
	}
	var after int
	_ = conn.QueryRow(`SELECT COUNT(*) FROM transactions WHERE payee_id = ?`, a.PayeeID).Scan(&after)
	if used == 0 || after != used {
		t.Errorf("transactions with the payee: %d before, %d after deleting the alias", used, after)
	}
	if issues, err := bookkeeping.CheckIntegrity(ctx, conn); err != nil || len(issues) != 0 {
		t.Errorf("integrity: %v %v", issues, err)
	}
}
