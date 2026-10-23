package importers_test

import (
	"math/rand"
	"strings"
	"testing"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/db"
	"financeplus/internal/importers"
)

func TestCleanDescription(t *testing.T) {
	for _, tc := range []struct {
		name, raw string
		want      importers.Cleaned
	}{
		{"pix out with a masked document", "Transferência enviada pelo Pix - JOAO EXEMPLO PEREIRA - •••.222.222-•• - NU PAGAMENTOS - IP (0260) Agência: 1 Conta: 1111111-1",
			importers.Cleaned{Kind: importers.KindPixOut, Name: "Joao Exemplo Pereira", MaskedDocument: "•••.222.222-••", Bank: "NU PAGAMENTOS - IP (0260)"}},
		{"pix in", "Transferência recebida pelo Pix - MARIA TESTE DA SILVA - •••.111.111-•• - BANCO EXEMPLO S.A. (0999) Agência: 10 Conta: 12345-6",
			importers.Cleaned{Kind: importers.KindPixIn, Name: "Maria Teste da Silva", MaskedDocument: "•••.111.111-••", Bank: "BANCO EXEMPLO S.A. (0999)"}},
		{"pix to a company: the full document is not kept, padding is collapsed",
			"Transferência enviada pelo Pix - LOJA EXEMPLO DE RELOGIOS LTDA                       - 22.222.222/0001-22 - BANCO EXEMPLO S.A. (0999) Agência: 184 Conta: 10397-6",
			importers.Cleaned{Kind: importers.KindPixOut, Name: "Loja Exemplo de Relogios Ltda", Bank: "BANCO EXEMPLO S.A. (0999)"}},
		{"pix without the usual structure", "Transferência recebida pelo Pix - Fulano", importers.Cleaned{Kind: importers.KindPixIn, Name: "Fulano"}},
		{"debit purchase", "Compra no débito - EXEMPLO PEDAGIO S.A*ATM TMOB", importers.Cleaned{Kind: importers.KindDebitPurchase, Name: "Exemplo Pedagio S.A*Atm Tmob"}},
		{"boleto", "Pagamento de boleto efetuado - ASSOCIACAO EXEMPLO DE ENSINO", importers.Cleaned{Kind: importers.KindBoleto, Name: "Associacao Exemplo de Ensino"}},
		{"card merchant", "Padaria da Praca", importers.Cleaned{Kind: importers.KindMerchant, Name: "Padaria da Praca"}},
		{"card merchant with an installment suffix", "Amazon Marketplace - Parcela 2/5", importers.Cleaned{Kind: importers.KindMerchant, Name: "Amazon Marketplace"}},
		{"merchant with a dash in its name", "Amazon BR VI - NuPay - Parcela 2/6", importers.Cleaned{Kind: importers.KindMerchant, Name: "Amazon BR VI - NuPay"}},
		{"IOF stays with its merchant", `IOF de "Servico Exemplo"`, importers.Cleaned{Kind: importers.KindIOF, Name: "Servico Exemplo"}},
		{"IOF given back", "IOF de volta de Servico Exemplo", importers.Cleaned{Kind: importers.KindIOFRefund, Name: "Servico Exemplo"}},
		{"refund", `Estorno de "Amazon Marketplace" (Amazon)`, importers.Cleaned{Kind: importers.KindRefund, Name: "Amazon Marketplace"}},
		{"own money", "Aplicação RDB", importers.Cleaned{Kind: importers.KindInternal}},
		{"statement payment", "Pagamento de fatura", importers.Cleaned{Kind: importers.KindInternal}},
		{"payment received on the card", "Pagamento recebido", importers.Cleaned{Kind: importers.KindInternal}},
		{"mercado pago pix out", "Pix enviado Padaria Exemplo Ltda ", importers.Cleaned{Kind: importers.KindPixOut, Name: "Padaria Exemplo Ltda"}},
		{"mercado pago pix in", "Pix recebido Maria Teste da Silva ", importers.Cleaned{Kind: importers.KindPixIn, Name: "Maria Teste da Silva"}},
		{"mercado pago pix refund", "Estorno Pix enviado Padaria Exemplo Ltda ", importers.Cleaned{Kind: importers.KindRefund, Name: "Padaria Exemplo Ltda"}},
		{"mercado pago yield has no payee", "Rendimentos ", importers.Cleaned{Kind: importers.KindYield}},
		{"mercado pago statement payment", "Pagamento de fatura do cartao ", importers.Cleaned{Kind: importers.KindInternal}},
		{"mercado pago invoice payment", "Pagamento da fatura de fevereiro/2026", importers.Cleaned{Kind: importers.KindInternal}},
		{"mercado pago card refund", "Estorno Livraria Inventada", importers.Cleaned{Kind: importers.KindRefund, Name: "Livraria Inventada"}},
		{"mercado pago card devolução", "Devolução Farmácia Exemplo", importers.Cleaned{Kind: importers.KindRefund, Name: "Farmácia Exemplo"}},
		{"mercado pago card installment", "Loja Teste Eletro Parcela 2 de 6", importers.Cleaned{Kind: importers.KindMerchant, Name: "Loja Teste Eletro"}},
		{"mercado pago card IOF has no payee", "IOF de compra internacional", importers.Cleaned{Kind: importers.KindIOF}},
		{"mercado pago card interest", "Juros do rotativo", importers.Cleaned{Kind: importers.KindCharge}},
		{"mercado pago card late fee", "Multa por atraso", importers.Cleaned{Kind: importers.KindCharge}},
		{"annual fee", "Anuidade 3 de 12", importers.Cleaned{Kind: importers.KindCharge}},
		{"a merchant that starts like a charge word", "MULTASHOP UTILIDADES", importers.Cleaned{Kind: importers.KindMerchant, Name: "Multashop Utilidades"}},
		{"empty", "  ", importers.Cleaned{Kind: importers.KindMerchant}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := importers.CleanDescription(tc.raw); got != tc.want {
				t.Errorf("CleanDescription(%q)\n got  %+v\n want %+v", tc.raw, got, tc.want)
			}
		})
	}
}

// Overlapping aliases resolve the same way whatever order they are listed in: the most specific
// match type, then the longer pattern, then the older alias.
func TestResolveAliasIsDeterministic(t *testing.T) {
	aliases := []db.PayeeAlias{
		{ID: 1, Pattern: "amazon", MatchType: db.AliasContains, PayeeID: 10},
		{ID: 2, Pattern: "amazon marketplace", MatchType: db.AliasContains, PayeeID: 11},
		{ID: 3, Pattern: "amaz", MatchType: db.AliasStartsWith, PayeeID: 12},
		{ID: 4, Pattern: "amazon mark", MatchType: db.AliasStartsWith, PayeeID: 13},
		{ID: 5, Pattern: "amazon marketplace", MatchType: db.AliasEquals, PayeeID: 14},
		{ID: 6, Pattern: "amazon marketplace", MatchType: db.AliasEquals, PayeeID: 15}, // unreachable twin: never created, ids still order it
		{ID: 7, Pattern: "marketplace", MatchType: db.AliasContains, PayeeID: 16},
	}
	for _, tc := range []struct {
		name string
		keys []string
		drop []int64 // aliases removed first
		want int64
	}{
		{"equals beats everything", []string{"amazon marketplace"}, nil, 5},
		{"older twin wins a tie", []string{"amazon marketplace"}, []int64{5}, 6},
		{"then a longer starts_with", []string{"amazon marketplace"}, []int64{5, 6}, 4},
		{"then a shorter starts_with", []string{"amazon marketplace"}, []int64{5, 6, 4}, 3},
		{"contains: longer pattern first", []string{"amazon marketplace"}, []int64{5, 6, 4, 3}, 2},
		{"contains: then the other", []string{"amazon marketplace"}, []int64{5, 6, 4, 3, 2}, 7},
		{"a longer text only reaches contains", []string{"the amazon marketplace store"}, nil, 2},
		{"any of the keys may match", []string{`iof de "x"`, "marketplace"}, nil, 7},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var list []db.PayeeAlias
			for _, a := range aliases {
				dropped := false
				for _, d := range tc.drop {
					dropped = dropped || d == a.ID
				}
				if !dropped {
					list = append(list, a)
				}
			}
			for seed := int64(0); seed < 20; seed++ {
				shuffled := append([]db.PayeeAlias(nil), list...)
				rand.New(rand.NewSource(seed)).Shuffle(len(shuffled), func(i, j int) { shuffled[i], shuffled[j] = shuffled[j], shuffled[i] })
				got, ok := importers.ResolveAlias(shuffled, tc.keys...)
				if !ok || got.ID != tc.want {
					t.Fatalf("seed %d: got %+v (%v), want alias %d", seed, got, ok, tc.want)
				}
			}
		})
	}
	if _, ok := importers.ResolveAlias(aliases, "padaria"); ok {
		t.Error("an alias matched text it does not contain")
	}
	if _, ok := importers.ResolveAlias(aliases, ""); ok {
		t.Error("an empty key matched")
	}
}

func proposalOf(p importers.ImportPlan, desc string) importers.PayeeProposal {
	for _, l := range p.Lines {
		if l.Line.Description == desc {
			return l.Payee
		}
	}
	return importers.PayeeProposal{Source: "missing"}
}

// The proposals on the two Nubank samples: Pix in and out, debit purchases, card merchants with an
// installment suffix, IOF lines attached to their merchant, refunds, and no payee for own money.
func TestPayeeProposalsOnTheSamples(t *testing.T) {
	l := newLedger(t)
	acc := l.plan(l.checking, sample(t, "nubank-account.ofx"))
	card := l.plan(l.card, sample(t, "nubank-card.ofx"))

	want := func(p importers.ImportPlan, desc string, source importers.PayeeSource, name string) {
		t.Helper()
		got := proposalOf(p, desc)
		if got.Source != source || got.Name != name {
			t.Errorf("%q: proposal = %q %q, want %q %q", desc, got.Source, got.Name, source, name)
		}
	}
	want(acc, "Compra no débito - EXEMPLO PEDAGIO S.A*ATM TMOB", importers.PayeeNew, "Exemplo Pedagio S.A*Atm Tmob")
	want(acc, "Pagamento de boleto efetuado - ASSOCIACAO EXEMPLO DE ENSINO", importers.PayeeNew, "Associacao Exemplo de Ensino")
	want(acc, "Pagamento de fatura", importers.PayeeNone, "")
	want(acc, "Resgate RDB", importers.PayeeNone, "")
	want(acc, "Crédito em conta", importers.PayeeNone, "")
	want(card, "Amazon Marketplace - Parcela 2/5", importers.PayeeNew, "Amazon Marketplace")
	want(card, `IOF de "Servico Exemplo"`, importers.PayeeNew, "Servico Exemplo")
	want(card, "IOF de volta de Servico Exemplo", importers.PayeeNew, "Servico Exemplo")
	want(card, `Estorno de "Amazon Marketplace" (Amazon)`, importers.PayeeNew, "Amazon Marketplace")
	want(card, "Pagamento recebido", importers.PayeeNone, "")

	pix := 0
	for _, line := range acc.Lines {
		if strings.HasPrefix(line.Line.Description, "Transferência") {
			pix++
			if line.Payee.Source != importers.PayeeNew || line.Payee.Name == "" || strings.Contains(line.Payee.Name, " - ") {
				t.Errorf("pix %q: %+v", line.Line.Description, line.Payee)
			}
			// Only a masked document is ever kept.
			if d := line.Payee.Cleaned.MaskedDocument; d != "" && !strings.Contains(d, "•") {
				t.Errorf("a full document was kept: %q", d)
			}
		}
	}
	if pix != 8 {
		t.Errorf("pix lines = %d", pix)
	}
	// The raw description is never changed by the proposal.
	for _, line := range card.Lines {
		if line.Line.Description != sample(t, "nubank-card.ofx").Lines[line.Index].Description {
			t.Errorf("line %d description changed", line.Index)
		}
	}
	// Every card line that names a merchant has a proposal; installments and IOF share the merchant name.
	for _, line := range card.Lines {
		if line.Line.Description != "Pagamento recebido" && line.Payee.Source != importers.PayeeNew {
			t.Errorf("card line %q has no proposal: %+v", line.Line.Description, line.Payee)
		}
	}
}

func (l *ledger) payeeOf(tx int64) string {
	l.t.Helper()
	var name *string
	if err := l.conn.QueryRow(`SELECT p.name FROM transactions t LEFT JOIN payees p ON p.id = t.payee_id WHERE t.id = ?`, tx).Scan(&name); err != nil {
		l.t.Fatal(err)
	}
	if name == nil {
		return ""
	}
	return *name
}

// applyProposals accepts every proposal as it is, remembering the new ones.
func applyProposals(p importers.ImportPlan) importers.PayeeChoices {
	out := importers.PayeeChoices{}
	for _, line := range p.Lines {
		switch line.Payee.Source {
		case importers.PayeeNew:
			out[line.Index] = importers.PayeeChoice{Name: line.Payee.Name, Remember: true}
		case importers.PayeeFromAlias, importers.PayeeExisting:
			out[line.Index] = importers.PayeeChoice{PayeeID: line.Payee.PayeeID}
		}
	}
	return out
}

func (l *ledger) commitWithPayees(p importers.ImportPlan, c importers.PayeeChoices) importers.CommitResult {
	l.t.Helper()
	r, err := importers.Commit(l.ctx, l.conn, p, nil, importers.WithPayees(c))
	if err != nil {
		l.t.Fatal(err)
	}
	return r
}

func TestCommitAssignsPayeesAndRemembersAliases(t *testing.T) {
	l := newLedger(t)
	cardStmt := sample(t, "nubank-card.ofx")
	p := l.plan(l.card, cardStmt)
	r := l.commitWithPayees(p, applyProposals(p))

	// Without a choice a line has no payee; with one it has, and the raw description is untouched.
	byDesc := map[string]int64{}
	for i, line := range p.Lines {
		byDesc[line.Line.Description] = r.TransactionIDs[i]
	}
	if got := l.payeeOf(byDesc["Amazon Marketplace - Parcela 2/5"]); got != "Amazon Marketplace" {
		t.Errorf("payee = %q", got)
	}
	if l.payeeOf(byDesc["Pagamento recebido"]) != "" {
		t.Error("a line without a proposal got a payee")
	}
	// IOF and the refund end up on the merchant's payee; the many Amazon Marketplace lines share one.
	if l.payeeOf(byDesc[`IOF de "Servico Exemplo"`]) != "Servico Exemplo" || l.payeeOf(byDesc["IOF de volta de Servico Exemplo"]) != "Servico Exemplo" {
		t.Error("IOF lines are not attached to their merchant")
	}
	if l.count(`SELECT COUNT(*) FROM payees WHERE name = 'Amazon Marketplace'`) != 1 {
		t.Error("the same name created more than one payee")
	}
	var desc string
	if err := l.conn.QueryRow(`SELECT description FROM transactions WHERE id = ?`, byDesc["Amazon Marketplace - Parcela 2/5"]).Scan(&desc); err != nil || desc != "Amazon Marketplace - Parcela 2/5" {
		t.Errorf("stored description = %q %v", desc, err)
	}

	// "Remember" saved an alias per distinct name, created from this batch.
	if n := l.count(`SELECT COUNT(*) FROM payee_aliases WHERE match_type = 'equals' AND created_from_batch_id = ?`, r.BatchID); n < 5 {
		t.Errorf("aliases = %d", n)
	}
	// The next statement proposes the saved payees from the alias, installments included.
	st := importers.Statement{Info: cardStmt.Info, Lines: []importers.StatementLine{
		{Date: "2026-12-01", Amount: -1000, Description: "Amazon Marketplace - Parcela 3/5", ExternalID: "x1"},
		{Date: "2026-12-02", Amount: -1, Description: `IOF de "Servico Exemplo"`, ExternalID: "x2"},
	}}
	next := l.plan(l.card, st)
	for _, line := range next.Lines {
		if line.Payee.Source != importers.PayeeFromAlias || line.Payee.AliasID == 0 || line.Payee.PayeeID == 0 {
			t.Errorf("%q: %+v", line.Line.Description, line.Payee)
		}
	}
	// Without Remember only the line gets the payee.
	before := l.count(`SELECT COUNT(*) FROM payee_aliases`)
	one := importers.Statement{Info: cardStmt.Info, Lines: []importers.StatementLine{
		{Date: "2026-12-05", Amount: -500, Description: "Mercado Unico", ExternalID: "y1"},
	}}
	pp := l.plan(l.card, one)
	l.commitWithPayees(pp, importers.PayeeChoices{0: {Name: "Mercado Unico"}})
	if l.count(`SELECT COUNT(*) FROM payee_aliases`) != before || l.count(`SELECT COUNT(*) FROM payees WHERE name = 'Mercado Unico'`) != 1 {
		t.Error("a choice without Remember created an alias, or did not create the payee")
	}
	// Next time that name is a payee that already exists, but with no alias.
	if got := l.plan(l.card, one).Lines[0].Payee; got.Source != importers.PayeeExisting || got.AliasID != 0 {
		t.Errorf("proposal = %+v", got)
	}
}

// The user can pick another payee than the proposal; remembering then points the alias at it.
func TestCommitRememberRepointsAnAlias(t *testing.T) {
	l := newLedger(t)
	other, err := bookkeeping.CreatePayee(l.ctx, l.conn, "Lojas Amazon")
	if err != nil {
		t.Fatal(err)
	}
	st := importers.Statement{Info: sample(t, "nubank-card.ofx").Info, Lines: []importers.StatementLine{
		{Date: "2026-12-01", Amount: -1000, Description: "Amazon Marketplace - Parcela 1/5", ExternalID: "a1"},
	}}
	p := l.plan(l.card, st)
	l.commitWithPayees(p, importers.PayeeChoices{0: {Name: "Amazon Marketplace", Remember: true}})
	st2 := importers.Statement{Info: st.Info, Lines: []importers.StatementLine{
		{Date: "2026-12-02", Amount: -2000, Description: "Amazon Marketplace - Parcela 2/5", ExternalID: "a2"},
	}}
	p2 := l.plan(l.card, st2)
	if p2.Lines[0].Payee.Source != importers.PayeeFromAlias {
		t.Fatalf("proposal = %+v", p2.Lines[0].Payee)
	}
	r := l.commitWithPayees(p2, importers.PayeeChoices{0: {PayeeID: other.ID, Remember: true}})
	if l.payeeOf(r.TransactionIDs[0]) != "Lojas Amazon" {
		t.Error("the chosen payee was not used")
	}
	if l.count(`SELECT COUNT(*) FROM payee_aliases`) != 1 {
		t.Error("remembering again created a second alias for the same text")
	}
	st3 := importers.Statement{Info: st.Info, Lines: []importers.StatementLine{
		{Date: "2026-12-03", Amount: -3000, Description: "Amazon Marketplace - Parcela 3/5", ExternalID: "a3"},
	}}
	if got := l.plan(l.card, st3).Lines[0].Payee; got.PayeeID != other.ID || got.Source != importers.PayeeFromAlias {
		t.Errorf("proposal = %+v", got)
	}
	// A choice for a line that does not exist is refused, nothing is written.
	n := l.count(`SELECT COUNT(*) FROM import_batches`)
	if _, err := importers.Commit(l.ctx, l.conn, p2, nil, importers.WithPayees(importers.PayeeChoices{5: {Name: "x"}})); err == nil {
		t.Error("an out of range payee choice was accepted")
	}
	if l.count(`SELECT COUNT(*) FROM import_batches`) != n {
		t.Error("a refused commit wrote a batch")
	}
}

// A payee given during the import is not an edit made afterwards: the undo warns only about
// payees changed or removed later.
func TestUndoDoesNotWarnAboutPayeesAssignedByTheImport(t *testing.T) {
	l := newLedger(t)
	p := l.plan(l.checking, sample(t, "nubank-account.ofx"))
	r := l.commitWithPayees(p, applyProposals(p))
	withPayee := 0
	for _, id := range r.TransactionIDs {
		if l.payeeOf(id) != "" {
			withPayee++
		}
	}
	if withPayee == 0 {
		t.Fatal("no transaction got a payee")
	}

	prev, err := bookkeeping.PreviewUndo(l.ctx, l.conn, r.BatchID)
	if err != nil || prev.Delete != 22 || prev.Edited != 0 || prev.NeedsConfirmation() {
		t.Fatalf("preview = %+v %v", prev, err)
	}

	// Changing the payee of one, and removing the payee of another, are edits.
	var assigned []int64
	for _, id := range r.TransactionIDs {
		if l.payeeOf(id) != "" {
			assigned = append(assigned, id)
		}
	}
	someone, err := bookkeeping.CreatePayee(l.ctx, l.conn, "Outra Pessoa")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SetTransactionPayee(l.ctx, l.conn, assigned[0], &someone.ID); err != nil {
		t.Fatal(err)
	}
	if err := db.SetTransactionPayee(l.ctx, l.conn, assigned[1], nil); err != nil {
		t.Fatal(err)
	}
	prev, err = bookkeeping.PreviewUndo(l.ctx, l.conn, r.BatchID)
	if err != nil || prev.Edited != 2 || !prev.NeedsConfirmation() {
		t.Fatalf("preview after edits = %+v %v", prev, err)
	}
	// A payee on a line that had none is an edit too.
	var bare int64
	for _, id := range r.TransactionIDs {
		if l.payeeOf(id) == "" {
			bare = id
			break
		}
	}
	if err := db.SetTransactionPayee(l.ctx, l.conn, bare, &someone.ID); err != nil {
		t.Fatal(err)
	}
	if prev, _ = bookkeeping.PreviewUndo(l.ctx, l.conn, r.BatchID); prev.Edited != 3 {
		t.Fatalf("edited = %d, want 3", prev.Edited)
	}
}

// Merging the payee an import assigned keeps the undo quiet.
func TestUndoStaysQuietAfterAPayeeMerge(t *testing.T) {
	l := newLedger(t)
	p := l.plan(l.checking, sample(t, "nubank-account.ofx"))
	r := l.commitWithPayees(p, applyProposals(p))
	var from, into int64
	rows, err := l.conn.Query(`SELECT DISTINCT payee_id FROM transactions WHERE payee_id IS NOT NULL ORDER BY payee_id`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		if from == 0 {
			from = id
		} else if into == 0 {
			into = id
		}
	}
	rows.Close()
	if _, err := bookkeeping.MergePayees(l.ctx, l.conn, from, into); err != nil {
		t.Fatal(err)
	}
	if prev, err := bookkeeping.PreviewUndo(l.ctx, l.conn, r.BatchID); err != nil || prev.Edited != 0 {
		t.Fatalf("preview = %+v %v", prev, err)
	}
	if _, err := bookkeeping.UndoImport(l.ctx, l.conn, r.BatchID, false); err != nil {
		t.Fatal(err)
	}
	// Payees and aliases stay after the undo.
	if l.count(`SELECT COUNT(*) FROM payees`) == 0 || l.count(`SELECT COUNT(*) FROM payee_aliases`) == 0 {
		t.Error("the undo removed payees or aliases")
	}
}
