package ledgers

import (
	"context"
	"database/sql"
	"errors"

	"financeplus/internal/db"
)

func openPasswordHash(ctx context.Context, q db.Querier) (hash string, ok bool, err error) {
	hash, err = db.GetMeta(ctx, q, db.MetaOpenPassword)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return hash, true, nil
}

type passwordFn func(ctx context.Context, tx *sql.Tx, hash string, locked bool) error

// SetPassword locks an unlocked ledger (open or not) with password.
func (s *Session) SetPassword(ctx context.Context, id, password string) (Entry, error) {
	return s.passwordOp(ctx, id, func(ctx context.Context, tx *sql.Tx, _ string, locked bool) error {
		if locked {
			return ErrPasswordAlreadySet
		}
		if err := checkPasswordRules(password); err != nil {
			return err
		}
		return storeHash(ctx, tx, password)
	})
}

// ChangePassword replaces the password; the current one is required.
func (s *Session) ChangePassword(ctx context.Context, id, current, password string) (Entry, error) {
	return s.passwordOp(ctx, id, func(ctx context.Context, tx *sql.Tx, hash string, locked bool) error {
		if !locked {
			return ErrPasswordNotSet
		}
		if !verifyPassword(hash, current) {
			return ErrPasswordInvalid
		}
		if err := checkPasswordRules(password); err != nil {
			return err
		}
		return storeHash(ctx, tx, password)
	})
}

// RemovePassword unlocks the ledger; the current password is required.
func (s *Session) RemovePassword(ctx context.Context, id, current string) (Entry, error) {
	return s.passwordOp(ctx, id, func(ctx context.Context, tx *sql.Tx, hash string, locked bool) error {
		if !locked {
			return ErrPasswordNotSet
		}
		if !verifyPassword(hash, current) {
			return ErrPasswordInvalid
		}
		return db.DeleteMeta(ctx, tx, db.MetaOpenPassword)
	})
}

func storeHash(ctx context.Context, tx *sql.Tx, password string) error {
	h, err := hashPassword(password)
	if err != nil {
		return err
	}
	return db.SetMeta(ctx, tx, db.MetaOpenPassword, h)
}

// passwordOp runs fn and the change-counter bump in one DB transaction on the ledger's meta (the
// open connection if the ledger is the open one, otherwise a short-lived one). A failed password
// check waits the failure delay afterwards, with no lock held.
func (s *Session) passwordOp(ctx context.Context, id string, fn passwordFn) (Entry, error) {
	entry, err := s.passwordOpLocked(ctx, id, fn)
	s.manager.penalize(ctx, err)
	return entry, err
}

func (s *Session) passwordOpLocked(ctx context.Context, id string, fn passwordFn) (Entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.manager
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
	isOpen := s.current != nil && s.current.ID == id
	var conn *sql.DB
	if isOpen {
		conn = s.conn
	} else {
		if err := m.ensureFile(id); err != nil {
			return Entry{}, err
		}
		if conn, err = db.Open(ctx, m.ledgerPath(id)); err != nil {
			return Entry{}, err
		}
	}
	var nowLocked bool
	// The open password is not ledger data on the screens, and the ledger may not be the open one.
	err = db.WriteQuietly(ctx, conn, func(tx *sql.Tx) error {
		hash, locked, err := openPasswordHash(ctx, tx)
		if err != nil {
			return err
		}
		if err := fn(ctx, tx, hash, locked); err != nil {
			return err
		}
		_, nowLocked, err = openPasswordHash(ctx, tx)
		return err
	})
	if !isOpen {
		if cerr := db.CloseFile(conn, m.ledgerPath(id)); cerr != nil && err == nil {
			err = cerr
		}
	}
	if err != nil {
		return Entry{}, err
	}
	entry := entries[i]
	entry.Locked = nowLocked
	if isOpen {
		s.current.Locked = nowLocked
	}
	return entry, nil
}
