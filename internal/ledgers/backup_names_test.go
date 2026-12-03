package ledgers

import (
	"context"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestBackupsOfTheSameInstantKeepSeparateFiles(t *testing.T) {
	ctx := context.Background()
	m := NewManager(t.TempDir())
	s := NewSession(m)
	t.Cleanup(func() { s.Close() })
	e, err := m.Create(ctx, "Ana")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Open(ctx, e.ID, ""); err != nil {
		t.Fatal(err)
	}
	frozen := time.Date(2026, 10, 22, 10, 0, 0, 0, time.UTC)
	m.now = func() time.Time { return frozen }

	const stored = 10
	paths := make([]string, stored)
	var wg sync.WaitGroup
	for i := range stored {
		wg.Go(func() {
			p, err := m.StoreBackup(e.ID, BackupDiscardedRemote, ".fpl.age", strings.NewReader(string(rune('a'+i))))
			if err != nil {
				t.Error(err)
			}
			paths[i] = p
		})
	}
	wg.Wait()
	for i, p := range paths {
		if got, err := os.ReadFile(p); err != nil || string(got) != string(rune('a'+i)) {
			t.Errorf("backup %d holds %q: %v", i, got, err)
		}
	}

	first, err := s.Snapshot(ctx, SnapshotBeforeUndo)
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.Snapshot(ctx, SnapshotBeforeUndo)
	if err != nil {
		t.Fatal(err)
	}
	if first >= second {
		t.Errorf("the later snapshot does not sort after the first: %s, %s", first, second)
	}
}
