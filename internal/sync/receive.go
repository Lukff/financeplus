package sync

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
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
)

// OutcomeReceived: the local ledger was replaced with the folder's version.
const OutcomeReceived Outcome = "received"

type ReceiveResult struct {
	Outcome Outcome
	// PasswordChanged is true when the received ledger's open password differs from the one this
	// computer had (set, changed or removed on the other computer): it applies from the next time
	// the livro is opened.
	PasswordChanged bool
}

type receiveOpts struct {
	// snapshotKind is the backup kind written before the local ledger is replaced.
	snapshotKind string
	// allowBoth lets a receive run in both_changed: the user chose the folder's version.
	allowBoth bool
	// expectHash, when set, is the folder file hash the user's choice was made on; a different
	// file now is sync_remote_changed_again.
	expectHash string
}

// Receive replaces the open ledger with the folder's version, only after that version has been
// copied, decrypted, inspected, migrated and integrity-checked in the tmp folder. Any refusal
// leaves the local ledger and the stored state untouched and removes the temporary files.
//
// An empty passphrase means the one this computer remembers (sync_passphrase_required when there is
// none). remember stores a typed passphrase in the OS keyring after the file decrypted with it; a
// remembered entry that the typed, working passphrase disagrees with (it was changed on the other
// computer) is replaced the same way.
func (s *Syncer) Receive(ctx context.Context, passphrase string, remember bool) (ReceiveResult, error) {
	return s.receive(ctx, passphrase, remember, receiveOpts{snapshotKind: ledgers.SnapshotBeforePull})
}

func (s *Syncer) receive(ctx context.Context, passphrase string, remember bool, o receiveOpts) (ReceiveResult, error) {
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
	if o.expectHash != "" && status.State != StateBothChanged {
		return ReceiveResult{}, ErrRemoteChangedAgain // the screen that asked is out of date
	}
	switch status.State {
	case StateFolderUnavail:
		return ReceiveResult{}, ErrFolderUnavailable
	case StateFolderOtherLedger:
		return ReceiveResult{}, ErrFolderOtherLedger
	case StateNotSent, StateRemoteMissing:
		return ReceiveResult{}, ErrRemoteMissing
	case StateLocalChanges:
		return ReceiveResult{}, ErrLocalChanges
	case StateBothChanged:
		if !o.allowBoth {
			return ReceiveResult{}, ErrBothChanged
		}
	case StateInSync:
		return ReceiveResult{Outcome: OutcomeInSync}, nil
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

	// What is verified is exactly what was hashed: copy first, hash while copying.
	hash, err := copyHashing(filepath.Join(st.Folder, FileName(e.ID)), encPath)
	if err != nil {
		return ReceiveResult{}, err
	}
	if o.expectHash != "" && hash != o.expectHash {
		return ReceiveResult{}, ErrRemoteChangedAgain
	}
	typed := passphrase != ""
	if !typed {
		p, ok, err := s.vault.Recall(e.ID)
		if err != nil || !ok {
			return ReceiveResult{}, ErrPassphraseRequired
		}
		passphrase = p
	}
	if err := decryptFile(encPath, plainPath, passphrase); err != nil {
		return ReceiveResult{}, err
	}
	counter, newPassword, err := verifyReceived(ctx, plainPath, e.ID)
	if err != nil {
		return ReceiveResult{}, err
	}
	os.Remove(encPath)

	var res ReceiveResult
	res.Outcome = OutcomeReceived
	if cur, err := s.session.DB(); err == nil {
		res.PasswordChanged = metaOrEmpty(ctx, cur, db.MetaOpenPassword) != newPassword
	}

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
	s.keepPassphrase(e.ID, passphrase, remember, typed)
	return res, nil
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
func verifyReceived(ctx context.Context, path, ledgerID string) (int64, string, error) {
	info, err := db.Inspect(ctx, path)
	if err != nil {
		if errors.Is(err, db.ErrSchemaTooNew) {
			if e, ok := errs.As(err); ok {
				return 0, "", ErrSchemaTooNew.With("found", e.Params["found"], "supported", e.Params["supported"])
			}
		}
		return 0, "", ErrRemoteCorrupt
	}
	if info.LedgerID != ledgerID {
		return 0, "", ErrLedgerMismatch
	}
	return migrateAndCheck(ctx, path)
}

// migrateAndCheck opens a copy (migrating an older schema, on the copy only), runs the integrity
// check and returns its change counter and open password hash. Anything wrong is sync_remote_corrupt.
// The copy is closed with its WAL checkpointed: the swap renames only the main file, so a
// migration left in the WAL would be lost.
func migrateAndCheck(ctx context.Context, path string) (counter int64, password string, err error) {
	conn, err := db.Open(ctx, path)
	if err != nil {
		return 0, "", ErrRemoteCorrupt
	}
	defer func() {
		if cerr := db.CloseFile(conn, path); cerr != nil && err == nil {
			// A local failure, not a bad file in the folder: reported as an internal error.
			counter, password, err = 0, "", fmt.Errorf("close the received copy: %w", cerr)
		}
	}()
	issues, err := bookkeeping.CheckIntegrity(ctx, conn)
	if err != nil {
		return 0, "", ErrRemoteCorrupt
	}
	if len(issues) > 0 {
		return 0, "", ErrRemoteCorrupt.With("count", len(issues))
	}
	counter, err = db.ChangeCounter(ctx, conn)
	if err != nil {
		return 0, "", ErrRemoteCorrupt
	}
	return counter, metaOrEmpty(ctx, conn, db.MetaOpenPassword), nil
}

func metaOrEmpty(ctx context.Context, q db.Querier, key string) string {
	v, err := db.GetMeta(ctx, q, key)
	if errors.Is(err, sql.ErrNoRows) {
		return ""
	}
	return v
}

