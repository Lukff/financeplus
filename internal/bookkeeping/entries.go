package bookkeeping

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"financeplus/internal/db"
	"financeplus/internal/errs"
)

// Domain errors of simple entries.
var (
	ErrUnknownEntryKind  = errs.New("unknown_entry_kind")
	ErrAmountNotPositive = errs.New("amount_not_positive")
	ErrEntryAccountType  = errs.New("entry_account_type")
	ErrSameAccount       = errs.New("entry_same_account")
	ErrAccountClosed     = errs.New("account_closed")
)

// EntryKind is what the user says happened: money spent, money received, money moved.
type EntryKind string

// The kinds of simple entry.
const (
	EntryExpense  EntryKind = "expense"
	EntryIncome   EntryKind = "income"
	EntryTransfer EntryKind = "transfer"
)

// EntryInput is the simple "from → to" form behind Gastei, Recebi and Transferi. The amount is
// always positive: the kind and the direction of from → to say where the money went, so the user
// never thinks about debits, credits or signs.
type EntryInput struct {
	Kind   EntryKind
	Amount int64 // centavos, > 0
	// FromID is where the money came from, ToID where it went. Zero means the default: for an
	// expense the To is the Expenses root, for an income the From is the Income root.
	FromID, ToID int64
	Date         string  // YYYY-MM-DD
	Time         *string // HH:MM, optional
	Description  string
	Notes        string
	// Tags are applied to the Income/Expenses split. Nil means no tags on a new entry and
	// "leave the existing tags alone" on an edit; a non-nil value replaces them (an empty value
	// clears). Transfers take no tags.
	Tags *EntryTags
	// Payee sets the transaction's payee (see PayeeRef). Nil means no payee on a new entry and
	// "leave the payee alone" on an edit; a non-nil value replaces it (an empty reference clears).
	Payee *PayeeRef
	// ConfirmReconciled allows an edit (UpdateTransaction only) to change the account or amount
	// of reconciled splits; without it ErrReconciledSplit is returned.
	ConfirmReconciled bool
}

// PostEntry writes a simple entry as a balanced two-split transaction (debit To, credit From)
// in one database transaction and returns the new transaction id.
//
//	Expense:  From is a real account (asset or liability), To an expense account.
//	Income:   From is an income account, To a real account.
//	Transfer: both are real accounts, and different.
func PostEntry(ctx context.Context, conn TxBeginner, in EntryInput) (int64, error) {
	if in.Amount <= 0 {
		return 0, ErrAmountNotPositive.With("amount", in.Amount)
	}
	var id int64
	err := inTx(ctx, conn, func(tx *sql.Tx) error {
		txIn, _, _, err := buildEntry(ctx, tx, in, 0, 0)
		if err != nil {
			return err
		}
		rows, err := entryTagRows(ctx, tx, in.Kind, tagsOf(in))
		if err != nil {
			return err
		}
		if in.Payee != nil {
			if txIn.PayeeID, err = resolvePayee(ctx, tx, *in.Payee); err != nil {
				return err
			}
		}
		id, err = postInTx(ctx, tx, txIn)
		if err != nil || len(rows) == 0 {
			return err
		}
		splits, err := db.ListTransactionSplits(ctx, tx, id)
		if err != nil {
			return err
		}
		// Splits were inserted in order: debit (To) first, credit (From) second.
		return db.ReplaceSplitTags(ctx, tx, taggedSplit(in.Kind, splits[0].ID, splits[1].ID), rows)
	})
	if err != nil {
		return 0, err
	}
	return id, nil
}

func tagsOf(in EntryInput) EntryTags {
	if in.Tags == nil {
		return EntryTags{}
	}
	return *in.Tags
}

// taggedSplit is the Income/Expenses split of an entry: the debit for an expense, the credit for
// an income. Transfers have none (0).
func taggedSplit(kind EntryKind, debitID, creditID int64) int64 {
	switch kind {
	case EntryExpense:
		return debitID
	case EntryIncome:
		return creditID
	}
	return 0
}

// buildEntry resolves and validates a simple entry into a balanced two-split transaction input,
// returning the resolved To (debit) and From (credit) account ids. A closed account is refused
// unless it is keepTo or keepFrom, the accounts an edited entry already used.
func buildEntry(ctx context.Context, tx *sql.Tx, in EntryInput, keepTo, keepFrom int64) (TransactionInput, int64, int64, error) {
	from, err := entryAccount(ctx, tx, in.FromID, defaultRoot(in.Kind, "from"))
	if err != nil {
		return TransactionInput{}, 0, 0, err
	}
	to, err := entryAccount(ctx, tx, in.ToID, defaultRoot(in.Kind, "to"))
	if err != nil {
		return TransactionInput{}, 0, 0, err
	}
	if err := checkEntryTypes(in.Kind, from, to); err != nil {
		return TransactionInput{}, 0, 0, err
	}
	if from.ID == to.ID {
		return TransactionInput{}, 0, 0, ErrSameAccount.With("account_id", from.ID)
	}
	for _, a := range []db.Account{from, to} {
		if a.Closed && a.ID != keepTo && a.ID != keepFrom {
			return TransactionInput{}, 0, 0, ErrAccountClosed.With("account_id", a.ID)
		}
	}
	txIn := TransactionInput{
		Date:        in.Date,
		Time:        in.Time,
		Description: strings.TrimSpace(in.Description),
		Notes:       strings.TrimSpace(in.Notes),
		Status:      StatusPosted,
		Splits: []SplitInput{
			{AccountID: to.ID, Amount: Amt(in.Amount)},
			{AccountID: from.ID, Amount: Amt(-in.Amount)},
		},
	}
	if err := validate(txIn); err != nil {
		return TransactionInput{}, 0, 0, err
	}
	return txIn, to.ID, from.ID, nil
}

// defaultRoot is the account type whose root stands in when the user gave no account for a role,
// or "" when the role must be given.
func defaultRoot(kind EntryKind, role string) string {
	switch {
	case kind == EntryExpense && role == "to":
		return TypeExpense
	case kind == EntryIncome && role == "from":
		return TypeIncome
	}
	return ""
}

// entryAccount loads the account for one role, falling back to a root when allowed.
func entryAccount(ctx context.Context, q db.Querier, id int64, rootType string) (db.Account, error) {
	if id == 0 {
		if rootType == "" {
			return db.Account{}, ErrAccountNotFound.With("account_id", 0)
		}
		root, err := db.RootAccountID(ctx, q, rootType)
		if err != nil {
			return db.Account{}, err
		}
		id = root
	}
	a, err := db.GetAccount(ctx, q, id)
	if errors.Is(err, sql.ErrNoRows) {
		return db.Account{}, ErrAccountNotFound.With("account_id", id)
	}
	return a, err
}

func isReal(typ string) bool { return typ == TypeAsset || typ == TypeLiability }

// checkEntryTypes enforces which kinds of account each form takes.
func checkEntryTypes(kind EntryKind, from, to db.Account) error {
	bad := func(role string, a db.Account) error {
		return ErrEntryAccountType.With("kind", string(kind), "role", role, "type", a.Type)
	}
	switch kind {
	case EntryExpense:
		if !isReal(from.Type) {
			return bad("from", from)
		}
		if to.Type != TypeExpense {
			return bad("to", to)
		}
	case EntryIncome:
		if from.Type != TypeIncome {
			return bad("from", from)
		}
		if !isReal(to.Type) {
			return bad("to", to)
		}
	case EntryTransfer:
		if !isReal(from.Type) {
			return bad("from", from)
		}
		if !isReal(to.Type) {
			return bad("to", to)
		}
	default:
		return ErrUnknownEntryKind.With("kind", string(kind))
	}
	return nil
}
