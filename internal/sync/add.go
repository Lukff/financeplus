package sync

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"financeplus/internal/ledgers"
)

// AddFromFolder adds a ledger that already lives in a sync folder to this computer ("Adicionar de
// uma pasta de sincronização"). The folder must hold exactly one <uuid>.fpl.age and follow the same
// folder rules as any sync folder; a ledger already registered here is refused
// (sync_ledger_already_here, with its name and id so the UI can offer to open it).
//
// The file is copied while hashed, decrypted into the tmp folder and checked as in a receive (the
// ledger_id inside must equal the file name's), then moved to ledgers/<ledger_id>.db with the same
// ledger_id and registered with its sync state (folder, hash, counter), so it starts in_sync. Nothing
// is left behind on failure. An empty passphrase means the remembered one; for a ledger that is not
// here yet there is none, so it is required. remember stores a typed passphrase after the add worked.
func AddFromFolder(ctx context.Context, m *ledgers.Manager, vault Vault, now func() time.Time, folder, passphrase string, remember bool) (ledgers.Entry, error) {
	folder = strings.TrimSpace(folder)
	if folder == "" {
		return ledgers.Entry{}, ErrFolderUnavailable
	}
	abs, err := filepath.Abs(folder)
	if err != nil {
		return ledgers.Entry{}, ErrFolderUnavailable
	}
	files, err := os.ReadDir(abs)
	if err != nil {
		return ledgers.Entry{}, ErrFolderUnavailable
	}
	var found []string
	for _, f := range files {
		if !f.IsDir() && uuidName.MatchString(f.Name()) {
			found = append(found, f.Name())
		}
	}
	switch len(found) {
	case 0:
		return ledgers.Entry{}, ErrRemoteMissing
	case 1:
	default:
		return ledgers.Entry{}, ErrFolderSeveralLedger
	}
	id := strings.ToLower(strings.TrimSuffix(found[0], FileExt))

	// Already here? Say so before asking for anything else.
	entries, err := m.List(ctx)
	if err != nil {
		return ledgers.Entry{}, err
	}
	for _, e := range entries {
		if e.ID == id {
			return ledgers.Entry{}, ledgers.ErrLedgerAlreadyHere.With("ledger_name", e.Name, "ledger_id", id)
		}
	}
	if abs, err = validateFolder(ctx, m, id, abs, false); err != nil {
		return ledgers.Entry{}, err
	}
	if passphrase == "" {
		return ledgers.Entry{}, ErrPassphraseRequired
	}

	tmp := m.TmpDir()
	if err := os.MkdirAll(tmp, 0o700); err != nil {
		return ledgers.Entry{}, fmt.Errorf("create tmp dir: %w", err)
	}
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return ledgers.Entry{}, err
	}
	token := hex.EncodeToString(b[:])
	encPath := filepath.Join(tmp, "added-"+token+".age")
	plainPath := filepath.Join(tmp, "added-"+token+".db")
	defer os.Remove(encPath)
	defer removeSQLite(plainPath) // gone already after a successful move

	hash, err := copyHashing(filepath.Join(abs, found[0]), encPath)
	if err != nil {
		return ledgers.Entry{}, err
	}
	if err := decryptFile(encPath, plainPath, passphrase); err != nil {
		return ledgers.Entry{}, err
	}
	counter, _, err := verifyReceived(ctx, plainPath, id)
	if err != nil {
		return ledgers.Entry{}, err
	}

	entry, err := m.AddLedger(ctx, id, plainPath, &ledgers.SyncState{
		Folder:              abs,
		AskOnClose:          true,
		SyncedRemoteHash:    hash,
		SyncedChangeCounter: counter,
		LastSyncAt:          now().UTC(),
	})
	if err != nil {
		return ledgers.Entry{}, err
	}
	if remember {
		if err := vault.Remember(id, passphrase); err != nil {
			slogWarnRemember(id)
		}
	}
	return entry, nil
}
