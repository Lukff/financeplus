package ledgers

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"financeplus/internal/db"
	"financeplus/internal/errs"
)

// Errors of backups.
var (
	ErrBackupOtherLedger = errs.New("backup_other_ledger")
	ErrBackupUnreadable  = errs.New("backup_unreadable")
	ErrBackupNotFound    = errs.New("backup_not_found")
)

// BackupKinds are the kinds of backup the app writes, newest first in a listing within a kind.
var BackupKinds = []string{
	SnapshotBeforeUndo,
	SnapshotBeforePull,
	SnapshotDiscardedLocal,
	BackupDiscardedRemote,
	SnapshotBeforeRestore,
	SnapshotBeforeMigrate,
}

// BackupInfo is one backup of a ledger as the list shows it.
type BackupInfo struct {
	// Name is the file name inside the ledger's backup folder; it identifies the backup.
	Name string
	Kind string
	// At is read from the name (UTC).
	At   time.Time
	Size int64
	// Encrypted is true for a .fpl.age file (the folder file as it was): it needs the frase-senha.
	Encrypted bool
	// Readable is false for a .db that could not be inspected; it cannot be restored.
	Readable bool
	// For a readable .db: schema version, transaction count and the date of the latest one.
	SchemaVersion     int64
	Transactions      int64
	LatestTransaction string
}

// ListBackups returns the ledger's backups, newest first. Files of an unknown kind (such as the
// final backup of a deleted ledger) and anything that is not a backup are not listed. A .db that
// cannot be read is listed with Readable false instead of being hidden.
func (m *Manager) ListBackups(ctx context.Context, ledgerID string) ([]BackupInfo, error) {
	dir := m.backupDir(ledgerID)
	files, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []BackupInfo
	for _, f := range files {
		if f.IsDir() {
			continue
		}
		info, ok := parseBackupName(f.Name())
		if !ok {
			continue
		}
		if st, err := f.Info(); err == nil {
			info.Size = st.Size()
		}
		path := filepath.Join(dir, f.Name())
		if info.Encrypted {
			info.Readable = true // only the passphrase can tell
		} else {
			fillFromFile(ctx, path, &info)
		}
		out = append(out, info)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Name > out[j].Name })
	return out, nil
}

// BackupPath returns the path of a listed backup of the ledger. The name must be exactly a backup
// file name: no folders, no ".." and a known kind.
func (m *Manager) BackupPath(ledgerID, name string) (string, error) {
	if name != filepath.Base(name) || strings.ContainsAny(name, `/\`) {
		return "", ErrBackupNotFound
	}
	if _, ok := parseBackupName(name); !ok {
		return "", ErrBackupNotFound
	}
	path := filepath.Join(m.backupDir(ledgerID), name)
	if st, err := os.Stat(path); err != nil || st.IsDir() {
		return "", ErrBackupNotFound
	}
	return path, nil
}

func fillFromFile(ctx context.Context, path string, info *BackupInfo) {
	meta, err := db.Inspect(ctx, path)
	if err != nil {
		// A newer schema is still a ledger worth listing; the restore will say why it refuses.
		if errors.Is(err, db.ErrSchemaTooNew) {
			info.Readable = true
		}
		return
	}
	stats, err := db.ReadFileStats(ctx, path)
	if err != nil {
		return
	}
	info.Readable = true
	info.SchemaVersion = meta.SchemaVersion
	info.Transactions = stats.Transactions
	info.LatestTransaction = stats.LatestDate
}

// parseBackupName splits "<stamp>-<kind>.db" or "<stamp>-<kind>.fpl.age" for a known kind.
func parseBackupName(name string) (BackupInfo, bool) {
	var ext string
	var encrypted bool
	switch {
	case strings.HasSuffix(name, ".fpl.age"):
		ext, encrypted = ".fpl.age", true
	case strings.HasSuffix(name, ".db"):
		ext = ".db"
	default:
		return BackupInfo{}, false
	}
	base := strings.TrimSuffix(name, ext)
	stamp, kind, ok := strings.Cut(base, "-")
	if !ok {
		return BackupInfo{}, false
	}
	known := false
	for _, k := range BackupKinds {
		if k == kind {
			known = true
		}
	}
	if !known || (encrypted && kind != BackupDiscardedRemote) || (!encrypted && kind == BackupDiscardedRemote) {
		return BackupInfo{}, false
	}
	at, err := time.Parse(backupStamp, stamp)
	if err != nil {
		if at, err = time.Parse("20060102T150405Z", stamp); err != nil {
			return BackupInfo{}, false
		}
	}
	return BackupInfo{Name: name, Kind: kind, At: at.UTC(), Encrypted: encrypted}, true
}
