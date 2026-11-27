package bookkeeping

import (
	"context"
	"database/sql"
	"errors"

	"financeplus/internal/dates"
	"financeplus/internal/db"
	"financeplus/internal/errs"
)

// ErrOpeningReconciled: the opening balance entry is reconciled with a statement, so its amount
// and date are fixed. Params: account_id, transaction_id.
var ErrOpeningReconciled = errs.New("opening_balance_reconciled")

// OpeningBalance is an account's opening balance as shown in the adjust dialog.
type OpeningBalance struct {
	AccountID int64
	Currency  string
	// Exists is false when the account has no opening balance entry; the fields below it are then
	// zero.
	Exists        bool
	TransactionID int64
	// Amount is in natural terms in the account's currency: what you hold in an asset, what you
	// owe in a liability.
	Amount int64
	// MainAmount is in natural terms in the ledger's main currency (equals Amount for main-currency accounts).
	MainAmount int64
	Date       string
	// Reconciled is set when the entry is reconciled with a statement (it cannot be adjusted).
	Reconciled bool
	// EarliestDate is the date of the account's earliest posted entry other than the opening
	// balance, "" when there is none. The dialog proposes the day before it.
	EarliestDate string
	// Balance is the account's current balance (every posted entry, natural terms, account currency),
	// the same figure as the account tree.
	Balance int64
}

// OpeningBalanceInput sets an account's opening balance.
type OpeningBalanceInput struct {
	AccountID int64
	// Amount is in natural terms in the account's currency. Zero removes the opening balance.
	Amount int64
	// MainAmount is the natural equivalent in the ledger's main currency. Required for
	// foreign-currency accounts when Amount is non-zero; nil defaults to Amount on main-currency accounts.
	MainAmount *int64
	Date       string // YYYY-MM-DD; ignored when Amount is zero
	// Description and OpeningAccountName are used only when the entry (or the opening balances
	// account) is created; the caller supplies them in the user's language.
	Description        string
	OpeningAccountName string
}

const (
	OpeningCreated   = "created"
	OpeningUpdated   = "updated"
	OpeningRemoved   = "removed"
	OpeningUnchanged = "unchanged"
)

type OpeningBalanceResult struct {
	Outcome string
	// TransactionID is the opening balance entry, 0 when removed or when there is none.
	TransactionID int64
}

// openingAccount loads an account whose opening balance may be read or set: it must exist, not be
// a root, and be a real account (asset or liability).
func openingAccount(ctx context.Context, q db.Querier, id int64) (db.Account, error) {
	acc, err := editable(ctx, q, id)
	if err != nil {
		return db.Account{}, err
	}
	if acc.Type != TypeAsset && acc.Type != TypeLiability {
		return db.Account{}, ErrOpeningNotAllowed.With("type", acc.Type)
	}
	return acc, nil
}

// GetOpeningBalance returns the account's opening balance entry, if any, with what the adjust
// dialog needs around it. The entry is the one CreateAccount writes: a posted transaction of two
// splits, one on the account and one on the opening balances account (the earliest by date, id).
func GetOpeningBalance(ctx context.Context, q db.Querier, accountID int64) (OpeningBalance, error) {
	acc, err := openingAccount(ctx, q, accountID)
	if err != nil {
		return OpeningBalance{}, err
	}
	out := OpeningBalance{AccountID: accountID, Currency: acc.Currency}
	equity, found, err := db.FindOpeningAccount(ctx, q)
	if err != nil {
		return OpeningBalance{}, err
	}
	if found {
		e, ok, err := db.FindOpeningEntry(ctx, q, accountID, equity)
		if err != nil {
			return OpeningBalance{}, err
		}
		if ok {
			out.Exists, out.TransactionID, out.Date = true, e.TransactionID, e.Date
			out.Amount = natural(acc.Type, e.Quantity)
			out.MainAmount = natural(acc.Type, e.Amount)
			out.Reconciled = e.ReconcileState == ReconcileReconciled
		}
	}
	if out.EarliestDate, err = db.EarliestEntryDate(ctx, q, accountID, out.TransactionID); err != nil {
		return OpeningBalance{}, err
	}
	raw, err := db.AccountBalanceOn(ctx, q, accountID, "9999-12-31")
	if err != nil {
		return OpeningBalance{}, err
	}
	out.Balance = natural(acc.Type, raw)
	return out, nil
}

// errNoChange rolls back a SetOpeningBalance that has nothing to write, so the change counter is
// not bumped.
var errNoChange = errors.New("opening balance unchanged")

// SetOpeningBalance sets, changes or removes an account's opening balance in one database
// transaction, bumping meta.change_counter once (not at all when nothing changes):
//   - with an opening balance entry, its amount and date are updated in place (no second entry);
//     an amount change sends a cleared split back to not cleared;
//   - without one, it is created exactly as CreateAccount does;
//   - a zero amount deletes the entry (nothing happens when there is none).
//
// It is refused for roots, accounts that are not real (ErrOpeningNotAllowed), placeholders,
// closed accounts, an invalid date or amount, and a reconciled entry (ErrOpeningReconciled).
func SetOpeningBalance(ctx context.Context, conn TxBeginner, in OpeningBalanceInput) (OpeningBalanceResult, error) {
	if err := validateOpeningInput(in); err != nil {
		return OpeningBalanceResult{}, err
	}
	var res OpeningBalanceResult
	err := inTx(ctx, conn, func(tx *sql.Tx) error {
		acc, mainNat, err := loadOpeningTarget(ctx, tx, in)
		if err != nil {
			return err
		}
		var (
			entry  db.OpeningEntry
			exists bool
		)
		equity, found, err := db.FindOpeningAccount(ctx, tx)
		if err != nil {
			return err
		}
		if found {
			if entry, exists, err = db.FindOpeningEntry(ctx, tx, acc.ID, equity); err != nil {
				return err
			}
		}
		if !exists {
			if in.Amount == 0 {
				res = OpeningBalanceResult{Outcome: OpeningUnchanged}
				return errNoChange
			}
			mainCur, err := db.LedgerCurrency(ctx, tx)
			if err != nil {
				return err
			}
			id, err := postOpeningBalance(ctx, tx, openingText{
				Date: in.Date, Description: in.Description, AccountName: in.OpeningAccountName,
			}, acc.Type, acc.ID, in.Amount, mainNat, mainCur)
			if err != nil {
				return err
			}
			res = OpeningBalanceResult{Outcome: OpeningCreated, TransactionID: id}
			return nil
		}

		if entry.ReconcileState == ReconcileReconciled {
			return ErrOpeningReconciled.With("account_id", acc.ID, "transaction_id", entry.TransactionID)
		}
		if in.Amount == 0 {
			if _, err := db.DeleteTransaction(ctx, tx, entry.TransactionID); err != nil {
				return err
			}
			res = OpeningBalanceResult{Outcome: OpeningRemoved}
			return nil
		}
		debitQty := openingDebit(acc.Type, in.Amount)
		debitAmt := openingDebit(acc.Type, mainNat)
		if debitAmt == entry.Amount && debitQty == entry.Quantity && in.Date == entry.Date {
			res = OpeningBalanceResult{Outcome: OpeningUnchanged, TransactionID: entry.TransactionID}
			return errNoChange
		}
		if in.Date != entry.Date {
			if err := db.UpdateTransactionHeader(ctx, tx, entry.TransactionID, db.TransactionRow{
				Date: in.Date, Time: entry.Time, Description: entry.Description, Notes: entry.Notes,
			}); err != nil {
				return err
			}
		}
		if debitAmt != entry.Amount || debitQty != entry.Quantity {
			if err := updateOpeningEntryAmounts(ctx, tx, entry, acc.ID, equity, debitAmt, debitQty); err != nil {
				return err
			}
		}
		res = OpeningBalanceResult{Outcome: OpeningUpdated, TransactionID: entry.TransactionID}
		return nil
	})
	if errors.Is(err, errNoChange) {
		return res, nil
	}
	if err != nil {
		return OpeningBalanceResult{}, err
	}
	return res, nil
}

func validateOpeningInput(in OpeningBalanceInput) error {
	if in.Amount > MaxAmount || in.Amount < -MaxAmount {
		return ErrAmountOutOfRange.With("amount", in.Amount)
	}
	if in.Amount != 0 && !dates.Valid(in.Date) {
		return ErrInvalidDate.With("date", in.Date)
	}
	return nil
}

func loadOpeningTarget(ctx context.Context, q db.Querier, in OpeningBalanceInput) (db.Account, int64, error) {
	acc, err := openingAccount(ctx, q, in.AccountID)
	if err != nil {
		return db.Account{}, 0, err
	}
	if acc.Placeholder {
		return db.Account{}, 0, ErrPlaceholderAccount.With("account_id", acc.ID)
	}
	if acc.Closed {
		return db.Account{}, 0, ErrAccountClosed.With("account_id", acc.ID)
	}
	mainCur, err := db.LedgerCurrency(ctx, q)
	if err != nil {
		return db.Account{}, 0, err
	}
	mainNat, err := resolveOpeningMainAmount(acc.Currency, mainCur, in.Amount, in.MainAmount)
	if err != nil {
		return db.Account{}, 0, err
	}
	return acc, mainNat, nil
}

func updateOpeningEntryAmounts(ctx context.Context, tx *sql.Tx, entry db.OpeningEntry, accID, equityID, debitAmt, debitQty int64) error {
	// The figures changed: a cleared mark no longer holds (reconciled was refused above).
	reset := entry.ReconcileState != ReconcileNone
	if err := db.UpdateSplitAccountAmount(ctx, tx, entry.AccountSplitID, accID, debitAmt, debitQty, reset); err != nil {
		return err
	}
	return db.UpdateSplitAccountAmount(ctx, tx, entry.EquitySplitID, equityID, -debitAmt, -debitAmt, true)
}
