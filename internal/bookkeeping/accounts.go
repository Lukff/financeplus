package bookkeeping

import (
	"context"
	"database/sql"
	"errors"
	"sort"
	"strings"
	"unicode/utf8"

	"financeplus/internal/cards"
	"financeplus/internal/currency"
	"financeplus/internal/dates"
	"financeplus/internal/db"
	"financeplus/internal/errs"
)

// MaxAccountNameLength is the longest account name, in characters.
const MaxAccountNameLength = 80

const (
	TypeAsset     = "asset"
	TypeLiability = "liability"
	TypeIncome    = "income"
	TypeExpense   = "expense"
	TypeEquity    = "equity"
)

var (
	ErrAccountNameEmpty    = errs.New("account_name_empty")
	ErrAccountNameTooLong  = errs.New("account_name_too_long")
	ErrAccountNameTaken    = errs.New("account_name_taken")
	ErrRootAccount         = errs.New("root_account_fixed")
	ErrAccountTypeMismatch = errs.New("account_type_mismatch")
	ErrAccountCycle        = errs.New("account_cycle")
	ErrAccountHasSplits    = errs.New("account_has_splits")
	// ErrAccountInFilterSet: a saved report filter uses the account. Params: account_id, count.
	ErrAccountInFilterSet = errs.New("account_in_filter_set")
	// ErrAccountInBudget: a monthly budget is narrowed to the account. Params: account_id, count.
	ErrAccountInBudget    = errs.New("account_in_budget")
	ErrAccountHasChildren = errs.New("account_has_children")
	ErrBalanceNotZero     = errs.New("account_balance_not_zero")
	ErrOpenChildren       = errs.New("account_has_open_children")
	ErrOpeningNotAllowed  = errs.New("opening_balance_not_allowed")
	ErrUnknownKind        = errs.New("unknown_account_kind")
)

// Kind is what the user says an account is. The app turns it into a type, a subtype and a
// suggested place in the tree.
type Kind string

// The kinds offered when creating an account.
const (
	KindChecking     Kind = "checking"
	KindSavings      Kind = "savings"
	KindCash         Kind = "cash"
	KindCreditCard   Kind = "credit_card"
	KindInvestment   Kind = "investment"
	KindLoan         Kind = "loan"
	KindReceivable   Kind = "receivable"
	KindIncomeSource Kind = "income_source"
)

type kindInfo struct {
	typ      string
	subtype  string
	groupKey string // container under the root, created on demand; empty: directly under the root
}

// AllowedForeignKind reports whether an account of kind k may hold a currency other than the
// ledger's main currency.
func AllowedForeignKind(k Kind) bool {
	switch k {
	case KindChecking, KindSavings, KindCash, KindInvestment, KindReceivable, KindLoan:
		return true
	}
	return false
}

func allowedForeignSubtype(typ, subtype string) bool {
	switch subtype {
	case "bank", "savings", "cash", "investment", "receivable", "loan":
		return typ == TypeAsset || typ == TypeLiability
	}
	return false
}

var kinds = map[Kind]kindInfo{
	KindChecking:     {TypeAsset, "bank", "bank"},
	KindSavings:      {TypeAsset, "savings", "bank"},
	KindCash:         {TypeAsset, "cash", "cash"},
	KindCreditCard:   {TypeLiability, "credit_card", "credit_card"},
	KindInvestment:   {TypeAsset, "investment", "investment"},
	KindLoan:         {TypeLiability, "loan", "loan"},
	KindReceivable:   {TypeAsset, "receivable", "receivable"},
	KindIncomeSource: {TypeIncome, "income_source", ""},
}

// Suggestion is where the app proposes to put a new account of some kind.
type Suggestion struct {
	Kind    Kind
	Type    string
	Subtype string
	RootID  int64
	// GroupKey names the container the account goes into ("bank", "credit_card", ...); empty when
	// it goes directly under the root.
	GroupKey string
	// GroupID is that container if it already exists, else 0 (it is created when needed).
	GroupID int64
}

// SuggestAccount proposes the type, subtype and parent for an account of the given kind. It only
// proposes: the user can pick any parent of the same type.
func SuggestAccount(ctx context.Context, q db.Querier, kind Kind) (Suggestion, error) {
	info, ok := kinds[kind]
	if !ok {
		return Suggestion{}, ErrUnknownKind.With("kind", string(kind))
	}
	root, err := db.RootAccountID(ctx, q, info.typ)
	if err != nil {
		return Suggestion{}, err
	}
	s := Suggestion{Kind: kind, Type: info.typ, Subtype: info.subtype, RootID: root, GroupKey: info.groupKey}
	if info.groupKey != "" {
		if s.GroupID, _, err = db.FindGroupAccount(ctx, q, root, info.groupKey); err != nil {
			return Suggestion{}, err
		}
	}
	return s, nil
}

type NewAccount struct {
	Name string
	Kind Kind
	// ParentID places the account under an existing account of the same type. Nil follows the
	// suggestion (see SuggestAccount), creating the group when it does not exist yet.
	ParentID *int64

	// GroupName names the group created on demand. Required only when it is created.
	GroupName string

	// Currency is the ISO 4217 code for this account. Empty defaults to the ledger's main currency.
	Currency string

	// ClosingDay and DueDay set the cycle of a credit card (both, or neither). Other kinds refuse
	// them with card_not_a_card.
	ClosingDay, DueDay int

	// OpeningBalance is the balance on OpeningDate in natural terms (in the account's currency):
	// what you have in an asset, what you owe in a liability. Nil or zero records nothing.
	OpeningBalance *int64
	// OpeningMainAmount is the natural equivalent in the ledger's main currency when OpeningBalance
	// is non-zero on a foreign-currency account (nil defaults to OpeningBalance on main-currency accounts).
	OpeningMainAmount *int64
	OpeningDate       string // YYYY-MM-DD
	// OpeningDescription and OpeningAccountName are shown to the user in the register, so the
	// caller supplies them in the user's language.
	OpeningDescription string
	OpeningAccountName string
}

// CreateAccount creates an account (and, when needed, its group and the opening balances
// account) and records the opening balance, all in one database transaction.
func CreateAccount(ctx context.Context, conn TxBeginner, in NewAccount) (int64, error) {
	name, info, opening, err := validateNewAccount(in)
	if err != nil {
		return 0, err
	}

	var id int64
	err = inTx(ctx, conn, func(tx *sql.Tx) error {
		mainCur, cur, mainNat, err := resolveNewAccountCurrency(ctx, tx, in, opening)
		if err != nil {
			return err
		}
		parentID, err := resolveParent(ctx, tx, in, info, mainCur)
		if err != nil {
			return err
		}
		taken, err := db.SiblingNameTaken(ctx, tx, &parentID, name, 0)
		if err != nil {
			return err
		}
		if taken {
			return ErrAccountNameTaken.With("name", name)
		}
		if id, err = db.InsertAccount(ctx, tx, db.NewAccountRow{
			ParentID: &parentID, Name: name, Type: info.typ, Subtype: info.subtype, Currency: cur,
			ClosingDay: in.ClosingDay, DueDay: in.DueDay,
		}); err != nil {
			return err
		}
		if opening == 0 {
			return nil
		}
		_, err = postOpeningBalance(ctx, tx, openingText{
			Date: in.OpeningDate, Description: in.OpeningDescription, AccountName: in.OpeningAccountName,
		}, info.typ, id, opening, mainNat, mainCur)
		return err
	})
	if err != nil {
		return 0, err
	}
	return id, nil
}

func validateNewAccount(in NewAccount) (string, kindInfo, int64, error) {
	name, err := cleanAccountName(in.Name)
	if err != nil {
		return "", kindInfo{}, 0, err
	}
	info, ok := kinds[in.Kind]
	if !ok {
		return "", kindInfo{}, 0, ErrUnknownKind.With("kind", string(in.Kind))
	}
	if in.ClosingDay != 0 || in.DueDay != 0 {
		if in.Kind != KindCreditCard {
			return "", kindInfo{}, 0, cards.ErrNotACard
		}
		if err := (cards.Settings{ClosingDay: in.ClosingDay, DueDay: in.DueDay}).Validate(); err != nil {
			return "", kindInfo{}, 0, err
		}
	}
	opening := int64(0)
	if in.OpeningBalance != nil {
		opening = *in.OpeningBalance
	}
	if opening != 0 {
		if info.typ != TypeAsset && info.typ != TypeLiability {
			return "", kindInfo{}, 0, ErrOpeningNotAllowed.With("type", info.typ)
		}
		if !dates.Valid(in.OpeningDate) {
			return "", kindInfo{}, 0, ErrInvalidDate.With("date", in.OpeningDate)
		}
		if opening > MaxAmount || opening < -MaxAmount {
			return "", kindInfo{}, 0, ErrAmountOutOfRange
		}
	}
	return name, info, opening, nil
}

func resolveNewAccountCurrency(ctx context.Context, q db.Querier, in NewAccount, opening int64) (mainCur, cur string, mainNat int64, err error) {
	mainCur, err = db.LedgerCurrency(ctx, q)
	if err != nil {
		return "", "", 0, err
	}
	cur = in.Currency
	if cur == "" {
		cur = mainCur
	}
	if !currency.Known(cur) {
		return "", "", 0, currency.ErrUnknownCurrency.With("currency", cur)
	}
	if cur != mainCur && !AllowedForeignKind(in.Kind) {
		return "", "", 0, ErrCurrencyNotAllowed.With("kind", string(in.Kind), "currency", cur)
	}
	mainNat, err = resolveOpeningMainAmount(cur, mainCur, opening, in.OpeningMainAmount)
	if err != nil {
		return "", "", 0, err
	}
	return mainCur, cur, mainNat, nil
}

func resolveOpeningMainAmount(accCur, mainCur string, opening int64, mainPtr *int64) (int64, error) {
	if opening == 0 {
		return 0, nil
	}
	if accCur == mainCur {
		if mainPtr != nil && *mainPtr != opening {
			return 0, ErrInvalidQuantity.With("amount", *mainPtr)
		}
		return opening, nil
	}
	if mainPtr == nil {
		return 0, ErrMissingMainAmount
	}
	m := *mainPtr
	if m == 0 || m > MaxAmount || m < -MaxAmount {
		return 0, ErrAmountOutOfRange.With("amount", m)
	}
	if (m > 0) != (opening > 0) {
		return 0, ErrInvalidQuantity.With("amount", m)
	}
	return m, nil
}

// resolveParent returns the parent for a new account: the one given, or the suggested one
// (creating its group when missing).
func resolveParent(ctx context.Context, tx *sql.Tx, in NewAccount, info kindInfo, mainCur string) (int64, error) {
	if in.ParentID != nil {
		parent, err := db.GetAccount(ctx, tx, *in.ParentID)
		if errors.Is(err, sql.ErrNoRows) {
			return 0, ErrAccountNotFound.With("account_id", *in.ParentID)
		}
		if err != nil {
			return 0, err
		}
		if parent.Type != info.typ {
			return 0, ErrAccountTypeMismatch.With("expected", info.typ, "found", parent.Type)
		}
		return parent.ID, nil
	}
	root, err := db.RootAccountID(ctx, tx, info.typ)
	if err != nil {
		return 0, err
	}
	if info.groupKey == "" {
		return root, nil
	}
	group, found, err := db.FindGroupAccount(ctx, tx, root, info.groupKey)
	if err != nil {
		return 0, err
	}
	if found {
		return group, nil
	}
	groupName, err := cleanAccountName(in.GroupName)
	if err != nil {
		return 0, err
	}
	taken, err := db.SiblingNameTaken(ctx, tx, &root, groupName, 0)
	if err != nil {
		return 0, err
	}
	if taken {
		return 0, ErrAccountNameTaken.With("name", groupName)
	}
	return db.InsertAccount(ctx, tx, db.NewAccountRow{
		ParentID: &root, Name: groupName, Type: info.typ, Subtype: info.groupKey, Currency: mainCur, Placeholder: true,
	})
}

// openingText is what an opening balance entry is written with: its date and the user-language
// texts (the entry's description and the name of the opening balances account, used only when
// that account is created).
type openingText struct {
	Date        string
	Description string
	AccountName string
}

// openingDebit is the raw amount of the account's split for a natural opening balance: an asset
// holds its balance as a debit, a liability as a credit.
func openingDebit(typ string, natural int64) int64 {
	if typ == TypeLiability {
		return -natural
	}
	return natural
}

// postOpeningBalance records the opening balance of an account against the opening balances
// account (created on demand) and returns the new transaction id.
func postOpeningBalance(ctx context.Context, tx *sql.Tx, in openingText, typ string, accountID, naturalQty, naturalMain int64, mainCur string) (int64, error) {
	equity, found, err := db.FindOpeningAccount(ctx, tx)
	if err != nil {
		return 0, err
	}
	if !found {
		name, err := cleanAccountName(in.AccountName)
		if err != nil {
			return 0, err
		}
		root, err := db.RootAccountID(ctx, tx, TypeEquity)
		if err != nil {
			return 0, err
		}
		taken, err := db.SiblingNameTaken(ctx, tx, &root, name, 0)
		if err != nil {
			return 0, err
		}
		if taken {
			return 0, ErrAccountNameTaken.With("name", name)
		}
		if equity, err = db.InsertAccount(ctx, tx, db.NewAccountRow{
			ParentID: &root, Name: name, Type: TypeEquity, Subtype: db.OpeningBalancesSubtype, Currency: mainCur,
		}); err != nil {
			return 0, err
		}
	}
	debitQty := openingDebit(typ, naturalQty)
	debitMain := openingDebit(typ, naturalMain)
	txIn := TransactionInput{
		Date:        in.Date,
		Description: in.Description,
		Status:      StatusPosted,
		Splits: []SplitInput{
			{AccountID: accountID, Amount: Amt(debitMain), Quantity: Amt(debitQty)},
			{AccountID: equity, Amount: Amt(-debitMain)},
		},
	}
	if err := validate(txIn); err != nil {
		return 0, err
	}
	return postInTx(ctx, tx, txIn)
}

// RenameAccount refuses root accounts.
func RenameAccount(ctx context.Context, conn TxBeginner, id int64, name string) error {
	name, err := cleanAccountName(name)
	if err != nil {
		return err
	}
	return inTx(ctx, conn, func(tx *sql.Tx) error {
		acc, err := editable(ctx, tx, id)
		if err != nil {
			return err
		}
		taken, err := db.SiblingNameTaken(ctx, tx, acc.ParentID, name, id)
		if err != nil {
			return err
		}
		if taken {
			return ErrAccountNameTaken.With("name", name)
		}
		return db.SetAccountName(ctx, tx, id, name)
	})
}

// SetCardSettings sets the closing and due day of a credit card. Both zero clears the cycle;
// otherwise both must be days of the month (1 to 31). Other accounts are refused with
// card_not_a_card.
func SetCardSettings(ctx context.Context, conn TxBeginner, id int64, closingDay, dueDay int) error {
	if closingDay != 0 || dueDay != 0 {
		if err := (cards.Settings{ClosingDay: closingDay, DueDay: dueDay}).Validate(); err != nil {
			return err
		}
	}
	return inTx(ctx, conn, func(tx *sql.Tx) error {
		acc, err := editable(ctx, tx, id)
		if err != nil {
			return err
		}
		if acc.Subtype != string(KindCreditCard) {
			return cards.ErrNotACard.With("account_id", id)
		}
		if err := db.SetCardSettings(ctx, tx, id, closingDay, dueDay); err != nil {
			return err
		}
		// Forecast installments follow the new cycle.
		return refreshPlanDates(ctx, tx, id)
	})
}

// MoveAccount moves an account (and everything below it) under another parent of the same type.
func MoveAccount(ctx context.Context, conn TxBeginner, id, newParentID int64) error {
	return inTx(ctx, conn, func(tx *sql.Tx) error {
		acc, err := editable(ctx, tx, id)
		if err != nil {
			return err
		}
		parent, err := db.GetAccount(ctx, tx, newParentID)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrAccountNotFound.With("account_id", newParentID)
		}
		if err != nil {
			return err
		}
		if parent.Type != acc.Type {
			return ErrAccountTypeMismatch.With("expected", acc.Type, "found", parent.Type)
		}
		inside, err := db.IsDescendant(ctx, tx, id, newParentID)
		if err != nil {
			return err
		}
		if inside {
			return ErrAccountCycle.With("account_id", id, "parent_id", newParentID)
		}
		taken, err := db.SiblingNameTaken(ctx, tx, &newParentID, acc.Name, id)
		if err != nil {
			return err
		}
		if taken {
			return ErrAccountNameTaken.With("name", acc.Name)
		}
		return db.SetAccountParent(ctx, tx, id, newParentID)
	})
}

func SetAccountHidden(ctx context.Context, conn TxBeginner, id int64, hidden bool) error {
	return inTx(ctx, conn, func(tx *sql.Tx) error {
		if _, err := editable(ctx, tx, id); err != nil {
			return err
		}
		return db.SetAccountHidden(ctx, tx, id, hidden)
	})
}

// SetAccountPlaceholder marks an account as a container that takes no splits, or turns it back
// into a regular one. Marking is refused while the account has splits.
func SetAccountPlaceholder(ctx context.Context, conn TxBeginner, id int64, placeholder bool) error {
	return inTx(ctx, conn, func(tx *sql.Tx) error {
		if _, err := editable(ctx, tx, id); err != nil {
			return err
		}
		if placeholder {
			n, err := db.CountAccountSplits(ctx, tx, id)
			if err != nil {
				return err
			}
			if n > 0 {
				return ErrAccountHasSplits.With("account_id", id, "count", n)
			}
		}
		return db.SetAccountPlaceholder(ctx, tx, id, placeholder)
	})
}

// SetAccountCurrency changes an account's currency while it has no splits.
func SetAccountCurrency(ctx context.Context, conn TxBeginner, id int64, cur string) error {
	if !currency.Known(cur) {
		return currency.ErrUnknownCurrency.With("currency", cur)
	}
	return inTx(ctx, conn, func(tx *sql.Tx) error {
		acc, err := editable(ctx, tx, id)
		if err != nil {
			return err
		}
		if acc.Placeholder {
			return ErrPlaceholderAccount.With("account_id", id)
		}
		mainCur, err := db.LedgerCurrency(ctx, tx)
		if err != nil {
			return err
		}
		if cur != mainCur && !allowedForeignSubtype(acc.Type, acc.Subtype) {
			return ErrCurrencyNotAllowed.With("kind", acc.Subtype, "currency", cur)
		}
		if acc.Currency == cur {
			return nil
		}
		splits, err := db.CountAccountSplits(ctx, tx, id)
		if err != nil {
			return err
		}
		if splits > 0 {
			return ErrCurrencyImmutable.With("account_id", id)
		}
		return db.SetAccountCurrency(ctx, tx, id, cur)
	})
}

// SetAccountClosed closes an account or reopens it. Closing is refused while the account (with
// everything below it) has a non-zero balance, or while it has children that are still open.
func SetAccountClosed(ctx context.Context, conn TxBeginner, id int64, closed bool) error {
	return inTx(ctx, conn, func(tx *sql.Tx) error {
		if _, err := editable(ctx, tx, id); err != nil {
			return err
		}
		if closed {
			open, err := db.CountOpenChildAccounts(ctx, tx, id)
			if err != nil {
				return err
			}
			if open > 0 {
				return ErrOpenChildren.With("account_id", id, "count", open)
			}
			nonZero, err := db.SubtreeHasNonZeroBalance(ctx, tx, id)
			if err != nil {
				return err
			}
			if nonZero {
				return ErrBalanceNotZero.With("account_id", id)
			}
		}
		return db.SetAccountClosed(ctx, tx, id, closed)
	})
}

// DeleteAccount deletes an account that has no splits and no children. There is no cascade:
// anything with history is closed or hidden instead.
func DeleteAccount(ctx context.Context, conn TxBeginner, id int64) error {
	return inTx(ctx, conn, func(tx *sql.Tx) error {
		if _, err := editable(ctx, tx, id); err != nil {
			return err
		}
		children, err := db.CountChildAccounts(ctx, tx, id)
		if err != nil {
			return err
		}
		if children > 0 {
			return ErrAccountHasChildren.With("account_id", id, "count", children)
		}
		splits, err := db.CountAccountSplits(ctx, tx, id)
		if err != nil {
			return err
		}
		if splits > 0 {
			return ErrAccountHasSplits.With("account_id", id, "count", splits)
		}
		sets, err := db.CountReportFilterSetsOfAccount(ctx, tx, id)
		if err != nil {
			return err
		}
		if sets > 0 {
			return ErrAccountInFilterSet.With("account_id", id, "count", sets)
		}
		budgets, err := db.CountBudgetsOfAccount(ctx, tx, id)
		if err != nil {
			return err
		}
		if budgets > 0 {
			return ErrAccountInBudget.With("account_id", id, "count", budgets)
		}
		return db.DeleteAccount(ctx, tx, id)
	})
}

// editable loads an account the user may change: it must exist and not be a root.
func editable(ctx context.Context, q db.Querier, id int64) (db.Account, error) {
	acc, err := db.GetAccount(ctx, q, id)
	if errors.Is(err, sql.ErrNoRows) {
		return db.Account{}, ErrAccountNotFound.With("account_id", id)
	}
	if err != nil {
		return db.Account{}, err
	}
	if acc.ParentID == nil {
		return db.Account{}, ErrRootAccount.With("account_id", id)
	}
	return acc, nil
}

func cleanAccountName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", ErrAccountNameEmpty
	}
	if n := utf8.RuneCountInString(name); n > MaxAccountNameLength {
		return "", ErrAccountNameTooLong.With("max", MaxAccountNameLength)
	}
	return name, nil
}

// AccountNode is an account in tree order with its balances in natural terms: an asset or an
// expense shows what it holds or spent, a liability, an income or an equity account shows the
// opposite of the raw sum. Only posted splits count.
type AccountNode struct {
	ID          int64
	ParentID    *int64
	Name        string
	Type        string
	Subtype     string
	Currency    string
	Placeholder bool
	Hidden      bool
	Closed      bool
	Root        bool
	Depth       int
	// ClosingDay and DueDay are the card cycle days; 0 when not set.
	ClosingDay int
	DueDay     int
	// Balance is the account's own balance in its currency; Total adds same-currency descendants
	// (or converted main-currency descendants on main-currency groups).
	Balance     int64
	Total       int64
	MainBalance *int64
	MissingRate bool
}

// ListAccounts returns every account in tree order (roots first, in their fixed order, each
// followed by its children sorted by name), with natural-sign balances.
func ListAccounts(ctx context.Context, q db.Querier) ([]AccountNode, error) {
	mainCur, err := db.LedgerCurrency(ctx, q)
	if err != nil {
		return nil, err
	}
	rows, err := db.ListAccountRows(ctx, q)
	if err != nil {
		return nil, err
	}
	rates := newRateLookup(ctx, q, mainCur, "9999-12-31")
	children := map[int64][]db.AccountRow{}
	var roots []db.AccountRow
	for _, r := range rows {
		if r.ParentID == nil {
			roots = append(roots, r)
		} else {
			children[*r.ParentID] = append(children[*r.ParentID], r)
		}
	}
	for _, list := range children {
		sort.SliceStable(list, func(i, j int) bool {
			return strings.ToLower(list[i].Name) < strings.ToLower(list[j].Name)
		})
	}

	var out []AccountNode
	var walk func(r db.AccountRow, depth int) (sameCurRaw int64, mainCurRaw int64, missing bool, err error)
	walk = func(r db.AccountRow, depth int) (int64, int64, bool, error) {
		at := len(out)
		out = append(out, AccountNode{
			ID: r.ID, ParentID: r.ParentID, Name: r.Name, Type: r.Type, Subtype: r.Subtype,
			Currency: r.Currency, Placeholder: r.Placeholder, Hidden: r.Hidden, Closed: r.Closed,
			Root: r.ParentID == nil, Depth: depth, Balance: natural(r.Type, r.Balance),
			ClosingDay: r.ClosingDay, DueDay: r.DueDay,
		})
		total := r.Balance
		mainTotal := r.Balance
		var missing bool
		if r.Currency != mainCur {
			mainTotal = 0
		}
		for _, c := range children[r.ID] {
			cSame, cMain, cMiss, err := walk(c, depth+1)
			if err != nil {
				return 0, 0, false, err
			}
			if c.Currency == r.Currency {
				total += cSame
			}
			if r.Currency == mainCur {
				mainTotal += cMain
				if cMiss {
					missing = true
				}
			}
		}
		if r.Currency == mainCur {
			total = mainTotal
		} else {
			convOwn, ok, err := rates.convert(r.Balance, r.Currency)
			if err != nil {
				return 0, 0, false, err
			}
			convTotal, _, err := rates.convert(total, r.Currency)
			if err != nil {
				return 0, 0, false, err
			}
			if ok {
				nat := natural(r.Type, convOwn)
				out[at].MainBalance = &nat
				mainTotal = convTotal
			} else if total != 0 {
				missing = true
			}
		}
		out[at].Total = natural(r.Type, total)
		out[at].MissingRate = missing
		return total, mainTotal, missing, nil
	}
	for _, r := range roots {
		if _, _, _, err := walk(r, 0); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// natural converts a raw balance (debits positive) to the sign people expect for the type.
func natural(accountType string, raw int64) int64 {
	switch accountType {
	case TypeLiability, TypeIncome, TypeEquity:
		return -raw
	}
	return raw
}
