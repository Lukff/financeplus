// Package reportsets keeps the saved filters of the report tabs (M5-S10): a named set of tags,
// accounts and a relative period, per tab, stored in the ledger so it travels with a sync. It knows
// nothing about Wails.
//
// Rules (the contract the screens rely on):
//
//   - A set belongs to one tab (gastos, comparar, patrimonio, caixa) and is applied only there.
//     The tags of a set are stored as chosen; the report core adds their descendants when it runs.
//   - A set stores a period shortcut (este-mes, mes-passado, 3-meses, 6-meses, 12-meses,
//     este-ano), tags and accounts. A custom date range is never stored: saving with one keeps
//     the other filters, stores no period and the result says PeriodSaved is false. The
//     patrimonio tab ignores tags, so none are stored for it. "Sem tags" is not stored either.
//   - A set with no period, no tags and no accounts is refused (filter_set_empty).
//   - The name is trimmed, 1 to MaxNameLen characters, and unique per tab ignoring case and
//     accents.
//   - At most one set per tab is the default; marking one clears the previous one in the same
//     write. Marking the default again (or unmarking a set that is not) changes nothing and does
//     not count as a change.
//   - Every write (save, rename, update, set/clear default, delete) is one database transaction
//     that bumps meta.change_counter exactly once. Apply and List only read.
//   - A tag or an account that a set uses cannot be deleted (tag_in_filter_set,
//     account_in_filter_set; the bookkeeping package enforces it), so a set never loses a member.
package reportsets

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/db"
	"financeplus/internal/errs"
	"financeplus/internal/reports"
	"financeplus/internal/textfold"
)

// MaxNameLen is the longest set name, in characters.
const MaxNameLen = 60

// Domain errors of the saved filters.
var (
	// ErrNameInvalid: the name is empty or longer than MaxNameLen. Params: max.
	ErrNameInvalid = errs.New("filter_set_name_invalid")
	// ErrNameDuplicate: another set of the tab has this name (ignoring case and accents).
	ErrNameDuplicate = errs.New("filter_set_name_duplicate")
	// ErrNotFound: no set with the id. Params: set_id.
	ErrNotFound = errs.New("filter_set_not_found")
	// ErrEmpty: nothing to save (no tags, accounts or period).
	ErrEmpty = errs.New("filter_set_empty")
	// ErrUnknownTab: the tab is not one of the four report tabs. Params: tab.
	ErrUnknownTab = errs.New("filter_set_tab_unknown")
	// ErrUnknownPeriod: the period is not a shortcut nor "personalizado". Params: period.
	ErrUnknownPeriod = errs.New("filter_set_period_unknown")
)

// Tabs are the report tabs, as the URL names them.
var Tabs = []string{"gastos", "comparar", "patrimonio", "caixa"}

// Periods are the shortcuts a set can store.
var Periods = []string{"este-mes", "mes-passado", "3-meses", "6-meses", "12-meses", "este-ano"}

// CustomPeriod is the period of a custom date range: never stored.
const CustomPeriod = "personalizado"

// Filter is what a save or an update takes from the screen. Period is a shortcut, CustomPeriod or
// "" (none).
type Filter struct {
	Period     string  `json:"period"`
	TagIDs     []int64 `json:"tagIds"`
	AccountIDs []int64 `json:"accountIds"`
}

// Set is a saved filter in the shape the screens apply: Period is the shortcut ("" when the set
// has none, so the period on screen stays), TagIDs and AccountIDs are never nil.
type Set struct {
	ID         int64   `json:"id"`
	Tab        string  `json:"tab"`
	Name       string  `json:"name"`
	Period     string  `json:"period"`
	TagIDs     []int64 `json:"tagIds"`
	AccountIDs []int64 `json:"accountIds"`
	IsDefault  bool    `json:"isDefault"`
}

// Saved is the result of a save or an update. PeriodSaved is false when the period was a custom
// range (or none), so the caller can tell the user the period stayed out.
type Saved struct {
	ID          int64 `json:"id"`
	PeriodSaved bool  `json:"periodSaved"`
}

func toSet(s db.ReportFilterSet) Set {
	return Set{ID: s.ID, Tab: s.Tab, Name: s.Name, Period: s.Period, TagIDs: nonNil(s.TagIDs),
		AccountIDs: nonNil(s.AccountIDs), IsDefault: s.IsDefault}
}

func nonNil(ids []int64) []int64 {
	if ids == nil {
		return []int64{}
	}
	return ids
}

// write runs fn in one database transaction and bumps meta.change_counter once before commit.
// Every write of this package goes through it. changed=false commits nothing and does not bump.
func write(ctx context.Context, conn bookkeeping.TxBeginner, fn func(tx *sql.Tx) (changed bool, err error)) error {
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback() // no-op after Commit
	changed, err := fn(tx)
	if err != nil {
		return err
	}
	if !changed {
		return nil
	}
	if err := db.BumpChangeCounter(ctx, tx); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	return nil
}

func validTab(tab string) error {
	for _, t := range Tabs {
		if t == tab {
			return nil
		}
	}
	return ErrUnknownTab.With("tab", tab)
}

func cleanName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > MaxNameLen {
		return "", ErrNameInvalid.With("max", MaxNameLen)
	}
	return name, nil
}

// checkName refuses a name another set of the tab (other than exceptID) already has.
func checkName(ctx context.Context, q db.Querier, tab, name string, exceptID int64) error {
	sets, err := db.ListReportFilterSets(ctx, q, tab)
	if err != nil {
		return err
	}
	folded := textfold.Fold(name)
	for _, s := range sets {
		if s.ID != exceptID && textfold.Fold(s.Name) == folded {
			return ErrNameDuplicate
		}
	}
	return nil
}

// normalize validates a filter for a tab and returns the rows to store: the period only when it is
// a shortcut, no tags for the net worth tab, sorted ids without duplicates, and every id checked.
func normalize(ctx context.Context, q db.Querier, tab string, f Filter) (db.ReportFilterSet, error) {
	out := db.ReportFilterSet{Tab: tab}
	switch {
	case f.Period == "" || f.Period == CustomPeriod:
	case contains(Periods, f.Period):
		out.Period = f.Period
	default:
		return out, ErrUnknownPeriod.With("period", f.Period)
	}
	tagIDs := f.TagIDs
	if tab == "patrimonio" {
		tagIDs = nil
	}
	out.TagIDs = uniqueSorted(tagIDs)
	out.AccountIDs = uniqueSorted(f.AccountIDs)
	if len(out.TagIDs) > 0 {
		tags, err := db.ListTags(ctx, q)
		if err != nil {
			return out, err
		}
		known := map[int64]bool{}
		for _, t := range tags {
			known[t.ID] = true
		}
		for _, id := range out.TagIDs {
			if !known[id] {
				return out, reports.ErrUnknownTag.With("tag_id", id)
			}
		}
	}
	for _, id := range out.AccountIDs {
		a, err := db.GetAccount(ctx, q, id)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && a.Type != "asset" && a.Type != "liability") {
			return out, reports.ErrUnknownAccount.With("account_id", id)
		}
		if err != nil {
			return out, err
		}
	}
	if out.Period == "" && len(out.TagIDs) == 0 && len(out.AccountIDs) == 0 {
		return out, ErrEmpty
	}
	return out, nil
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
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

func load(ctx context.Context, q db.Querier, id int64) (db.ReportFilterSet, error) {
	s, err := db.GetReportFilterSet(ctx, q, id)
	if errors.Is(err, sql.ErrNoRows) {
		return s, ErrNotFound.With("set_id", id)
	}
	return s, err
}

// Save stores the filter as a new set of the tab (never the default) and returns its id.
func Save(ctx context.Context, conn bookkeeping.TxBeginner, tab, name string, f Filter) (Saved, error) {
	var res Saved
	err := write(ctx, conn, func(tx *sql.Tx) (bool, error) {
		if err := validTab(tab); err != nil {
			return false, err
		}
		name, err := cleanName(name)
		if err != nil {
			return false, err
		}
		row, err := normalize(ctx, tx, tab, f)
		if err != nil {
			return false, err
		}
		if err := checkName(ctx, tx, tab, name, 0); err != nil {
			return false, err
		}
		row.Name = name
		id, err := db.InsertReportFilterSet(ctx, tx, row)
		if err != nil {
			return false, err
		}
		res = Saved{ID: id, PeriodSaved: row.Period != ""}
		return true, nil
	})
	return res, err
}

// Apply returns the set in the shape the report filter understands (period shortcut, tagIds,
// accountIds). It reads only.
func Apply(ctx context.Context, q db.Querier, id int64) (Set, error) {
	s, err := load(ctx, q, id)
	if err != nil {
		return Set{}, err
	}
	return toSet(s), nil
}

// List returns the sets of a tab, the default first, then by name ignoring case and accents.
func List(ctx context.Context, q db.Querier, tab string) ([]Set, error) {
	if err := validTab(tab); err != nil {
		return nil, err
	}
	rows, err := db.ListReportFilterSets(ctx, q, tab)
	if err != nil {
		return nil, err
	}
	out := make([]Set, len(rows))
	for i, r := range rows {
		out[i] = toSet(r)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].IsDefault != out[j].IsDefault {
			return out[i].IsDefault
		}
		return textfold.Fold(out[i].Name) < textfold.Fold(out[j].Name)
	})
	return out, nil
}

// Rename changes the name of a set.
func Rename(ctx context.Context, conn bookkeeping.TxBeginner, id int64, name string) error {
	return write(ctx, conn, func(tx *sql.Tx) (bool, error) {
		s, err := load(ctx, tx, id)
		if err != nil {
			return false, err
		}
		name, err := cleanName(name)
		if err != nil {
			return false, err
		}
		if err := checkName(ctx, tx, s.Tab, name, id); err != nil {
			return false, err
		}
		return true, db.RenameReportFilterSet(ctx, tx, id, name)
	})
}

// Update overwrites a set's period, tags and accounts with the current filter (name, tab and
// default stay).
func Update(ctx context.Context, conn bookkeeping.TxBeginner, id int64, f Filter) (Saved, error) {
	var res Saved
	err := write(ctx, conn, func(tx *sql.Tx) (bool, error) {
		s, err := load(ctx, tx, id)
		if err != nil {
			return false, err
		}
		row, err := normalize(ctx, tx, s.Tab, f)
		if err != nil {
			return false, err
		}
		if err := db.ReplaceReportFilterSetMembers(ctx, tx, id, row.TagIDs, row.AccountIDs); err != nil {
			return false, err
		}
		res = Saved{ID: id, PeriodSaved: row.Period != ""}
		return true, db.UpdateReportFilterSetPeriod(ctx, tx, id, row.Period)
	})
	return res, err
}

// Delete removes a set.
func Delete(ctx context.Context, conn bookkeeping.TxBeginner, id int64) error {
	return write(ctx, conn, func(tx *sql.Tx) (bool, error) {
		if _, err := load(ctx, tx, id); err != nil {
			return false, err
		}
		return true, db.DeleteReportFilterSet(ctx, tx, id)
	})
}

// SetDefault makes the set the default of its tab, clearing the previous default in the same write.
func SetDefault(ctx context.Context, conn bookkeeping.TxBeginner, id int64) error {
	return write(ctx, conn, func(tx *sql.Tx) (bool, error) {
		s, err := load(ctx, tx, id)
		if err != nil {
			return false, err
		}
		if s.IsDefault {
			return false, nil
		}
		if err := db.ClearReportFilterSetDefault(ctx, tx, s.Tab); err != nil {
			return false, err
		}
		return true, db.MarkReportFilterSetDefault(ctx, tx, id)
	})
}

// ClearDefault unmarks the set when it is the default of its tab.
func ClearDefault(ctx context.Context, conn bookkeeping.TxBeginner, id int64) error {
	return write(ctx, conn, func(tx *sql.Tx) (bool, error) {
		s, err := load(ctx, tx, id)
		if err != nil {
			return false, err
		}
		if !s.IsDefault {
			return false, nil
		}
		return true, db.ClearReportFilterSetDefault(ctx, tx, s.Tab)
	})
}
