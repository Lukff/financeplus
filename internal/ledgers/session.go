package ledgers

import (
	"context"
	"database/sql"
	"sync"

	"financeplus/internal/db"
)

// Session is the single holder of the open ledger's database. Services ask it for the database
// on every call (DB) and never keep their own handle, so there is no global *sql.DB and a
// switch cannot leave a stale connection to the previous ledger in use.
type Session struct {
	manager *Manager

	mu      sync.RWMutex
	conn    *sql.DB
	current *Entry
}

// NewSession returns a session with no ledger open.
func NewSession(m *Manager) *Session { return &Session{manager: m} }

// Manager returns the manager behind the session (listing and creating need no open ledger).
func (s *Session) Manager() *Manager { return s.manager }

// Open opens a ledger, closing the one that was open first: only one is ever open. password is
// required (and only used) when the ledger is locked; a failed check waits the failure delay.
func (s *Session) Open(ctx context.Context, id, password string) (Entry, error) {
	entry, err := s.open(ctx, id, password)
	s.manager.penalize(ctx, err)
	return entry, err
}

func (s *Session) open(ctx context.Context, id, password string) (Entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closeLocked()
	conn, entry, err := s.manager.open(ctx, id, password)
	if err != nil {
		return Entry{}, err
	}
	s.conn, s.current = conn, &entry
	return entry, nil
}

// Close closes the open ledger, if any ("switch ledger" returns to the picker).
func (s *Session) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.closeLocked()
}

func (s *Session) closeLocked() error {
	if s.conn == nil {
		return nil
	}
	err := s.conn.Close()
	s.conn, s.current = nil, nil
	return err
}

// Current returns the open ledger, or nil if none is open.
func (s *Session) Current() *Entry {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil {
		return nil
	}
	c := *s.current
	return &c
}

// DB returns the open ledger's database, or ErrNoLedgerOpen. Do not keep the handle across calls.
func (s *Session) DB() (*sql.DB, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.conn == nil {
		return nil, ErrNoLedgerOpen
	}
	return s.conn, nil
}

// ChangeCounter returns the open ledger's meta.change_counter. Sync uses it only to tell whether
// the ledger changed since the last send or receive.
func (s *Session) ChangeCounter(ctx context.Context) (int64, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.conn == nil {
		return 0, ErrNoLedgerOpen
	}
	return db.ChangeCounter(ctx, s.conn)
}

// Rename renames a ledger, open or not.
func (s *Session) Rename(ctx context.Context, id, name string) (Entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var conn *sql.DB
	if s.current != nil && s.current.ID == id {
		conn = s.conn
	}
	entry, err := s.manager.rename(ctx, id, name, conn)
	if err != nil {
		return Entry{}, err
	}
	if conn != nil {
		s.current.Name = entry.Name
	}
	return entry, nil
}

// Delete removes a ledger that is not open, after the user typed its exact name.
func (s *Session) Delete(ctx context.Context, id, confirmName string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current != nil && s.current.ID == id {
		return ErrInUse.With("id", id)
	}
	return s.manager.delete(ctx, id, confirmName)
}
