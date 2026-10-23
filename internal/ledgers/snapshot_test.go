package ledgers

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"financeplus/internal/db"
)

func TestSnapshotKeepsARollingWindowOfItsKind(t *testing.T) {
	ctx := context.Background()
	m := NewManager(t.TempDir())
	s := NewSession(m)
	t.Cleanup(func() { s.Close() })
	if _, err := s.Snapshot(ctx, SnapshotBeforeUndo); !errors.Is(err, ErrNoLedgerOpen) {
		t.Fatalf("without a ledger: %v", err)
	}
	e, err := m.Create(ctx, "Ana")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Open(ctx, e.ID, ""); err != nil {
		t.Fatal(err)
	}
	dir := m.backupDir(e.ID)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(dir, "20000101T000000Z-deleted.db")
	if err := os.WriteFile(other, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	clock := time.Date(2026, 10, 22, 10, 0, 0, 0, time.UTC)
	m.now = func() time.Time { clock = clock.Add(time.Second); return clock }
	var first, last string
	for i := 0; i < SnapshotKeep+2; i++ {
		p, err := s.Snapshot(ctx, SnapshotBeforeUndo)
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			first = p
		}
		last = p
	}
	entries, _ := os.ReadDir(dir)
	n := 0
	for _, x := range entries {
		if strings.HasSuffix(x.Name(), "-"+SnapshotBeforeUndo+".db") {
			n++
		}
	}
	if n != SnapshotKeep {
		t.Errorf("%d snapshots kept, want %d", n, SnapshotKeep)
	}
	if _, err := os.Stat(first); !os.IsNotExist(err) {
		t.Error("the oldest snapshot was kept")
	}
	if _, err := os.Stat(other); err != nil {
		t.Error("a backup of another kind was pruned")
	}
	info, err := db.Inspect(ctx, last)
	if err != nil || info.LedgerID != e.ID {
		t.Errorf("snapshot is not the ledger: %v %+v", err, info)
	}
}
