package ledgers

import (
	"context"
	"time"
)

// SyncState is one ledger's sync settings and the state of its last send or receive on this
// machine. It is machine-local (stored in ledgers.json) because the other machine has its own.
type SyncState struct {
	// Folder is the ledger's sync folder, kept in step by the user's cloud program.
	Folder string `json:"folder"`
	// AskOnClose asks whether to send when closing a ledger with unsent changes.
	AskOnClose bool `json:"askOnClose"`
	// SyncedRemoteHash is the SHA-256 (hex) of the whole encrypted folder file as this machine last
	// sent or received it; empty when never synced here.
	SyncedRemoteHash string `json:"syncedRemoteHash,omitempty"`
	// SyncedChangeCounter is the meta.change_counter of the snapshot that was sent or received.
	SyncedChangeCounter int64 `json:"syncedChangeCounter,omitempty"`
	// LastSyncAt is for display only; it never decides anything.
	LastSyncAt time.Time `json:"lastSyncAt,omitzero"`
}

// DataDir returns the machine-local data folder the manager is rooted at.
func (m *Manager) DataDir() string { return m.dataDir }

// SyncOf returns a copy of the ledger's sync state, or nil when sync is off for it.
func (m *Manager) SyncOf(ctx context.Context, id string) (*SyncState, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	entries, err := m.load(ctx)
	if err != nil {
		return nil, err
	}
	i := indexOf(entries, id)
	if i < 0 {
		return nil, ErrNotFound.With("id", id)
	}
	return copySync(entries[i].Sync), nil
}

// SetSync replaces the ledger's sync state; nil turns sync off. It never touches the folder.
func (m *Manager) SetSync(ctx context.Context, id string, s *SyncState) error {
	return m.UpdateSync(ctx, id, func(*SyncState) *SyncState { return s })
}

// UpdateSync reads the ledger's sync state, lets fn return the new one (nil turns sync off) and
// saves it, all under the registry lock.
func (m *Manager) UpdateSync(ctx context.Context, id string, fn func(cur *SyncState) *SyncState) error {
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
	entries[i].Sync = copySync(fn(copySync(entries[i].Sync)))
	return m.save(entries)
}

// SyncFolders returns the sync state of every other ledger that has sync on, keyed by ledger id,
// with the ledger names (for the "folder used by" message).
func (m *Manager) SyncFolders(ctx context.Context, exceptID string) (map[string]SyncedLedger, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	entries, err := m.load(ctx)
	if err != nil {
		return nil, err
	}
	out := map[string]SyncedLedger{}
	for _, e := range entries {
		if e.ID != exceptID && e.Sync != nil {
			out[e.ID] = SyncedLedger{Name: e.Name, Folder: e.Sync.Folder}
		}
	}
	return out, nil
}

// SyncedLedger is another ledger's name and sync folder on this machine.
type SyncedLedger struct {
	Name   string
	Folder string
}

func copySync(s *SyncState) *SyncState {
	if s == nil {
		return nil
	}
	c := *s
	return &c
}
