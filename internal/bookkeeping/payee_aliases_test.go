package bookkeeping

import (
	"context"
	"testing"
)

func TestMatchKey(t *testing.T) {
	for in, want := range map[string]string{
		"  Amazon   Marketplace - Parcela 2/5 ": "amazon marketplace",
		"Escola Exemplo - parcela 11/12":        "escola exemplo",
		"Amazon BR VI - NuPay - Parcela 2/6":    "amazon br vi - nupay",
		"Padaria da Praça":                      "padaria da praça", // accents are kept, like the fingerprint
		"Parcela 1/2 de algo":                   "parcela 1/2 de algo",
		"   ":                                   "",
	} {
		if got := MatchKey(in); got != want {
			t.Errorf("MatchKey(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestAliasRules(t *testing.T) {
	ctx := context.Background()
	e := newEntryFixture(t)
	shop := e.mustPayee(t, "Amazon")
	other := e.mustPayee(t, "Outra")

	// The pattern is normalized; validation errors are typed.
	a, err := CreateAlias(ctx, e.conn, AliasInput{Pattern: "  AMAZON Marketplace - Parcela 1/3 ", MatchType: MatchEquals, PayeeID: shop})
	if err != nil || a.Pattern != "amazon marketplace" || a.PayeeName != "Amazon" || a.MatchType != MatchEquals {
		t.Fatalf("create = %+v %v", a, err)
	}
	wantCode(t, errOf(CreateAlias(ctx, e.conn, AliasInput{Pattern: "   ", MatchType: MatchEquals, PayeeID: shop})), ErrAliasPatternEmpty)
	wantCode(t, errOf(CreateAlias(ctx, e.conn, AliasInput{Pattern: "x", MatchType: "like", PayeeID: shop})), ErrAliasMatchInvalid)
	wantCode(t, errOf(CreateAlias(ctx, e.conn, AliasInput{Pattern: "x", MatchType: MatchContains, PayeeID: 999})), ErrPayeeNotFound)
	dup := wantCode(t, errOf(CreateAlias(ctx, e.conn, AliasInput{Pattern: "Amazon Marketplace", MatchType: MatchEquals, PayeeID: other})), ErrAliasExists)
	if dup.Params["alias_id"] != a.ID {
		t.Errorf("params = %v", dup.Params)
	}
	// The same pattern with another match type is a different alias.
	b, err := CreateAlias(ctx, e.conn, AliasInput{Pattern: "amazon marketplace", MatchType: MatchContains, PayeeID: shop})
	if err != nil {
		t.Fatal(err)
	}

	// Changing the match type, and a clash with another alias being refused.
	up, err := UpdateAlias(ctx, e.conn, a.ID, AliasInput{Pattern: "amazon marketplace", MatchType: MatchStartsWith, PayeeID: shop})
	if err != nil || up.MatchType != MatchStartsWith {
		t.Fatalf("update = %+v %v", up, err)
	}
	wantCode(t, errOf(UpdateAlias(ctx, e.conn, a.ID, AliasInput{Pattern: "amazon marketplace", MatchType: MatchContains, PayeeID: shop})), ErrAliasExists)
	wantCode(t, errOf(UpdateAlias(ctx, e.conn, 999, AliasInput{Pattern: "x", MatchType: MatchContains, PayeeID: shop})), ErrAliasNotFound)
	if _, err := UpdateAlias(ctx, e.conn, b.ID, AliasInput{Pattern: "amazon marketplace", MatchType: MatchContains, PayeeID: other}); err != nil {
		t.Fatalf("an alias may be saved unchanged in its own key: %v", err)
	}

	// Deleting an alias never changes past transactions.
	tx := e.spendTo(t, 100, "2026-10-05", "Amazon Marketplace - Parcela 1/3", &PayeeRef{ID: shop})
	if err := DeleteAlias(ctx, e.conn, a.ID); err != nil {
		t.Fatal(err)
	}
	if e.payeeID(t, tx) != shop {
		t.Error("deleting an alias changed a transaction")
	}
	wantCode(t, DeleteAlias(ctx, e.conn, a.ID), ErrAliasNotFound)
}

func errOf[T any](_ T, err error) error { return err }

func TestAliasesFollowPayeeDeleteAndMerge(t *testing.T) {
	ctx := context.Background()
	e := newEntryFixture(t)
	a := e.mustPayee(t, "Ifood")
	b := e.mustPayee(t, "iFood Restaurantes")
	unused := e.mustPayee(t, "Unused")
	e.spendTo(t, 100, "2026-10-05", "1", &PayeeRef{ID: a})
	mk := func(pattern string, m MatchType, payee int64) int64 {
		info, err := CreateAlias(ctx, e.conn, AliasInput{Pattern: pattern, MatchType: m, PayeeID: payee})
		if err != nil {
			t.Fatal(err)
		}
		return info.ID
	}
	mk("ifood", MatchContains, a)
	mk("ifood *rest", MatchStartsWith, a)
	mk("unused", MatchEquals, unused)

	if err := DeletePayee(ctx, e.conn, unused); err != nil {
		t.Fatal(err)
	}
	if n := e.count(t, "payee_aliases"); n != 2 {
		t.Fatalf("deleting a payee left %d aliases, want 2", n)
	}
	if _, err := MergePayees(ctx, e.conn, a, b); err != nil {
		t.Fatal(err)
	}
	all, err := ListAliases(ctx, e.conn)
	if err != nil || len(all) != 2 {
		t.Fatalf("aliases after merge = %+v %v", all, err)
	}
	for _, x := range all {
		if x.PayeeID != b || x.PayeeName != "iFood Restaurantes" {
			t.Errorf("alias %+v not moved to the surviving payee", x)
		}
	}
	if issues, _ := CheckIntegrity(ctx, e.conn); len(issues) != 0 {
		t.Errorf("integrity: %v", issues)
	}
}
