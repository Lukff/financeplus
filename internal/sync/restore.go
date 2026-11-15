package sync

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"

	"financeplus/internal/db"
	"financeplus/internal/errs"
	"financeplus/internal/ledgers"
)

// OutcomeRestored: the open ledger was replaced with a backup.
const OutcomeRestored Outcome = "restored"

// Restore replaces the open ledger with one of its own backups. The backup file is never changed:
// it is copied (or, for a folder file kept as a backup, decrypted with the passphrase) into the tmp
// folder, inspected, migrated and integrity-checked there. The current state is kept first as a
// before-restore backup. The restored ledger's change counter becomes the previous local value plus
// one, so sync sees a local change. The file that was there is put back on any failure.
//
// A backup of another ledger is refused (backup_other_ledger), as is a newer schema
// (schema_too_new), a file that is not a ledger (not_a_ledger) and one that cannot be read
// (backup_unreadable). An empty passphrase means the remembered one.
func (s *Syncer) Restore(ctx context.Context, name, passphrase string) (ReceiveResult, error) {
	e, err := s.current()
	if err != nil {
		return ReceiveResult{}, err
	}
	src, err := s.manager().BackupPath(e.ID, name)
	if err != nil {
		return ReceiveResult{}, err
	}
	info, ok := backupInfoOf(name)
	if !ok {
		return ReceiveResult{}, ledgers.ErrBackupNotFound
	}

	tmp := s.manager().TmpDir()
	if err := os.MkdirAll(tmp, 0o700); err != nil {
		return ReceiveResult{}, fmt.Errorf("create tmp dir: %w", err)
	}
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return ReceiveResult{}, err
	}
	plain := filepath.Join(tmp, "restore-"+hex.EncodeToString(b[:])+".db")
	defer removeSQLite(plain)

	if info.Encrypted {
		if passphrase == "" {
			p, ok, err := s.vault.Recall(e.ID)
			if err != nil || !ok {
				return ReceiveResult{}, ErrPassphraseRequired
			}
			passphrase = p
		}
		if err := decryptFile(src, plain, passphrase); err != nil {
			if errors.Is(err, ErrRemoteIncomplete) {
				return ReceiveResult{}, ledgers.ErrBackupUnreadable
			}
			return ReceiveResult{}, err
		}
	} else if err := copyToTmp(src, plain); err != nil {
		return ReceiveResult{}, ledgers.ErrBackupUnreadable
	}

	meta, err := db.Inspect(ctx, plain)
	switch {
	case errors.Is(err, db.ErrSchemaTooNew), errors.Is(err, db.ErrNotALedger):
		return ReceiveResult{}, err
	case err != nil:
		return ReceiveResult{}, ledgers.ErrBackupUnreadable
	case meta.LedgerID != e.ID:
		return ReceiveResult{}, ledgers.ErrBackupOtherLedger
	}
	_, newPassword, err := migrateAndCheck(ctx, plain)
	if _, coded := errs.As(err); coded {
		return ReceiveResult{}, ledgers.ErrBackupUnreadable // the backup itself is bad
	} else if err != nil {
		return ReceiveResult{}, err // a local failure (closing the copy), not the backup
	}
	local, err := s.session.ChangeCounter(ctx)
	if err != nil {
		return ReceiveResult{}, err
	}
	if err := setChangeCounter(ctx, plain, local+1); err != nil {
		return ReceiveResult{}, err
	}

	res := ReceiveResult{Outcome: OutcomeRestored}
	if cur, err := s.session.DB(); err == nil {
		res.PasswordChanged = metaOrEmpty(ctx, cur, db.MetaOpenPassword) != newPassword
	}
	if _, err := s.session.Snapshot(ctx, ledgers.SnapshotBeforeRestore); err != nil {
		return ReceiveResult{}, err
	}
	if s.hooks.beforeReplace != nil {
		s.hooks.beforeReplace(plain)
	}
	if err := s.session.ReplaceCurrent(ctx, plain); err != nil {
		return ReceiveResult{}, err
	}
	return res, nil
}

func backupInfoOf(name string) (ledgers.BackupInfo, bool) {
	for _, ext := range []string{".fpl.age", ".db"} {
		if len(name) > len(ext) && name[len(name)-len(ext):] == ext {
			return ledgers.BackupInfo{Name: name, Encrypted: ext == ".fpl.age"}, true
		}
	}
	return ledgers.BackupInfo{}, false
}

func setChangeCounter(ctx context.Context, path string, n int64) error {
	conn, err := db.Open(ctx, path)
	if err != nil {
		return ledgers.ErrBackupUnreadable
	}
	if err := db.SetMeta(ctx, conn, db.MetaChangeCounter, strconv.FormatInt(n, 10)); err != nil {
		conn.Close()
		return err
	}
	return db.CloseFile(conn, path)
}

func copyToTmp(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(dst)
		return err
	}
	return out.Close()
}
