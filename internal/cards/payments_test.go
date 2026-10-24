package cards_test

import (
	"context"
	"errors"
	"strconv"
	"testing"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/cards"
	"financeplus/internal/errs"
)

func (f *fixture) pay(amount int64, month, date string) int64 {
	f.t.Helper()
	id, err := bookkeeping.PayStatement(context.Background(), f.conn, bookkeeping.PayStatementInput{
		CardID: f.card, Month: month, FromID: f.bank, Date: date, Amount: amount, Description: "Pagamento da fatura",
	})
	if err != nil {
		f.t.Fatal(err)
	}
	return id
}

func (f *fixture) statement(month, today string) cards.Statement {
	f.t.Helper()
	st, err := cards.StatementFor(context.Background(), f.conn, f.card, month, today)
	if err != nil {
		f.t.Fatal(err)
	}
	return st
}

func (f *fixture) counter() int {
	f.t.Helper()
	var v string
	if err := f.conn.QueryRow(`SELECT value FROM meta WHERE key = 'change_counter'`).Scan(&v); err != nil {
		f.t.Fatal(err)
	}
	n, _ := strconv.Atoi(v)
	return n
}

func (f *fixture) balance(account int64) int64 {
	f.t.Helper()
	var b int64
	if err := f.conn.QueryRow(`SELECT COALESCE(SUM(s.amount),0) FROM splits s JOIN transactions t ON t.id = s.transaction_id
		WHERE s.account_id = ? AND t.status = 'posted'`, account).Scan(&b); err != nil {
		f.t.Fatal(err)
	}
	return b
}

func TestPayInFull(t *testing.T) {
	f := newFixture(t, 10, 17)
	f.purchase(10000, "2026-03-05", "compra")
	f.purchase(2500, "2026-03-09", "outra")
	st := f.statement("2026-03", "2026-03-20")
	if st.Total != 12500 || st.PaymentState != "" || st.Remaining != 12500 {
		t.Fatalf("before: %+v", st)
	}
	before := f.counter()
	id := f.pay(st.Remaining, "2026-03", "2026-03-17")
	if f.counter() != before+1 {
		t.Fatalf("change_counter went %d -> %d, want one bump", before, f.counter())
	}
	st = f.statement("2026-03", "2026-03-20")
	if st.Paid != 12500 || st.PaidCount != 1 || st.Remaining != 0 || st.PaymentState != cards.PaymentPaid || st.Total != 12500 {
		t.Fatalf("after: %+v", st)
	}
	// A transfer: the bank went down and the card's debt went down by the same amount.
	if f.balance(f.card) != -0 || f.balance(f.bank) != -12500 {
		t.Fatalf("balances: card %d bank %d", f.balance(f.card), f.balance(f.bank))
	}
	// The payment is listed with its statement even when dated after the closing date, and it is
	// not part of the next statement's total.
	pays, err := cards.StatementPayments(context.Background(), f.conn, f.card, "2026-03")
	if err != nil || len(pays) != 1 || pays[0].TransactionID != id || pays[0].Amount != 12500 {
		t.Fatalf("payments: %+v %v", pays, err)
	}
	if next := f.statement("2026-04", "2026-03-20"); next.Total != 0 || next.PaidCount != 0 {
		t.Fatalf("next: %+v", next)
	}
	// Two splits summing to zero.
	var n, sum int
	if err := f.conn.QueryRow(`SELECT COUNT(*), SUM(amount) FROM splits WHERE transaction_id = ?`, id).Scan(&n, &sum); err != nil || n != 2 || sum != 0 {
		t.Fatalf("splits: %d sum %d %v", n, sum, err)
	}
}

func TestPartialAndOverPayments(t *testing.T) {
	f := newFixture(t, 10, 17)
	f.purchase(10000, "2026-03-05", "compra")
	f.pay(4000, "2026-03", "2026-03-17")
	st := f.statement("2026-03", "2026-03-20")
	if st.PaymentState != cards.PaymentPartial || st.Paid != 4000 || st.Remaining != 6000 {
		t.Fatalf("partial: %+v", st)
	}
	f.pay(6000, "2026-03", "2026-03-18")
	st = f.statement("2026-03", "2026-03-20")
	if st.PaymentState != cards.PaymentPaid || st.PaidCount != 2 || st.Remaining != 0 {
		t.Fatalf("two payments: %+v", st)
	}
	f.pay(1500, "2026-03", "2026-03-19")
	st = f.statement("2026-03", "2026-03-20")
	if st.PaymentState != cards.PaymentPaid || st.Remaining != -1500 || st.Paid != 11500 {
		t.Fatalf("over: %+v", st)
	}
}

func TestLinkAnExistingTransferNeverSilently(t *testing.T) {
	f := newFixture(t, 10, 17)
	ctx := context.Background()
	f.purchase(10000, "2026-03-05", "compra")
	f.payment(10000, "2026-03-16") // a transfer typed by hand, or linked by the import
	f.payment(500, "2026-02-01")   // too early for March's statement
	f.payment(700, "2026-06-30")   // too late (due 2026-03-17 + 45 days = 2026-05-01)
	late := f.paymentID(300, "2026-04-20")

	// Suggested, not linked.
	sug, err := cards.SuggestedPayments(ctx, f.conn, f.card, "2026-03")
	if err != nil || len(sug) != 2 || sug[0].Amount != 10000 || sug[1].TransactionID != late {
		t.Fatalf("suggestions: %+v %v", sug, err)
	}
	if st := f.statement("2026-03", "2026-03-20"); st.PaidCount != 0 {
		t.Fatalf("linked silently: %+v", st)
	}

	if err := bookkeeping.LinkStatementPayment(ctx, f.conn, f.card, "2026-03", sug[0].TransactionID); err != nil {
		t.Fatal(err)
	}
	st := f.statement("2026-03", "2026-03-20")
	if st.PaymentState != cards.PaymentPaid || st.Paid != 10000 {
		t.Fatalf("after link: %+v", st)
	}
	// No longer suggested, and a second link is refused.
	if sug, _ = cards.SuggestedPayments(ctx, f.conn, f.card, "2026-03"); len(sug) != 1 {
		t.Fatalf("still suggested: %+v", sug)
	}
	var e *errs.Error
	if err := bookkeeping.LinkStatementPayment(ctx, f.conn, f.card, "2026-04", st0(t, f, "2026-03")); !errors.As(err, &e) || e.Code != "statement_payment_linked_already" {
		t.Fatalf("relink: %v", err)
	}
	// A purchase is not a payment.
	purchase := f.purchase(100, "2026-03-06", "x")
	if err := bookkeeping.LinkStatementPayment(ctx, f.conn, f.card, "2026-03", purchase); !errors.As(err, &e) || e.Code != "statement_payment_not_a_payment" {
		t.Fatalf("purchase: %v", err)
	}
}

// st0 is the id of the transaction linked to a statement (there is only one in the test).
func st0(t *testing.T, f *fixture, month string) int64 {
	t.Helper()
	pays, err := cards.StatementPayments(context.Background(), f.conn, f.card, month)
	if err != nil || len(pays) == 0 {
		t.Fatalf("no payment: %v", err)
	}
	return pays[0].TransactionID
}

func (f *fixture) paymentID(amount int64, date string) int64 {
	f.t.Helper()
	id, err := bookkeeping.PostEntry(context.Background(), f.conn, bookkeeping.EntryInput{
		Kind: bookkeeping.EntryTransfer, Amount: amount, FromID: f.bank, ToID: f.card, Date: date, Description: "Pagamento",
	})
	if err != nil {
		f.t.Fatal(err)
	}
	return id
}

func TestUnlinkKeepsTheTransfer(t *testing.T) {
	f := newFixture(t, 10, 17)
	ctx := context.Background()
	f.purchase(10000, "2026-03-05", "compra")
	id := f.pay(10000, "2026-03", "2026-03-17")
	if err := bookkeeping.UnlinkStatementPayment(ctx, f.conn, id); err != nil {
		t.Fatal(err)
	}
	if st := f.statement("2026-03", "2026-03-20"); st.PaidCount != 0 || st.PaymentState != "" {
		t.Fatalf("still linked: %+v", st)
	}
	if f.balance(f.bank) != -10000 {
		t.Fatal("the transfer must stay")
	}
	var e *errs.Error
	if err := bookkeeping.UnlinkStatementPayment(ctx, f.conn, id); !errors.As(err, &e) || e.Code != "statement_payment_not_linked" {
		t.Fatalf("unlink twice: %v", err)
	}
	// It is a candidate again.
	if sug, _ := cards.SuggestedPayments(ctx, f.conn, f.card, "2026-03"); len(sug) != 1 {
		t.Fatalf("suggestions: %+v", sug)
	}
}

func TestDeletingALinkedTransferClearsTheLink(t *testing.T) {
	f := newFixture(t, 10, 17)
	ctx := context.Background()
	f.purchase(10000, "2026-03-05", "compra")
	id := f.pay(10000, "2026-03", "2026-03-17")
	if err := bookkeeping.DeleteTransaction(ctx, f.conn, id, false); err != nil {
		t.Fatal(err)
	}
	if st := f.statement("2026-03", "2026-03-20"); st.PaidCount != 0 || st.Remaining != 10000 {
		t.Fatalf("link survived: %+v", st)
	}
	var n int
	if err := f.conn.QueryRow(`SELECT COUNT(*) FROM card_statement_payments`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("rows left: %d %v", n, err)
	}
}

func TestPaymentRefusals(t *testing.T) {
	f := newFixture(t, 10, 17)
	ctx := context.Background()
	check := func(name string, in bookkeeping.PayStatementInput, code string) {
		t.Helper()
		_, err := bookkeeping.PayStatement(ctx, f.conn, in)
		var e *errs.Error
		if !errors.As(err, &e) || e.Code != code {
			t.Errorf("%s: got %v, want %s", name, err, code)
		}
	}
	ok := bookkeeping.PayStatementInput{CardID: f.card, Month: "2026-03", FromID: f.bank, Date: "2026-03-17", Amount: 100, Description: "x"}
	bad := ok
	bad.Amount = 0
	check("zero amount", bad, "amount_not_positive")
	bad = ok
	bad.Month = "03/2026"
	check("bad month", bad, "statement_not_found")
	bad = ok
	bad.CardID = f.bank
	check("not a card", bad, "card_not_a_card")
	bad = ok
	bad.FromID = f.expense
	check("from is not an asset", bad, "statement_payment_account_invalid")
	bad = ok
	bad.FromID = f.card
	check("from is the card", bad, "statement_payment_account_invalid")
	bad = ok
	bad.Date = "2026-13-40"
	check("bad date", bad, "invalid_date")
	// Nothing was written by the refusals.
	var n int
	if err := f.conn.QueryRow(`SELECT COUNT(*) FROM card_statement_payments`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("rows: %d %v", n, err)
	}
}
