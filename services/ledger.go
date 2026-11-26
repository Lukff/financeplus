package services

import (
	"context"
	"log/slog"
	"time"

	"financeplus/internal/config"
	"financeplus/internal/db"
	"financeplus/internal/ledgers"
)

type LedgerService struct {
	session *ledgers.Session
}

func NewLedgerService(session *ledgers.Session) *LedgerService {
	return &LedgerService{session: session}
}

type LedgerSummary struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// LastOpened is an RFC 3339 UTC timestamp, empty if the ledger was never opened.
	LastOpened string `json:"lastOpened"`
	// Locked is true when opening the ledger asks for its password on this machine (an app lock,
	// not encryption).
	Locked bool `json:"locked"`
	// HasPassword is true when the ledger has a password, asked here or not.
	HasPassword bool `json:"hasPassword"`
	// PasswordLost is true only on the summary Open returns, when this machine's keyring no longer
	// holds the ledger's password: the ledger opened and the user must set the password again.
	PasswordLost bool `json:"passwordLost"`
}

func summary(e ledgers.Entry) LedgerSummary {
	s := LedgerSummary{ID: e.ID, Name: e.Name, Locked: e.Locked, HasPassword: e.HasPassword, PasswordLost: e.PasswordLost}
	if !e.LastOpened.IsZero() {
		s.LastOpened = e.LastOpened.UTC().Format(time.RFC3339)
	}
	return s
}

// List returns the ledgers on this machine, most recently opened first.
func (s *LedgerService) List() ([]LedgerSummary, error) {
	entries, err := s.session.Manager().List(context.Background())
	if err != nil {
		return nil, err
	}
	out := make([]LedgerSummary, len(entries))
	for i, e := range entries {
		out[i] = summary(e)
	}
	return out, nil
}

// Create makes a new ledger. It does not open it.
func (s *LedgerService) Create(name string) (LedgerSummary, error) {
	e, err := s.session.Manager().Create(context.Background(), name)
	if err != nil {
		return LedgerSummary{}, err
	}
	return summary(e), nil
}

// Open opens a ledger, closing the one that was open. password is needed only for a locked ledger;
// any failure of the check is the single code ledger_password_invalid.
func (s *LedgerService) Open(id, password string) (LedgerSummary, error) {
	e, err := s.session.Open(context.Background(), id, password)
	if err != nil {
		return LedgerSummary{}, err
	}
	return summary(e), nil
}

// Current returns the open ledger, or nil if none is open.
func (s *LedgerService) Current() *LedgerSummary {
	e := s.session.Current()
	if e == nil {
		return nil
	}
	sum := summary(*e)
	return &sum
}

func (s *LedgerService) Close() error {
	return s.session.Close()
}

func (s *LedgerService) Rename(id, name string) (LedgerSummary, error) {
	e, err := s.session.Rename(context.Background(), id, name)
	if err != nil {
		return LedgerSummary{}, err
	}
	return summary(e), nil
}

// Delete removes a ledger that is not open. confirmName must match its exact name; a final backup
// is kept in the backups folder.
func (s *LedgerService) Delete(id, confirmName string) error {
	if err := s.session.Delete(context.Background(), id, confirmName); err != nil {
		return err
	}
	// The ledger's remembered sync passphrase goes with it (its password already went with the
	// ledger); a vault that does not answer is not an error here.
	if err := (config.Keyring{}).Forget(id); err != nil {
		slog.Warn("could not forget the sync passphrase of a deleted ledger", "ledger_id", id)
	}
	return nil
}

type LedgerFileInfo struct {
	LedgerID      string `json:"ledgerId"`
	Name          string `json:"name"`
	SchemaVersion int64  `json:"schemaVersion"`
}

// InspectLedgerFile reads a ledger file's identity read-only. A file written by a newer app
// version fails with code schema_too_new, a file that is not a ledger with not_a_ledger.
func (s *LedgerService) InspectLedgerFile(path string) (LedgerFileInfo, error) {
	info, err := db.Inspect(context.Background(), path)
	if err != nil {
		return LedgerFileInfo{}, err
	}
	return LedgerFileInfo{LedgerID: info.LedgerID, Name: info.Name, SchemaVersion: info.SchemaVersion}, nil
}

// SetPassword gives a ledger a password (at least 8 characters), kept only in this machine's
// keyring, and turns on asking for it here. Opening with it is an app lock: the file on disk is not
// encrypted.
func (s *LedgerService) SetPassword(id, password string) (LedgerSummary, error) {
	e, err := s.session.SetPassword(context.Background(), id, password)
	if err != nil {
		return LedgerSummary{}, err
	}
	return summary(e), nil
}

func (s *LedgerService) ChangePassword(id, current, password string) (LedgerSummary, error) {
	e, err := s.session.ChangePassword(context.Background(), id, current, password)
	if err != nil {
		return LedgerSummary{}, err
	}
	return summary(e), nil
}

func (s *LedgerService) RemovePassword(id, current string) (LedgerSummary, error) {
	e, err := s.session.RemovePassword(context.Background(), id, current)
	if err != nil {
		return LedgerSummary{}, err
	}
	return summary(e), nil
}

// SetAskPassword turns asking for the password on this machine on or off; turning it off needs
// the current password.
func (s *LedgerService) SetAskPassword(id string, ask bool, current string) (LedgerSummary, error) {
	e, err := s.session.SetAskPassword(context.Background(), id, ask, current)
	if err != nil {
		return LedgerSummary{}, err
	}
	return summary(e), nil
}
