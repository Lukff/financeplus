package ledgers_test

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/db"
	"financeplus/internal/db/dbtest"
	"financeplus/internal/ledgers"
)

// TestALedgerOf010IsBackedUpBeforeMigratingAndCanGoBack follows the README's way back: the newer
// app keeps a before-migration copy, and that copy put in the ledger's place opens in the old app.
func TestALedgerOf010IsBackedUpBeforeMigratingAndCanGoBack(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	manager := ledgers.NewManager(dir)
	src := filepath.Join(t.TempDir(), "ledger.db")
	dbtest.Write010(t, src)
	if _, err := manager.AddLedger(ctx, dbtest.Release010ID, src, nil); err != nil {
		t.Fatal(err)
	}
	live := filepath.Join(dir, "ledgers", dbtest.Release010ID+".db")
	old, err := db.SupportedSchemaVersion()
	if err != nil {
		t.Fatal(err)
	}

	var backup string
	t.Run("newer app", func(t *testing.T) {
		dbtest.NewerApp(t)
		session := ledgers.NewSession(manager)
		if _, err := session.Open(ctx, dbtest.Release010ID, ""); err != nil {
			t.Fatal(err)
		}
		if err := session.Close(); err != nil {
			t.Fatal(err)
		}
		files, _ := filepath.Glob(filepath.Join(dir, "backups", dbtest.Release010ID, "*-"+ledgers.SnapshotBeforeMigrate+".db"))
		if len(files) != 1 {
			t.Fatalf("before-migration backups = %v", files)
		}
		backup = files[0]
		if info, err := db.Inspect(ctx, backup); err != nil || info.SchemaVersion != old {
			t.Fatalf("backup = %+v, %v", info, err)
		}
	})

	if _, err := db.Inspect(ctx, live); err == nil {
		t.Fatal("the old app should refuse the migrated ledger")
	}
	for _, p := range []string{live, live + "-wal", live + "-shm"} {
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}
	copyFile(t, backup, live)

	session := ledgers.NewSession(manager)
	if _, err := session.Open(ctx, dbtest.Release010ID, ""); err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	conn, err := session.DB()
	if err != nil {
		t.Fatal(err)
	}
	if issues, err := bookkeeping.CheckIntegrity(ctx, conn); err != nil || len(issues) > 0 {
		t.Errorf("integrity: %v %v", issues, err)
	}
}

func copyFile(t *testing.T, from, to string) {
	t.Helper()
	in, err := os.Open(from)
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	out, err := os.Create(to)
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	if _, err := io.Copy(out, in); err != nil {
		t.Fatal(err)
	}
}
