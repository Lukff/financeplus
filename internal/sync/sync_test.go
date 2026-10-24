package sync

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"financeplus/internal/config"
	"financeplus/internal/db"
	"financeplus/internal/errs"
	"financeplus/internal/ledgers"
)

// machine is one computer: its own data folder, registry and session.
type machine struct {
	t       *testing.T
	dataDir string
	session *ledgers.Session
	syncer  *Syncer
	ledger  ledgers.Entry
}

func newMachine(t *testing.T) *machine {
	t.Helper()
	dir := t.TempDir()
	m := ledgers.NewManager(dir)
	s := ledgers.NewSession(m)
	t.Cleanup(func() { s.Close() })
	sy := New(s)
	sy.workFactor = 10       // keep scrypt fast in tests
	sy.vault = newMemVault() // each machine has its own vault, and the real one is never touched
	return &machine{t: t, dataDir: dir, session: s, syncer: sy}
}

// openLedger creates a ledger named name and opens it.
func (m *machine) openLedger(name string) ledgers.Entry {
	m.t.Helper()
	ctx := context.Background()
	e, err := m.session.Manager().Create(ctx, name)
	if err != nil {
		m.t.Fatal(err)
	}
	if _, err := m.session.Open(ctx, e.ID, ""); err != nil {
		m.t.Fatal(err)
	}
	m.ledger = e
	return e
}

// write simulates one bookkeeping write: it bumps the change counter.
func (m *machine) write() {
	m.t.Helper()
	conn, err := m.session.DB()
	if err != nil {
		m.t.Fatal(err)
	}
	if err := db.BumpChangeCounter(context.Background(), conn); err != nil {
		m.t.Fatal(err)
	}
}

func (m *machine) counter() int64 {
	m.t.Helper()
	n, err := m.session.ChangeCounter(context.Background())
	if err != nil {
		m.t.Fatal(err)
	}
	return n
}

func (m *machine) status() Status {
	m.t.Helper()
	st, err := m.syncer.Status(context.Background())
	if err != nil {
		m.t.Fatal(err)
	}
	return st
}

// markSynced records that this machine sent or received `content` (the folder file) at the
// current change counter, the way a completed send or receive will.
func (m *machine) markSynced(content []byte) {
	m.t.Helper()
	hash := hashBytes(content)
	err := m.session.Manager().UpdateSync(context.Background(), m.ledger.ID, func(cur *ledgers.SyncState) *ledgers.SyncState {
		cur.SyncedRemoteHash = hash
		cur.SyncedChangeCounter = m.counter()
		cur.LastSyncAt = time.Date(2026, 10, 24, 12, 0, 0, 0, time.UTC)
		return cur
	})
	if err != nil {
		m.t.Fatal(err)
	}
}

func hashBytes(b []byte) string {
	p := filepath.Join(os.TempDir(), "fp-hash-probe")
	if err := os.WriteFile(p, b, 0o600); err != nil {
		panic(err)
	}
	defer os.Remove(p)
	h, _, err := hashFile(p)
	if err != nil {
		panic(err)
	}
	return h
}

func writeFile(t *testing.T, path string, b []byte) {
	t.Helper()
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
}

func wantCode(t *testing.T, err error, want *errs.Error) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Fatalf("error = %v, want code %s", err, want.Code)
	}
}

const otherUUID = "11111111-2222-3333-4444-555555555555"

func TestFileName(t *testing.T) {
	if got := FileName("abc"); got != "abc.fpl.age" {
		t.Errorf("FileName = %q", got)
	}
}

func TestConfigureDisableAndAskOnClose(t *testing.T) {
	ctx := context.Background()
	a := newMachine(t)
	a.openLedger("Ana")
	folder := t.TempDir()

	if st := a.status(); st.State != StateOff {
		t.Fatalf("state before configuring = %s", st.State)
	}
	if set, err := a.syncer.Settings(ctx); err != nil || set != nil {
		t.Fatalf("settings before configuring = %v, %v", set, err)
	}
	wantCode(t, a.syncer.SetAskOnClose(ctx, false), ErrNotConfigured)

	if err := a.syncer.Configure(ctx, folder); err != nil {
		t.Fatal(err)
	}
	set, err := a.syncer.Settings(ctx)
	if err != nil || set == nil || !set.AskOnClose || set.Folder != folder {
		t.Fatalf("settings = %+v, %v", set, err)
	}
	if err := a.syncer.SetAskOnClose(ctx, false); err != nil {
		t.Fatal(err)
	}
	if set, _ := a.syncer.Settings(ctx); set.AskOnClose {
		t.Error("askOnClose not saved")
	}

	// Reconfiguring the same folder keeps the sync history; another folder starts clean.
	a.markSynced([]byte("x"))
	if err := a.syncer.Configure(ctx, folder); err != nil {
		t.Fatal(err)
	}
	st, _ := a.session.Manager().SyncOf(ctx, a.ledger.ID)
	if st.SyncedRemoteHash == "" || st.AskOnClose {
		t.Errorf("same folder lost its state: %+v", st)
	}
	if err := a.syncer.Configure(ctx, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	st, _ = a.session.Manager().SyncOf(ctx, a.ledger.ID)
	if st.SyncedRemoteHash != "" || st.SyncedChangeCounter != 0 {
		t.Errorf("new folder kept the old history: %+v", st)
	}

	// Disable removes the block and never touches the folder's files.
	keep := filepath.Join(folder, FileName(a.ledger.ID))
	writeFile(t, keep, []byte("cipher"))
	if err := a.syncer.Configure(ctx, folder); err != nil {
		t.Fatal(err)
	}
	if err := a.syncer.Disable(ctx); err != nil {
		t.Fatal(err)
	}
	if st, _ := a.session.Manager().SyncOf(ctx, a.ledger.ID); st != nil {
		t.Errorf("sync block after Disable: %+v", st)
	}
	if _, err := os.Stat(keep); err != nil {
		t.Errorf("Disable touched the folder file: %v", err)
	}
	if got := a.status().State; got != StateOff {
		t.Errorf("state after Disable = %s", got)
	}
}

func TestSyncBlockRoundTripsAndRegistryWithoutItLoads(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	m := ledgers.NewManager(dir)
	e, err := m.Create(ctx, "Ana")
	if err != nil {
		t.Fatal(err)
	}
	if st, err := m.SyncOf(ctx, e.ID); err != nil || st != nil {
		t.Fatalf("registry without a block: %v, %v", st, err)
	}
	want := &ledgers.SyncState{Folder: "/x", AskOnClose: true, SyncedRemoteHash: "ab", SyncedChangeCounter: 7,
		LastSyncAt: time.Date(2026, 10, 24, 1, 2, 3, 0, time.UTC)}
	if err := m.SetSync(ctx, e.ID, want); err != nil {
		t.Fatal(err)
	}
	got, err := ledgers.NewManager(dir).SyncOf(ctx, e.ID) // a fresh manager reads it from disk
	if err != nil || got == nil || *got != *want {
		t.Fatalf("round trip = %+v, %v", got, err)
	}
	// Renaming (which rewrites the registry) keeps the block.
	if _, err := ledgers.NewSession(m).Rename(ctx, e.ID, "Bia"); err != nil {
		t.Fatal(err)
	}
	if got, _ := m.SyncOf(ctx, e.ID); got == nil || got.Folder != "/x" {
		t.Errorf("block lost on rename: %+v", got)
	}
	if err := m.SetSync(ctx, "nope", want); !errors.Is(err, ledgers.ErrNotFound) {
		t.Errorf("unknown ledger: %v", err)
	}
}

func TestValidateFolder(t *testing.T) {
	ctx := context.Background()
	a := newMachine(t)
	a.openLedger("Ana")
	// A second ledger on the same machine that already syncs to its own folder.
	b, err := a.session.Manager().Create(ctx, "Bia")
	if err != nil {
		t.Fatal(err)
	}
	bParent := t.TempDir() // holds only Bia's folder, so containing it is not containing the data folder
	bFolder := filepath.Join(bParent, "bia")
	if err := os.MkdirAll(bFolder, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := a.session.Manager().SetSync(ctx, b.ID, &ledgers.SyncState{Folder: bFolder}); err != nil {
		t.Fatal(err)
	}

	file := filepath.Join(t.TempDir(), "afile")
	writeFile(t, file, []byte("x"))
	otherFolder := t.TempDir()
	writeFile(t, filepath.Join(otherFolder, otherUUID+FileExt), []byte("x"))
	severalFolder := t.TempDir()
	writeFile(t, filepath.Join(severalFolder, otherUUID+FileExt), []byte("x"))
	writeFile(t, filepath.Join(severalFolder, "66666666-2222-3333-4444-555555555555"+FileExt), []byte("x"))
	ownFolder := t.TempDir()
	writeFile(t, filepath.Join(ownFolder, FileName(a.ledger.ID)), []byte("x"))
	noiseFolder := t.TempDir() // conflicted copies, notes and partial uploads are ignored
	for _, n := range []string{"notes.txt", FileName(a.ledger.ID) + ".partial", a.ledger.ID + " (conflicted copy).fpl.age",
		otherUUID + ".fpl (1).age"} {
		writeFile(t, filepath.Join(noiseFolder, n), []byte("x"))
	}
	insideData := filepath.Join(a.dataDir, "sync")
	if err := os.MkdirAll(insideData, 0o700); err != nil {
		t.Fatal(err)
	}
	nestedInB := filepath.Join(bFolder, "sub")
	if err := os.MkdirAll(nestedInB, 0o700); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name   string
		folder string
		want   *errs.Error // nil: accepted
	}{
		{"valid", t.TempDir(), nil},
		{"holds this ledger's file", ownFolder, nil},
		{"ignored files", noiseFolder, nil},
		{"empty", "", ErrFolderUnavailable},
		{"missing", filepath.Join(t.TempDir(), "nope"), ErrFolderUnavailable},
		{"a file", file, ErrFolderUnavailable},
		{"the data folder", a.dataDir, ErrFolderInsideData},
		{"inside the data folder", insideData, ErrFolderInsideData},
		{"containing the data folder", filepath.Dir(a.dataDir), ErrFolderInsideData},
		{"another ledger's folder", bFolder, ErrFolderUsedByLedger},
		{"inside another ledger's folder", nestedInB, ErrFolderUsedByLedger},
		{"containing another ledger's folder", bParent, ErrFolderUsedByLedger},
		{"another ledger's file", otherFolder, ErrFolderOtherLedger},
		{"several ledgers' files", severalFolder, ErrFolderSeveralLedger},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := a.syncer.ValidateFolder(ctx, a.ledger.ID, tc.folder)
			if tc.want == nil {
				if err != nil || got == "" {
					t.Fatalf("got %q, %v; want accepted", got, err)
				}
				return
			}
			wantCode(t, err, tc.want)
		})
	}

	// The message names the other ledger.
	_, err = a.syncer.ValidateFolder(ctx, a.ledger.ID, bFolder)
	if e, ok := errs.As(err); !ok || e.Params["ledger_name"] != "Bia" {
		t.Errorf("params = %v", err)
	}
	// The ledger's own current folder is fine when it is reconfigured.
	if err := a.syncer.Configure(ctx, ownFolder); err != nil {
		t.Fatal(err)
	}
	if _, err := a.syncer.ValidateFolder(ctx, a.ledger.ID, ownFolder); err != nil {
		t.Errorf("own folder rejected: %v", err)
	}
	// A refused folder leaves no probe file behind.
	left, _ := os.ReadDir(ownFolder)
	for _, f := range left {
		if f.Name() != FileName(a.ledger.ID) {
			t.Errorf("leftover %s", f.Name())
		}
	}
}

func TestValidateFolderNotWritable(t *testing.T) {
	if os.Getenv("OS") == "Windows_NT" {
		t.Skip("directory permission bits are not enforced on Windows")
	}
	a := newMachine(t)
	a.openLedger("Ana")
	ro := t.TempDir()
	if err := os.Chmod(ro, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(ro, 0o700) })
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	_, err := a.syncer.ValidateFolder(context.Background(), a.ledger.ID, ro)
	wantCode(t, err, ErrFolderNotWritable)
}

func TestStatusStates(t *testing.T) {
	ctx := context.Background()
	remoteV1 := []byte("ciphertext v1")
	remoteV2 := []byte("ciphertext v2 from the other computer")

	tests := []struct {
		name      string
		setup     func(m *machine, folder string)
		want      State
		wantLocal int64
	}{
		{"never sent, empty folder", func(m *machine, f string) {}, StateNotSent, 0},
		{"never synced, this ledger's file in the folder", func(m *machine, f string) {
			writeFile(t, filepath.Join(f, FileName(m.ledger.ID)), remoteV1)
		}, StateBothChanged, 0},
		{"in sync", func(m *machine, f string) {
			writeFile(t, filepath.Join(f, FileName(m.ledger.ID)), remoteV1)
			m.markSynced(remoteV1)
		}, StateInSync, 0},
		{"local changes", func(m *machine, f string) {
			writeFile(t, filepath.Join(f, FileName(m.ledger.ID)), remoteV1)
			m.markSynced(remoteV1)
			m.write()
			m.write()
		}, StateLocalChanges, 2},
		{"remote changed", func(m *machine, f string) {
			writeFile(t, filepath.Join(f, FileName(m.ledger.ID)), remoteV1)
			m.markSynced(remoteV1)
			writeFile(t, filepath.Join(f, FileName(m.ledger.ID)), remoteV2)
		}, StateRemoteChanged, 0},
		{"both changed", func(m *machine, f string) {
			writeFile(t, filepath.Join(f, FileName(m.ledger.ID)), remoteV1)
			m.markSynced(remoteV1)
			m.write()
			writeFile(t, filepath.Join(f, FileName(m.ledger.ID)), remoteV2)
		}, StateBothChanged, 1},
		{"folder file removed after a sync", func(m *machine, f string) {
			writeFile(t, filepath.Join(f, FileName(m.ledger.ID)), remoteV1)
			m.markSynced(remoteV1)
			os.Remove(filepath.Join(f, FileName(m.ledger.ID)))
		}, StateRemoteMissing, 0},
		{"another ledger's file", func(m *machine, f string) {
			writeFile(t, filepath.Join(f, otherUUID+FileExt), remoteV1)
		}, StateFolderOtherLedger, 0},
		{"folder gone", func(m *machine, f string) {
			os.RemoveAll(f)
		}, StateFolderUnavail, 0},
		{"a conflicted copy next to the file is ignored", func(m *machine, f string) {
			writeFile(t, filepath.Join(f, FileName(m.ledger.ID)), remoteV1)
			m.markSynced(remoteV1)
			writeFile(t, filepath.Join(f, m.ledger.ID+" (conflicted copy).fpl.age"), remoteV2)
			writeFile(t, filepath.Join(f, FileName(m.ledger.ID)+".abc.partial"), remoteV2)
		}, StateInSync, 0},
		{"a changed modified time with the same bytes is still in sync", func(m *machine, f string) {
			p := filepath.Join(f, FileName(m.ledger.ID))
			writeFile(t, p, remoteV1)
			m.markSynced(remoteV1)
			later := time.Now().Add(48 * time.Hour)
			if err := os.Chtimes(p, later, later); err != nil {
				t.Fatal(err)
			}
		}, StateInSync, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m := newMachine(t)
			m.openLedger("Ana")
			folder := t.TempDir()
			if err := m.syncer.Configure(ctx, folder); err != nil {
				t.Fatal(err)
			}
			tc.setup(m, folder)
			st := m.status()
			if st.State != tc.want {
				t.Fatalf("state = %s, want %s", st.State, tc.want)
			}
			if st.LocalChanges != tc.wantLocal {
				t.Errorf("local changes = %d, want %d", st.LocalChanges, tc.wantLocal)
			}
			if st.Folder != folder || !st.AskOnClose {
				t.Errorf("status = %+v", st)
			}
		})
	}
}

func TestStatusReportsTimesAndNeedsNoPassphrase(t *testing.T) {
	ctx := context.Background()
	m := newMachine(t)
	m.openLedger("Ana")
	folder := t.TempDir()
	if err := m.syncer.Configure(ctx, folder); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(folder, FileName(m.ledger.ID))
	writeFile(t, p, []byte("not even age data"))
	when := time.Date(2026, 10, 20, 8, 30, 0, 0, time.UTC)
	if err := os.Chtimes(p, when, when); err != nil {
		t.Fatal(err)
	}
	m.markSynced([]byte("not even age data"))
	st := m.status()
	if !st.RemoteModifiedAt.Equal(when) {
		t.Errorf("RemoteModifiedAt = %v, want %v", st.RemoteModifiedAt, when)
	}
	if st.LastSyncAt.IsZero() {
		t.Error("LastSyncAt not reported")
	}
}

func TestTwoMachinesHaveIndependentState(t *testing.T) {
	ctx := context.Background()
	folderA, folderB := t.TempDir(), t.TempDir() // each machine's own view of the cloud folder
	a, b := newMachine(t), newMachine(t)
	a.openLedger("Ana")
	b.openLedger("Ana")
	if err := a.syncer.Configure(ctx, folderA); err != nil {
		t.Fatal(err)
	}
	if err := b.syncer.Configure(ctx, folderB); err != nil {
		t.Fatal(err)
	}
	// A "sent": its file reaches B's view of the folder, but B's own ledger is another one.
	content := []byte("ciphertext from A")
	writeFile(t, filepath.Join(folderA, FileName(a.ledger.ID)), content)
	a.markSynced(content)
	if got := a.status().State; got != StateInSync {
		t.Errorf("A = %s", got)
	}
	if got := b.status().State; got != StateNotSent {
		t.Errorf("B = %s", got)
	}
	// The cloud delivers A's file to B's view; B has never synced it.
	writeFile(t, filepath.Join(folderB, FileName(b.ledger.ID)), content)
	if got := b.status().State; got != StateBothChanged {
		t.Errorf("B after delivery = %s", got)
	}
}

func TestStatusWithoutALedgerOpen(t *testing.T) {
	s := ledgers.NewSession(ledgers.NewManager(t.TempDir()))
	_, err := New(s).Status(context.Background())
	if !errors.Is(err, ledgers.ErrNoLedgerOpen) {
		t.Errorf("err = %v", err)
	}
}

// memVault is a machine's password vault in memory.
type memVault struct {
	entries     map[string]string
	unavailable bool
}

func newMemVault() *memVault { return &memVault{entries: map[string]string{}} }

func (v *memVault) Remember(id, pass string) error {
	if v.unavailable {
		return config.ErrKeyringUnavailable
	}
	v.entries[id] = pass
	return nil
}

func (v *memVault) Recall(id string) (string, bool, error) {
	if v.unavailable {
		return "", false, config.ErrKeyringUnavailable
	}
	p, ok := v.entries[id]
	return p, ok, nil
}

func (v *memVault) Forget(id string) error {
	if v.unavailable {
		return config.ErrKeyringUnavailable
	}
	delete(v.entries, id)
	return nil
}

func (v *memVault) Available() bool { return !v.unavailable }
