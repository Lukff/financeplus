package bookkeeping

import (
	"context"
	"strings"
	"testing"

	"financeplus/internal/db"
	"financeplus/internal/errs"
)

func (e *entryFixture) payeeID(t *testing.T, txID int64) int64 {
	t.Helper()
	var id *int64
	if err := e.conn.QueryRow(`SELECT payee_id FROM transactions WHERE id = ?`, txID).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if id == nil {
		return 0
	}
	return *id
}

func (e *entryFixture) spendTo(t *testing.T, amount int64, date, desc string, p *PayeeRef) int64 {
	t.Helper()
	id, err := PostEntry(context.Background(), e.conn, EntryInput{
		Kind: EntryExpense, Amount: amount, FromID: e.nubank, Date: date, Description: desc, Payee: p,
	})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func (e *entryFixture) mustPayee(t *testing.T, name string) int64 {
	t.Helper()
	p, err := CreatePayee(context.Background(), e.conn, name)
	if err != nil {
		t.Fatal(err)
	}
	return p.ID
}

func TestPayeeCreateRules(t *testing.T) {
	ctx := context.Background()
	e := newEntryFixture(t)
	before := e.counter(t)
	p, err := CreatePayee(ctx, e.conn, "  Padaria   do João ")
	if err != nil || p.Name != "Padaria do João" || p.ID == 0 {
		t.Fatalf("create = %+v %v", p, err)
	}
	if e.counter(t) != before+1 {
		t.Error("change_counter not bumped")
	}
	tests := []struct {
		name string
		in   string
		want *errs.Error
	}{
		{"empty", "   ", ErrPayeeNameEmpty},
		{"same name", "Padaria do João", ErrPayeeNameTaken},
		{"case insensitive", "PADARIA DO JOÃO", ErrPayeeNameTaken},
		{"accent insensitive", "padaria do joao", ErrPayeeNameTaken},
		{"inner spaces", "Padaria  do   Joao", ErrPayeeNameTaken},
		{"too long", strings.Repeat("x", MaxPayeeNameLength+1), ErrPayeeNameTooLong},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c := e.counter(t)
			_, err := CreatePayee(ctx, e.conn, tc.in)
			wantCode(t, err, tc.want)
			if e.counter(t) != c {
				t.Error("failed create bumped the counter")
			}
		})
	}
	if e.count(t, "payees") != 1 {
		t.Errorf("payees = %d", e.count(t, "payees"))
	}
}

func TestPayeeRename(t *testing.T) {
	ctx := context.Background()
	e := newEntryFixture(t)
	a := e.mustPayee(t, "Mercado")
	b := e.mustPayee(t, "Padaria")

	if err := RenamePayee(ctx, e.conn, a, "MERCADO"); err != nil { // own name, other case
		t.Fatalf("recase: %v", err)
	}
	if err := RenamePayee(ctx, e.conn, a, "  Supermercado Central "); err != nil {
		t.Fatal(err)
	}
	got, _ := GetPayee(ctx, e.conn, a)
	if got.Name != "Supermercado Central" {
		t.Errorf("name = %q", got.Name)
	}
	wantCode(t, RenamePayee(ctx, e.conn, b, "supermercado CENTRAL"), ErrPayeeNameTaken)
	wantCode(t, RenamePayee(ctx, e.conn, b, " "), ErrPayeeNameEmpty)
	wantCode(t, RenamePayee(ctx, e.conn, 999, "X"), ErrPayeeNotFound)
}

func TestPayeeDeleteOnlyWhenUnused(t *testing.T) {
	ctx := context.Background()
	e := newEntryFixture(t)
	used := e.mustPayee(t, "Used")
	unused := e.mustPayee(t, "Unused")
	e.spendTo(t, 100, "2026-10-05", "x", &PayeeRef{ID: used})

	before := e.counter(t)
	err := DeletePayee(ctx, e.conn, used)
	got := wantCode(t, err, ErrPayeeInUse)
	if got.Params["uses"] != 1 {
		t.Errorf("params = %v", got.Params)
	}
	if e.counter(t) != before || e.count(t, "payees") != 2 {
		t.Error("refused delete changed something")
	}
	if err := DeletePayee(ctx, e.conn, unused); err != nil {
		t.Fatal(err)
	}
	if e.count(t, "payees") != 1 || e.counter(t) != before+1 {
		t.Error("delete did not apply")
	}
	wantCode(t, DeletePayee(ctx, e.conn, unused), ErrPayeeNotFound)
}

func TestPayeeMerge(t *testing.T) {
	ctx := context.Background()
	e := newEntryFixture(t)
	a := e.mustPayee(t, "Ifood")
	b := e.mustPayee(t, "iFood Restaurantes")
	other := e.mustPayee(t, "Other")
	t1 := e.spendTo(t, 100, "2026-10-05", "1", &PayeeRef{ID: a})
	t2 := e.spendTo(t, 200, "2026-10-06", "2", &PayeeRef{ID: a})
	t3 := e.spendTo(t, 300, "2026-10-07", "3", &PayeeRef{ID: b})
	t4 := e.spendTo(t, 400, "2026-10-08", "4", &PayeeRef{ID: other})

	before := e.counter(t)
	wantCode(t, mustErr(MergePayees(ctx, e.conn, a, a)), ErrPayeeMergeSame)
	wantCode(t, mustErr(MergePayees(ctx, e.conn, a, 999)), ErrPayeeNotFound)
	wantCode(t, mustErr(MergePayees(ctx, e.conn, 999, a)), ErrPayeeNotFound)
	if e.counter(t) != before || e.count(t, "payees") != 3 {
		t.Fatal("refused merges changed something")
	}

	moved, err := MergePayees(ctx, e.conn, a, b)
	if err != nil || moved != 2 {
		t.Fatalf("merge = %d %v", moved, err)
	}
	for tx, want := range map[int64]int64{t1: b, t2: b, t3: b, t4: other} {
		if got := e.payeeID(t, tx); got != want {
			t.Errorf("tx %d payee = %d, want %d", tx, got, want)
		}
	}
	if e.count(t, "payees") != 2 || e.counter(t) != before+1 {
		t.Error("merge did not delete the source in one counted write")
	}
	list, _ := ListPayees(ctx, e.conn)
	if len(list) != 2 {
		t.Fatalf("list = %+v", list)
	}
	for _, p := range list {
		if p.ID == b && p.Uses != 3 {
			t.Errorf("merged uses = %d", p.Uses)
		}
	}
	if issues, _ := CheckIntegrity(ctx, e.conn); len(issues) != 0 {
		t.Errorf("integrity: %v", issues)
	}
}

func mustErr(_ int, err error) error { return err }

func TestPayeeSearchFoldsCaseAndAccents(t *testing.T) {
	ctx := context.Background()
	e := newEntryFixture(t)
	acai := e.mustPayee(t, "Açaí da Praça")
	pao := e.mustPayee(t, "Pão Quente")
	e.mustPayee(t, "Praia Bar")
	e.spendTo(t, 100, "2026-10-05", "x", &PayeeRef{ID: pao})
	e.spendTo(t, 100, "2026-10-06", "y", &PayeeRef{ID: pao})
	e.spendTo(t, 100, "2026-10-07", "z", &PayeeRef{ID: acai})

	names := func(q string, limit int) []string {
		t.Helper()
		got, err := SearchPayees(ctx, e.conn, q, limit)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, p := range got {
			out = append(out, p.Name)
		}
		return out
	}
	tests := []struct {
		q     string
		limit int
		want  []string
	}{
		{"ACAI", 10, []string{"Açaí da Praça"}},
		{"pao", 10, []string{"Pão Quente"}},
		{"PRA", 10, []string{"Praia Bar", "Açaí da Praça"}}, // prefix first, then contains
		{"", 10, []string{"Pão Quente", "Açaí da Praça", "Praia Bar"}},
		{"", 2, []string{"Pão Quente", "Açaí da Praça"}},
		{"zzz", 10, nil},
	}
	for _, tc := range tests {
		got := names(tc.q, tc.limit)
		if len(got) != len(tc.want) {
			t.Errorf("search %q = %v, want %v", tc.q, got, tc.want)
			continue
		}
		for i := range got {
			if got[i] != tc.want[i] {
				t.Errorf("search %q = %v, want %v", tc.q, got, tc.want)
				break
			}
		}
	}
}

func TestEntryPayeeCreateAndUpdate(t *testing.T) {
	ctx := context.Background()
	e := newEntryFixture(t)

	// Create on the fly by name; a second entry with a differently written name reuses it.
	a := e.spendTo(t, 100, "2026-10-05", "1", &PayeeRef{Name: " Ifood "})
	b := e.spendTo(t, 100, "2026-10-06", "2", &PayeeRef{Name: "IFOOD"})
	none := e.spendTo(t, 100, "2026-10-07", "3", nil)
	if e.count(t, "payees") != 1 || e.payeeID(t, a) == 0 || e.payeeID(t, a) != e.payeeID(t, b) || e.payeeID(t, none) != 0 {
		t.Fatalf("payees=%d a=%d b=%d none=%d", e.count(t, "payees"), e.payeeID(t, a), e.payeeID(t, b), e.payeeID(t, none))
	}

	// Unknown id refuses and rolls back the whole entry (and any payee it would create).
	before, txs := e.counter(t), e.count(t, "transactions")
	_, err := PostEntry(ctx, e.conn, EntryInput{Kind: EntryExpense, Amount: 100, FromID: e.nubank,
		Date: "2026-10-08", Payee: &PayeeRef{ID: 999}})
	wantCode(t, err, ErrPayeeNotFound)
	if e.counter(t) != before || e.count(t, "transactions") != txs {
		t.Error("refused entry left changes")
	}

	in := EntryInput{Kind: EntryExpense, Amount: 100, FromID: e.nubank, Date: "2026-10-05", Description: "1"}
	// Payee nil leaves it alone.
	if err := UpdateTransaction(ctx, e.conn, a, in); err != nil || e.payeeID(t, a) == 0 {
		t.Fatalf("leave alone: %v payee=%d", err, e.payeeID(t, a))
	}
	// New name creates and replaces.
	in.Payee = &PayeeRef{Name: "Padaria"}
	if err := UpdateTransaction(ctx, e.conn, a, in); err != nil || e.count(t, "payees") != 2 {
		t.Fatalf("replace: %v payees=%d", err, e.count(t, "payees"))
	}
	// Empty reference clears.
	in.Payee = &PayeeRef{}
	if err := UpdateTransaction(ctx, e.conn, a, in); err != nil || e.payeeID(t, a) != 0 {
		t.Fatalf("clear: %v payee=%d", err, e.payeeID(t, a))
	}
	if issues, _ := CheckIntegrity(ctx, e.conn); len(issues) != 0 {
		t.Errorf("integrity: %v", issues)
	}
}

func TestSplitTransactionPayee(t *testing.T) {
	ctx := context.Background()
	f := newSplitFixture(t)
	id, err := CreateTransaction(ctx, f.conn, NewTransaction{
		Header: TransactionHeader{Date: "2026-10-20", Description: "Market", Payee: &PayeeRef{Name: "Mercado Bom"}},
		Splits: []SplitEdit{{AccountID: f.nubank, Amount: -1000}, {AccountID: f.foodAcc, Amount: 1000}},
	})
	if err != nil {
		t.Fatal(err)
	}
	d := f.detail(t, id)
	if d.PayeeID == nil || d.PayeeName != "Mercado Bom" {
		t.Fatalf("detail payee = %v %q", d.PayeeID, d.PayeeName)
	}
	update := func(p *PayeeRef) error {
		h := hdr(f.detail(t, id))
		h.Payee = p
		return UpdateTransactionSplits(ctx, f.conn, id, SplitsUpdate{Header: h, Splits: edits(f.detail(t, id))})
	}
	if err := update(nil); err != nil || f.detail(t, id).PayeeName != "Mercado Bom" {
		t.Fatalf("leave alone: %v", err)
	}
	if err := update(&PayeeRef{Name: "Outro"}); err != nil || f.detail(t, id).PayeeName != "Outro" {
		t.Fatalf("replace: %v", err)
	}
	wantCode(t, update(&PayeeRef{ID: 999}), ErrPayeeNotFound)
	if f.detail(t, id).PayeeName != "Outro" {
		t.Error("refused update changed the payee")
	}
	if err := update(&PayeeRef{}); err != nil || f.detail(t, id).PayeeID != nil {
		t.Fatalf("clear: %v", err)
	}
	if issues, _ := CheckIntegrity(ctx, f.conn); len(issues) != 0 {
		t.Errorf("integrity: %v", issues)
	}
}

func TestRegisterPayeeAndAccentInsensitiveText(t *testing.T) {
	e := newEntryFixture(t)
	p := e.mustPayee(t, "Restaurante Sabor")
	e.spendTo(t, 4200, "2026-10-05", "ALMOÇO executivo", &PayeeRef{ID: p})
	e.spendTo(t, 1000, "2026-10-06", "Cafe", nil)
	e.spendTo(t, 3000, "2026-10-07", "jantar", &PayeeRef{ID: p})
	if _, err := PostEntry(context.Background(), e.conn, EntryInput{Kind: EntryExpense, Amount: 500,
		FromID: e.nubank, Date: "2026-10-08", Description: "x", Notes: "pão de queijo"}); err != nil {
		t.Fatal(err)
	}

	descs := func(f db.RegisterFilter, limit, offset int) (RegisterPage, []string) {
		pg := e.reg(t, e.nubank, RegisterQuery{Filter: f, Limit: limit, Offset: offset})
		var out []string
		for _, x := range pg.Entries {
			out = append(out, x.Description)
		}
		return pg, out
	}
	pg, got := descs(db.RegisterFilter{PayeeID: &p}, 100, 0)
	if pg.Total != 2 || len(got) != 2 || got[0] != "jantar" || got[1] != "ALMOÇO executivo" {
		t.Errorf("payee filter = %v total %d", got, pg.Total)
	}
	if x := pg.Entries[0]; x.PayeeID != p || x.PayeeName != "Restaurante Sabor" || x.Balance != 150000-4200-1000-3000 {
		t.Errorf("entry = %+v", x)
	}
	if none := e.reg(t, e.nubank, RegisterQuery{}).Entries[2]; none.PayeeID != 0 || none.PayeeName != "" {
		t.Errorf("no-payee entry = %+v", none)
	}

	tests := []struct {
		name string
		text string
		want []string
	}{
		{"upper vs lower cedilla", "almoco", []string{"ALMOÇO executivo"}},
		{"lower vs upper accent", "ALMOÇO", []string{"ALMOÇO executivo"}},
		{"accented query on plain text", "café", []string{"Cafe"}},
		{"notes folded", "PAO DE QUEIJO", []string{"x"}},
		{"percent literal", "%", nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			pg, got := descs(db.RegisterFilter{Text: tc.text}, 100, 0)
			if pg.Total != len(tc.want) || len(got) != len(tc.want) {
				t.Fatalf("got %v total %d, want %v", got, pg.Total, tc.want)
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Errorf("got %v, want %v", got, tc.want)
				}
			}
		})
	}

	// Text filter paginates over the matches and keeps the full-history balance.
	pg, got = descs(db.RegisterFilter{Text: "a"}, 2, 1)
	if pg.Total < 4 || len(got) != 2 {
		t.Fatalf("page = %v total %d", got, pg.Total)
	}
	full := e.reg(t, e.nubank, RegisterQuery{Filter: db.RegisterFilter{Text: "a"}})
	for i, x := range pg.Entries {
		if x.TransactionID != full.Entries[i+1].TransactionID || x.Balance != full.Entries[i+1].Balance {
			t.Errorf("page entry %d differs from the full listing", i)
		}
	}
	if pg, _ := descs(db.RegisterFilter{Text: "a"}, 2, 5000); len(pg.Entries) != 0 || pg.Total < 4 {
		t.Errorf("past the end = %+v", pg)
	}
	// Combined with the payee filter.
	if pg, got := descs(db.RegisterFilter{Text: "JANTAR", PayeeID: &p}, 100, 0); pg.Total != 1 || got[0] != "jantar" {
		t.Errorf("combined = %v", got)
	}
}
