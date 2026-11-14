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

// MetaHomeLayout is the meta key that holds the Home dashboard layout. It lives in the ledger so
// the layout travels with it (snapshot, sync), and writing it counts as a change.
const MetaHomeLayout = "home_layout"

// MaxHomeLayoutIDs caps how many ids a SetHomeLayout call may carry; more is refused as invalid.
const MaxHomeLayoutIDs = 32

var ErrHomeLayoutInvalid = errs.New("home_layout_invalid")

// HomeCards are the dashboard cards the user can turn on, off and reorder, in default order.
// The fixed blocks of the Home are not part of the layout.
var HomeCards = []string{"spending", "networth", "upcoming", "cashflow"}

// retiredHomeCards maps legacy card ids to their current replacement so older stored layouts
// keep the replacement card at the original position.
var retiredHomeCards = map[string]string{"budget": "spending"}

func DefaultHomeLayout() []string { return slices.Clone(HomeCards) }

type storedHomeLayout struct {
	Cards []string `json:"cards"`
}

// cleanHomeLayout keeps the known ids (a retired id becomes its replacement), drops the unknown
// ones and repeated ones, and keeps order.
func cleanHomeLayout(ids []string) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if next, ok := retiredHomeCards[id]; ok {
			id = next
		}
		if slices.Contains(HomeCards, id) && !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out
}

// HomeLayout returns the visible dashboard cards in order. With nothing stored (or unreadable
// JSON) it is the default layout; an empty list is a valid choice (everything turned off).
func HomeLayout(ctx context.Context, q db.Querier) ([]string, error) {
	raw, err := db.GetMeta(ctx, q, MetaHomeLayout)
	if errors.Is(err, sql.ErrNoRows) {
		return DefaultHomeLayout(), nil
	}
	if err != nil {
		return nil, err
	}
	var stored storedHomeLayout
	if json.Unmarshal([]byte(raw), &stored) != nil || stored.Cards == nil {
		return DefaultHomeLayout(), nil
	}
	return cleanHomeLayout(stored.Cards), nil
}

// SetHomeLayout stores the visible cards in order, in one database transaction that bumps
// meta.change_counter once. Unknown ids and repeated ones are dropped; more than MaxHomeLayoutIDs
// ids is ErrHomeLayoutInvalid. When the cleaned layout equals the current one nothing is written
// and the counter does not move. It returns the layout now in force.
func SetHomeLayout(ctx context.Context, conn interface {
	TxBeginner
	db.Querier
}, ids []string) ([]string, error) {
	if len(ids) > MaxHomeLayoutIDs {
		return nil, ErrHomeLayoutInvalid.With("max", MaxHomeLayoutIDs)
	}
	next := cleanHomeLayout(ids)
	current, err := HomeLayout(ctx, conn)
	if err != nil {
		return nil, err
	}
	if slices.Equal(current, next) {
		return current, nil
	}
	raw, err := json.Marshal(storedHomeLayout{Cards: next})
	if err != nil {
		return nil, err
	}
	err = inTx(ctx, conn, func(tx *sql.Tx) error {
		return db.SetMeta(ctx, tx, MetaHomeLayout, string(raw))
	})
	if err != nil {
		return nil, err
	}
	return next, nil
}
