package bookkeeping

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"financeplus/internal/categorize"
	"financeplus/internal/errs"
)

func transferRule(name, text string, account int64) RuleInput {
	return descRule(name, text, categorize.Actions{CounterpartID: account})
}

func TestTransferRuleValidation(t *testing.T) {
	ctx := context.Background()
	f := newBatchFixture(t)
	payee := f.mustPayee(t, "Padaria")
	closed := f.create(t, NewAccount{Name: "Closed bank", Kind: KindChecking, GroupName: "Banks"})
	if err := SetAccountClosed(ctx, f.conn, closed, true); err != nil {
		t.Fatal(err)
	}
	var group int64
	if err := f.conn.QueryRow(`SELECT parent_id FROM accounts WHERE id = ?`, f.nubank).Scan(&group); err != nil {
		t.Fatal(err)
	}
	continued := transferRule("x", "pix", f.wallet)
	continued.Continue = true
	sameAccount := transferRule("x", "pix", f.wallet)
	sameAccount.Conditions.AccountID = f.wallet
	cases := []struct {
		name string
		in   RuleInput
		want *errs.Error
	}{
		{"with tags", descRule("x", "pix", categorize.Actions{CounterpartID: f.wallet, TagIDs: []int64{f.work}}), ErrRuleCounterpartExclusive},
		{"with a payee", descRule("x", "pix", categorize.Actions{CounterpartID: f.wallet, PayeeID: payee}), ErrRuleCounterpartExclusive},
		{"continue", continued, ErrRuleContinue},
		{"missing", transferRule("x", "pix", 9999), ErrRuleCounterpart},
		{"closed", transferRule("x", "pix", closed), ErrRuleCounterpart},
		{"group", transferRule("x", "pix", group), ErrRuleCounterpart},
		{"expense account", transferRule("x", "pix", f.foodAcc), ErrRuleCounterpart},
		{"account condition is the other account", sameAccount, ErrRuleCounterpartSameAccount},
	}
	for _, c := range cases {
		if _, err := CreateRule(ctx, f.conn, c.in); !errors.Is(err, c.want) {
			t.Errorf("%s: err = %v, want %s", c.name, err, c.want.Code)
		}
	}
	if f.count(t, "categorization_rules") != 0 {
		t.Fatal("a refused rule was stored")
	}

	in := transferRule("Wallet", "pix", f.wallet)
	in.Conditions.AccountID, in.Conditions.Direction = f.nubank, categorize.DirOut
	r, err := CreateRule(ctx, f.conn, in)
	if err != nil {
		t.Fatal(err)
	}
	if r.CounterpartID != f.wallet || len(r.TagIDs) != 0 || r.Actions.PayeeID != 0 || len(r.Problems) != 0 {
		t.Fatalf("rule = %+v", r)
	}
	// The schema is the second line of defense.
	if _, err := f.conn.Exec(`UPDATE categorization_rules SET continue_matching = 1 WHERE id = ?`, r.ID); err == nil {
		t.Error("a continue transfer rule was stored")
	}
	if _, err := f.conn.Exec(`UPDATE categorization_rules SET set_payee_id = ? WHERE id = ?`, payee, r.ID); err == nil {
		t.Error("a transfer rule with a payee was stored")
	}
	cp, err := DuplicateRule(ctx, f.conn, r.ID, "Copy")
	if err != nil || cp.CounterpartID != f.wallet {
		t.Fatalf("duplicate = %+v %v", cp, err)
	}
	// Editing it into a tag rule drops the account.
	up, err := UpdateRule(ctx, f.conn, r.ID, descRule("Wallet", "pix", categorize.Actions{TagIDs: []int64{f.work}}))
	if err != nil || up.CounterpartID != 0 {
		t.Fatalf("update = %+v %v", up, err)
	}
}

func TestTransferRuleBreaksWhenTheAccountTakesNoTransfer(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name   string
		change func(t *testing.T, f *batchFixture, account int64)
	}{
		{"closed", func(t *testing.T, f *batchFixture, account int64) {
			if err := SetAccountClosed(ctx, f.conn, account, true); err != nil {
				t.Fatal(err)
			}
		}},
		{"deleted", func(t *testing.T, f *batchFixture, account int64) {
			if err := DeleteAccount(ctx, f.conn, account); err != nil {
				t.Fatal(err)
			}
		}},
		{"turned into a group", func(t *testing.T, f *batchFixture, account int64) {
			if _, err := f.conn.Exec(`UPDATE accounts SET placeholder = 1 WHERE id = ?`, account); err != nil {
				t.Fatal(err)
			}
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newBatchFixture(t)
			acc := f.create(t, NewAccount{Name: "Spare bank", Kind: KindChecking, GroupName: "Banks"})
			if _, err := CreateRule(ctx, f.conn, transferRule("spare", "dinner", acc)); err != nil {
				t.Fatal(err)
			}
			c.change(t, f, acc)
			all, err := ListRules(ctx, f.conn)
			if err != nil || len(all) != 1 || !reflect.DeepEqual(all[0].Problems, []string{categorize.ProblemCounterpart}) {
				t.Fatalf("rules = %+v %v", all, err)
			}
			book, err := LoadRuleBook(ctx, f.conn)
			if err != nil {
				t.Fatal(err)
			}
			if res := book.Match(categorize.Line{Description: "Dinner", Amount: -5000, AccountID: f.nubank}); !res.Empty() {
				t.Fatalf("broken rule applied: %+v", res)
			}
		})
	}
}

// What can only take tags and a payee never sees a transfer rule, so a later rule still applies.
func TestApplyAndReviewIgnoreTransferRules(t *testing.T) {
	ctx := context.Background()
	f := newBatchFixture(t)
	if _, err := CreateRule(ctx, f.conn, transferRule("wallet", "dinner", f.wallet)); err != nil {
		t.Fatal(err)
	}
	if p, err := PreviewApplyRules(ctx, f.conn, nil); err != nil || p.Total != 0 {
		t.Fatalf("only a transfer rule matches: %+v %v", p, err)
	}
	later, err := CreateRule(ctx, f.conn, descRule("food", "dinner", categorize.Actions{TagIDs: []int64{f.food}}))
	if err != nil {
		t.Fatal(err)
	}
	p, err := PreviewApplyRules(ctx, f.conn, nil)
	if err != nil || p.Total != 1 || !reflect.DeepEqual(p.Items[0].RuleIDs, []int64{later.ID}) {
		t.Fatalf("preview = %+v %v", p, err)
	}
	if n, err := ApplyRules(ctx, f.conn, p.TransactionIDs, nil); err != nil || n != 1 {
		t.Fatalf("apply = %d %v", n, err)
	}
	if got := f.tagsOf(t, f.dinner); !reflect.DeepEqual(got, []int64{f.food}) {
		t.Errorf("dinner tags %v", got)
	}
	cat, err := LoadCategorizer(ctx, f.conn, nil)
	if err != nil {
		t.Fatal(err)
	}
	res, sugg := cat.Categorize(categorize.Line{Description: "Dinner", Amount: -5000, AccountID: f.nubank})
	if res.CounterpartID != 0 || sugg.TagID != f.food {
		t.Errorf("categorize = %+v %+v", res, sugg)
	}
	f.integrity(t)
}
