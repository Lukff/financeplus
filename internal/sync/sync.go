// Package sync moves one ledger between this machine and one encrypted file in a sync folder that
// the user's cloud program keeps in step. Nothing here is automatic: the user sends or receives.
// This file holds the settings, folder validation and the status; it needs no passphrase and
// decrypts nothing.
package sync

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"financeplus/internal/config"
	"financeplus/internal/errs"
	"financeplus/internal/ledgers"
)

// Domain errors (stable codes; the frontend translates them).
var (
	ErrNotConfigured       = errs.New("sync_not_configured")
	ErrFolderUnavailable   = errs.New("sync_folder_unavailable")
	ErrFolderNotWritable   = errs.New("sync_folder_not_writable")
	ErrFolderInsideData    = errs.New("sync_folder_inside_data")
	ErrFolderUsedByLedger  = errs.New("sync_folder_used_by_ledger")
	ErrFolderOtherLedger   = errs.New("sync_folder_other_ledger")
	ErrFolderSeveralLedger = errs.New("sync_folder_several_ledgers")
)

// FileExt is the extension of the encrypted ledger file in the sync folder.
const FileExt = ".fpl.age"

// FileName is the folder file of a ledger: its UUID, so the file identifies its ledger without the
// passphrase and shows nothing readable, not even the ledger name.
func FileName(ledgerID string) string { return ledgerID + FileExt }

// State is where this computer and the folder stand, as the table in the backlog defines it.
type State string

const (
	StateOff               State = "off"
	StateInSync            State = "in_sync"
	StateLocalChanges      State = "local_changes"
	StateRemoteChanged     State = "remote_changed"
	StateBothChanged       State = "both_changed"
	StateNotSent           State = "not_sent"
	StateRemoteMissing     State = "remote_missing"
	StateFolderOtherLedger State = "folder_other_ledger"
	StateFolderUnavail     State = "folder_unavailable"
)

// Settings are a ledger's sync settings for the screen.
type Settings struct {
	Folder     string
	AskOnClose bool
	LastSyncAt time.Time
}

// Status is the result of comparing this computer with the folder.
type Status struct {
	State State
	// Folder is empty when sync is off.
	Folder string
	// RemoteModifiedAt is the folder file's modified time, for information only (zero if absent).
	RemoteModifiedAt time.Time
	// LocalChanges is how many changes were made here since the last send or receive; it is only
	// meaningful (and non-zero) when the ledger was synced on this machine before.
	LocalChanges int64
	LastSyncAt   time.Time
	AskOnClose   bool
}

// Syncer works on the ledger that is open in the session.
// Vault keeps the sync passphrases this computer was asked to remember: one per ledger.
type Vault interface {
	Remember(ledgerID, passphrase string) error
	Recall(ledgerID string) (passphrase string, ok bool, err error)
	Forget(ledgerID string) error
	Available() bool
}

type Syncer struct {
	session *ledgers.Session
	vault   Vault
	now     func() time.Time
	// workFactor overrides the age scrypt work factor when positive (tests lower it).
	workFactor int
	// renameFile swaps the received ledger in (os.Rename; tests inject faults).
	renameFile func(oldpath, newpath string) error
	hooks      struct {
		afterPartial func() error // after the .partial is written, before the final check
		beforeRename func()       // right before the folder file is checked and replaced
	}
}

// New returns a syncer over the session. It keeps no database handle and no passphrase.
func New(session *ledgers.Session) *Syncer {
	return &Syncer{session: session, vault: config.Keyring{}, now: time.Now, renameFile: os.Rename}
}

func (s *Syncer) manager() *ledgers.Manager { return s.session.Manager() }

func (s *Syncer) current() (ledgers.Entry, error) {
	e := s.session.Current()
	if e == nil {
		return ledgers.Entry{}, ledgers.ErrNoLedgerOpen
	}
	return *e, nil
}

// Settings returns the open ledger's sync settings, or nil when sync is off.
func (s *Syncer) Settings(ctx context.Context) (*Settings, error) {
	e, err := s.current()
	if err != nil {
		return nil, err
	}
	st, err := s.manager().SyncOf(ctx, e.ID)
	if err != nil || st == nil {
		return nil, err
	}
	return &Settings{Folder: st.Folder, AskOnClose: st.AskOnClose, LastSyncAt: st.LastSyncAt}, nil
}

// Configure turns sync on for the open ledger, or moves it to another folder. A new folder starts
// with no sync history (the stored hash belongs to the old folder's file); the same folder keeps it.
func (s *Syncer) Configure(ctx context.Context, folder string) error {
	e, err := s.current()
	if err != nil {
		return err
	}
	folder, err = s.ValidateFolder(ctx, e.ID, folder)
	if err != nil {
		return err
	}
	return s.manager().UpdateSync(ctx, e.ID, func(cur *ledgers.SyncState) *ledgers.SyncState {
		if cur != nil && sameDir(cur.Folder, folder) {
			cur.Folder = folder
			return cur
		}
		return &ledgers.SyncState{Folder: folder, AskOnClose: cur == nil || cur.AskOnClose}
	})
}

// Disable turns sync off for the open ledger. The folder and its file stay where they are.
func (s *Syncer) Disable(ctx context.Context) error {
	e, err := s.current()
	if err != nil {
		return err
	}
	if err := s.manager().SetSync(ctx, e.ID, nil); err != nil {
		return err
	}
	// The remembered passphrase belongs to the folder file that is no longer followed.
	if err := s.vault.Forget(e.ID); err != nil {
		slog.Warn("could not forget the sync passphrase", "ledger_id", e.ID)
	}
	return nil
}

// PassphraseInfo says whether this computer can remember a passphrase and whether it does for the
// open ledger.
type PassphraseInfo struct {
	Available  bool
	Remembered bool
}

// Passphrase reports the vault state for the open ledger. It never returns the passphrase.
func (s *Syncer) Passphrase() (PassphraseInfo, error) {
	e, err := s.current()
	if err != nil {
		return PassphraseInfo{}, err
	}
	if !s.vault.Available() {
		return PassphraseInfo{}, nil
	}
	_, ok, err := s.vault.Recall(e.ID)
	if err != nil {
		return PassphraseInfo{}, nil
	}
	return PassphraseInfo{Available: true, Remembered: ok}, nil
}

// Forget removes the passphrase this computer remembers for the open ledger.
func (s *Syncer) Forget() error {
	e, err := s.current()
	if err != nil {
		return err
	}
	return s.vault.Forget(e.ID)
}

// SetAskOnClose changes the "ask when closing" setting of the open ledger.
func (s *Syncer) SetAskOnClose(ctx context.Context, ask bool) error {
	e, err := s.current()
	if err != nil {
		return err
	}
	var missing bool
	err = s.manager().UpdateSync(ctx, e.ID, func(cur *ledgers.SyncState) *ledgers.SyncState {
		if cur == nil {
			missing = true
			return nil
		}
		cur.AskOnClose = ask
		return cur
	})
	if err != nil {
		return err
	}
	if missing {
		return ErrNotConfigured
	}
	return nil
}

// ValidateFolder checks that folder can be the sync folder of ledgerID and returns it cleaned. A
// folder already holding this ledger's file is accepted (the state is then both_changed until the
// user chooses).
func (s *Syncer) ValidateFolder(ctx context.Context, ledgerID, folder string) (string, error) {
	return validateFolder(ctx, s.manager(), ledgerID, folder, true)
}

// validateFolder holds the folder rules. rejectOthers refuses a folder with another ledger's file
// in it; adding a ledger from a folder turns that off, since the file in it is the point.
func validateFolder(ctx context.Context, m *ledgers.Manager, ledgerID, folder string, rejectOthers bool) (string, error) {
	folder = strings.TrimSpace(folder)
	if folder == "" {
		return "", ErrFolderUnavailable
	}
	abs, err := filepath.Abs(folder)
	if err != nil {
		return "", ErrFolderUnavailable
	}
	folder = abs
	info, err := os.Stat(folder)
	if err != nil || !info.IsDir() {
		return "", ErrFolderUnavailable
	}
	files, err := os.ReadDir(folder)
	if err != nil {
		return "", ErrFolderUnavailable
	}

	dataDir, err := filepath.Abs(m.DataDir())
	if err == nil && nested(dataDir, folder) {
		return "", ErrFolderInsideData
	}
	others, err := m.SyncFolders(ctx, ledgerID)
	if err != nil {
		return "", err
	}
	for _, o := range others {
		if o.Folder != "" && nested(o.Folder, folder) {
			return "", ErrFolderUsedByLedger.With("ledger_name", o.Name)
		}
	}
	if rejectOthers {
		switch others := otherLedgerFiles(files, ledgerID); {
		case len(others) == 1:
			// Say whose file it is and whether that livro is on this computer: a file of a livro
			// that is not here (say, one that was deleted) can be brought in instead.
			id := strings.ToLower(strings.TrimSuffix(others[0], FileExt))
			here := false
			if list, err := m.List(ctx); err == nil {
				for _, e := range list {
					here = here || e.ID == id
				}
			}
			return "", ErrFolderOtherLedger.With("ledger_id", id, "registered_here", here)
		case len(others) > 1:
			return "", ErrFolderSeveralLedger
		}
	}

	probe, err := os.CreateTemp(folder, ".financeplus-probe-*")
	if err != nil {
		return "", ErrFolderNotWritable
	}
	name := probe.Name()
	probe.Close()
	if err := os.Remove(name); err != nil {
		return "", ErrFolderNotWritable
	}
	return folder, nil
}

// Status compares the open ledger with its folder file. It streams the file through SHA-256 and
// decrypts nothing, so it needs no passphrase.
func (s *Syncer) Status(ctx context.Context) (Status, error) {
	e, err := s.current()
	if err != nil {
		return Status{}, err
	}
	st, err := s.manager().SyncOf(ctx, e.ID)
	if err != nil {
		return Status{}, err
	}
	if st == nil {
		return Status{State: StateOff}, nil
	}
	out := Status{Folder: st.Folder, LastSyncAt: st.LastSyncAt, AskOnClose: st.AskOnClose}
	syncedHere := st.SyncedRemoteHash != ""

	counter, err := s.session.ChangeCounter(ctx)
	if err != nil {
		return Status{}, err
	}
	localChanged := !syncedHere || counter != st.SyncedChangeCounter
	if syncedHere {
		out.LocalChanges = counter - st.SyncedChangeCounter
	}

	files, err := os.ReadDir(st.Folder)
	if err != nil {
		out.State = StateFolderUnavail
		return out, nil
	}
	if len(otherLedgerFiles(files, e.ID)) > 0 {
		out.State = StateFolderOtherLedger
		return out, nil
	}

	hash, modified, err := hashFile(filepath.Join(st.Folder, FileName(e.ID)))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		if syncedHere {
			out.State = StateRemoteMissing
		} else {
			out.State = StateNotSent
		}
		return out, nil
	case err != nil:
		out.State = StateFolderUnavail
		return out, nil
	}
	out.RemoteModifiedAt = modified

	remoteChanged := !syncedHere || hash != st.SyncedRemoteHash
	switch {
	case !remoteChanged && !localChanged:
		out.State = StateInSync
	case !remoteChanged:
		out.State = StateLocalChanges
	case !localChanged:
		out.State = StateRemoteChanged
	default:
		out.State = StateBothChanged
	}
	return out, nil
}

// uuidName matches a folder file named for some ledger: <uuid>.fpl.age. Anything else (a cloud
// client's conflicted copy, notes, partial uploads) is not a ledger file and is ignored.
var uuidName = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}` +
	regexp.QuoteMeta(FileExt) + `$`)

// otherLedgerFiles returns the files in the folder that belong to a ledger other than ledgerID.
func otherLedgerFiles(files []fs.DirEntry, ledgerID string) []string {
	var out []string
	for _, f := range files {
		if f.IsDir() || !uuidName.MatchString(f.Name()) {
			continue
		}
		if !strings.EqualFold(f.Name(), FileName(ledgerID)) {
			out = append(out, f.Name())
		}
	}
	return out
}

// hashFile streams a file through SHA-256 and returns the hex digest and the modified time.
func hashFile(path string) (string, time.Time, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", time.Time{}, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "", time.Time{}, err
	}
	if info.IsDir() {
		return "", time.Time{}, fmt.Errorf("%s is a folder", filepath.Base(path))
	}
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", time.Time{}, err
	}
	return hex.EncodeToString(h.Sum(nil)), info.ModTime(), nil
}

// nested reports whether a and b are the same folder or one is inside the other.
func nested(a, b string) bool { return inside(a, b) || inside(b, a) }

// inside reports whether child is parent or lies below it.
func inside(parent, child string) bool {
	rel, err := filepath.Rel(filepath.Clean(parent), filepath.Clean(child))
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

func sameDir(a, b string) bool { return inside(a, b) && inside(b, a) }
