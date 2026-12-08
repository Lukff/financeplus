package ledgers

import (
	"context"
	"log/slog"

	"financeplus/internal/db"
	"financeplus/internal/errs"
)

// ErrReplaceFailed: the open ledger could not be replaced with the received or backup copy. The
// open ledger is unchanged and stays open.
var ErrReplaceFailed = errs.New("ledger_replace_failed")

// ReplaceCurrent replaces the open ledger's database contents in place with src, a copy already
// verified and migrated by the caller. The session stays open on the same ledger and no open
// password is asked again; SQLite runs the copy atomically in WAL mode, so any failure rolls back
// and leaves the open ledger untouched.
func (s *Session) ReplaceCurrent(ctx context.Context, src string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.conn == nil {
		return ErrNoLedgerOpen
	}
	if err := db.RestoreFile(ctx, s.conn, src, s.manager.TmpDir()); err != nil {
		slog.Error("ledger replace failed", "ledger_id", s.current.ID, "err", err)
		return ErrReplaceFailed
	}
	// The data is already in place: a stale copy of the look must not report the replace as failed.
	look, err := readLook(ctx, s.conn)
	if err == nil {
		s.current.Color, s.current.Icon = look.Color, look.Icon
		err = s.manager.copyLook(ctx, s.current.ID, look)
	}
	if err != nil {
		slog.Warn("profile look not copied", "ledger_id", s.current.ID, "err", err)
	}
	return nil
}
