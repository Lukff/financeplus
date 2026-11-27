package ledgers

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"

	"financeplus/internal/db"
)

// BackupDiscardedRemote is the kind of a folder file set aside ("Manter a minha", or the old form
// after the file was written in the other form): a copy as it was, byte for byte, kept without
// decrypting it (.fpl.age, or .db for the unencrypted form).
const BackupDiscardedRemote = "discarded-remote"

// StoreBackup writes src to <dataDir>/backups/<ledger_id>/<timestamp>-<kind><ext> and keeps only
// the newest SnapshotKeep backups of that kind. It returns the path. The bytes are written to a
// temporary name first, so a half-written backup never has a final name.
func (m *Manager) StoreBackup(ledgerID, kind, ext string, src io.Reader) (string, error) {
	dir := m.backupDir(ledgerID)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("create backup dir: %w", err)
	}
	stamp := m.now().UTC().Format(backupStamp)
	path := filepath.Join(dir, stamp+"-"+kind+ext)
	var b [4]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	tmp := path + "." + hex.EncodeToString(b[:]) + ".tmp"
	out, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return "", fmt.Errorf("create backup: %w", err)
	}
	if _, err := io.Copy(out, src); err != nil {
		out.Close()
		os.Remove(tmp)
		return "", fmt.Errorf("write backup: %w", err)
	}
	if err := out.Sync(); err != nil {
		out.Close()
		os.Remove(tmp)
		return "", fmt.Errorf("flush backup: %w", err)
	}
	if err := out.Close(); err != nil {
		os.Remove(tmp)
		return "", fmt.Errorf("close backup: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return "", fmt.Errorf("name backup: %w", err)
	}
	if err := pruneSnapshots(dir, kind, SnapshotKeep); err != nil {
		return "", err
	}
	return path, nil
}

// backupStamp is the sortable UTC timestamp that starts every backup name.
const backupStamp = "20060102T150405.000Z"

// backupBeforeMigration writes a before-migration copy of a ledger whose schema is older than this
// app's, from a read-only connection, before db.Open migrates it. A file that cannot be inspected
// (newer schema, not a ledger) is left to db.Open to report. If the copy cannot be written, the
// ledger is not migrated.
func (m *Manager) backupBeforeMigration(ctx context.Context, id string) error {
	path := m.ledgerPath(id)
	info, err := db.Inspect(ctx, path)
	if err != nil {
		return nil
	}
	supported, err := db.SupportedSchemaVersion()
	if err != nil || info.SchemaVersion >= supported {
		return nil
	}
	dir := m.backupDir(id)
	dest := filepath.Join(dir, m.now().UTC().Format(backupStamp)+"-"+SnapshotBeforeMigrate+".db")
	if err := db.BackupFile(ctx, path, dest); err != nil {
		return err
	}
	slog.Info("ledger backed up before migration", "ledger_id", id, "from_version", info.SchemaVersion, "to_version", supported)
	return pruneSnapshots(dir, SnapshotBeforeMigrate, SnapshotKeep)
}
