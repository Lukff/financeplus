// Package budget keeps the monthly budgets by tag (M5-S3): a ceiling per tag, optionally narrowed to
// some real accounts, as a default for every month or as an exception for one month. It knows
// nothing about Wails. Realized spending and progress are not here (M5-S4).
//
// Rules (the contract the screens rely on):
//
//   - A budget with Month "" is the default of every month; one with a month ("YYYY-MM") is an
//     exception. For a month and a tag, if any exception exists for that tag, the default rows of
//     that tag are ignored for that month (the exception replaces the default as a whole);
//     deleting the last exception falls back to the default. Changing a default changes every
//     month without an exception, past ones included.
//   - Amount is centavos and must be greater than zero. The tag must exist (any tag can carry
//     Expenses splits; income budgets are out of scope). Accounts must be real ones (asset or
//     liability); no accounts means every account.
//   - Two budgets with the same month value and the same tag may not have overlapping account sets;
//     "every account" overlaps with everything. A parent tag and its child may both have one.
//   - A tag or an account that a budget uses cannot be deleted (tag_in_budget, account_in_budget;
//     the bookkeeping package enforces it). Hiding a tag keeps its budgets.
//   - Every write is one database transaction that bumps meta.change_counter exactly once.
package budget

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/db"
	"financeplus/internal/errs"
)

// Domain errors of the budgets.
var (
	// ErrAmountInvalid: the amount is zero or negative.
	ErrAmountInvalid = errs.New("budget_amount_invalid")
	// ErrTagInvalid: the tag does not exist. Params: tag_id.
	ErrTagInvalid = errs.New("budget_tag_invalid")
	// ErrAccountInvalid: the account does not exist or is not an asset or liability. Params: account_id.
	ErrAccountInvalid = errs.New("budget_account_invalid")
	// ErrDuplicate: another budget of the same tag and month value overlaps the accounts. Params:
	// budget_id (the one in the way).
	ErrDuplicate = errs.New("budget_duplicate")
	// ErrMonthInvalid: the month is not "YYYY-MM". Params: month.
	ErrMonthInvalid = errs.New("budget_month_invalid")
	// ErrNotFound: no budget with the id. Params: budget_id.
	ErrNotFound = errs.New("budget_not_found")
	// ErrNotDefault: the budget is not a default, so it has nothing to make an exception from.
	ErrNotDefault = errs.New("budget_not_default")
	// ErrExceptionExists: the tag already has an exception in that month. Params: tag_id, month.
	ErrExceptionExists = errs.New("budget_exception_exists")
)

// Input is what a create takes from the screen. Month "" writes the default.
type Input struct {
	Month      string  `json:"month"`
	TagID      int64   `json:"tagId"`
	Amount     int64   `json:"amount"`
	AccountIDs []int64 `json:"accountIds"`
}

// Change is what an update takes: the month scope of a budget never changes.
type Change struct {
	TagID      int64   `json:"tagId"`
	Amount     int64   `json:"amount"`
	AccountIDs []int64 `json:"accountIds"`
}

// Budget is a stored budget in the shape the screens use. Month is "" for the default.
type Budget struct {
	ID         int64   `json:"id"`
	Month      string  `json:"month"`
	TagID      int64   `json:"tagId"`
	Amount     int64   `json:"amount"`
	AccountIDs []int64 `json:"accountIds"`
}

// Row is a budget in force in a month. FromDefault is true when it is a default row (no exception
// for its tag in that month); Month is the row's own scope ("" for a default).
type Row struct {
	Budget
	FromDefault bool `json:"fromDefault"`
}

// Exception is the result of CreateException: the new rows of the month (a copy of every default
// row of the tag, so the ones the user does not touch keep counting) and the copy of the row the
// user asked to change.
type Exception struct {
	ID  int64   `json:"id"`
	IDs []int64 `json:"ids"`
}

func toBudget(b db.Budget) Budget {
	ids := b.AccountIDs
	if ids == nil {
		ids = []int64{}
	}
	return Budget{ID: b.ID, Month: b.Month, TagID: b.TagID, Amount: b.Amount, AccountIDs: ids}
}

// write runs fn in one database transaction and bumps meta.change_counter once before commit.
func write(ctx context.Context, conn bookkeeping.TxBeginner, fn func(tx *sql.Tx) error) error {
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback() // no-op after Commit
	if err := fn(tx); err != nil {
		return err
	}
	if err := db.BumpChangeCounter(ctx, tx); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	return nil
}

// ValidMonth reports whether s is a "YYYY-MM" month.
func ValidMonth(s string) bool {
	if len(s) != 7 || s[4] != '-' {
		return false
	}
	for i, c := range s {
		if i != 4 && (c < '0' || c > '9') {
			return false
		}
	}
	year := int(s[0]-'0')*1000 + int(s[1]-'0')*100 + int(s[2]-'0')*10 + int(s[3]-'0')
	month := int(s[5]-'0')*10 + int(s[6]-'0')
	return year >= 1900 && month >= 1 && month <= 12
}

func uniqueSorted(ids []int64) []int64 {
	seen := map[int64]bool{}
	out := []int64{}
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// Overlap reports whether two account sets share an account; an empty set means every account and
// overlaps with everything.
func Overlap(a, b []int64) bool {
	if len(a) == 0 || len(b) == 0 {
		return true
	}
	in := map[int64]bool{}
	for _, id := range a {
		in[id] = true
	}
	for _, id := range b {
		if in[id] {
			return true
		}
	}
	return false
}

// validate checks the fields of a budget and returns the account ids cleaned. exceptID is the
// budget being updated (0 for a create); month is its scope.
func validate(ctx context.Context, q db.Querier, month string, tagID, amount int64, accountIDs []int64, exceptID int64) ([]int64, error) {
	if month != "" && !ValidMonth(month) {
		return nil, ErrMonthInvalid.With("month", month)
	}
	if amount <= 0 {
		return nil, ErrAmountInvalid
	}
	tags, err := db.ListTags(ctx, q)
	if err != nil {
		return nil, err
	}
	found := false
	for _, t := range tags {
		if t.ID == tagID {
			found = true
			break
		}
	}
	if !found {
		return nil, ErrTagInvalid.With("tag_id", tagID)
	}
	accountIDs = uniqueSorted(accountIDs)
	for _, id := range accountIDs {
		a, err := db.GetAccount(ctx, q, id)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && a.Type != "asset" && a.Type != "liability") {
			return nil, ErrAccountInvalid.With("account_id", id)
		}
		if err != nil {
			return nil, err
		}
	}
	all, err := db.ListBudgets(ctx, q)
	if err != nil {
		return nil, err
	}
	for _, o := range all {
		if o.ID != exceptID && o.TagID == tagID && o.Month == month && Overlap(o.AccountIDs, accountIDs) {
			return nil, ErrDuplicate.With("budget_id", o.ID)
		}
	}
	return accountIDs, nil
}

func load(ctx context.Context, q db.Querier, id int64) (db.Budget, error) {
	b, err := db.GetBudget(ctx, q, id)
	if errors.Is(err, sql.ErrNoRows) {
		return b, ErrNotFound.With("budget_id", id)
	}
	return b, err
}

// Create stores a budget (the default when Month is "") and returns its id.
func Create(ctx context.Context, conn bookkeeping.TxBeginner, in Input) (int64, error) {
	var id int64
	err := write(ctx, conn, func(tx *sql.Tx) error {
		accounts, err := validate(ctx, tx, in.Month, in.TagID, in.Amount, in.AccountIDs, 0)
		if err != nil {
			return err
		}
		id, err = db.InsertBudget(ctx, tx, db.Budget{Month: in.Month, TagID: in.TagID, Amount: in.Amount, AccountIDs: accounts})
		return err
	})
	return id, err
}

// Update changes the tag, amount and accounts of a budget; its month scope stays.
func Update(ctx context.Context, conn bookkeeping.TxBeginner, id int64, c Change) error {
	return write(ctx, conn, func(tx *sql.Tx) error {
		b, err := load(ctx, tx, id)
		if err != nil {
			return err
		}
		accounts, err := validate(ctx, tx, b.Month, c.TagID, c.Amount, c.AccountIDs, id)
		if err != nil {
			return err
		}
		if err := db.UpdateBudget(ctx, tx, id, c.TagID, c.Amount); err != nil {
			return err
		}
		return db.ReplaceBudgetAccounts(ctx, tx, id, accounts)
	})
}

// Delete removes a budget. Deleting the last exception of a tag in a month brings the default back.
func Delete(ctx context.Context, conn bookkeeping.TxBeginner, id int64) error {
	return write(ctx, conn, func(tx *sql.Tx) error {
		if _, err := load(ctx, tx, id); err != nil {
			return err
		}
		return db.DeleteBudget(ctx, tx, id)
	})
}

// CreateException makes the default budget defaultID an exception of month ("Mudar só neste mês"):
// every default row of the same tag is copied to the month, because an exception replaces the
// default as a whole and the rows the user does not touch must keep counting. The result carries
// the copy of defaultID (to open for editing) and all copies.
func CreateException(ctx context.Context, conn bookkeeping.TxBeginner, defaultID int64, month string) (Exception, error) {
	var res Exception
	err := write(ctx, conn, func(tx *sql.Tx) error {
		if !ValidMonth(month) {
			return ErrMonthInvalid.With("month", month)
		}
		d, err := load(ctx, tx, defaultID)
		if err != nil {
			return err
		}
		if d.Month != "" {
			return ErrNotDefault
		}
		all, err := db.ListBudgets(ctx, tx)
		if err != nil {
			return err
		}
		for _, o := range all {
			if o.TagID == d.TagID && o.Month == month {
				return ErrExceptionExists.With("tag_id", d.TagID, "month", month)
			}
		}
		for _, o := range all {
			if o.TagID != d.TagID || o.Month != "" {
				continue
			}
			id, err := db.InsertBudget(ctx, tx, db.Budget{Month: month, TagID: o.TagID, Amount: o.Amount, AccountIDs: o.AccountIDs})
			if err != nil {
				return err
			}
			res.IDs = append(res.IDs, id)
			if o.ID == defaultID {
				res.ID = id
			}
		}
		return nil
	})
	return res, err
}

// Effective resolves which budgets are in force in month from every stored budget: the exception
// rows of a tag replace its default rows as a whole. The order is by id. Pure, no database.
func Effective(all []db.Budget, month string) []Row {
	hasException := map[int64]bool{}
	for _, b := range all {
		if b.Month != "" && b.Month == month {
			hasException[b.TagID] = true
		}
	}
	out := []Row{}
	for _, b := range all {
		switch {
		case b.Month != "" && b.Month == month:
			out = append(out, Row{Budget: toBudget(b)})
		case b.Month == "" && !hasException[b.TagID]:
			out = append(out, Row{Budget: toBudget(b), FromDefault: true})
		}
	}
	return out
}

// ListForMonth returns the budgets in force in month (see Effective). It reads only.
func ListForMonth(ctx context.Context, q db.Querier, month string) ([]Row, error) {
	if !ValidMonth(month) {
		return nil, ErrMonthInvalid.With("month", month)
	}
	all, err := db.ListBudgets(ctx, q)
	if err != nil {
		return nil, err
	}
	return Effective(all, month), nil
}

// ListDefaults returns the default budgets (the ones that hold for every month without an
// exception), by id. It reads only.
func ListDefaults(ctx context.Context, q db.Querier) ([]Row, error) {
	all, err := db.ListBudgets(ctx, q)
	if err != nil {
		return nil, err
	}
	return Effective(all, ""), nil
}

// Get returns one stored budget. It reads only.
func Get(ctx context.Context, q db.Querier, id int64) (Budget, error) {
	b, err := load(ctx, q, id)
	if err != nil {
		return Budget{}, err
	}
	return toBudget(b), nil
}
