// Package ledgers manages the ledgers on this machine: the machine-local registry
// (ledgers.json), creating, renaming and deleting them, and the session holder that keeps at
// most one open. Each ledger is its own SQLite file; nothing here mixes them.
package ledgers

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"financeplus/internal/currency"
	"financeplus/internal/db"
	"financeplus/internal/errs"
)

// MaxNameLength is the longest ledger name, in characters.
const MaxNameLength = 80

var (
	ErrNotFound             = errs.New("ledger_not_found")
	ErrNameEmpty            = errs.New("ledger_name_empty")
	ErrNameTooLong          = errs.New("ledger_name_too_long")
	ErrNameTaken            = errs.New("ledger_name_taken")
	ErrConfirmationMismatch = errs.New("confirmation_mismatch")
	ErrInUse                = errs.New("ledger_in_use")
	ErrNoLedgerOpen         = errs.New("no_ledger_open")
	// ErrFileMissing: the ledger's database file is missing.
	ErrFileMissing = errs.New("ledger_file_missing")
)

type Entry struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Currency string `json:"currency,omitempty"`
	// Color and Icon copy the ledger's own look; "" is the default.
	Color      string    `json:"color,omitempty"`
	Icon       string    `json:"icon,omitempty"`
	LastOpened time.Time `json:"lastOpened"` // zero if never opened
	// HasPassword is true when the ledger has a password; the password itself lives only in this
	// machine's keyring. AskPassword is this machine's "ask for it to open" setting.
	HasPassword bool `json:"hasPassword,omitempty"`
	AskPassword bool `json:"askPassword,omitempty"`
	// Locked is true when opening the ledger asks for its password here (HasPassword and
	// AskPassword); derived, never stored.
	Locked bool `json:"-"`
	// PasswordLost is set by an open that found the ledger's password missing from the keyring.
	PasswordLost bool `json:"-"`
	// Sync is this machine's sync settings and state for the ledger; nil means sync is off. It lives
	// here and never in the ledger database, so a snapshot cannot carry it to another machine.
	Sync *SyncState `json:"sync,omitempty"`
}

type registryFile struct {
	Version int     `json:"version"`
	Ledgers []Entry `json:"ledgers"`
}

// Manager owns the registry and the ledger files under one data folder:
//
//	<dataDir>/ledgers.json
//	<dataDir>/ledgers/<ledger_id>.db
//	<dataDir>/backups/<ledger_id>/<timestamp>-deleted.db
type Manager struct {
	dataDir string
	now     func() time.Time
	mu      sync.Mutex // serializes registry reads and writes

	backupMu sync.Mutex // held from picking a backup name until its file exists

	vault Vault // ledger passwords; see SetVault

	// failDelay is how long a failed password check waits before answering (slows guessing).
	failDelay time.Duration
	sleep     func(ctx context.Context, d time.Duration) // test hook; nil means really wait
}

const DefaultFailDelay = 500 * time.Millisecond

// SetFailureDelay overrides failDelay (0 in tests).
func (m *Manager) SetFailureDelay(d time.Duration) { m.failDelay = d }

// penalize waits failDelay when err is a failed password check. Call it with no lock held.
func (m *Manager) penalize(ctx context.Context, err error) {
	if err == nil || !errors.Is(err, ErrPasswordInvalid) || m.failDelay <= 0 {
		return
	}
	if m.sleep != nil {
		m.sleep(ctx, m.failDelay)
		return
	}
	t := time.NewTimer(m.failDelay)
	defer t.Stop()
	select {
	case <-t.C:
	case <-ctx.Done():
	}
}

// NewManager returns a manager rooted at dataDir (the machine-local app data folder, never a
// sync folder).
func NewManager(dataDir string) *Manager {
	return &Manager{dataDir: dataDir, now: time.Now, failDelay: DefaultFailDelay}
}

func (m *Manager) registryPath() string { return filepath.Join(m.dataDir, "ledgers.json") }
func (m *Manager) ledgersDir() string   { return filepath.Join(m.dataDir, "ledgers") }
func (m *Manager) ledgerPath(id string) string {
	return filepath.Join(m.ledgersDir(), id+".db")
}

// hasFile reports whether the ledger's database file exists on disk.
func (m *Manager) hasFile(id string) bool {
	_, err := os.Stat(m.ledgerPath(id))
	return err == nil
}

// ensureFile makes sure the ledger's file exists before anything opens it, since opening a missing
// SQLite file creates an empty one.
func (m *Manager) ensureFile(id string) error {
	_, err := os.Stat(m.ledgerPath(id))
	if err == nil {
		return nil
	}
	if errors.Is(err, fs.ErrNotExist) {
		return ErrFileMissing.With("id", id)
	}
	return err
}
func (m *Manager) backupDir(id string) string { return filepath.Join(m.dataDir, "backups", id) }

// List returns the known ledgers, most recently opened first (never-opened ones by name).
// Entries whose file is gone are dropped. A missing registry is rebuilt by scanning ledgers/.
func (m *Manager) List(ctx context.Context) ([]Entry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	entries, err := m.load(ctx)
	if err != nil {
		return nil, err
	}
	out := sorted(entries)
	for i := range out {
		out[i] = withLock(out[i])
	}
	return out, nil
}

// Create makes a new ledger named name in the default currency and returns its entry.
func (m *Manager) Create(ctx context.Context, name string) (Entry, error) {
	return m.CreateWithCurrency(ctx, name, currency.Default)
}

// CreateWithCurrency makes a new ledger named name in cur (empty defaults to currency.Default)
// and returns its entry. It does not open it.
func (m *Manager) CreateWithCurrency(ctx context.Context, name, cur string) (Entry, error) {
	return m.CreateProfile(ctx, name, cur, Look{})
}

// CreateProfile is CreateWithCurrency with the color and icon chosen for it.
func (m *Manager) CreateProfile(ctx context.Context, name, cur string, look Look) (Entry, error) {
	look, err := cleanLook(look)
	if err != nil {
		return Entry{}, err
	}
	name, err = cleanName(name)
	if err != nil {
		return Entry{}, err
	}
	if cur == "" {
		cur = currency.Default
	}
	if !currency.Known(cur) {
		return Entry{}, currency.ErrUnknownCurrency.With("currency", cur)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	entries, err := m.load(ctx)
	if err != nil {
		return Entry{}, err
	}
	if nameTaken(entries, name, "") {
		return Entry{}, ErrNameTaken.With("name", name)
	}
	id, err := db.NewUUID()
	if err != nil {
		return Entry{}, err
	}
	if err := os.MkdirAll(m.ledgersDir(), 0o700); err != nil {
		return Entry{}, fmt.Errorf("create ledgers dir: %w", err)
	}
	conn, err := db.CreateWithCurrency(ctx, m.ledgerPath(id), id, name, cur)
	if err != nil {
		return Entry{}, err
	}
	if look != (Look{}) {
		err = db.WriteQuietly(ctx, conn, func(tx *sql.Tx) error { return writeLook(ctx, tx, look) })
	}
	if cerr := conn.Close(); cerr != nil && err == nil {
		err = fmt.Errorf("close new ledger: %w", cerr)
	}
	if err != nil {
		return Entry{}, err
	}
	entry := Entry{ID: id, Name: name, Currency: cur, Color: look.Color, Icon: look.Icon}
	if err := m.save(append(entries, entry)); err != nil {
		return Entry{}, err
	}
	slog.Info("ledger created", "ledger_id", id)
	return entry, nil
}

// open opens a ledger's database and stamps its last-opened time. Callers (the Session) own the
// returned connection.
//
// A locked ledger needs its password; a wrong or missing one fails with ErrPasswordInvalid before
// anything is stamped. The caller applies the failure delay once no lock is held.
func (m *Manager) open(ctx context.Context, id, password string) (*sql.DB, Entry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	entries, err := m.load(ctx)
	if err != nil {
		return nil, Entry{}, err
	}
	i := indexOf(entries, id)
	if i < 0 {
		return nil, Entry{}, ErrNotFound.With("id", id)
	}
	if err := m.ensureFile(id); err != nil {
		return nil, Entry{}, err
	}
	lost, err := m.checkOpen(&entries[i], password)
	if err != nil {
		return nil, Entry{}, err
	}
	if err := m.backupBeforeMigration(ctx, id); err != nil {
		return nil, Entry{}, err
	}
	conn, err := db.Open(ctx, m.ledgerPath(id))
	if err != nil {
		return nil, Entry{}, err
	}
	// The ledger just opened must sort first even when the clock has coarse resolution.
	opened := m.now().UTC()
	for _, e := range entries {
		if !opened.After(e.LastOpened) {
			opened = e.LastOpened.Add(time.Nanosecond)
		}
	}
	entries[i].LastOpened = opened
	if look, err := readLook(ctx, conn); err == nil {
		entries[i].Color, entries[i].Icon = look.Color, look.Icon
	}
	if err := m.save(entries); err != nil {
		conn.Close()
		return nil, Entry{}, err
	}
	entry := withLock(entries[i])
	entry.PasswordLost = lost
	return conn, entry, nil
}

// withLock fills the derived Locked flag.
func withLock(e Entry) Entry {
	e.Locked = e.HasPassword && e.AskPassword
	return e
}

// checkOpen checks the password of a ledger about to open. A keyring that does not answer while the
// ledger has a password fails closed. A password missing from the keyring does not block the open
// (lost is true; see checkCurrent for the marker). e may be changed; the caller saves it.
func (m *Manager) checkOpen(e *Entry, password string) (lost bool, err error) {
	if !e.HasPassword {
		return false, nil
	}
	if e.AskPassword {
		err := m.checkCurrent(e, password)
		if errors.Is(err, ErrPasswordLost) {
			return true, nil
		}
		return false, err
	}
	if m.vault == nil {
		return false, errVaultMissing
	}
	_, ok, err := m.vault.Recall(e.ID)
	if err != nil {
		return false, err
	}
	if !ok {
		if e.Sync == nil {
			e.HasPassword = false
		}
		return true, nil
	}
	return false, nil
}

// rename changes a ledger's name in the registry and in its own meta table. conn is the ledger's
// open connection if the caller has one; otherwise a short-lived one is used.
func (m *Manager) rename(ctx context.Context, id, name string, conn *sql.DB) (Entry, error) {
	name, err := cleanName(name)
	if err != nil {
		return Entry{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	entries, err := m.load(ctx)
	if err != nil {
		return Entry{}, err
	}
	i := indexOf(entries, id)
	if i < 0 {
		return Entry{}, ErrNotFound.With("id", id)
	}
	if nameTaken(entries, name, id) {
		return Entry{}, ErrNameTaken.With("name", name)
	}
	var closedConn *sql.DB
	if conn == nil {
		if err := m.ensureFile(id); err != nil {
			return Entry{}, err
		}
		if conn, err = db.Open(ctx, m.ledgerPath(id)); err != nil {
			return Entry{}, err
		}
		closedConn = conn
	}
	// The name is not ledger data on the screens (the picker reloads its own list), and the ledger
	// may not be the open one: it syncs, but no screen reloads.
	err = db.WriteQuietly(ctx, conn, func(tx *sql.Tx) error {
		return db.SetMeta(ctx, tx, db.MetaDisplayName, name)
	})
	if closedConn != nil {
		if cerr := db.CloseFile(closedConn, m.ledgerPath(id)); cerr != nil && err == nil {
			err = cerr
		}
	}
	if err != nil {
		return Entry{}, err
	}
	entries[i].Name = name
	if err := m.save(entries); err != nil {
		return Entry{}, err
	}
	return entries[i], nil
}

// delete removes a closed ledger after the user typed its exact name. A final backup is written
// to the backups folder first; if that fails nothing is removed.
func (m *Manager) delete(ctx context.Context, id, confirmName string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	entries, err := m.load(ctx)
	if err != nil {
		return err
	}
	i := indexOf(entries, id)
	if i < 0 {
		return ErrNotFound.With("id", id)
	}
	if confirmName != entries[i].Name {
		return ErrConfirmationMismatch.With("name", entries[i].Name)
	}
	if err := m.ensureFile(id); err != nil {
		return err
	}

	conn, err := db.Open(ctx, m.ledgerPath(id))
	if err != nil {
		return err
	}
	stamp := m.now().UTC().Format("20060102T150405Z")
	err = db.Backup(ctx, conn, filepath.Join(m.backupDir(id), stamp+"-deleted.db"))
	conn.Close()
	if err != nil {
		return err
	}

	path := m.ledgerPath(id)
	for _, p := range []string{path, path + "-wal", path + "-shm"} {
		if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("remove %s: %w", filepath.Base(p), err)
		}
	}
	slog.Info("ledger deleted", "ledger_id", id)
	m.forgetPassword(id)
	return m.save(append(entries[:i:i], entries[i+1:]...))
}

// load reads the registry, dropping entries whose file is gone, or rebuilds it from ledgers/
// when there is no registry file. Caller holds m.mu.
func (m *Manager) load(ctx context.Context) ([]Entry, error) {
	data, err := os.ReadFile(m.registryPath())
	if errors.Is(err, fs.ErrNotExist) {
		return m.rebuild(ctx)
	}
	if err != nil {
		return nil, fmt.Errorf("read registry: %w", err)
	}
	var rf registryFile
	if err := json.Unmarshal(data, &rf); err != nil {
		// The registry is a cache of what is on disk: a damaged one is rebuilt, not fatal.
		slog.Warn("ledger registry unreadable, rebuilding", "error", err)
		return m.rebuild(ctx)
	}
	kept := rf.Ledgers[:0]
	for _, e := range rf.Ledgers {
		if m.hasFile(e.ID) { // never moves files: a swap may be running
			if e.Currency == "" {
				e.Currency = currency.Default
			}
			kept = append(kept, e)
		} else {
			slog.Warn("ledger file missing, dropping from registry", "ledger_id", e.ID)
		}
	}
	if len(kept) != len(rf.Ledgers) {
		if err := m.save(kept); err != nil {
			return nil, err
		}
	}
	return kept, nil
}

// rebuild scans ledgers/ and reads each file's identity. Files that are not ledgers, or that a
// newer app wrote, are skipped (and logged); they are never modified.
func (m *Manager) rebuild(ctx context.Context) ([]Entry, error) {
	files, err := os.ReadDir(m.ledgersDir())
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("scan ledgers: %w", err)
	}
	var entries []Entry
	for _, f := range files {
		id, ok := strings.CutSuffix(f.Name(), ".db")
		if !ok || f.IsDir() {
			continue
		}
		info, err := db.Inspect(ctx, filepath.Join(m.ledgersDir(), f.Name()))
		if err != nil || info.LedgerID != id {
			slog.Warn("skipping file while rebuilding registry", "file", f.Name(), "error", err)
			continue
		}
		look := knownLook(info.Color, info.Icon)
		e := Entry{ID: id, Name: info.Name, Currency: info.Currency, Color: look.Color, Icon: look.Icon}
		// The registry is the only record of a password besides the keyring: a rebuilt one finds it there.
		if m.vault != nil {
			if _, ok, err := m.vault.Recall(id); err == nil && ok {
				e.HasPassword, e.AskPassword = true, true
			}
		}
		entries = append(entries, e)
	}
	if len(entries) == 0 {
		return nil, nil // first run, or nothing usable: no registry to write yet
	}
	return entries, m.save(entries)
}

// save writes the registry atomically (temp file, then rename).
func (m *Manager) save(entries []Entry) error {
	if entries == nil {
		entries = []Entry{}
	}
	data, err := json.MarshalIndent(registryFile{Version: 1, Ledgers: entries}, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(m.dataDir, 0o700); err != nil {
		return fmt.Errorf("create data dir: %w", err)
	}
	tmp := m.registryPath() + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return fmt.Errorf("write registry: %w", err)
	}
	if err := os.Rename(tmp, m.registryPath()); err != nil {
		return fmt.Errorf("replace registry: %w", err)
	}
	return nil
}

func sorted(entries []Entry) []Entry {
	out := append([]Entry(nil), entries...)
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if !a.LastOpened.Equal(b.LastOpened) {
			return a.LastOpened.After(b.LastOpened)
		}
		return strings.ToLower(a.Name) < strings.ToLower(b.Name)
	})
	return out
}

func indexOf(entries []Entry, id string) int {
	for i, e := range entries {
		if e.ID == id {
			return i
		}
	}
	return -1
}

func nameTaken(entries []Entry, name, exceptID string) bool {
	for _, e := range entries {
		if e.ID != exceptID && strings.EqualFold(e.Name, name) {
			return true
		}
	}
	return false
}

func cleanName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", ErrNameEmpty
	}
	if n := utf8.RuneCountInString(name); n > MaxNameLength {
		return "", ErrNameTooLong.With("max", MaxNameLength)
	}
	return name, nil
}
