package ledgers

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// BackupDiscardedRemote is the kind of the folder file set aside by "Manter a minha": a copy of the
// encrypted file as it was, byte for byte (.fpl.age), kept without decrypting it.
const BackupDiscardedRemote = "discarded-remote"

// StoreBackup writes src to <dataDir>/backups/<ledger_id>/<timestamp>-<kind><ext> and keeps only
// the newest SnapshotKeep backups of that kind. It returns the path. The bytes are written to a
// temporary name first, so a half-written backup never has a final name.
func (m *Manager) StoreBackup(ledgerID, kind, ext string, src io.Reader) (string, error) {
	dir := m.backupDir(ledgerID)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("create backup dir: %w", err)
	}
	stamp := m.now().UTC().Format("20060102T150405.000Z")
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
	if err := pruneSnapshots(dir, kind, ext, SnapshotKeep); err != nil {
		return "", err
	}
	return path, nil
}
