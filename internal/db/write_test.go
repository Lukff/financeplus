package db

import (
	"context"
	"database/sql"
	"os"
	"strconv"
	"sync"
	"testing"
)

// Wails runs service calls concurrently, and every write reads before it writes. In WAL a
// deferred transaction that read before another one committed cannot upgrade to a write lock and
// fails at once (busy_timeout does not retry it), so write transactions must take the lock first.
func TestConcurrentWritesAllCommit(t *testing.T) {
	ctx := context.Background()
	conn, _ := newLedger(t)
	before := counter(t, conn)

	const writers = 16
	var wg sync.WaitGroup
	errs := make(chan error, writers)
	for i := range writers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- Write(ctx, conn, func(tx *sql.Tx) error {
				if _, err := GetMeta(ctx, tx, MetaDisplayName); err != nil {
					return err
				}
				return SetMeta(ctx, tx, MetaDisplayName, "Writer "+strconv.Itoa(i))
			})
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("Write: %v", err)
		}
	}
	if got := counter(t, conn); got != before+writers {
		t.Fatalf("change_counter = %d, want %d", got, before+writers)
	}
}

func TestWriteIfUnchangedDoesNotBump(t *testing.T) {
	ctx := context.Background()
	conn, _ := newLedger(t)
	before := counter(t, conn)
	err := WriteIf(ctx, conn, func(tx *sql.Tx) (bool, error) {
		return false, SetMeta(ctx, tx, MetaDisplayName, "Not kept")
	})
	if err != nil {
		t.Fatalf("WriteIf: %v", err)
	}
	if got := counter(t, conn); got != before {
		t.Fatalf("change_counter = %d, want %d", got, before)
	}
	if name, _ := GetMeta(ctx, conn, MetaDisplayName); name == "Not kept" {
		t.Fatal("an unchanged write was committed")
	}
}

func counter(t *testing.T, conn *sql.DB) int64 {
	t.Helper()
	v, err := GetMeta(context.Background(), conn, MetaChangeCounter)
	if err != nil {
		t.Fatalf("GetMeta: %v", err)
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		t.Fatalf("change_counter %q: %v", v, err)
	}
	return n
}

func TestCloseFileKeepsTheLastWrite(t *testing.T) {
	ctx := context.Background()
	conn, path := newLedger(t)
	if err := SetMeta(ctx, conn, MetaDisplayName, "Kept"); err != nil {
		t.Fatal(err)
	}
	if err := CloseFile(conn, path); err != nil {
		t.Fatalf("CloseFile: %v", err)
	}
	if _, err := os.Stat(path + "-wal"); !os.IsNotExist(err) {
		t.Errorf("-wal left behind: %v", err)
	}
	info, err := Inspect(ctx, path)
	if err != nil || info.Name != "Kept" {
		t.Fatalf("Inspect = %+v, %v", info, err)
	}
}

func TestOnWriteRunsAfterACommitOnly(t *testing.T) {
	ctx := context.Background()
	conn, _ := newLedger(t)
	calls := 0
	OnWrite(func() { calls++ })
	t.Cleanup(func() { OnWrite(nil) })

	if err := Write(ctx, conn, func(tx *sql.Tx) error { return SetMeta(ctx, tx, MetaDisplayName, "A") }); err != nil {
		t.Fatal(err)
	}
	_ = WriteIf(ctx, conn, func(tx *sql.Tx) (bool, error) { return false, nil })
	_ = Write(ctx, conn, func(tx *sql.Tx) error { return sql.ErrNoRows })
	if calls != 1 {
		t.Fatalf("calls = %d, want 1 (only the committed write)", calls)
	}
}

func TestWriteQuietlyBumpsWithoutTellingTheScreens(t *testing.T) {
	ctx := context.Background()
	conn, _ := newLedger(t)
	before := counter(t, conn)
	calls := 0
	OnWrite(func() { calls++ })
	t.Cleanup(func() { OnWrite(nil) })
	if err := WriteQuietly(ctx, conn, func(tx *sql.Tx) error { return SetMeta(ctx, tx, MetaDisplayName, "Q") }); err != nil {
		t.Fatal(err)
	}
	if calls != 0 || counter(t, conn) != before+1 {
		t.Fatalf("calls = %d, counter = %d (before %d)", calls, counter(t, conn), before)
	}
}
