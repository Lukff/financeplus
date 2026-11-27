package bookkeeping

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"financeplus/internal/db"
	"financeplus/internal/errs"
)

var (
	ErrUnknownEntryKind  = errs.New("unknown_entry_kind")
	ErrAmountNotPositive = errs.New("amount_not_positive")
	ErrEntryAccountType  = errs.New("entry_account_type")
	ErrSameAccount       = errs.New("entry_same_account")
	ErrAccountClosed     = errs.New("account_closed")
	// ErrForecastAmountState: a forecast entry's kind of amount is not fixed, estimated or unknown,
	// or an unknown one carries an amount.
	ErrForecastAmountState = errs.New("forecast_amount_state")
)

// EntryKind is what the user says happened: money spent, money received, money moved.
type EntryKind string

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
	Amount int64 // main currency minor units, > 0
	// FromQuantity and ToQuantity are non-negative minor units in the respective account's
	// currency. 0 defaults to Amount on main-currency legs and is refused on foreign legs (unless
	// an unknown-amount forecast).
	FromQuantity int64
	ToQuantity   int64
	// FromID is where the money came from, ToID where it went. Zero means the default: for an
	// expense the To is the Expenses root, for an income the From is the Income root.
	FromID, ToID int64
	Date         string  // YYYY-MM-DD
	Time         *string // HH:MM, optional
	Description  string
	Notes        string
	// TagIDs are applied to the Income/Expenses split (any number, at most one per tree). Nil
	// means no tags on a new entry and "leave the existing tags alone" on an edit; a non-nil value
	// replaces them (an empty slice clears). Transfers take no tags.
	TagIDs []int64
	// Payee sets the transaction's payee (see PayeeRef). Nil means no payee on a new entry and
	// "leave the payee alone" on an edit; a non-nil value replaces it (an empty reference clears).
	Payee *PayeeRef
	// ConfirmReconciled allows an edit (UpdateTransaction only) to change the account or amount
	// of reconciled splits; without it ErrReconciledSplit is returned.
	ConfirmReconciled bool
	// Forecast writes a one-off forecast (no schedule) instead of a posted entry. AmountState is
	// then AmountFixed (or ""), AmountEstimated or AmountUnknown; an unknown amount takes Amount 0.
	Forecast    bool
	AmountState string
}

// PostEntry writes a simple entry as a balanced two-split transaction (debit To, credit From)
// in one database transaction and returns the new transaction id.
//
//	Expense:  From is a real account (asset or liability), To an expense account.
//	Income:   From is an income account, To a real account.
//	Transfer: both are real accounts, and different.
func PostEntry(ctx context.Context, conn TxBeginner, in EntryInput) (int64, error) {
	if err := checkEntryAmount(in); err != nil {
		return 0, err
	}
	var id int64
	err := inTx(ctx, conn, func(tx *sql.Tx) error {
		txIn, _, _, err := buildEntry(ctx, tx, in, 0, 0)
		if err != nil {
			return err
		}
		rows, err := entryTagIDs(ctx, tx, in.Kind, in.TagIDs)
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
	mainCur, err := db.LedgerCurrency(ctx, tx)
	if err != nil {
		return TransactionInput{}, 0, 0, err
	}
	status, debit, credit, est := entryAmounts(in)
	toQty, err := resolveEntryLegQty(to.Currency, mainCur, in.Amount, in.ToQuantity, status, debit == nil, 0)
	if err != nil {
		return TransactionInput{}, 0, 0, err
	}
	fromQty, err := resolveEntryLegQty(from.Currency, mainCur, in.Amount, in.FromQuantity, status, credit == nil, 1)
	if err != nil {
		return TransactionInput{}, 0, 0, err
	}
	var negFromQty *int64
	if fromQty != nil {
		v := -*fromQty
		negFromQty = &v
	}
	txIn := TransactionInput{
		Date:        in.Date,
		Time:        in.Time,
		Description: strings.TrimSpace(in.Description),
		Notes:       strings.TrimSpace(in.Notes),
		Status:      status,
		Splits: []SplitInput{
			{AccountID: to.ID, Amount: debit, Quantity: toQty, Estimated: est},
			{AccountID: from.ID, Amount: credit, Quantity: negFromQty, Estimated: est},
		},
	}
	if err := validate(txIn); err != nil {
		return TransactionInput{}, 0, 0, err
	}
	return txIn, to.ID, from.ID, nil
}

func resolveEntryLegQty(accCur, mainCur string, mainAmt, legQty int64, status string, unknown bool, splitIdx int) (*int64, error) {
	if unknown {
		if legQty != 0 {
			return nil, ErrInvalidQuantity.With("split", splitIdx)
		}
		return nil, nil
	}
	if accCur == mainCur {
		if legQty != 0 && legQty != mainAmt {
			return nil, ErrInvalidQuantity.With("split", splitIdx)
		}
		v := mainAmt
		return &v, nil
	}
	if legQty <= 0 || legQty > MaxAmount {
		return nil, ErrInvalidQuantity.With("split", splitIdx)
	}
	v := legQty
	return &v, nil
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

// checkEntryAmount checks the amount against the entry's kind of amount: a posted entry and a fixed
// or estimated forecast need a positive amount, an unknown forecast none.
func checkEntryAmount(in EntryInput) error {
	if !in.Forecast {
		if in.Amount <= 0 {
			return ErrAmountNotPositive.With("amount", in.Amount)
		}
		return nil
	}
	switch in.AmountState {
	case "", AmountFixed, AmountEstimated:
		if in.Amount <= 0 || in.Amount > MaxAmount {
			return ErrAmountNotPositive.With("amount", in.Amount)
		}
	case AmountUnknown:
		if in.Amount != 0 {
			return ErrForecastAmountState.With("state", in.AmountState, "amount", in.Amount)
		}
	default:
		return ErrForecastAmountState.With("state", in.AmountState)
	}
	return nil
}

// entryAmounts is the status and the debit and credit amounts an entry writes.
func entryAmounts(in EntryInput) (status string, debit, credit *int64, estimated bool) {
	if !in.Forecast {
		return StatusPosted, Amt(in.Amount), Amt(-in.Amount), false
	}
	if in.AmountState == AmountUnknown {
		return StatusForecast, nil, nil, false
	}
	return StatusForecast, Amt(in.Amount), Amt(-in.Amount), in.AmountState == AmountEstimated
}
