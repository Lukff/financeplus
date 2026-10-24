package sync

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"filippo.io/age"

	"financeplus/internal/errs"
	"financeplus/internal/ledgers"
)

// Errors of sending (and of the passphrase, shared with receiving).
var (
	ErrRemoteChanged      = errs.New("sync_remote_changed")
	ErrBothChanged        = errs.New("sync_both_changed")
	ErrRemoteMissing      = errs.New("sync_remote_missing")
	ErrPassphraseRequired = errs.New("sync_passphrase_required")
	ErrPassphraseWrong    = errs.New("sync_passphrase_wrong")
	ErrPassphraseTooShort = errs.New("sync_passphrase_too_short")
	ErrPassphraseTooLong  = errs.New("sync_passphrase_too_long")
	ErrRemoteCorrupt      = errs.New("sync_remote_corrupt")
	ErrReplaceFailed      = errs.New("sync_replace_failed")
)

// Passphrase length limits, in characters.
const (
	MinPassphrase = 8
	MaxPassphrase = 256
)

// partialMaxAge is how old a leftover .partial must be before the next send removes it (a younger
// one may belong to a send that is still running on another computer).
const partialMaxAge = time.Hour

// Outcome says what Send did.
type Outcome string

const (
	// OutcomeSent: the folder file was replaced with the current state of the ledger.
	OutcomeSent Outcome = "sent"
	// OutcomeInSync: nothing had changed, so nothing was written.
	OutcomeInSync Outcome = "in_sync"
)

// CheckPassphrase validates a passphrase chosen for a new folder file.
func CheckPassphrase(passphrase string) error {
	n := utf8.RuneCountInString(passphrase)
	switch {
	case n < MinPassphrase:
		return ErrPassphraseTooShort.With("min", MinPassphrase, "max", MaxPassphrase)
	case n > MaxPassphrase:
		return ErrPassphraseTooLong.With("min", MinPassphrase, "max", MaxPassphrase)
	}
	return nil
}

// Send writes the current state of the open ledger to its folder file, encrypted with the
// passphrase, then records what was sent. It refuses before writing anything when the folder file
// is not the one this computer last sent or received. The passphrase is used for this call only.
//
// An empty passphrase means "the one this computer remembers" (sync_passphrase_required when there
// is none). remember stores a typed passphrase in the OS keyring, but only after the send worked
// with it; a remembered entry that a typed, working passphrase disagrees with is replaced.
//
// confirmMissing is the user's yes to creating the file again when it vanished from the folder.
// Any failure leaves the folder file and the stored state as they were and removes this send's
// temporary files.
func (s *Syncer) Send(ctx context.Context, passphrase string, confirmMissing, remember bool) (Outcome, error) {
	return s.send(ctx, passphrase, confirmMissing, remember, sendOpts{})
}

// ChangePassphrase re-encrypts the folder file under a new passphrase and sends right away, so the
// new one never has to be held for later. current (empty: the remembered one) is checked against
// the folder file. It is allowed when the folder file is the one this computer sent or received
// (in sync, or only local changes); in any other state it is refused with that state's code. The
// other computer finds out on its next receive.
func (s *Syncer) ChangePassphrase(ctx context.Context, current, next string, remember bool) error {
	if err := CheckPassphrase(next); err != nil {
		return err
	}
	_, err := s.send(ctx, current, false, remember, sendOpts{force: true, newPassphrase: next})
	return err
}

// sendOpts are the extras of the sends that are not the plain one.
type sendOpts struct {
	// replaceHash, when set, is "Manter a minha": a send that replaces a folder file this computer
	// never received. It is allowed in both_changed and is the hash of the folder file the user
	// chose to set aside; a different file at the rename is sync_remote_changed_again.
	replaceHash string
	// force sends even when nothing changed locally (changing the passphrase).
	force bool
	// newPassphrase, when set, encrypts the file instead of the passphrase that opens the old one.
	newPassphrase string
}

func (s *Syncer) send(ctx context.Context, passphrase string, confirmMissing, remember bool, o sendOpts) (Outcome, error) {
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
	status, err := s.Status(ctx)
	if err != nil {
		return "", err
	}
	if o.replaceHash != "" {
		if status.State != StateBothChanged {
			return "", ErrRemoteChangedAgain
		}
		if h, _, err := hashFile(filepath.Join(st.Folder, FileName(e.ID))); err != nil || h != o.replaceHash {
			return "", ErrRemoteChangedAgain
		}
	}
	switch status.State {
	case StateFolderUnavail:
		return "", ErrFolderUnavailable
	case StateFolderOtherLedger:
		return "", ErrFolderOtherLedger
	case StateRemoteChanged:
		return "", ErrRemoteChanged
	case StateBothChanged:
		if o.replaceHash == "" {
			return "", ErrBothChanged
		}
	case StateInSync:
		if !o.force {
			return OutcomeInSync, nil
		}
	case StateRemoteMissing, StateNotSent:
		if o.force {
			return "", ErrRemoteMissing // there is no folder file to change the passphrase of
		}
		if status.State == StateRemoteMissing && !confirmMissing {
			return "", ErrRemoteMissing
		}
	}

	target := filepath.Join(st.Folder, FileName(e.ID))
	// The folder holds this ledger's file in every state that gets here except the two without one.
	hasRemote := status.State != StateNotSent && status.State != StateRemoteMissing
	typed := passphrase != ""
	if hasRemote && !typed {
		p, ok, err := s.vault.Recall(e.ID)
		if err != nil || !ok {
			return "", ErrPassphraseRequired
		}
		passphrase = p
	}
	if hasRemote {
		err := checkAgainstFile(target, passphrase)
		switch {
		case err == nil:
		case o.replaceHash != "" && errors.Is(err, ErrRemoteCorrupt):
			// The file being set aside does not even open: whatever is typed becomes the new passphrase.
			if err := CheckPassphrase(passphrase); err != nil {
				return "", err
			}
		default:
			return "", err
		}
	} else if err := CheckPassphrase(passphrase); err != nil {
		return "", err
	}
	encPassphrase := passphrase
	if o.newPassphrase != "" {
		encPassphrase = o.newPassphrase
	}
	expected := st.SyncedRemoteHash
	if o.replaceHash != "" {
		expected = o.replaceHash
	}

	s.removeOldPartials(st.Folder, FileName(e.ID))

	snapshot, counter, err := s.session.SnapshotToTmp(ctx)
	if err != nil {
		return "", err
	}
	defer removeSQLite(snapshot)

	partial, err := partialName(target)
	if err != nil {
		return "", err
	}
	defer os.Remove(partial) // gone already after a successful rename
	hash, err := s.encrypt(snapshot, partial, encPassphrase)
	if err != nil {
		return "", err
	}
	if s.hooks.afterPartial != nil {
		if err := s.hooks.afterPartial(); err != nil {
			return "", err
		}
	}

	// The folder file may have changed while we were encrypting: look again right before the rename.
	if s.hooks.beforeRename != nil {
		s.hooks.beforeRename()
	}
	cur, _, hashErr := hashFile(target)
	switch {
	case hasRemote && (hashErr != nil || cur != expected):
		if o.replaceHash != "" {
			return "", ErrRemoteChangedAgain
		}
		return "", ErrRemoteChanged
	case !hasRemote && hashErr == nil:
		return "", ErrRemoteChanged
	case !hasRemote && !errors.Is(hashErr, fs.ErrNotExist):
		return "", ErrFolderUnavailable
	}
	if err := os.Rename(partial, target); err != nil {
		if _, statErr := os.Stat(st.Folder); statErr != nil {
			return "", ErrFolderUnavailable
		}
		return "", ErrReplaceFailed
	}

	now := s.now().UTC()
	err = s.manager().UpdateSync(ctx, e.ID, func(cur *ledgers.SyncState) *ledgers.SyncState {
		if cur == nil {
			return nil
		}
		cur.SyncedRemoteHash = hash
		cur.SyncedChangeCounter = counter
		cur.LastSyncAt = now
		return cur
	})
	if err != nil {
		return "", err
	}
	// Only now, with the folder file written and the state recorded, is the passphrase worth keeping.
	s.keepPassphrase(e.ID, encPassphrase, remember, typed || o.newPassphrase != "")
	return OutcomeSent, nil
}

// keepPassphrase stores the passphrase that just worked, if the user asked or an older entry has to
// follow it. A vault that refuses now must not undo a completed step: the user is asked next time.
func (s *Syncer) keepPassphrase(ledgerID, passphrase string, remember, typed bool) {
	if !typed {
		return // it came from the vault
	}
	if !remember {
		if _, ok, err := s.vault.Recall(ledgerID); err != nil || !ok {
			return
		}
	}
	if err := s.vault.Remember(ledgerID, passphrase); err != nil {
		slogWarnRemember(ledgerID)
	}
}

// slogWarnRemember logs that the vault refused, without the passphrase.
func slogWarnRemember(ledgerID string) {
	slog.Warn("could not remember the sync passphrase", "ledger_id", ledgerID)
}

// encrypt writes src to dst as an age file protected by the passphrase and returns the SHA-256 of
// the ciphertext, hashed while it is written. dst is created new and flushed to disk.
func (s *Syncer) encrypt(srcPath, dstPath, passphrase string) (string, error) {
	rec, err := age.NewScryptRecipient(passphrase)
	if err != nil {
		return "", fmt.Errorf("passphrase: %w", err)
	}
	if s.workFactor > 0 {
		rec.SetWorkFactor(s.workFactor)
	}
	src, err := os.Open(srcPath)
	if err != nil {
		return "", fmt.Errorf("open snapshot: %w", err)
	}
	defer src.Close()
	dst, err := os.OpenFile(dstPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "", ErrFolderUnavailable
		}
		return "", ErrFolderNotWritable
	}
	h := sha256.New()
	fail := func(err error) (string, error) {
		dst.Close()
		os.Remove(dstPath)
		return "", err
	}
	enc, err := age.Encrypt(io.MultiWriter(dst, h), rec)
	if err != nil {
		return fail(fmt.Errorf("encrypt: %w", err))
	}
	if _, err := io.Copy(enc, src); err != nil {
		return fail(folderWriteError(err))
	}
	if err := enc.Close(); err != nil {
		return fail(folderWriteError(err))
	}
	if err := dst.Sync(); err != nil {
		return fail(folderWriteError(err))
	}
	if err := dst.Close(); err != nil {
		os.Remove(dstPath)
		return "", folderWriteError(err)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// folderWriteError tells a vanished folder from any other write failure.
func folderWriteError(err error) error {
	if errors.Is(err, fs.ErrNotExist) {
		return ErrFolderUnavailable
	}
	return fmt.Errorf("write folder file: %w", err)
}

// checkAgainstFile opens the header of an existing folder file with the passphrase, which is
// enough to know whether the passphrase is the one the file was made with; no payload is read.
func checkAgainstFile(path, passphrase string) error {
	id, err := age.NewScryptIdentity(passphrase)
	if err != nil {
		return ErrPassphraseWrong
	}
	f, err := os.Open(path)
	if err != nil {
		return ErrFolderUnavailable
	}
	defer f.Close()
	if _, err := age.Decrypt(f, id); err != nil {
		var wrong *age.NoIdentityMatchError
		if errors.As(err, &wrong) {
			return ErrPassphraseWrong
		}
		return ErrRemoteCorrupt
	}
	return nil
}

// partialName returns a new unique name for the temporary file of a send, in the same folder as
// target so the final rename never crosses a volume.
func partialName(target string) (string, error) {
	var b [6]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return target + "." + hex.EncodeToString(b[:]) + ".partial", nil
}

// removeOldPartials deletes this ledger's .partial files left by a crashed send once they are more
// than an hour old. It is cleanup only and never decides anything.
func (s *Syncer) removeOldPartials(folder, fileName string) {
	files, err := os.ReadDir(folder)
	if err != nil {
		return
	}
	for _, f := range files {
		if f.IsDir() || !strings.HasPrefix(f.Name(), fileName+".") || !strings.HasSuffix(f.Name(), ".partial") {
			continue
		}
		info, err := f.Info()
		if err != nil || s.now().Sub(info.ModTime()) <= partialMaxAge {
			continue
		}
		os.Remove(filepath.Join(folder, f.Name()))
	}
}

func removeSQLite(path string) {
	for _, p := range []string{path, path + "-wal", path + "-shm"} {
		os.Remove(p)
	}
}
