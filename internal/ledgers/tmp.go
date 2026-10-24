package ledgers

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"

	"financeplus/internal/db"
)

// TmpDir is where plaintext copies of a ledger live while a sync step works on them
// (<dataDir>/tmp). It is never inside a sync folder and is emptied after every step.
func (m *Manager) TmpDir() string { return filepath.Join(m.dataDir, "tmp") }

// CleanTmp removes whatever a crashed sync step left in the tmp folder. Call it at start-up.
func (m *Manager) CleanTmp() error {
	err := os.RemoveAll(m.TmpDir())
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("clean tmp: %w", err)
	}
	return nil
}

// SnapshotToTmp writes a VACUUM INTO copy of the open ledger (which stays open) to a new file in
// the tmp folder and returns its path and the snapshot's own change_counter, read from the copy
// and not from the live database, which later writes may have moved on. The caller removes it.
func (s *Session) SnapshotToTmp(ctx context.Context) (string, int64, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.conn == nil {
		return "", 0, ErrNoLedgerOpen
	}
	if err := os.MkdirAll(s.manager.TmpDir(), 0o700); err != nil {
		return "", 0, fmt.Errorf("create tmp dir: %w", err)
	}
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", 0, err
	}
	path := filepath.Join(s.manager.TmpDir(), "snapshot-"+hex.EncodeToString(b[:])+".db")
	if err := db.Backup(ctx, s.conn, path); err != nil {
		os.Remove(path)
		return "", 0, err
	}
	v, ok, err := db.ReadMetaReadOnly(ctx, path, db.MetaChangeCounter)
	if err == nil && !ok {
		err = errors.New("snapshot has no change counter")
	}
	if err == nil {
		var n int64
		if n, err = strconv.ParseInt(v, 10, 64); err == nil {
			return path, n, nil
		}
	}
	removeSQLite(path)
	return "", 0, fmt.Errorf("read snapshot counter: %w", err)
}

// removeSQLite removes a database file and any -wal/-shm left beside it.
func removeSQLite(path string) {
	for _, p := range []string{path, path + "-wal", path + "-shm"} {
		os.Remove(p)
	}
}
