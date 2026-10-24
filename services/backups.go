package services

import (
	"context"
	"time"

	"financeplus/internal/ledgers"
	"financeplus/internal/sync"
)

// BackupService lists the automatic copies of the open ledger kept on this computer and restores
// one of them.
type BackupService struct {
	session *ledgers.Session
	syncer  *sync.Syncer
}

// NewBackupService returns the service over a session.
func NewBackupService(session *ledgers.Session) *BackupService {
	return &BackupService{session: session, syncer: sync.New(session)}
}

// BackupView is one backup as the list shows it.
type BackupView struct {
	// Name identifies the backup (a file name inside the ledger's backup folder).
	Name string `json:"name"`
	// Kind is one of before-undo, before-pull, discarded-local, discarded-remote, before-restore,
	// before-migration.
	Kind string `json:"kind"`
	// At is an RFC 3339 UTC timestamp read from the name.
	At   string `json:"at"`
	Size int64  `json:"size"`
	// Encrypted: the folder file as it was; restoring it needs the frase-senha.
	Encrypted bool `json:"encrypted"`
	// Readable is false for a backup that could not be inspected; it cannot be restored.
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

// RestoreResult is what a restore did.
type RestoreResult struct {
	// PasswordChanged: the restored ledger has another open password, which applies from the next
	// time the livro is opened.
	PasswordChanged bool `json:"passwordChanged"`
}

// Restore replaces the open ledger with one of its backups. The current state is kept first as a
// before-restore backup. passphrase is needed only for a backup of the folder file (encrypted); an
// empty one means the remembered passphrase.
func (s *BackupService) Restore(name, passphrase string) (RestoreResult, error) {
	res, err := s.syncer.Restore(context.Background(), name, passphrase)
	if err != nil {
		return RestoreResult{}, err
	}
	return RestoreResult{PasswordChanged: res.PasswordChanged}, nil
}
