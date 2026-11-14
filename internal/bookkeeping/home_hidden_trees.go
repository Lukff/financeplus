package bookkeeping

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"

	"financeplus/internal/db"
	"financeplus/internal/errs"
)

// MetaHomeHiddenTrees holds the tag trees without a budget that the Home spending card leaves
// out. Storing the hidden ones keeps every tree shown in a new ledger and for a tree created later.
const MetaHomeHiddenTrees = "home_hidden_trees"

// MaxHomeHiddenTrees caps how many ids a SetHomeHiddenTrees call may carry.
const MaxHomeHiddenTrees = 256

var ErrHomeHiddenTreesInvalid = errs.New("home_hidden_trees_invalid")

type storedHomeHiddenTrees struct {
	TagIDs []int64 `json:"tagIds"`
}

// cleanHiddenTrees drops non-positive and repeated ids and sorts the rest. Ids of deleted tags
// are harmless: the reader ignores ids that are not tree roots.
func cleanHiddenTrees(ids []int64) []int64 {
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id > 0 && !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	slices.Sort(out)
	return out
}

// HomeHiddenTrees returns the root tag ids hidden on the spending card; empty when nothing is
// stored or the stored value is unreadable.
func HomeHiddenTrees(ctx context.Context, q db.Querier) ([]int64, error) {
	raw, err := db.GetMeta(ctx, q, MetaHomeHiddenTrees)
	if errors.Is(err, sql.ErrNoRows) {
		return []int64{}, nil
	}
	if err != nil {
		return nil, err
	}
	var stored storedHomeHiddenTrees
	if json.Unmarshal([]byte(raw), &stored) != nil {
		return []int64{}, nil
	}
	return cleanHiddenTrees(stored.TagIDs), nil
}

// SetHomeHiddenTrees stores the hidden root tag ids in one transaction that bumps
// meta.change_counter once. More than MaxHomeHiddenTrees ids is ErrHomeHiddenTreesInvalid; an
// unchanged set writes nothing. It returns the set now in force.
func SetHomeHiddenTrees(ctx context.Context, conn interface {
	TxBeginner
	db.Querier
}, ids []int64) ([]int64, error) {
	if len(ids) > MaxHomeHiddenTrees {
		return nil, ErrHomeHiddenTreesInvalid.With("max", MaxHomeHiddenTrees)
	}
	next := cleanHiddenTrees(ids)
	current, err := HomeHiddenTrees(ctx, conn)
	if err != nil {
		return nil, err
	}
	if slices.Equal(current, next) {
		return current, nil
	}
	raw, err := json.Marshal(storedHomeHiddenTrees{TagIDs: next})
	if err != nil {
		return nil, err
	}
	err = inTx(ctx, conn, func(tx *sql.Tx) error {
		return db.SetMeta(ctx, tx, MetaHomeHiddenTrees, string(raw))
	})
	if err != nil {
		return nil, err
	}
	return next, nil
}
