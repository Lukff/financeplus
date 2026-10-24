package ledgers

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"financeplus/internal/db"
)

// SnapshotKeep is how many automatic snapshots of one kind are kept per ledger (rolling window).
const SnapshotKeep = 30

// Snapshot kinds (the file name suffix).
const (
	SnapshotBeforeUndo     = "before-undo"
	SnapshotBeforePull     = "before-pull"      // before a receive replaces the local ledger
	SnapshotDiscardedLocal = "discarded-local"  // the local version set aside by "Usar a da pasta"
	SnapshotBeforeRestore  = "before-restore"   // before a backup replaces the local ledger
	SnapshotBeforeMigrate  = "before-migration" // before an older ledger is migrated by a newer app
)

// Snapshot writes a VACUUM INTO copy of the open ledger to
// <dataDir>/backups/<ledger_id>/<timestamp>-<kind>.db and keeps only the newest SnapshotKeep
// snapshots of that kind (other backups, such as the final one of a deleted ledger, are never
// pruned). It returns the snapshot's path.
func (s *Session) Snapshot(ctx context.Context, kind string) (string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.conn == nil {
		return "", ErrNoLedgerOpen
	}
	dir := s.manager.backupDir(s.current.ID)
	stamp := s.manager.now().UTC().Format("20060102T150405.000Z")
	path := filepath.Join(dir, stamp+"-"+kind+".db")
	if err := db.Backup(ctx, s.conn, path); err != nil {
		return "", err
	}
	if err := pruneSnapshots(dir, kind, SnapshotKeep); err != nil {
		return "", err
	}
	return path, nil
}

// pruneSnapshots removes the oldest snapshots of a kind beyond keep. Names start with a sortable
// UTC timestamp, so name order is age order.
func pruneSnapshots(dir, kind string, keep int) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("list snapshots: %w", err)
	}
	// A kind's window counts its .db and .fpl.age files together.
	suffixes := []string{"-" + kind + ".db", "-" + kind + ".fpl.age"}
	var names []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		for _, suffix := range suffixes {
			if strings.HasSuffix(e.Name(), suffix) {
				names = append(names, e.Name())
				break
			}
		}
	}
	sort.Strings(names)
	for len(names) > keep {
		if err := os.Remove(filepath.Join(dir, names[0])); err != nil {
			return fmt.Errorf("prune snapshot: %w", err)
		}
		names = names[1:]
	}
	return nil
}
