package ledgers

import (
	"context"
	"fmt"
	"os"
	"strconv"

	"financeplus/internal/db"
	"financeplus/internal/errs"
)

// ErrLedgerAlreadyHere: the ledger being added is already registered on this computer (params
// ledger_name and ledger_id, so the UI can offer to open it).
var ErrLedgerAlreadyHere = errs.New("sync_ledger_already_here")

// AddLedger registers a ledger that arrived as a file (a verified copy in the tmp folder) under its
// own ledger_id: the file is moved to ledgers/<ledger_id>.db and the entry gets the sync state. A
// name that another ledger here already uses gets " (2)", " (3)" and so on, also inside the file,
// so names stay unique ignoring case. On any failure nothing is left behind: no ledger file and no
// registry entry. src is consumed on success.
func (m *Manager) AddLedger(ctx context.Context, id, src string, sync *SyncState) (Entry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	entries, err := m.load(ctx)
	if err != nil {
		return Entry{}, err
	}
	if i := indexOf(entries, id); i >= 0 {
		return Entry{}, ErrLedgerAlreadyHere.With("ledger_name", entries[i].Name, "ledger_id", id)
	}
	info, err := db.Inspect(ctx, src)
	if err != nil {
		return Entry{}, err
	}
	if info.LedgerID != id {
		return Entry{}, ErrBackupOtherLedger
	}
	name := uniqueName(entries, info.Name)
	if name != info.Name {
		if err := renameInFile(ctx, src, name); err != nil {
			return Entry{}, err
		}
	}

	if err := os.MkdirAll(m.ledgersDir(), 0o700); err != nil {
		return Entry{}, fmt.Errorf("create ledgers dir: %w", err)
	}
	dest := m.ledgerPath(id)
	if _, err := os.Stat(dest); err == nil {
		return Entry{}, ErrLedgerAlreadyHere.With("ledger_name", info.Name, "ledger_id", id) // a file the registry lost
	}
	if err := os.Rename(src, dest); err != nil {
		return Entry{}, fmt.Errorf("move ledger into place: %w", err)
	}
	removeSidecars(src)
	look := knownLook(info.Color, info.Icon)
	entry := Entry{ID: id, Name: name, Currency: info.Currency, Color: look.Color, Icon: look.Icon, Sync: copySync(sync)}
	if err := m.save(append(entries, entry)); err != nil {
		os.Remove(dest)
		removeSidecars(dest)
		return Entry{}, err
	}
	return entry, nil
}

func uniqueName(entries []Entry, name string) string {
	if !nameTaken(entries, name, "") {
		return name
	}
	for n := 2; ; n++ {
		candidate := name + " (" + strconv.Itoa(n) + ")"
		if !nameTaken(entries, candidate, "") {
			return candidate
		}
	}
}

func renameInFile(ctx context.Context, path, name string) error {
	conn, err := db.Open(ctx, path)
	if err != nil {
		return err
	}
	if err := db.SetMeta(ctx, conn, db.MetaDisplayName, name); err != nil {
		conn.Close()
		return err
	}
	return db.CloseFile(conn, path)
}

func removeSidecars(path string) {
	os.Remove(path + "-wal")
	os.Remove(path + "-shm")
}
