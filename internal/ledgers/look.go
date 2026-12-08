package ledgers

import (
	"context"
	"database/sql"
	"slices"

	"financeplus/internal/db"
	"financeplus/internal/errs"
)

var ErrLookInvalid = errs.New("ledger_look_invalid")

// The color and icon a profile can be told apart by. The first of each is the default, stored as "".
var (
	lookColors = []string{"violet", "blue", "green", "orange", "pink", "cyan"}
	lookIcons  = []string{"user", "users", "house", "briefcase", "wallet", "piggy-bank",
		"graduation-cap", "heart", "baby", "plane", "store", "flask-conical"}
)

// Look is a profile's color and icon. It lives in the ledger, so it syncs; the registry keeps a copy
// so the start screen shows it without opening the ledger or asking its password.
type Look struct {
	Color string
	Icon  string
}

// cleanLook returns the canonical form of a choice, or ErrLookInvalid.
func cleanLook(l Look) (Look, error) {
	pick := func(value string, allowed []string) (string, bool) {
		if value == "" || value == allowed[0] {
			return "", true
		}
		return value, slices.Contains(allowed, value)
	}
	color, okColor := pick(l.Color, lookColors)
	icon, okIcon := pick(l.Icon, lookIcons)
	if !okColor || !okIcon {
		return Look{}, ErrLookInvalid
	}
	return Look{Color: color, Icon: icon}, nil
}

// knownLook drops what this version does not know (written by a newer one).
func knownLook(color, icon string) Look {
	var out Look
	if l, err := cleanLook(Look{Color: color}); err == nil {
		out.Color = l.Color
	}
	if l, err := cleanLook(Look{Icon: icon}); err == nil {
		out.Icon = l.Icon
	}
	return out
}

func readLook(ctx context.Context, q db.Querier) (Look, error) {
	stored, err := db.MetaWithPrefix(ctx, q, db.MetaLookPrefix)
	if err != nil {
		return Look{}, err
	}
	return knownLook(stored[db.MetaLookColor], stored[db.MetaLookIcon]), nil
}

func writeLook(ctx context.Context, tx *sql.Tx, l Look) error {
	if err := db.SetMeta(ctx, tx, db.MetaLookColor, l.Color); err != nil {
		return err
	}
	return db.SetMeta(ctx, tx, db.MetaLookIcon, l.Icon)
}

// SetLook changes a profile's color and icon, in the ledger and in the registry, open or not.
func (s *Session) SetLook(ctx context.Context, id string, l Look) (Entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var conn *sql.DB
	if s.current != nil && s.current.ID == id {
		conn = s.conn
	}
	entry, err := s.manager.setLook(ctx, id, l, conn)
	if err != nil {
		return Entry{}, err
	}
	if conn != nil {
		s.current.Color, s.current.Icon = entry.Color, entry.Icon
	}
	return entry, nil
}

// setLook uses conn when the ledger is the open one, otherwise a short-lived connection.
func (m *Manager) setLook(ctx context.Context, id string, l Look, conn *sql.DB) (Entry, error) {
	l, err := cleanLook(l)
	if err != nil {
		return Entry{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	entries, err := m.load(ctx)
	if err != nil {
		return Entry{}, err
	}
	i := indexOf(entries, id)
	if i < 0 {
		return Entry{}, ErrNotFound.With("id", id)
	}
	var own *sql.DB
	if conn == nil {
		if err := m.ensureFile(id); err != nil {
			return Entry{}, err
		}
		if conn, err = db.Open(ctx, m.ledgerPath(id)); err != nil {
			return Entry{}, err
		}
		own = conn
	}
	current, err := readLook(ctx, conn)
	if err == nil && current != l { // an unchanged choice is not a change to send
		err = db.WriteQuietly(ctx, conn, func(tx *sql.Tx) error { return writeLook(ctx, tx, l) })
	}
	if own != nil {
		if cerr := db.CloseFile(own, m.ledgerPath(id)); cerr != nil && err == nil {
			err = cerr
		}
	}
	if err != nil {
		return Entry{}, err
	}
	entries[i].Color, entries[i].Icon = l.Color, l.Icon
	if err := m.save(entries); err != nil {
		return Entry{}, err
	}
	return withLock(entries[i]), nil
}

// copyLook refreshes the registry copy from the ledger's contents.
func (m *Manager) copyLook(ctx context.Context, id string, l Look) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	entries, err := m.load(ctx)
	if err != nil {
		return err
	}
	i := indexOf(entries, id)
	if i < 0 {
		return ErrNotFound.With("id", id)
	}
	entries[i].Color, entries[i].Icon = l.Color, l.Icon
	return m.save(entries)
}
