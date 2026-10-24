package bookkeeping

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"financeplus/internal/cards"
	"financeplus/internal/db"
	"financeplus/internal/errs"
)

// Domain errors of statement payments (M4-S2).
var (
	// ErrStatementPaymentAccount: the account the payment leaves from is not an asset account.
	ErrStatementPaymentAccount = errs.New("statement_payment_account_invalid")
	// ErrNotAPayment: the transaction is not a posted transfer into the card.
	ErrNotAPayment = errs.New("statement_payment_not_a_payment")
	// ErrPaymentLinked: the transaction already pays a statement.
	ErrPaymentLinked = errs.New("statement_payment_linked_already")
	// ErrPaymentNotLinked: the transaction pays no statement.
	ErrPaymentNotLinked = errs.New("statement_payment_not_linked")
)

// PayStatementInput describes a payment of a card statement.
type PayStatementInput struct {
	CardID int64
	// Month is the statement's closing month, YYYY-MM.
	Month string
	// FromID is the bank account (asset) the money leaves.
	FromID      int64
	Date        string // YYYY-MM-DD
	Amount      int64  // centavos, > 0; may be less (partial) or more (credit) than the total
	Description string
}

func checkStatementMonth(month string) error {
	if _, err := time.Parse("2006-01", month); err != nil {
		return cards.ErrStatementNotFound.With("month", month)
	}
	return nil
}

// cardAccount loads an account and requires it to be a credit card.
func cardAccount(ctx context.Context, q db.Querier, id int64) (db.Account, error) {
	acc, err := db.GetAccount(ctx, q, id)
	if errors.Is(err, sql.ErrNoRows) {
		return db.Account{}, cards.ErrNotACard.With("account_id", id)
	}
	if err != nil {
		return db.Account{}, err
	}
	if acc.Subtype != string(KindCreditCard) {
		return db.Account{}, cards.ErrNotACard.With("account_id", id)
	}
	return acc, nil
}

// PayStatement posts the payment of a statement as a transfer from a bank account to the card and
// links it to the statement, all in one database transaction. It returns the transaction id. The
// amount may be less than the statement's total (a partial payment) or more (a credit on the card).
func PayStatement(ctx context.Context, conn TxBeginner, in PayStatementInput) (int64, error) {
	if in.Amount <= 0 {
		return 0, ErrAmountNotPositive.With("amount", in.Amount)
	}
	if err := checkStatementMonth(in.Month); err != nil {
		return 0, err
	}
	var id int64
	err := inTx(ctx, conn, func(tx *sql.Tx) error {
		if _, err := cardAccount(ctx, tx, in.CardID); err != nil {
			return err
		}
		from, err := db.GetAccount(ctx, tx, in.FromID)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrAccountNotFound.With("account_id", in.FromID)
		}
		if err != nil {
			return err
		}
		if from.Type != TypeAsset {
			return ErrStatementPaymentAccount.With("account_id", in.FromID)
		}
		txIn, _, _, err := buildEntry(ctx, tx, EntryInput{
			Kind: EntryTransfer, Amount: in.Amount, FromID: in.FromID, ToID: in.CardID,
			Date: in.Date, Description: in.Description,
		}, 0, 0)
		if err != nil {
			return err
		}
		if id, err = postInTx(ctx, tx, txIn); err != nil {
			return err
		}
		return db.InsertStatementPayment(ctx, tx, in.CardID, in.Month, id)
	})
	if err != nil {
		return 0, err
	}
	return id, nil
}

// LinkStatementPayment attaches an existing transfer into the card to a statement. Nothing links
// silently: the caller is the user's explicit choice.
func LinkStatementPayment(ctx context.Context, conn TxBeginner, cardID int64, month string, transactionID int64) error {
	if err := checkStatementMonth(month); err != nil {
		return err
	}
	return inTx(ctx, conn, func(tx *sql.Tx) error {
		if _, err := cardAccount(ctx, tx, cardID); err != nil {
			return err
		}
		if linked, _, err := db.StatementPaymentOf(ctx, tx, transactionID); err != nil {
			return err
		} else if linked != 0 {
			return ErrPaymentLinked.With("transaction_id", transactionID)
		}
		ok, _, err := db.IsCardPayment(ctx, tx, cardID, transactionID)
		if err != nil {
			return err
		}
		if !ok {
			return ErrNotAPayment.With("transaction_id", transactionID)
		}
		return db.InsertStatementPayment(ctx, tx, cardID, month, transactionID)
	})
}

// UnlinkStatementPayment removes the link of a payment; the transfer itself stays.
func UnlinkStatementPayment(ctx context.Context, conn TxBeginner, transactionID int64) error {
	return inTx(ctx, conn, func(tx *sql.Tx) error {
		ok, err := db.DeleteStatementPayment(ctx, tx, transactionID)
		if err != nil {
			return err
		}
		if !ok {
			return ErrPaymentNotLinked.With("transaction_id", transactionID)
		}
		return nil
	})
}
