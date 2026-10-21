package services

import (
	"context"

	"financeplus/internal/db"
)

// LedgerService exposes ledger files to the frontend. Opening, creating and switching ledgers
// arrive with M1-S3; for now it can look at a file without opening it for writing.
type LedgerService struct{}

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
