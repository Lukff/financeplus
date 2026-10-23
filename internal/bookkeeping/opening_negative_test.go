package bookkeeping

import (
	"context"
	"errors"
	"testing"
)

// rawSplits returns the opening entry's two splits: the account's and the opening balances one.
func (f *fixture) rawSplits(t *testing.T, tx, acc int64) (own, other int64) {
	t.Helper()
	rows, err := f.conn.Query(`SELECT account_id, amount FROM splits WHERE transaction_id = ?`, tx)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		var a, amt int64
		if err := rows.Scan(&a, &amt); err != nil {
			t.Fatal(err)
		}
		if a == acc {
			own = amt
		} else {
			other = amt
		}
		n++
	}
	if n != 2 {
		t.Fatalf("entry has %d splits, want 2", n)
	}
	return own, other
}

// A negative natural opening balance (an overdrawn account, a credit on a card or loan) is created
// and adjusted like a positive one: two balanced splits, the account's raw sign following its type.
func TestNegativeOpeningBalances(t *testing.T) {
	tests := []struct {
		kind Kind
		raw  int64 // the account's split for a natural -80000
	}{
		{KindChecking, -80000},
		{KindInvestment, -80000},
		{KindCreditCard, 80000},
		{KindLoan, 80000},
	}
	for _, tt := range tests {
		t.Run(string(tt.kind), func(t *testing.T) {
			f := newFixture(t)

			// Creation with a negative amount.
			acc := f.create(t, NewAccount{
				Name: "Conta", Kind: tt.kind, OpeningBalance: Amt(-80000), OpeningDate: "2026-01-01",
				OpeningDescription: "Saldo inicial", OpeningAccountName: "Saldos iniciais",
			})
			o := f.opening(t, acc)
			if !o.Exists || o.Amount != -80000 || o.Balance != -80000 || o.Date != "2026-01-01" {
				t.Fatalf("after creation: %+v", o)
			}
			own, other := f.rawSplits(t, o.TransactionID, acc)
			if own != tt.raw || other != -tt.raw {
				t.Errorf("splits %d / %d, want %d / %d", own, other, tt.raw, -tt.raw)
			}
			if raw := f.balanceOn(t, acc, "2026-01-01"); raw != tt.raw {
				t.Errorf("AccountBalanceOn = %d, want raw %d", raw, tt.raw)
			}
			if raw := f.balanceOn(t, acc, "2025-12-31"); raw != 0 {
				t.Errorf("before the opening date: %d", raw)
			}
			f.sound(t)

			// Adjust to another negative value, then across zero to a positive one and back.
			for _, want := range []int64{-30000, 45000, -1} {
				r := f.setOpening(t, acc, want, "2026-01-01")
				if r.Outcome != OpeningUpdated || r.TransactionID != o.TransactionID || f.openingEntries(t, acc) != 1 {
					t.Fatalf("setting %d: %+v", want, r)
				}
				got := f.opening(t, acc)
				if got.Amount != want || got.Balance != want {
					t.Errorf("setting %d: %+v", want, got)
				}
				sign := int64(1)
				if tt.raw > 0 {
					sign = -1
				}
				own, other := f.rawSplits(t, o.TransactionID, acc)
				if own != sign*want || own+other != 0 {
					t.Errorf("setting %d: splits %d / %d", want, own, other)
				}
				f.sound(t)
			}

			// Setting the same negative value again changes nothing.
			if r := f.setOpening(t, acc, -1, "2026-01-01"); r.Outcome != OpeningUnchanged {
				t.Errorf("same value: %+v", r)
			}

			// Created later through SetOpeningBalance on an account without one, then zero removes it.
			late := f.create(t, NewAccount{Name: "Outra", Kind: tt.kind})
			if r := f.setOpening(t, late, -25000, "2026-02-01"); r.Outcome != OpeningCreated {
				t.Fatalf("late create: %+v", r)
			}
			if own, _ := f.rawSplits(t, f.opening(t, late).TransactionID, late); own != tt.raw/80000*25000 {
				t.Errorf("late create raw %d", own)
			}
			if o := f.opening(t, late); o.Amount != -25000 || o.Balance != -25000 {
				t.Errorf("late create: %+v", o)
			}
			if r := f.setOpening(t, late, 0, ""); r.Outcome != OpeningRemoved || f.openingEntries(t, late) != 0 {
				t.Errorf("zero: %+v", r)
			}
			if o := f.opening(t, late); o.Exists || o.Balance != 0 {
				t.Errorf("after zero: %+v", o)
			}
			f.sound(t)
		})
	}
}

// Other entries and a negative opening balance add up as expected, and the limits still hold on
// the negative side.
func TestNegativeOpeningBalanceWithEntriesAndLimits(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	acc := f.create(t, NewAccount{Name: "Conta", Kind: KindChecking})
	f.setOpening(t, acc, -20000, "2026-01-01")
	f.spendFrom(t, acc, 5000, "2026-01-10")
	if o := f.opening(t, acc); o.Amount != -20000 || o.Balance != -25000 {
		t.Errorf("%+v", o)
	}
	if b := f.balanceOn(t, acc, "2026-01-05"); b != -20000 {
		t.Errorf("on the 5th %d", b)
	}
	f.sound(t)

	// At the limit it works; one centavo beyond it is refused, with the same typed error.
	if _, err := SetOpeningBalance(ctx, f.conn, OpeningBalanceInput{AccountID: acc, Amount: -MaxAmount, Date: "2026-01-01"}); err != nil {
		t.Errorf("at the limit: %v", err)
	}
	_, err := SetOpeningBalance(ctx, f.conn, OpeningBalanceInput{AccountID: acc, Amount: -MaxAmount - 1, Date: "2026-01-01"})
	if !errors.Is(err, ErrAmountOutOfRange) {
		t.Errorf("beyond the limit: %v", err)
	}
	_, err = CreateAccount(ctx, f.conn, NewAccount{
		Name: "Grande", Kind: KindChecking, GroupName: "G", OpeningBalance: Amt(-MaxAmount - 1), OpeningDate: "2026-01-01",
	})
	if !errors.Is(err, ErrAmountOutOfRange) {
		t.Errorf("create beyond the limit: %v", err)
	}
	f.sound(t)
}
