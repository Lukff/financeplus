package services

import (
	"context"
	"testing"

	"financeplus/internal/ledgers"
)

func TestTransactionServiceSplitFlow(t *testing.T) {
	ctx := context.Background()
	session := ledgers.NewSession(ledgers.NewManager(t.TempDir()))
	t.Cleanup(func() { session.Close() })
	txs := NewTransactionService(session)

	if _, err := txs.Get(1); ToPayload(err).Code != "no_ledger_open" {
		t.Fatalf("without a ledger: %v", err)
	}
	entry, _ := session.Manager().Create(ctx, "Ana")
	if _, err := session.Open(ctx, entry.ID, ""); err != nil {
		t.Fatal(err)
	}
	bank, err := NewAccountService(session).Create(NewAccountInput{Name: "Nubank", Kind: "checking", GroupName: "Bancos",
		OpeningBalance: 100000, OpeningDate: "2026-10-01", OpeningAccountName: "Saldos iniciais"})
	if err != nil {
		t.Fatal(err)
	}
	conn, _ := session.DB()
	sub := func(name string) int64 {
		r, err := conn.Exec(`INSERT INTO accounts (parent_id, name, type) VALUES
			((SELECT id FROM accounts WHERE parent_id IS NULL AND type = 'expense'), ?, 'expense')`, name)
		if err != nil {
			t.Fatal(err)
		}
		id, _ := r.LastInsertId()
		return id
	}
	foodAcc, homeAcc := sub("Alimentação"), sub("Casa")
	tags := NewTagService(session)
	tree, _ := tags.List()
	cat := tree[0].ID
	food, _ := tags.CreateTag(NewTagInput{GroupID: cat, Name: "alimentação"})
	groceries, _ := tags.CreateTag(NewTagInput{GroupID: cat, ParentID: food, Name: "mercado"})
	home, _ := tags.CreateTag(NewTagInput{GroupID: cat, Name: "casa"})
	cleaning, _ := tags.CreateTag(NewTagInput{GroupID: cat, ParentID: home, Name: "limpeza"})

	in := TransactionInput{Date: "2026-10-20", Time: "10:15", Description: "Mercado", Splits: []SplitInput{
		{AccountID: bank, Amount: -30000},
		{AccountID: foodAcc, Amount: 25000, CategoryTagID: &groceries},
		{AccountID: homeAcc, Amount: 4000, CategoryTagID: &cleaning},
	}}
	_, err = txs.Create(in)
	p := ToPayload(err)
	if p.Code != "unbalanced_transaction" || p.Params["remaining"] != int64(1000) || p.Params["sum"] != int64(-1000) {
		t.Fatalf("unbalanced payload = %+v", p)
	}
	in.Splits[2].Amount = 5000
	id, err := txs.Create(in)
	if err != nil {
		t.Fatal(err)
	}
	d, err := txs.Get(id)
	if err != nil {
		t.Fatal(err)
	}
	if d.SplitCount != 3 || d.Time != "10:15" || d.Splits[0].Side != "credit" || d.Splits[1].Side != "debit" ||
		*d.Splits[0].Amount != -30000 || d.Splits[1].CategoryTag == nil || d.Splits[1].CategoryTag.Path != "alimentação > mercado" ||
		d.Splits[2].AccountPath != "Despesas > Casa" && d.Splits[2].AccountPath != "Expenses > Casa" ||
		d.Splits[0].ReconcileState != "none" || d.Splits[1].OtherTags == nil {
		t.Fatalf("detail = %+v", d)
	}

	// The register tells the frontend it is not a simple transaction.
	page, err := NewRegisterService(session).List(RegisterQuery{AccountID: bank, Limit: 10})
	if err != nil || page.Entries[0].SplitCount != 3 {
		t.Fatalf("register: %v %+v", err, page.Entries)
	}

	up := TransactionInput{Date: d.Date, Description: "Mercado e limpeza", Splits: []SplitInput{
		{ID: d.Splits[0].ID, AccountID: bank, Amount: -30000},
		{ID: d.Splits[1].ID, AccountID: foodAcc, Amount: 30000, CategoryTagID: &groceries},
	}}
	if err := txs.Update(id, up); err != nil {
		t.Fatal(err)
	}
	if n, _ := txs.Get(id); n.SplitCount != 2 || n.Time != "" || n.Splits[0].ID != d.Splits[0].ID {
		t.Fatalf("after update = %+v", n)
	}

	conn.Exec(`UPDATE splits SET reconcile_state = 'reconciled', reconcile_date = '2026-10-31' WHERE id = ?`, d.Splits[0].ID)
	up.Splits[0].Amount, up.Splits[1].Amount = -31000, 31000
	if p := ToPayload(txs.Update(id, up)); p.Code != "reconciled_split" || p.Params["transaction_id"] != id {
		t.Fatalf("reconciled payload = %+v", p)
	}
	up.ConfirmReconciled = true
	if err := txs.Update(id, up); err != nil {
		t.Fatal(err)
	}
	if ToPayload(txs.Update(999, up)).Code != "transaction_not_found" {
		t.Error("unknown transaction")
	}
}
