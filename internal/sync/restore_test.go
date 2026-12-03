package sync

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"financeplus/internal/db"
	"financeplus/internal/db/dbtest"
	"financeplus/internal/errs"
	"financeplus/internal/ledgers"
)

func (m *machine) listBackups() []ledgers.BackupInfo {
	m.t.Helper()
	list, err := m.session.Manager().ListBackups(context.Background(), m.ledger.ID)
	if err != nil {
		m.t.Fatal(err)
	}
	return list
}

func (m *machine) restore(name, passphrase string) (ReceiveResult, error) {
	return m.syncer.Restore(context.Background(), name, passphrase)
}

// snapshot writes a backup of the open ledger and returns its listed name.
func (m *machine) snapshot(kind string) string {
	m.t.Helper()
	p, err := m.session.Snapshot(context.Background(), kind)
	if err != nil {
		m.t.Fatal(err)
	}
	return filepath.Base(p)
}

func TestBackupListShowsKindTimeSizeAndDetails(t *testing.T) {
	m, _ := setup(t)
	name := m.snapshot(ledgers.SnapshotBeforeUndo)
	list := m.listBackups()
	if len(list) != 1 || list[0].Name != name || list[0].Kind != ledgers.SnapshotBeforeUndo {
		t.Fatalf("list = %+v", list)
	}
	b := list[0]
	if !b.Readable || b.Size == 0 || b.At.IsZero() || b.SchemaVersion == 0 || b.Transactions != 0 || b.LatestTransaction != "" {
		t.Errorf("details = %+v", b)
	}
}

func TestBackupListNewestFirstUnreadableAndUnknownFiles(t *testing.T) {
	m, _ := setup(t)
	dir := filepath.Join(m.dataDir, "backups", m.ledger.ID)
	first := m.snapshot(ledgers.SnapshotBeforeUndo)
	writeFile(t, filepath.Join(dir, "20000101T000000.000Z-before-pull.db"), []byte("this is not a database"))
	writeFile(t, filepath.Join(dir, "20000102T000000Z-deleted.db"), []byte("final backup of a deleted ledger"))
	writeFile(t, filepath.Join(dir, "notes.txt"), []byte("x"))
	writeFile(t, filepath.Join(dir, "20000103T000000.000Z-discarded-remote.fpl.age"), []byte("cipher"))

	list := m.listBackups()
	var names []string
	for _, b := range list {
		names = append(names, b.Name)
	}
	if len(list) != 3 || list[0].Name != first {
		t.Fatalf("names = %v", names)
	}
	byName := map[string]ledgers.BackupInfo{}
	for _, b := range list {
		byName[b.Name] = b
	}
	if bad := byName["20000101T000000.000Z-before-pull.db"]; bad.Readable {
		t.Error("a file that is not a database is listed as readable")
	}
	if enc := byName["20000103T000000.000Z-discarded-remote.fpl.age"]; !enc.Encrypted || enc.Kind != ledgers.BackupDiscardedRemote {
		t.Errorf("encrypted = %+v", enc)
	}
}

func TestWindowsPerKindAreIndependentAndMixedExtensionsPrunedTogether(t *testing.T) {
	m, _ := setup(t)
	mgr := m.session.Manager()
	dir := filepath.Join(m.dataDir, "backups", m.ledger.ID)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	// 20 old .db and 20 old .fpl.age of the same kind, plus 5 of another kind and a deleted ledger's.
	for i := 0; i < 20; i++ {
		writeFile(t, filepath.Join(dir, "2001010"+string(rune('a'+i%26))+"T000000.000Z-discarded-remote.fpl.age"), []byte("x"))
	}
	for i := 0; i < 5; i++ {
		writeFile(t, filepath.Join(dir, "2002010"+string(rune('a'+i))+"T000000.000Z-before-pull.db"), []byte("x"))
	}
	writeFile(t, filepath.Join(dir, "19990101T000000Z-deleted.db"), []byte("x"))
	for i := 0; i < 20; i++ {
		if _, err := mgr.StoreBackup(m.ledger.ID, ledgers.BackupDiscardedRemote, ".fpl.age", strings.NewReader("new")); err != nil {
			t.Fatal(err)
		}
	}
	count := func(suffix string) int {
		files, _ := filepath.Glob(filepath.Join(dir, "*"+suffix))
		return len(files)
	}
	if got := count("-discarded-remote.fpl.age"); got != ledgers.SnapshotKeep {
		t.Errorf("discarded-remote kept %d, want %d", got, ledgers.SnapshotKeep)
	}
	if got := count("-before-pull.db"); got != 5 {
		t.Errorf("another kind was pruned: %d left", got)
	}
	if got := count("-deleted.db"); got != 1 {
		t.Error("a deleted ledger's final backup was pruned")
	}
	// A .db of the same kind counts in the same window as the .fpl.age ones.
	for i := 0; i < 15; i++ {
		m.snapshot(ledgers.BackupDiscardedRemote)
		time.Sleep(2 * time.Millisecond) // backup names carry milliseconds
	}
	both, _ := filepath.Glob(filepath.Join(dir, "*-discarded-remote.*"))
	if len(both) != ledgers.SnapshotKeep {
		t.Errorf("mixed extensions kept %d, want %d", len(both), ledgers.SnapshotKeep)
	}
}

func TestBeforeMigrationOnlyForAnOlderSchema(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	mgr := ledgers.NewManager(dir)
	e, err := mgr.Create(ctx, "Ana")
	if err != nil {
		t.Fatal(err)
	}
	s := ledgers.NewSession(mgr)
	t.Cleanup(func() { s.Close() })
	// Current schema: opening writes no before-migration backup.
	if _, err := s.Open(ctx, e.ID, ""); err != nil {
		t.Fatal(err)
	}
	s.Close()
	files, _ := filepath.Glob(filepath.Join(dir, "backups", e.ID, "*-before-migration.db"))
	if len(files) != 0 {
		t.Fatalf("a backup was written for a current schema: %v", files)
	}

	// An older schema: one copy of the old file, then the ledger opens migrated.
	current, _ := db.SupportedSchemaVersion()
	older := filepath.Join(dir, "ledgers", e.ID+".db")
	os.Remove(older)
	os.Remove(older + "-wal")
	os.Remove(older + "-shm")
	conn, err := db.MigrateUpTo(ctx, older, current)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMeta(ctx, conn, db.MetaLedgerID, e.ID)
	db.SetMeta(ctx, conn, db.MetaDisplayName, "Ana")
	conn.Close()
	dbtest.NewerApp(t)
	if _, err := s.Open(ctx, e.ID, ""); err != nil {
		t.Fatal(err)
	}
	files, _ = filepath.Glob(filepath.Join(dir, "backups", e.ID, "*-before-migration.db"))
	if len(files) != 1 {
		t.Fatalf("before-migration backups = %v", files)
	}
	if info, err := db.Inspect(ctx, files[0]); err != nil || info.SchemaVersion != current {
		t.Errorf("the backup is at version %d (%v), want %d", info.SchemaVersion, err, current)
	}
}

func TestRestoreRoundTrip(t *testing.T) {
	m, folder := setup(t)
	m.rename("Ana antes")
	m.mustSend(pass)
	good := m.snapshot(ledgers.SnapshotBeforeUndo)
	m.rename("Ana depois")
	m.write()
	counterBefore := m.counter()
	backupBytes, _ := os.ReadFile(filepath.Join(m.dataDir, "backups", m.ledger.ID, good))

	res, err := m.restore(good, "")
	if err != nil || res.Outcome != OutcomeRestored {
		t.Fatalf("restore = %+v, %v", res, err)
	}
	if m.displayName() != "Ana antes" {
		t.Errorf("name = %q", m.displayName())
	}
	if m.counter() != counterBefore+1 {
		t.Errorf("counter = %d, want %d", m.counter(), counterBefore+1)
	}
	// The state before the restore was kept, and the backup itself did not change.
	before := m.backups(ledgers.SnapshotBeforeRestore)
	if len(before) != 1 || metaOf(t, before[0], db.MetaDisplayName) != "Ana depois" {
		t.Errorf("before-restore = %v", before)
	}
	after, _ := os.ReadFile(filepath.Join(m.dataDir, "backups", m.ledger.ID, good))
	if string(after) != string(backupBytes) {
		t.Error("the backup file was changed")
	}
	// Sync sees a local change.
	if got := m.status().State; got != StateLocalChanges {
		t.Errorf("state = %s", got)
	}
	assertSound(t, []*machine{m}, folder)
}

func TestRestoreOnASyncedLedgerWhoseFolderChangedIsBothChanged(t *testing.T) {
	a, b, folderA, folderB := pair(t)
	good := b.snapshot(ledgers.SnapshotBeforeUndo)
	aSendsV2(t, a, b, folderA, folderB)
	if _, err := b.restore(good, ""); err != nil {
		t.Fatal(err)
	}
	if got := b.status().State; got != StateBothChanged {
		t.Errorf("state = %s", got)
	}
	assertSound(t, []*machine{b}, folderB)
}

func TestRestoreFromTheFolderFileKeptAsABackup(t *testing.T) {
	a, b, folderA, folderB := bothChanged(t)
	_ = a
	c := b.choice()
	if _, err := b.syncer.KeepMine(context.Background(), pass, c.RemoteHash); err != nil {
		t.Fatal(err)
	}
	kept := filepath.Base(b.backups(ledgers.BackupDiscardedRemote)[0]) // A's version, encrypted as it was
	b.rename("Ana (B) later")

	_, err := b.restore(kept, "wrong passphrase")
	wantCode(t, err, ErrPassphraseWrong)
	if b.displayName() != "Ana (B) later" || len(b.backups(ledgers.SnapshotBeforeRestore)) != 0 {
		t.Error("a failed restore touched the ledger")
	}
	// Empty uses the ledger password this computer holds, and the restore never changes it.
	if _, err := b.restore(kept, ""); err != nil {
		t.Fatalf("restore with the ledger password: %v", err)
	}
	if v, _, _ := b.vault().Recall(b.ledger.ID); v != pass {
		t.Errorf("keyring = %q", v)
	}
	if b.displayName() != "Ana v2" {
		t.Errorf("name = %q, want the version that was set aside", b.displayName())
	}
	assertSound(t, []*machine{a, b}, folderA, folderB)
}

func TestRestoreRefusals(t *testing.T) {
	m, folder := setup(t)
	dir := filepath.Join(m.dataDir, "backups", m.ledger.ID)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	other := newMachine(t)
	other.openLedger("Bia")
	foreign := other.snapshot(ledgers.SnapshotBeforeUndo)
	foreignBytes, _ := os.ReadFile(filepath.Join(other.dataDir, "backups", other.ledger.ID, foreign))
	writeFile(t, filepath.Join(dir, "20000101T000000.000Z-before-pull.db"), foreignBytes)

	supported, _ := db.SupportedSchemaVersion()
	conn, _ := m.session.DB()
	if _, err := conn.Exec(`INSERT INTO goose_db_version (version_id, is_applied) VALUES (?, 1)`, supported+1); err != nil {
		t.Fatal(err)
	}
	newer := m.snapshot(ledgers.SnapshotBeforeUndo)
	conn.Exec(`DELETE FROM goose_db_version WHERE version_id = ?`, supported+1)

	writeFile(t, filepath.Join(dir, "20000102T000000.000Z-before-undo.db"), []byte("not a database at all"))

	cases := []struct {
		name string
		file string
		want string
	}{
		{"another ledger's backup", "20000101T000000.000Z-before-pull.db", "backup_other_ledger"},
		{"a newer schema", newer, "schema_too_new"},
		{"not a database", "20000102T000000.000Z-before-undo.db", ""},
		{"a path", "../ledgers.json", "backup_not_found"},
		{"another folder", "sub/20000101T000000.000Z-before-pull.db", "backup_not_found"},
		{"no such backup", "20000103T000000.000Z-before-pull.db", "backup_not_found"},
		{"an unknown kind", "20000101T000000.000Z-deleted.db", "backup_not_found"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := m.restore(tc.file, "")
			e, ok := errs.As(err)
			if !ok {
				t.Fatalf("err = %v", err)
			}
			if tc.want != "" && e.Code != tc.want {
				t.Errorf("code = %s, want %s", e.Code, tc.want)
			}
			if tc.want == "" && e.Code != "not_a_ledger" && e.Code != "backup_unreadable" {
				t.Errorf("code = %s, want not_a_ledger or backup_unreadable", e.Code)
			}
			if m.displayName() != "Ana" || len(m.backups(ledgers.SnapshotBeforeRestore)) != 0 {
				t.Error("a refused restore touched the ledger")
			}
		})
	}
	assertSound(t, []*machine{m, other}, folder)
}

func TestFailureDuringARestorePutsTheFileBack(t *testing.T) {
	m, folder := setup(t)
	m.rename("Ana antes")
	good := m.snapshot(ledgers.SnapshotBeforeUndo)
	m.rename("Ana depois")
	counter := m.counter()
	m.syncer.hooks.beforeReplace = func(src string) {
		_ = os.WriteFile(src, nil, 0o600)
	}
	_, err := m.restore(good, "")
	if !errors.Is(err, ledgers.ErrReplaceFailed) {
		t.Fatalf("err = %v, want ErrReplaceFailed", err)
	}
	if m.displayName() != "Ana depois" || m.counter() != counter {
		t.Errorf("the ledger changed")
	}
	m.syncer.hooks.beforeReplace = nil
	if _, err := m.restore(good, ""); err != nil {
		t.Fatalf("retry restore: %v", err)
	}
	if m.displayName() != "Ana antes" {
		t.Errorf("after retry: displayName = %q, want Ana antes", m.displayName())
	}
	m.write() // the session still works
	assertSound(t, []*machine{m}, folder)
}
