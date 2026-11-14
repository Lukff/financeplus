package bookkeeping

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"financeplus/internal/db"
	"financeplus/internal/errs"
)

// MetaPreferencePrefix is prepended to a preference key to make its meta key. Personal preferences
// live in the ledger (the ledger works as a person's profile), so they travel with a snapshot and
// with sync; what depends on the machine (sidebar, window size) does not belong here.
const MetaPreferencePrefix = "pref."

// Preference keys. PrefPayFromPrefix is followed by a card account id.
const (
	PrefTheme            = "theme"
	PrefContentWidth     = "content_width"
	PrefLastAccounts     = "quick_entry.last_accounts"
	PrefPayFromPrefix    = "pay_from."
	PrefCommandRecent    = "command_bar.recent"
	PrefShortcuts        = "shortcuts"
	maxShortcuts         = 64
	maxCommandRecent     = 8
	maxCommandID         = 200
	maxPreferenceValue   = 2048
	maxPreferenceAccount = 1<<53 - 1 // ids stay exact in JavaScript
)

var (
	ErrPreferenceUnknown = errs.New("preference_unknown")
	ErrPreferenceInvalid = errs.New("preference_invalid")
)

var (
	payFromKey      = regexp.MustCompile(`^pay_from\.[1-9][0-9]{0,15}$`)
	lastAccountKind = []string{"expense", "income", "transfer"}
	commandBarModes = []string{"command", "search"}
	shortcutID      = regexp.MustCompile(`^[a-z0-9][a-z0-9:/._-]{0,63}$`)
	// A key spec as the frontend writes it: lowercase modifiers in this order, then one key.
	shortcutSpec = regexp.MustCompile(`^(?:ctrl\+)?(?:alt\+)?(?:shift\+)?[^+\sA-Z]{1,12}$`)
	modifierKeys = []string{"ctrl", "alt", "shift", "meta", "control"}
)

// lastAccountsEntry is the remembered pair of accounts of one kind of quick entry.
type lastAccountsEntry struct {
	From int64 `json:"from,omitempty"`
	To   int64 `json:"to,omitempty"`
}

// normalizePreference validates value for key and returns its canonical text (what is stored).
func normalizePreference(key, value string) (string, error) {
	bad := func() (string, error) { return "", ErrPreferenceInvalid.With("key", key) }
	if len(value) > maxPreferenceValue {
		return bad()
	}
	switch {
	case key == PrefTheme:
		if !slices.Contains([]string{"system", "light", "dark"}, value) {
			return bad()
		}
		return value, nil
	case key == PrefContentWidth:
		if !slices.Contains([]string{"centered", "full"}, value) {
			return bad()
		}
		return value, nil
	case key == PrefLastAccounts:
		var parsed map[string]lastAccountsEntry
		if json.Unmarshal([]byte(value), &parsed) != nil || parsed == nil {
			return bad()
		}
		for kind, entry := range parsed {
			if !slices.Contains(lastAccountKind, kind) || entry.From < 0 || entry.To < 0 ||
				entry.From > maxPreferenceAccount || entry.To > maxPreferenceAccount {
				return bad()
			}
		}
		raw, err := json.Marshal(parsed) // map keys come out sorted: a canonical form
		if err != nil {
			return "", err
		}
		return string(raw), nil
	case key == PrefCommandRecent:
		// The ids are opaque to Go: the frontend builds them ("go:/contas", "account:3").
		var parsed map[string][]string
		if json.Unmarshal([]byte(value), &parsed) != nil || parsed == nil {
			return bad()
		}
		for mode, ids := range parsed {
			if !slices.Contains(commandBarModes, mode) || len(ids) > maxCommandRecent {
				return bad()
			}
			for _, id := range ids {
				if id == "" || len(id) > maxCommandID {
					return bad()
				}
			}
		}
		raw, err := json.Marshal(parsed)
		if err != nil {
			return "", err
		}
		return string(raw), nil
	case key == PrefShortcuts:
		// The keys the user chose, by shortcut id; "" means no key. Ids are the frontend's.
		var parsed map[string]string
		if json.Unmarshal([]byte(value), &parsed) != nil || parsed == nil || len(parsed) > maxShortcuts {
			return bad()
		}
		for id, spec := range parsed {
			if !shortcutID.MatchString(id) {
				return bad()
			}
			if spec == "" {
				continue
			}
			parts := strings.Split(spec, "+")
			if !shortcutSpec.MatchString(spec) || slices.Contains(modifierKeys, parts[len(parts)-1]) {
				return bad()
			}
		}
		raw, err := json.Marshal(parsed)
		if err != nil {
			return "", err
		}
		return string(raw), nil
	case payFromKey.MatchString(key):
		id, err := strconv.ParseInt(value, 10, 64)
		if err != nil || id < 1 || id > maxPreferenceAccount {
			return bad()
		}
		return strconv.FormatInt(id, 10), nil
	}
	return "", ErrPreferenceUnknown.With("key", key)
}

// Preferences returns every preference stored in the ledger, by key (without the meta prefix).
// A preference never set is absent: the caller decides the default (and may migrate an older
// value). Unreadable stored values are left out. Read only.
func Preferences(ctx context.Context, q db.Querier) (map[string]string, error) {
	rows, err := q.QueryContext(ctx, `SELECT key, value FROM meta WHERE substr(key, 1, ?) = ?`,
		len(MetaPreferencePrefix), MetaPreferencePrefix)
	if err != nil {
		return nil, fmt.Errorf("list preferences: %w", err)
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var key, value string
		if err := rows.Scan(&key, &value); err != nil {
			return nil, fmt.Errorf("scan preference: %w", err)
		}
		key = key[len(MetaPreferencePrefix):]
		if norm, err := normalizePreference(key, value); err == nil {
			out[key] = norm
		}
	}
	return out, rows.Err()
}

// SetPreference stores one preference and returns the value now in force. The key must be a known
// one (ErrPreferenceUnknown) and the value valid for it (ErrPreferenceInvalid). When the
// canonical value equals the stored one nothing is written and meta.change_counter does not
// move; otherwise one database transaction writes it and bumps the counter once.
func SetPreference(ctx context.Context, conn interface {
	TxBeginner
	db.Querier
}, key, value string) (string, error) {
	next, err := normalizePreference(key, value)
	if err != nil {
		return "", err
	}
	metaKey := MetaPreferencePrefix + key
	current, err := db.GetMeta(ctx, conn, metaKey)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	if err == nil && current == next {
		return next, nil
	}
	err = inTx(ctx, conn, func(tx *sql.Tx) error {
		return db.SetMeta(ctx, tx, metaKey, next)
	})
	if err != nil {
		return "", err
	}
	return next, nil
}
