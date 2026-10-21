package services

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"financeplus/internal/db"
)

func TestInspectLedgerFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "l.db")
	conn, err := db.Create(context.Background(), path, "Family")
	if err != nil {
		t.Fatal(err)
	}
	conn.Close()

	info, err := (&LedgerService{}).InspectLedgerFile(path)
	if err != nil || info.Name != "Family" || info.LedgerID == "" || info.SchemaVersion < 1 {
		t.Fatalf("info = %+v, %v", info, err)
	}

	_, err = (&LedgerService{}).InspectLedgerFile(filepath.Join(t.TempDir(), "missing.db"))
	if err == nil || errors.Is(err, db.ErrNotALedger) {
		t.Errorf("missing file: err = %v", err)
	}
}
