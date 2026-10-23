package bookkeeping

import (
	"context"
	"database/sql"
	"errors"
	"sort"
	"strings"
	"unicode/utf8"

	"financeplus/internal/db"
	"financeplus/internal/errs"
	"financeplus/internal/textfold"
)

// Domain errors of payees.
var (
	ErrPayeeNotFound    = errs.New("payee_not_found")
	ErrPayeeNameEmpty   = errs.New("payee_name_empty")
	ErrPayeeNameTooLong = errs.New("payee_name_too_long")
	ErrPayeeNameTaken   = errs.New("payee_name_taken")
	ErrPayeeInUse       = errs.New("payee_in_use")
	ErrPayeeMergeSame   = errs.New("payee_merge_same")
)

// MaxPayeeNameLength bounds a payee name, in characters.
const MaxPayeeNameLength = 120

// PayeeRef points an entry at a payee: an existing one by ID or, when ID is zero, one by Name,
// reused if a payee with that name (ignoring case and accents) exists and created otherwise. A
// reference with neither clears the payee.
type PayeeRef struct {
	ID   int64
	Name string
}

// PayeeInfo is a payee with the number of transactions that use it.
type PayeeInfo struct {
	ID   int64
	Name string
	Uses int
}

// cleanPayeeName trims the name and collapses inner whitespace.
func cleanPayeeName(s string) string { return strings.Join(strings.Fields(s), " ") }

func checkPayeeName(name string) error {
	if name == "" {
		return ErrPayeeNameEmpty
	}
	if utf8.RuneCountInString(name) > MaxPayeeNameLength {
		return ErrPayeeNameTooLong.With("max", MaxPayeeNameLength)
	}
	return nil
}

// findPayeeByName returns the payee whose name equals name ignoring case and accents, skipping
// exceptID. ok is false when none matches.
func findPayeeByName(ctx context.Context, q db.Querier, name string, exceptID int64) (db.PayeeUsage, bool, error) {
	all, err := db.ListPayees(ctx, q)
	if err != nil {
		return db.PayeeUsage{}, false, err
	}
	key := textfold.Fold(name)
	for _, p := range all {
		if p.ID != exceptID && textfold.Fold(p.Name) == key {
			return p, true, nil
		}
	}
	return db.PayeeUsage{}, false, nil
}

func loadPayee(ctx context.Context, q db.Querier, id int64) (db.Payee, error) {
	p, err := db.GetPayee(ctx, q, id)
	if errors.Is(err, sql.ErrNoRows) {
		return db.Payee{}, ErrPayeeNotFound.With("payee_id", id)
	}
	return p, err
}

// resolvePayee turns a reference into the payee id to store: nil clears. A named reference that
// matches an existing payee reuses it; otherwise the payee is created.
func resolvePayee(ctx context.Context, tx db.DBTX, ref PayeeRef) (*int64, error) {
	if ref.ID != 0 {
		p, err := loadPayee(ctx, tx, ref.ID)
		if err != nil {
			return nil, err
		}
		return &p.ID, nil
	}
	name := cleanPayeeName(ref.Name)
	if name == "" {
		return nil, nil
	}
	if err := checkPayeeName(name); err != nil {
		return nil, err
	}
	if p, ok, err := findPayeeByName(ctx, tx, name, 0); err != nil {
		return nil, err
	} else if ok {
		return &p.ID, nil
	}
	id, err := db.InsertPayee(ctx, tx, name)
	if err != nil {
		return nil, err
	}
	return &id, nil
}

// CreatePayee adds a payee. The name is trimmed and must not match another payee ignoring case
// and accents (ErrPayeeNameTaken, params name and payee_id of the existing one).
func CreatePayee(ctx context.Context, conn TxBeginner, name string) (PayeeInfo, error) {
	name = cleanPayeeName(name)
	if err := checkPayeeName(name); err != nil {
		return PayeeInfo{}, err
	}
	var out PayeeInfo
	err := inTx(ctx, conn, func(tx *sql.Tx) error {
		if dup, ok, err := findPayeeByName(ctx, tx, name, 0); err != nil {
			return err
		} else if ok {
			return ErrPayeeNameTaken.With("name", name, "payee_id", dup.ID)
		}
		id, err := db.InsertPayee(ctx, tx, name)
		if err != nil {
			return err
		}
		out = PayeeInfo{ID: id, Name: name}
		return nil
	})
	return out, err
}

// RenamePayee changes a payee's name under the same rules as CreatePayee. Changing only the
// case or accents of its own name is allowed.
func RenamePayee(ctx context.Context, conn TxBeginner, id int64, name string) error {
	name = cleanPayeeName(name)
	if err := checkPayeeName(name); err != nil {
		return err
	}
	return inTx(ctx, conn, func(tx *sql.Tx) error {
		if _, err := loadPayee(ctx, tx, id); err != nil {
			return err
		}
		if dup, ok, err := findPayeeByName(ctx, tx, name, id); err != nil {
			return err
		} else if ok {
			return ErrPayeeNameTaken.With("name", name, "payee_id", dup.ID)
		}
		return db.RenamePayee(ctx, tx, id, name)
	})
}

// DeletePayee removes a payee that no transaction uses. A used one fails with ErrPayeeInUse
// (params payee_id and uses): merge it into another payee instead.
func DeletePayee(ctx context.Context, conn TxBeginner, id int64) error {
	return inTx(ctx, conn, func(tx *sql.Tx) error {
		if _, err := loadPayee(ctx, tx, id); err != nil {
			return err
		}
		uses, err := db.CountPayeeUses(ctx, tx, id)
		if err != nil {
			return err
		}
		if uses > 0 {
			return ErrPayeeInUse.With("payee_id", id, "uses", uses)
		}
		// Aliases pointing at a payee that is going away would match for nothing.
		if err := db.DeletePayeeAliasesOf(ctx, tx, id); err != nil {
			return err
		}
		return db.DeletePayee(ctx, tx, id)
	})
}

// MergePayees re-points every transaction of payee from at payee into and deletes from, in one
// database transaction. It returns the number of transactions moved.
func MergePayees(ctx context.Context, conn TxBeginner, from, into int64) (int, error) {
	if from == into {
		return 0, ErrPayeeMergeSame.With("payee_id", from)
	}
	var moved int
	err := inTx(ctx, conn, func(tx *sql.Tx) error {
		if _, err := loadPayee(ctx, tx, from); err != nil {
			return err
		}
		if _, err := loadPayee(ctx, tx, into); err != nil {
			return err
		}
		var err error
		if moved, err = db.ReassignPayee(ctx, tx, from, into); err != nil {
			return err
		}
		// What the merged payee was recognized by now leads to the surviving one, and the undo of
		// an import keeps seeing the payee its lines assigned.
		if err := db.MovePayeeAliases(ctx, tx, from, into); err != nil {
			return err
		}
		if err := db.RepointImportPayees(ctx, tx, from, into); err != nil {
			return err
		}
		return db.DeletePayee(ctx, tx, from)
	})
	if err != nil {
		return 0, err
	}
	return moved, nil
}

// ListPayees returns every payee with its usage count, ordered by name.
func ListPayees(ctx context.Context, q db.Querier) ([]PayeeInfo, error) {
	rows, err := db.ListPayees(ctx, q)
	if err != nil {
		return nil, err
	}
	out := make([]PayeeInfo, len(rows))
	for i, r := range rows {
		out[i] = PayeeInfo{ID: r.ID, Name: r.Name, Uses: r.Uses}
	}
	return out, nil
}

// GetPayee returns one payee with its usage count.
func GetPayee(ctx context.Context, q db.Querier, id int64) (PayeeInfo, error) {
	p, err := loadPayee(ctx, q, id)
	if err != nil {
		return PayeeInfo{}, err
	}
	uses, err := db.CountPayeeUses(ctx, q, id)
	if err != nil {
		return PayeeInfo{}, err
	}
	return PayeeInfo{ID: p.ID, Name: p.Name, Uses: uses}, nil
}

// SearchPayees returns up to limit payees whose name contains query, ignoring case and accents.
// Names starting with the query come first, then the most used, then by name. An empty query
// returns the most used payees.
func SearchPayees(ctx context.Context, q db.Querier, query string, limit int) ([]PayeeInfo, error) {
	all, err := db.ListPayees(ctx, q)
	if err != nil {
		return nil, err
	}
	key := textfold.Fold(query)
	type hit struct {
		info   PayeeInfo
		fold   string
		prefix bool
	}
	var hits []hit
	for _, p := range all {
		f := textfold.Fold(p.Name)
		if !strings.Contains(f, key) {
			continue
		}
		hits = append(hits, hit{PayeeInfo{ID: p.ID, Name: p.Name, Uses: p.Uses}, f, strings.HasPrefix(f, key)})
	}
	sort.SliceStable(hits, func(i, j int) bool {
		a, b := hits[i], hits[j]
		switch {
		case a.prefix != b.prefix:
			return a.prefix
		case a.info.Uses != b.info.Uses:
			return a.info.Uses > b.info.Uses
		}
		return a.fold < b.fold
	})
	if limit > 0 && len(hits) > limit {
		hits = hits[:limit]
	}
	out := make([]PayeeInfo, len(hits))
	for i, h := range hits {
		out[i] = h.info
	}
	return out, nil
}
