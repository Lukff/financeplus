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

	"filippo.io/age"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/db"
	"financeplus/internal/errs"
	"financeplus/internal/ledgers"
)

var (
	ErrRemoteIncomplete   = errs.New("sync_remote_incomplete")
	ErrLocalChanges       = errs.New("sync_local_changes")
	ErrLedgerMismatch     = errs.New("sync_ledger_mismatch")
	ErrSchemaTooNew       = errs.New("sync_schema_too_new")
	ErrRemoteChangedAgain = errs.New("sync_remote_changed_again")
	ErrPasswordRemoved    = errs.New("sync_password_removed")
)

// OutcomeReceived: the local ledger was replaced with the folder's version.
const OutcomeReceived Outcome = "received"

type ReceiveResult struct {
	Outcome Outcome
}

type receiveOpts struct {
	// snapshotKind is the backup kind written before the local ledger is replaced.
	snapshotKind string
	// allowBoth lets a receive run in both_changed: the user chose the folder's version.
	allowBoth bool
	// expectHash, when set, is the folder file hash the user's choice was made on; a different
	// file now is sync_remote_changed_again.
	expectHash string
	// acceptRemoved is the user's yes to an unencrypted folder file for a ledger that has a
	// password here: the password was removed on the other computer.
	acceptRemoved bool
}

// Receive replaces the open ledger with the folder's version, only after that version has been
// copied, decrypted, inspected, migrated and integrity-checked in the tmp folder. Any refusal
// leaves the local ledger and the stored state untouched and removes the temporary files.
//
// An empty passphrase means the ledger password this computer's keyring holds
// (sync_passphrase_required when there is none). A typed passphrase that decrypted the file becomes
// the ledger password here, replacing an older entry (it was changed on the other computer).
//
// An unencrypted folder file needs no passphrase. For a ledger that has a password here it is
// refused with sync_password_removed unless acceptRemoved is the user's yes; once received, the
// password is removed here too. Without that yes nothing changes: an unencrypted file appearing
// may also be someone replacing the folder file.
func (s *Syncer) Receive(ctx context.Context, passphrase string, acceptRemoved bool) (ReceiveResult, error) {
	return s.receive(ctx, passphrase, receiveOpts{snapshotKind: ledgers.SnapshotBeforePull, acceptRemoved: acceptRemoved})
}

func (s *Syncer) receive(ctx context.Context, passphrase string, o receiveOpts) (ReceiveResult, error) {
	e, err := s.current()
	if err != nil {
		return ReceiveResult{}, err
	}
	st, err := s.manager().SyncOf(ctx, e.ID)
	if err != nil {
		return ReceiveResult{}, err
	}
	if st == nil {
		return ReceiveResult{}, ErrNotConfigured
	}
	status, err := s.Status(ctx)
	if err != nil {
		return ReceiveResult{}, err
	}
	if out, err := receiveGate(status.State, o); out != "" || err != nil {
		return ReceiveResult{Outcome: out}, err
	}
	remotePath, remotePlain, err := remoteFile(st.Folder, e.ID)
	if err != nil {
		return ReceiveResult{}, remoteFileError(err)
	}
	hasPw, err := s.hasPassword(ctx, e.ID)
	if err != nil {
		return ReceiveResult{}, err
	}
	if remotePlain && hasPw && !o.acceptRemoved {
		return ReceiveResult{}, ErrPasswordRemoved
	}

	tmp := s.manager().TmpDir()
	if err := os.MkdirAll(tmp, 0o700); err != nil {
		return ReceiveResult{}, fmt.Errorf("create tmp dir: %w", err)
	}
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return ReceiveResult{}, err
	}
	token := hex.EncodeToString(b[:])
	encPath := filepath.Join(tmp, "received-"+token+".age")
	plainPath := filepath.Join(tmp, "received-"+token+".db")
	defer os.Remove(encPath)
	defer removeSQLite(plainPath)

	typed := passphrase != "" && !remotePlain
	if !remotePlain && !typed {
		passphrase = s.recalled(e.ID)
	}
	hash, err := fetchRemote(remotePath, remotePlain, encPath, plainPath, passphrase, o.expectHash)
	if err != nil {
		return ReceiveResult{}, err
	}
	counter, err := verifyReceived(ctx, plainPath, e.ID)
	if err != nil {
		return ReceiveResult{}, err
	}
	os.Remove(encPath)

	res := ReceiveResult{Outcome: OutcomeReceived}

	if _, err := s.session.Snapshot(ctx, o.snapshotKind); err != nil {
		return ReceiveResult{}, err
	}
	if s.hooks.beforeReplace != nil {
		s.hooks.beforeReplace(plainPath)
	}
	if err := s.session.ReplaceCurrent(ctx, plainPath); err != nil {
		return ReceiveResult{}, err
	}

	// The received file is in place, so the ledger is received whatever happens next. A state that
	// cannot be stored only makes the next status read as changed on both sides, where the user
	// chooses; reporting a failure here would leave the screens showing the old ledger.
	now := s.now().UTC()
	err = nil
	if s.hooks.beforeState != nil {
		err = s.hooks.beforeState()
	}
	if err == nil {
		err = s.manager().UpdateSync(ctx, e.ID, func(cur *ledgers.SyncState) *ledgers.SyncState {
			if cur == nil {
				return nil
			}
			cur.SyncedRemoteHash = hash
			cur.SyncedChangeCounter = counter
			cur.LastSyncAt = now
			return cur
		})
	}
	if err != nil {
		slog.Warn("sync state not stored after receive", "ledger_id", e.ID, "err", err)
	}
	switch {
	case remotePlain && hasPw:
		s.dropPassword(ctx, e.ID)
	case typed:
		s.adopt(ctx, e.ID, passphrase)
	}
	return res, nil
}

// receiveGate decides from the state whether a receive may go on. A non-empty outcome or an error
// ends the receive there.
func receiveGate(state State, o receiveOpts) (Outcome, error) {
	if o.expectHash != "" && state != StateBothChanged {
		return "", ErrRemoteChangedAgain // the screen that asked is out of date
	}
	switch state {
	case StateFolderUnavail:
		return "", ErrFolderUnavailable
	case StateFolderOtherLedger:
		return "", ErrFolderOtherLedger
	case StateFolderBothForms:
		return "", ErrFolderBothForms
	case StateNotSent, StateRemoteMissing:
		return "", ErrRemoteMissing
	case StateLocalChanges:
		return "", ErrLocalChanges
	case StateBothChanged:
		if !o.allowBoth {
			return "", ErrBothChanged
		}
	case StateInSync:
		return OutcomeInSync, nil
	}
	return "", nil
}

// remoteFileError turns a remoteFile failure into the code a receive or an add reports.
func remoteFileError(err error) error {
	switch {
	case errors.Is(err, ErrFolderBothForms):
		return ErrFolderBothForms
	case errors.Is(err, fs.ErrNotExist):
		return ErrRemoteMissing
	default:
		return ErrFolderUnavailable
	}
}

// recalled is the keyring's password for the ledger, or "" when there is none.
func (s *Syncer) recalled(ledgerID string) string {
	p, ok, err := s.keyring().Recall(ledgerID)
	if err != nil || !ok {
		return ""
	}
	return p
}

// fetchRemote copies the folder file into the tmp folder while hashing it (what is verified is
// exactly what was hashed) and, for the encrypted form, decrypts it into plainPath with passphrase
// (sync_passphrase_required when empty). expectHash, when set, must match the copy. It returns the
// hash.
func fetchRemote(src string, plain bool, encPath, plainPath, passphrase, expectHash string) (string, error) {
	copyTo := encPath
	if plain {
		copyTo = plainPath
	}
	hash, err := copyHashing(src, copyTo)
	if err != nil {
		return "", err
	}
	if expectHash != "" && hash != expectHash {
		return "", ErrRemoteChangedAgain
	}
	if plain {
		return hash, nil
	}
	if passphrase == "" {
		return "", ErrPassphraseRequired
	}
	return hash, decryptFile(encPath, plainPath, passphrase)
}

func copyHashing(src, dst string) (string, error) {
	in, err := os.Open(src)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "", ErrRemoteMissing
		}
		return "", ErrFolderUnavailable
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return "", fmt.Errorf("create tmp copy: %w", err)
	}
	h := sha256.New()
	if _, err := io.Copy(io.MultiWriter(out, h), in); err != nil {
		out.Close()
		os.Remove(dst)
		return "", ErrFolderUnavailable
	}
	if err := out.Close(); err != nil {
		os.Remove(dst)
		return "", fmt.Errorf("write tmp copy: %w", err)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// decryptFile decrypts src into dst. A header that does not parse, a payload that fails its
// authentication or an unexpected end of file all mean the file is not complete (the cloud
// program is probably still syncing it); only a passphrase that matches nothing is "wrong".
func decryptFile(src, dst, passphrase string) error {
	id, err := age.NewScryptIdentity(passphrase)
	if err != nil {
		return ErrPassphraseWrong
	}
	in, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("open tmp copy: %w", err)
	}
	defer in.Close()
	r, err := age.Decrypt(in, id)
	if err != nil {
		var wrong *age.NoIdentityMatchError
		if errors.As(err, &wrong) {
			return ErrPassphraseWrong
		}
		return ErrRemoteIncomplete
	}
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("create tmp ledger: %w", err)
	}
	if _, err := io.Copy(out, r); err != nil {
		out.Close()
		os.Remove(dst)
		return ErrRemoteIncomplete
	}
	if err := out.Close(); err != nil {
		os.Remove(dst)
		return fmt.Errorf("write tmp ledger: %w", err)
	}
	return nil
}

// verifyReceived inspects the decrypted copy, checks it is this ledger, migrates an older schema on
// the copy, runs the integrity check and returns its change counter and open password hash.
func verifyReceived(ctx context.Context, path, ledgerID string) (int64, error) {
	info, err := db.Inspect(ctx, path)
	if err != nil {
		if errors.Is(err, db.ErrSchemaTooNew) {
			if e, ok := errs.As(err); ok {
				return 0, ErrSchemaTooNew.With("found", e.Params["found"], "supported", e.Params["supported"])
			}
		}
		if errors.Is(err, db.ErrPreReleaseLedger) {
			return 0, err // a sound file this app cannot use, not a corrupt one
		}
		return 0, ErrRemoteCorrupt
	}
	if info.LedgerID != ledgerID {
		return 0, ErrLedgerMismatch
	}
	return migrateAndCheck(ctx, path)
}

// migrateAndCheck opens a copy (migrating an older schema, on the copy only), runs the integrity
// check and returns its change counter and open password hash. Anything wrong is sync_remote_corrupt.
// The copy is closed with its WAL checkpointed: the swap renames only the main file, so a
// migration left in the WAL would be lost.
func migrateAndCheck(ctx context.Context, path string) (counter int64, err error) {
	conn, err := db.Open(ctx, path)
	if err != nil {
		return 0, ErrRemoteCorrupt
	}
	defer func() {
		if cerr := db.CloseFile(conn, path); cerr != nil && err == nil {
			// A local failure, not a bad file in the folder: reported as an internal error.
			counter, err = 0, fmt.Errorf("close the received copy: %w", cerr)
		}
	}()
	issues, err := bookkeeping.CheckIntegrity(ctx, conn)
	if err != nil {
		return 0, ErrRemoteCorrupt
	}
	if len(issues) > 0 {
		return 0, ErrRemoteCorrupt.With("count", len(issues))
	}
	counter, err = db.ChangeCounter(ctx, conn)
	if err != nil {
		return 0, ErrRemoteCorrupt
	}
	return counter, nil
}
