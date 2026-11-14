package services

import (
	"context"
	"time"

	"financeplus/internal/ledgers"
	"financeplus/internal/sync"
)

type BackupService struct {
	session *ledgers.Session
	syncer  *sync.Syncer
}

func NewBackupService(session *ledgers.Session) *BackupService {
	return &BackupService{session: session, syncer: sync.New(session)}
}

type BackupView struct {
	// Name is the file name inside the ledger's backup folder.
	Name string `json:"name"`
	// Kind is one of before-undo, before-pull, discarded-local, discarded-remote, before-restore,
	// before-migration.
	Kind string `json:"kind"`
	// At is an RFC 3339 UTC timestamp read from the name.
	At   string `json:"at"`
	Size int64  `json:"size"`
	// Encrypted: restoring it needs the sync passphrase.
	Encrypted bool `json:"encrypted"`
	// Readable is false when the backup could not be inspected; it cannot be restored.
	Readable          bool   `json:"readable"`
	SchemaVersion     int64  `json:"schemaVersion"`
	Transactions      int64  `json:"transactions"`
	LatestTransaction string `json:"latestTransaction"`
}

// List returns the open ledger's backups, newest first.
func (s *BackupService) List() ([]BackupView, error) {
	e := s.session.Current()
	if e == nil {
		return nil, ledgers.ErrNoLedgerOpen
	}
	list, err := s.session.Manager().ListBackups(context.Background(), e.ID)
	if err != nil {
		return nil, err
	}
	out := make([]BackupView, len(list))
	for i, b := range list {
		out[i] = BackupView{
			Name: b.Name, Kind: b.Kind, At: b.At.UTC().Format(time.RFC3339), Size: b.Size,
			Encrypted: b.Encrypted, Readable: b.Readable, SchemaVersion: b.SchemaVersion,
			Transactions: b.Transactions, LatestTransaction: b.LatestTransaction,
		}
	}
	return out, nil
}

type RestoreResult struct {
	// PasswordChanged applies from the next time the ledger is opened.
	PasswordChanged bool `json:"passwordChanged"`
}

// Restore keeps the current state as a before-restore backup first, then replaces the open ledger.
// passphrase is needed only when Encrypted is true; empty uses the remembered passphrase.
func (s *BackupService) Restore(name, passphrase string) (RestoreResult, error) {
	res, err := s.syncer.Restore(context.Background(), name, passphrase)
	if err != nil {
		return RestoreResult{}, err
	}
	return RestoreResult{PasswordChanged: res.PasswordChanged}, nil
}
