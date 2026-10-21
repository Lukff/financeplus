package services

import (
	"context"
	"time"

	"financeplus/internal/db"
	"financeplus/internal/ledgers"
)

// LedgerService lets the frontend list, create, open, switch, rename and delete ledgers. The open
// ledger lives in the session holder; this service keeps no database handle of its own.
type LedgerService struct {
	session *ledgers.Session
}

// NewLedgerService returns the service over a session.
func NewLedgerService(session *ledgers.Session) *LedgerService {
	return &LedgerService{session: session}
}

// LedgerSummary is a ledger as the picker shows it.
type LedgerSummary struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// LastOpened is an RFC 3339 UTC timestamp, empty if the ledger was never opened.
	LastOpened string `json:"lastOpened"`
}

func summary(e ledgers.Entry) LedgerSummary {
	s := LedgerSummary{ID: e.ID, Name: e.Name}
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

// Open opens a ledger, closing the one that was open.
func (s *LedgerService) Open(id string) (LedgerSummary, error) {
	e, err := s.session.Open(context.Background(), id)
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

// Close closes the open ledger ("switch ledger": the frontend returns to the picker).
func (s *LedgerService) Close() error {
	return s.session.Close()
}

// Rename renames a ledger.
func (s *LedgerService) Rename(id, name string) (LedgerSummary, error) {
	e, err := s.session.Rename(context.Background(), id, name)
	if err != nil {
		return LedgerSummary{}, err
	}
	return summary(e), nil
}

// Delete removes a ledger that is not open. confirmName must be its exact name; a final backup is
// kept in the backups folder.
func (s *LedgerService) Delete(id, confirmName string) error {
	return s.session.Delete(context.Background(), id, confirmName)
}

// LedgerFileInfo identifies a ledger file.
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
