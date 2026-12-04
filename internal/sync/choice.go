package sync

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"financeplus/internal/db"
	"financeplus/internal/errs"
	"financeplus/internal/ledgers"
)

// ChoiceInfo is what the user sees when the livro changed here and in the folder: only what is
// cheap and certain. Nothing compares transactions, and the two versions are never merged.
type ChoiceInfo struct {
	// RemoteModifiedAt is when the folder file was last modified (information only).
	RemoteModifiedAt time.Time
	// LocalChanges is how many changes were saved here since the last sync; meaningless when
	// NeverSyncedHere is true.
	LocalChanges int64
	// NeverSyncedHere: this computer never sent or received this livro with this folder.
	NeverSyncedHere bool
	// RemoteHash is the hash of the folder file the information was computed from; both choices take
	// it back and refuse (sync_remote_changed_again) if the file is not that one any more.
	RemoteHash string
}

// Choice describes the both_changed situation. In any other state it fails with
// sync_remote_changed_again: the screen that asked is out of date and should read the state again.
func (s *Syncer) Choice(ctx context.Context) (ChoiceInfo, error) {
	e, err := s.current()
	if err != nil {
		return ChoiceInfo{}, err
	}
	st, err := s.manager().SyncOf(ctx, e.ID)
	if err != nil {
		return ChoiceInfo{}, err
	}
	if st == nil {
		return ChoiceInfo{}, ErrNotConfigured
	}
	status, err := s.Status(ctx)
	if err != nil {
		return ChoiceInfo{}, err
	}
	if status.State != StateBothChanged {
		return ChoiceInfo{}, ErrRemoteChangedAgain
	}
	path, _, err := remoteFile(st.Folder, e.ID)
	if err != nil {
		return ChoiceInfo{}, ErrFolderUnavailable
	}
	hash, modified, err := hashFile(path)
	if err != nil {
		return ChoiceInfo{}, ErrFolderUnavailable
	}
	return ChoiceInfo{
		RemoteModifiedAt: modified,
		LocalChanges:     status.LocalChanges,
		NeverSyncedHere:  st.SyncedRemoteHash == "",
		RemoteHash:       hash,
	}, nil
}

// KeepMine ("Manter a minha") sets the folder's version aside and sends this computer's. The folder
// file is first copied byte for byte to the ledger's backups (kind discarded-remote, no decryption
// needed, so it works even for a file that does not open), then the normal send runs against the
// hash the user saw. If the send fails the copy is removed again and nothing changed.
//
// The passphrase must open the file being set aside; if that file does not open at all, the
// passphrase typed becomes the folder file's new one. A file saved by a newer app is never replaced
// (sync_schema_too_new): this app cannot say what it would throw away.
func (s *Syncer) KeepMine(ctx context.Context, passphrase, expectHash string) (Outcome, error) {
	if expectHash == "" {
		return "", ErrRemoteChangedAgain
	}
	e, err := s.current()
	if err != nil {
		return "", err
	}
	st, err := s.manager().SyncOf(ctx, e.ID)
	if err != nil {
		return "", err
	}
	if st == nil {
		return "", ErrNotConfigured
	}
	target, plain, err := remoteFile(st.Folder, e.ID)
	if err != nil {
		return "", ErrRemoteChangedAgain
	}

	if err := s.refuseNewer(ctx, e.ID, target, plain, passphrase); err != nil {
		return "", err
	}
	backup, err := s.backupFolderFile(e.ID, target, plain, expectHash)
	if err != nil {
		return "", err
	}
	out, err := s.send(ctx, passphrase, false, sendOpts{replaceHash: expectHash})
	if err != nil {
		os.Remove(backup)
		return "", err
	}
	return out, nil
}

// refuseNewer reads a copy of the folder file and reports one saved with a newer schema. Anything
// else that stops the reading is left to the checks of the send.
func (s *Syncer) refuseNewer(ctx context.Context, ledgerID, target string, plain bool, passphrase string) error {
	tmp := s.manager().TmpDir()
	if err := os.MkdirAll(tmp, 0o700); err != nil {
		return fmt.Errorf("create tmp dir: %w", err)
	}
	dir, err := os.MkdirTemp(tmp, "folder-*")
	if err != nil {
		return fmt.Errorf("create tmp dir: %w", err)
	}
	defer os.RemoveAll(dir)
	if !plain && passphrase == "" {
		passphrase = s.recalled(ledgerID)
	}
	plainPath := filepath.Join(dir, "folder.db")
	if _, err := fetchRemote(target, plain, filepath.Join(dir, "folder.age"), plainPath, passphrase, ""); err != nil {
		return nil
	}
	_, err = db.Inspect(ctx, plainPath)
	if e, ok := errs.As(err); ok && errors.Is(err, db.ErrSchemaTooNew) {
		return ErrSchemaTooNew.With("found", e.Params["found"], "supported", e.Params["supported"])
	}
	return nil
}

// backupFolderFile copies the folder file to the ledger's backups, checking that what was copied is
// the file the user decided about.
func (s *Syncer) backupFolderFile(ledgerID, target string, plain bool, expectHash string) (string, error) {
	f, err := os.Open(target)
	if err != nil {
		return "", ErrRemoteChangedAgain
	}
	defer f.Close()
	ext := FileExt
	if plain {
		ext = ".db"
	}
	h := sha256.New()
	path, err := s.manager().StoreBackup(ledgerID, ledgers.BackupDiscardedRemote, ext, io.TeeReader(f, h))
	if err != nil {
		return "", err
	}
	if hex.EncodeToString(h.Sum(nil)) != expectHash {
		os.Remove(path)
		return "", ErrRemoteChangedAgain
	}
	return path, nil
}

// UseFolder ("Usar a da pasta") sets this computer's version aside (a discarded-local backup) and
// receives the folder's, with every check of a normal receive (acceptRemoved as in Receive). A
// failed check leaves both sides as they were.
func (s *Syncer) UseFolder(ctx context.Context, passphrase, expectHash string, acceptRemoved bool) (ReceiveResult, error) {
	if expectHash == "" {
		return ReceiveResult{}, ErrRemoteChangedAgain
	}
	return s.receive(ctx, passphrase, receiveOpts{
		snapshotKind:  ledgers.SnapshotDiscardedLocal,
		allowBoth:     true,
		expectHash:    expectHash,
		acceptRemoved: acceptRemoved,
	})
}
