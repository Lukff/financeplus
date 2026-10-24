package ledgers

import (
	"context"
	"os"
	"path/filepath"

	"financeplus/internal/db"
	"financeplus/internal/errs"
)

// ErrReplaceFailed: the open ledger's file could not be swapped for the received copy. The
// previous file is back in place and nothing changed.
var ErrReplaceFailed = errs.New("sync_replace_failed")

// ReplaceCurrent swaps the open ledger's database file for src, a copy already verified and
// migrated by the caller, and reopens it. The session stays open on the same ledger and no open
// password is asked again. rename is os.Rename in production (tests inject faults); the old file
// is set aside first and put back if anything fails, so a failure leaves the ledger as it was.
// No -wal/-shm of the old file survives the swap.
func (s *Session) ReplaceCurrent(ctx context.Context, src string, rename func(oldpath, newpath string) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.conn == nil {
		return ErrNoLedgerOpen
	}
	path := s.manager.ledgerPath(s.current.ID)
	aside := filepath.Join(s.manager.TmpDir(), "replaced-"+s.current.ID+".db")
	if err := os.MkdirAll(s.manager.TmpDir(), 0o700); err != nil {
		return ErrReplaceFailed
	}
	if err := s.conn.Close(); err != nil {
		return ErrReplaceFailed
	}
	s.conn = nil

	reopen := func() {
		if conn, err := db.Open(ctx, path); err == nil {
			s.conn = conn
		}
	}
	if err := rename(path, aside); err != nil {
		reopen()
		return ErrReplaceFailed
	}
	removeSidecars(path)
	restore := func() {
		os.Remove(path)
		removeSidecars(path)
		os.Rename(aside, path)
		reopen()
	}
	if err := rename(src, path); err != nil {
		restore()
		return ErrReplaceFailed
	}
	conn, err := db.Open(ctx, path)
	if err != nil {
		restore()
		return ErrReplaceFailed
	}
	s.conn = conn
	os.Remove(aside)
	removeSidecars(aside)
	return nil
}

func removeSidecars(path string) {
	os.Remove(path + "-wal")
	os.Remove(path + "-shm")
}
