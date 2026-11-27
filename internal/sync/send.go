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

type Outcome string

const (
	// OutcomeSent: the folder file was replaced with the current state of the ledger.
	OutcomeSent Outcome = "sent"
	// OutcomeInSync: nothing had changed, so nothing was written.
	OutcomeInSync Outcome = "in_sync"
)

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
// The passphrase is the ledger password. Empty means the one this computer's keyring holds
// (sync_passphrase_required when there is none). A typed passphrase that worked becomes the ledger
// password here (AdoptPassword), but only after the send succeeded; this is how the first send of a
// ledger without a password gives it one.
//
// confirmMissing is the user's yes to creating the file again when it vanished from the folder.
// Any failure leaves the folder file and the stored state as they were and removes this send's
// temporary files.
func (s *Syncer) Send(ctx context.Context, passphrase string, confirmMissing bool) (Outcome, error) {
	return s.send(ctx, passphrase, confirmMissing, sendOpts{})
}

// ChangePassphrase changes the ledger password of a synced ledger: it re-encrypts the folder file
// under next and sends right away, so the new one never has to be held for later, then stores it as
// the ledger password. current must match the keyring entry, when there is one, and open the folder
// file. It is allowed when the folder file is the one this computer sent or received (in sync, or
// only local changes); in any other state it is refused with that state's code. The other computer
// finds out on its next receive.
func (s *Syncer) ChangePassphrase(ctx context.Context, current, next string) error {
	if err := CheckPassphrase(next); err != nil {
		return err
	}
	if current == "" {
		return ErrPassphraseRequired
	}
	e, err := s.current()
	if err != nil {
		return err
	}
	if stored, ok, err := s.keyring().Recall(e.ID); err == nil && ok && stored != current {
		return ErrPassphraseWrong
	}
	_, err = s.send(ctx, current, false, sendOpts{force: true, newPassphrase: next})
	return err
}

// SendUnencrypted is the user's explicit choice to send a ledger without a password as the
// unencrypted form of the folder file. Later sends of that ledger keep the form on their own; a
// ledger with a password is refused (ledger_password_already_set).
func (s *Syncer) SendUnencrypted(ctx context.Context, confirmMissing bool) (Outcome, error) {
	return s.send(ctx, "", confirmMissing, sendOpts{plain: true})
}

// SetPassphrase gives a password to a synced ledger whose folder file is unencrypted: the file is
// written again, encrypted with next, and the old form is set aside; only then is next stored as the
// ledger password. The states allowed are those of ChangePassphrase.
func (s *Syncer) SetPassphrase(ctx context.Context, next string) error {
	if err := CheckPassphrase(next); err != nil {
		return err
	}
	e, err := s.current()
	if err != nil {
		return err
	}
	if has, err := s.hasPassword(ctx, e.ID); err != nil {
		return err
	} else if has {
		return ledgers.ErrPasswordAlreadySet
	}
	_, err = s.send(ctx, "", false, sendOpts{force: true, newPassphrase: next})
	return err
}

// RemovePassphrase removes the password of a synced ledger: current must match it (and open the
// folder file), the file is written again unencrypted and the old form is set aside, and only then is
// the password removed here. The other computer is asked to accept it on its next receive. The states
// allowed are those of ChangePassphrase.
func (s *Syncer) RemovePassphrase(ctx context.Context, current string) error {
	if current == "" {
		return ErrPassphraseRequired
	}
	e, err := s.current()
	if err != nil {
		return err
	}
	if has, err := s.hasPassword(ctx, e.ID); err != nil {
		return err
	} else if !has {
		return ledgers.ErrPasswordNotSet
	}
	if stored, ok, err := s.keyring().Recall(e.ID); err == nil && ok && stored != current {
		return ErrPassphraseWrong
	}
	_, err = s.send(ctx, current, false, sendOpts{force: true, plain: true, dropPassword: true})
	return err
}

type sendOpts struct {
	// replaceHash, when set, is "Manter a minha": a send that replaces a folder file this computer
	// never received. It is allowed in both_changed and is the hash of the folder file the user
	// chose to set aside; a different file at the rename is sync_remote_changed_again.
	replaceHash string
	// force sends even when nothing changed locally (changing the passphrase).
	force bool
	// newPassphrase, when set, encrypts the file instead of the passphrase that opens the old one.
	newPassphrase string
	// plain writes the unencrypted form (SendUnencrypted, RemovePassphrase).
	plain bool
	// dropPassword removes the ledger password here once the unencrypted form is written.
	dropPassword bool
}

func (s *Syncer) send(ctx context.Context, passphrase string, confirmMissing bool, o sendOpts) (Outcome, error) {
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
	if out, err := sendGate(status.State, st.Folder, e.ID, confirmMissing, o); out != "" || err != nil {
		return out, err
	}
	p, err := s.planSend(ctx, e.ID, st, status.State, passphrase, o)
	if err != nil {
		return "", err
	}

	s.removeOldPartials(st.Folder, FileName(e.ID))
	snapshot, counter, err := s.session.SnapshotToTmp(ctx)
	if err != nil {
		return "", err
	}
	defer removeSQLite(snapshot)
	partial, err := partialName(p.target)
	if err != nil {
		return "", err
	}
	defer os.Remove(partial) // gone already after a successful rename
	hash, err := s.writePartial(snapshot, partial, p)
	if err != nil {
		return "", err
	}
	if err := s.renameIntoPlace(st.Folder, partial, p, o); err != nil {
		return "", err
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
	if p.formChange {
		s.setAsideOldForm(e.ID, p.oldPath, p.remotePlain, o.replaceHash != "")
	}
	// Only now, with the folder file written and the state recorded, is the password worth keeping
	// (or, for the unencrypted form, worth dropping).
	switch {
	case o.dropPassword:
		s.dropPassword(ctx, e.ID)
	case !p.writePlain && (p.typed || o.newPassphrase != ""):
		s.adopt(ctx, e.ID, p.encPassphrase)
	}
	return OutcomeSent, nil
}

// sendGate decides from the state whether a send may go on. A non-empty outcome or an error ends the
// send there.
func sendGate(state State, folder, ledgerID string, confirmMissing bool, o sendOpts) (Outcome, error) {
	if o.replaceHash != "" {
		if state != StateBothChanged {
			return "", ErrRemoteChangedAgain
		}
		path, _, err := remoteFile(folder, ledgerID)
		if err != nil {
			return "", ErrRemoteChangedAgain
		}
		if h, _, err := hashFile(path); err != nil || h != o.replaceHash {
			return "", ErrRemoteChangedAgain
		}
	}
	switch state {
	case StateFolderUnavail:
		return "", ErrFolderUnavailable
	case StateFolderOtherLedger:
		return "", ErrFolderOtherLedger
	case StateFolderBothForms:
		return "", ErrFolderBothForms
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
		if state == StateRemoteMissing && !confirmMissing {
			return "", ErrRemoteMissing
		}
	}
	return "", nil
}

// sendPlan is what a send writes and with what.
type sendPlan struct {
	hasRemote     bool   // the folder holds this ledger's file
	oldPath       string // that file (the encrypted name when there is none)
	remotePlain   bool   // it is the unencrypted form
	writePlain    bool   // the send writes the unencrypted form
	target        string // the name written
	formChange    bool   // the send replaces one form with the other
	typed         bool   // the passphrase was typed, not taken from the keyring
	encPassphrase string // what encrypts the new file
	expected      string // the folder file hash the send must still find before the rename
}

func (s *Syncer) planSend(ctx context.Context, ledgerID string, st *ledgers.SyncState, state State, passphrase string, o sendOpts) (sendPlan, error) {
	hasPw, err := s.hasPassword(ctx, ledgerID)
	if err != nil {
		return sendPlan{}, err
	}
	if o.plain && hasPw && !o.dropPassword {
		return sendPlan{}, ledgers.ErrPasswordAlreadySet
	}
	p := sendPlan{
		// The folder holds this ledger's file in every state that gets here except the two without one.
		hasRemote: state != StateNotSent && state != StateRemoteMissing,
		oldPath:   filepath.Join(st.Folder, FileName(ledgerID)),
		expected:  st.SyncedRemoteHash,
		typed:     passphrase != "",
	}
	if o.replaceHash != "" {
		p.expected = o.replaceHash
	}
	if p.hasRemote {
		if p.oldPath, p.remotePlain, err = remoteFile(st.Folder, ledgerID); err != nil {
			return sendPlan{}, ErrRemoteChanged // it changed since the status was read
		}
	}
	// Unencrypted only when asked, or to keep a ledger without a password in the form its folder
	// file already has; a typed or new passphrase encrypts.
	p.writePlain = o.plain || (!hasPw && passphrase == "" && o.newPassphrase == "" && p.remotePlain)
	p.target = filepath.Join(st.Folder, formName(ledgerID, p.writePlain))
	p.formChange = p.hasRemote && p.remotePlain != p.writePlain

	passphrase, err = s.checkSendPassphrase(ledgerID, passphrase, p, o)
	if err != nil {
		return sendPlan{}, err
	}
	p.encPassphrase = passphrase
	if o.newPassphrase != "" {
		p.encPassphrase = o.newPassphrase
	}
	return p, nil
}

// checkSendPassphrase takes the passphrase from the keyring when none was typed and it is needed,
// checks it against an encrypted folder file (or against the rules when there is none to check) and
// returns it.
func (s *Syncer) checkSendPassphrase(ledgerID, passphrase string, p sendPlan, o sendOpts) (string, error) {
	needOld := p.hasRemote && !p.remotePlain // the passphrase must open the folder file
	needEnc := !p.writePlain && o.newPassphrase == ""
	if !needOld && !needEnc {
		return passphrase, nil
	}
	if passphrase == "" {
		stored, ok, err := s.keyring().Recall(ledgerID)
		if err != nil || !ok {
			return "", ErrPassphraseRequired
		}
		passphrase = stored
	}
	if !needOld {
		return passphrase, CheckPassphrase(passphrase)
	}
	err := checkAgainstFile(p.oldPath, passphrase)
	if o.replaceHash != "" && errors.Is(err, ErrRemoteCorrupt) {
		// The file being set aside does not even open: whatever is typed becomes the new passphrase.
		return passphrase, CheckPassphrase(passphrase)
	}
	return passphrase, err
}

func (s *Syncer) writePartial(snapshot, partial string, p sendPlan) (string, error) {
	var hash string
	var err error
	if p.writePlain {
		hash, err = writeCopy(snapshot, partial)
	} else {
		hash, err = s.encrypt(snapshot, partial, p.encPassphrase)
	}
	if err != nil {
		return "", err
	}
	if s.hooks.afterPartial != nil {
		if err := s.hooks.afterPartial(); err != nil {
			return "", err
		}
	}
	return hash, nil
}

// renameIntoPlace looks at the folder again (it may have changed while the file was written) and
// renames the partial file to its final name.
func (s *Syncer) renameIntoPlace(folder, partial string, p sendPlan, o sendOpts) error {
	if s.hooks.beforeRename != nil {
		s.hooks.beforeRename()
	}
	if p.hasRemote {
		if cur, _, err := hashFile(p.oldPath); err != nil || cur != p.expected {
			if o.replaceHash != "" {
				return ErrRemoteChangedAgain
			}
			return ErrRemoteChanged
		}
	}
	if !p.hasRemote || p.formChange {
		// The name being written must be free: the other form appearing is a send from elsewhere.
		_, _, err := hashFile(p.target)
		switch {
		case err == nil:
			return ErrRemoteChanged
		case !errors.Is(err, fs.ErrNotExist):
			return ErrFolderUnavailable
		}
	}
	if err := os.Rename(partial, p.target); err != nil {
		if _, statErr := os.Stat(folder); statErr != nil {
			return ErrFolderUnavailable
		}
		return ErrReplaceFailed
	}
	return nil
}

// setAsideOldForm moves the folder file of the old form to the ledger's backups (kind
// discarded-remote) once the new form and the sync state are saved. It runs after the send is
// complete, so a failure is only logged: the folder then holds both forms, which the status reports
// (folder_both_forms) until the user removes one. backedUp means "Manter a minha" already kept it.
func (s *Syncer) setAsideOldForm(ledgerID, oldPath string, plain, backedUp bool) {
	if s.hooks.beforeOldForm != nil {
		if err := s.hooks.beforeOldForm(); err != nil {
			return
		}
	}
	if !backedUp {
		ext := FileExt
		if plain {
			ext = ".db" // the unencrypted form is a SQLite file and lists as one
		}
		f, err := os.Open(oldPath)
		if err != nil {
			slog.Warn("could not set aside the old form of the folder file", "ledger_id", ledgerID, "err", err)
			return
		}
		_, err = s.manager().StoreBackup(ledgerID, ledgers.BackupDiscardedRemote, ext, f)
		f.Close()
		if err != nil {
			slog.Warn("could not back up the old form of the folder file", "ledger_id", ledgerID, "err", err)
			return
		}
	}
	if err := os.Remove(oldPath); err != nil {
		slog.Warn("could not remove the old form of the folder file", "ledger_id", ledgerID, "err", err)
	}
}

// dropPassword removes the ledger password here once the folder file no longer needs it. A keyring
// that refuses only leaves the entry behind; the marker is cleared anyway.
func (s *Syncer) dropPassword(ctx context.Context, ledgerID string) {
	if _, err := s.session.DropPassword(ctx, ledgerID); err != nil {
		slog.Warn("could not remove the ledger password", "ledger_id", ledgerID, "err", err)
	}
}

// adopt keeps a typed passphrase that just worked as the ledger password here. A keyring that
// refuses now must not undo a completed step: the user is asked next time.
func (s *Syncer) adopt(ctx context.Context, ledgerID, passphrase string) {
	if err := s.session.AdoptPassword(ctx, ledgerID, passphrase); err != nil {
		slogWarnRemember(ledgerID)
	}
}

func slogWarnRemember(ledgerID string) {
	slog.Warn("could not keep the ledger password", "ledger_id", ledgerID)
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

// writeCopy copies src to dst (the unencrypted form) and returns the SHA-256 of what was written.
// dst is created new and flushed to disk.
func writeCopy(srcPath, dstPath string) (string, error) {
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
	if _, err := io.Copy(io.MultiWriter(dst, h), src); err != nil {
		dst.Close()
		os.Remove(dstPath)
		return "", folderWriteError(err)
	}
	if err := dst.Sync(); err != nil {
		dst.Close()
		os.Remove(dstPath)
		return "", folderWriteError(err)
	}
	if err := dst.Close(); err != nil {
		os.Remove(dstPath)
		return "", folderWriteError(err)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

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
