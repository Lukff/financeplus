package sync

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"filippo.io/age"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/db"
	"financeplus/internal/errs"
	"financeplus/internal/ledgers"
)

const pass = "correct horse battery"

var errBoom = errors.New("fault injected")

// ---------- helpers: a second machine, the "cloud", and the invariants ----------

// cloneTo gives machine b the same ledger as a (what a receive will do): b has the ledger file and
// opens it, with its own registry and no sync state yet.
func (m *machine) cloneTo(b *machine) {
	m.t.Helper()
	ctx := context.Background()
	conn, err := m.session.DB()
	if err != nil {
		m.t.Fatal(err)
	}
	dest := filepath.Join(b.dataDir, "ledgers", m.ledger.ID+".db")
	if err := db.Backup(ctx, conn, dest); err != nil {
		m.t.Fatal(err)
	}
	entries, err := b.session.Manager().List(ctx) // no registry yet: it is rebuilt by scanning
	if err != nil || len(entries) != 1 {
		m.t.Fatalf("clone list = %v, %v", entries, err)
	}
	if _, err := b.session.Open(ctx, m.ledger.ID, ""); err != nil {
		m.t.Fatal(err)
	}
	b.ledger = entries[0]
}

// markReceived records that this machine holds exactly what the folder file holds, as a completed
// receive will (the receive itself is a later story).
func (m *machine) markReceived(folder string) {
	m.t.Helper()
	b, err := os.ReadFile(filepath.Join(folder, FileName(m.ledger.ID)))
	if err != nil {
		m.t.Fatal(err)
	}
	m.markSynced(b)
}

func (m *machine) send(passphrase string) (Outcome, error) {
	return m.syncer.Send(context.Background(), passphrase, false, false)
}

func (m *machine) mustSend(passphrase string) {
	m.t.Helper()
	if out, err := m.send(passphrase); err != nil || out != OutcomeSent {
		m.t.Fatalf("send = %q, %v", out, err)
	}
}

// rename is a bookkeeping write that also changes something visible in the copy.
func (m *machine) rename(name string) {
	m.t.Helper()
	if _, err := m.session.Rename(context.Background(), m.ledger.ID, name); err != nil {
		m.t.Fatal(err)
	}
}

func (m *machine) syncState() ledgers.SyncState {
	m.t.Helper()
	st, err := m.session.Manager().SyncOf(context.Background(), m.ledger.ID)
	if err != nil || st == nil {
		m.t.Fatalf("sync state = %v, %v", st, err)
	}
	return *st
}

// setup makes a machine with an open ledger and a configured, empty folder.
func setup(t *testing.T) (*machine, string) {
	t.Helper()
	m := newMachine(t)
	m.openLedger("Ana")
	folder := t.TempDir()
	if err := m.syncer.Configure(context.Background(), folder); err != nil {
		t.Fatal(err)
	}
	return m, folder
}

// copyFile is the cloud delivering a file from one machine's view of the folder to another's.
func copyFile(t *testing.T, fromFolder, toFolder, name string) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(fromFolder, name))
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(toFolder, name), b)
}

// decryptFolderFile opens the folder file with the passphrase into a plain ledger file outside the
// machines' folders and returns its path.
func decryptFolderFile(t *testing.T, folder, ledgerID, passphrase string) string {
	t.Helper()
	f, err := os.Open(filepath.Join(folder, FileName(ledgerID)))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	id, err := age.NewScryptIdentity(passphrase)
	if err != nil {
		t.Fatal(err)
	}
	r, err := age.Decrypt(f, id)
	if err != nil {
		t.Fatalf("decrypt: %v", err)
	}
	out := filepath.Join(t.TempDir(), "plain.db")
	w, err := os.Create(out)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(w, r); err != nil {
		t.Fatalf("decrypt payload: %v", err)
	}
	w.Close()
	return out
}

func metaOf(t *testing.T, path, key string) string {
	t.Helper()
	v, ok, err := db.ReadMetaReadOnly(context.Background(), path, key)
	if err != nil || !ok {
		t.Fatalf("meta %s of %s: %v %v", key, path, ok, err)
	}
	return v
}

// assertSound is the ending of every test that writes: the integrity check on the machine, no
// SQLite header in any folder view, nothing left in the machine's tmp folder, and no leftover
// .partial of this run in the folders.
func assertSound(t *testing.T, machines []*machine, folders ...string) {
	t.Helper()
	ctx := context.Background()
	for _, m := range machines {
		conn, err := m.session.DB()
		if err != nil {
			t.Fatal(err)
		}
		issues, err := bookkeeping.CheckIntegrity(ctx, conn)
		if err != nil || len(issues) > 0 {
			t.Errorf("integrity of %s: %v %v", m.dataDir, issues, err)
		}
		if left, _ := os.ReadDir(m.session.Manager().TmpDir()); len(left) > 0 {
			t.Errorf("tmp folder not empty: %d file(s)", len(left))
		}
	}
	for _, folder := range folders {
		files, _ := os.ReadDir(folder)
		for _, f := range files {
			b, err := os.ReadFile(filepath.Join(folder, f.Name()))
			if err != nil {
				continue
			}
			if bytes.HasPrefix(b, []byte("SQLite format 3\x00")) {
				t.Errorf("plaintext ledger in the sync folder: %s", f.Name())
			}
		}
	}
}

func folderNames(t *testing.T, folder string) []string {
	t.Helper()
	files, err := os.ReadDir(folder)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, f := range files {
		out = append(out, f.Name())
	}
	return out
}

// ---------- tests ----------

func TestFirstSendWritesOneEncryptedFileAndRecordsTheState(t *testing.T) {
	m, folder := setup(t)
	m.rename("Ana Souza")
	before := m.counter()
	if got := m.status().State; got != StateNotSent {
		t.Fatalf("state before = %s", got)
	}
	m.mustSend(pass)

	if names := folderNames(t, folder); len(names) != 1 || names[0] != FileName(m.ledger.ID) {
		t.Fatalf("folder = %v", names)
	}
	plain := decryptFolderFile(t, folder, m.ledger.ID, pass)
	if got := metaOf(t, plain, db.MetaDisplayName); got != "Ana Souza" {
		t.Errorf("name in the copy = %q", got)
	}
	if got := metaOf(t, plain, db.MetaChangeCounter); got != "1" || before != 1 {
		t.Errorf("counter in the copy = %s (live %d)", got, before)
	}
	st := m.status()
	if st.State != StateInSync || st.LocalChanges != 0 || st.LastSyncAt.IsZero() {
		t.Errorf("status after = %+v", st)
	}
	if h, _, _ := hashFile(filepath.Join(folder, FileName(m.ledger.ID))); m.syncState().SyncedRemoteHash != h {
		t.Error("stored hash is not the hash of the file written")
	}
	assertSound(t, []*machine{m}, folder)
}

func TestSecondSendAfterAChange(t *testing.T) {
	m, folder := setup(t)
	m.mustSend(pass)
	first, _ := os.ReadFile(filepath.Join(folder, FileName(m.ledger.ID)))

	m.rename("Ana Maria")
	if got := m.status(); got.State != StateLocalChanges || got.LocalChanges != 1 {
		t.Fatalf("status = %+v", got)
	}
	m.mustSend(pass)
	second, _ := os.ReadFile(filepath.Join(folder, FileName(m.ledger.ID)))
	if bytes.Equal(first, second) {
		t.Error("the folder file did not change")
	}
	plain := decryptFolderFile(t, folder, m.ledger.ID, pass)
	if metaOf(t, plain, db.MetaDisplayName) != "Ana Maria" || metaOf(t, plain, db.MetaChangeCounter) != "1" {
		t.Error("the new copy does not hold the change")
	}
	if got := m.status().State; got != StateInSync {
		t.Errorf("state = %s", got)
	}
	assertSound(t, []*machine{m}, folder)
}

func TestSendWithNothingChangedWritesNothing(t *testing.T) {
	m, folder := setup(t)
	m.mustSend(pass)
	p := filepath.Join(folder, FileName(m.ledger.ID))
	before, _ := os.ReadFile(p)
	info, _ := os.Stat(p)

	out, err := m.send(pass)
	if err != nil || out != OutcomeInSync {
		t.Fatalf("send = %q, %v", out, err)
	}
	after, _ := os.ReadFile(p)
	info2, _ := os.Stat(p)
	if !bytes.Equal(before, after) || !info.ModTime().Equal(info2.ModTime()) {
		t.Error("the folder file was touched")
	}
	if len(folderNames(t, folder)) != 1 {
		t.Errorf("folder = %v", folderNames(t, folder))
	}
	assertSound(t, []*machine{m}, folder)
}

func TestSendRefusedWhenTheOtherMachineSentAfterThisOnesLastSync(t *testing.T) {
	a, folderA := setup(t)
	a.mustSend(pass)

	b := newMachine(t)
	a.cloneTo(b)
	folderB := t.TempDir()
	if err := b.syncer.Configure(context.Background(), folderB); err != nil {
		t.Fatal(err)
	}
	copyFile(t, folderA, folderB, FileName(a.ledger.ID))
	b.markReceived(folderB)
	b.rename("Ana (B)")
	b.mustSend(pass)
	copyFile(t, folderB, folderA, FileName(a.ledger.ID)) // the cloud delivers B's file to A

	delivered, _ := os.ReadFile(filepath.Join(folderA, FileName(a.ledger.ID)))
	if got := a.status().State; got != StateRemoteChanged {
		t.Fatalf("A = %s", got)
	}
	_, err := a.send(pass)
	wantCode(t, err, ErrRemoteChanged)

	a.rename("Ana (A)") // now both changed
	_, err = a.send(pass)
	wantCode(t, err, ErrBothChanged)

	now, _ := os.ReadFile(filepath.Join(folderA, FileName(a.ledger.ID)))
	if !bytes.Equal(now, delivered) || len(folderNames(t, folderA)) != 1 {
		t.Errorf("a refused send wrote something: %v", folderNames(t, folderA))
	}
	assertSound(t, []*machine{a, b}, folderA, folderB)
}

func TestFolderFileChangedBetweenTheCheckAndTheRename(t *testing.T) {
	m, folder := setup(t)
	m.mustSend(pass)
	m.rename("Ana 2")
	stateBefore := m.syncState()
	target := filepath.Join(folder, FileName(m.ledger.ID))
	other := []byte("the other computer's file arrived")
	m.syncer.hooks.beforeRename = func() { writeFile(t, target, other) }

	_, err := m.send(pass)
	wantCode(t, err, ErrRemoteChanged)
	got, _ := os.ReadFile(target)
	if !bytes.Equal(got, other) {
		t.Error("the folder does not hold the other machine's file")
	}
	if names := folderNames(t, folder); len(names) != 1 {
		t.Errorf("leftovers: %v", names)
	}
	if m.syncState() != stateBefore {
		t.Error("the stored state changed")
	}
	assertSound(t, []*machine{m}, folder)
}

func TestInterruptedSendLeavesThePreviousFileIntact(t *testing.T) {
	a, folderA := setup(t)
	a.mustSend(pass)
	target := filepath.Join(folderA, FileName(a.ledger.ID))
	previous, _ := os.ReadFile(target)
	a.rename("Ana 2")
	stateBefore := a.syncState()

	a.syncer.hooks.afterPartial = func() error { return errBoom } // the app dies before the rename
	_, err := a.send(pass)
	if !errors.Is(err, errBoom) {
		t.Fatalf("err = %v", err)
	}
	a.syncer.hooks.afterPartial = nil
	if got, _ := os.ReadFile(target); !bytes.Equal(got, previous) {
		t.Error("the previous folder file changed")
	}
	if names := folderNames(t, folderA); len(names) != 1 {
		t.Errorf("a .partial was left: %v", names)
	}
	if a.syncState() != stateBefore {
		t.Error("the stored state changed")
	}

	// The other machine still receives the previous version.
	plain := decryptFolderFile(t, folderA, a.ledger.ID, pass)
	if metaOf(t, plain, db.MetaDisplayName) != "Ana" {
		t.Error("the previous copy does not open")
	}
	assertSound(t, []*machine{a}, folderA)
}

func TestLeftoverPartialsAreCleanedOnlyWhenOld(t *testing.T) {
	m, folder := setup(t)
	name := FileName(m.ledger.ID)
	old := filepath.Join(folder, name+".aaaaaaaaaaaa.partial")
	young := filepath.Join(folder, name+".bbbbbbbbbbbb.partial")
	unrelated := filepath.Join(folder, "notes.partial")
	for _, p := range []string{old, young, unrelated} {
		writeFile(t, p, []byte("half a file"))
	}
	longAgo := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(old, longAgo, longAgo); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(unrelated, longAgo, longAgo); err != nil {
		t.Fatal(err)
	}
	m.mustSend(pass)
	exists := func(p string) bool { _, err := os.Stat(p); return err == nil }
	if exists(old) {
		t.Error("the old .partial was kept")
	}
	if !exists(young) || !exists(unrelated) {
		t.Error("a young or unrelated file was removed")
	}
	if !exists(filepath.Join(folder, name)) {
		t.Error("the send did not complete")
	}
	assertSound(t, []*machine{m}, folder)
}

func TestFolderRemovedMidSend(t *testing.T) {
	m, folder := setup(t)
	stateBefore := m.syncState()
	m.syncer.hooks.beforeRename = func() { os.RemoveAll(folder) }
	_, err := m.send(pass)
	wantCode(t, err, ErrFolderUnavailable)
	if m.syncState() != stateBefore {
		t.Error("the stored state changed")
	}
	assertSound(t, []*machine{m})
}

func TestWrongPassphraseOnALaterSendWritesNothing(t *testing.T) {
	m, folder := setup(t)
	m.mustSend(pass)
	m.rename("Ana 2")
	target := filepath.Join(folder, FileName(m.ledger.ID))
	before, _ := os.ReadFile(target)

	_, err := m.send("another passphrase")
	wantCode(t, err, ErrPassphraseWrong)
	if after, _ := os.ReadFile(target); !bytes.Equal(before, after) || len(folderNames(t, folder)) != 1 {
		t.Error("something was written")
	}
	if got := m.status().State; got != StateLocalChanges {
		t.Errorf("state = %s", got)
	}
	m.mustSend(pass) // the right one still works
	assertSound(t, []*machine{m}, folder)
}

func TestAWriteAfterTheSnapshotLeavesLocalChanges(t *testing.T) {
	m, folder := setup(t)
	m.syncer.hooks.beforeRename = func() { m.write() } // lands after the snapshot was taken
	m.mustSend(pass)
	m.syncer.hooks.beforeRename = nil
	st := m.status()
	if st.State != StateLocalChanges || st.LocalChanges != 1 {
		t.Errorf("status = %+v", st)
	}
	if got := m.syncState().SyncedChangeCounter; got != 0 {
		t.Errorf("stored counter = %d, want the snapshot's 0", got)
	}
	assertSound(t, []*machine{m}, folder)
}

func TestMissingFolderFileIsRecreatedOnlyWithConfirmation(t *testing.T) {
	m, folder := setup(t)
	m.mustSend(pass)
	target := filepath.Join(folder, FileName(m.ledger.ID))
	if err := os.Remove(target); err != nil {
		t.Fatal(err)
	}
	if got := m.status().State; got != StateRemoteMissing {
		t.Fatalf("state = %s", got)
	}
	_, err := m.send(pass)
	wantCode(t, err, ErrRemoteMissing)
	if len(folderNames(t, folder)) != 0 {
		t.Error("a refused send wrote something")
	}
	// Confirmed, and the passphrase is checked as for a first send.
	_, err = m.syncer.Send(context.Background(), "short", true, false)
	wantCode(t, err, ErrPassphraseTooShort)
	if out, err := m.syncer.Send(context.Background(), "a new passphrase", true, false); err != nil || out != OutcomeSent {
		t.Fatalf("send = %q, %v", out, err)
	}
	decryptFolderFile(t, folder, m.ledger.ID, "a new passphrase")
	assertSound(t, []*machine{m}, folder)
}

func TestRefusalsBeforeAnythingIsWritten(t *testing.T) {
	ctx := context.Background()
	// Not configured.
	n := newMachine(t)
	n.openLedger("Ana")
	_, err := n.send(pass)
	wantCode(t, err, ErrNotConfigured)

	// Passphrase limits on a first send.
	m, folder := setup(t)
	_, err = m.send("1234567")
	wantCode(t, err, ErrPassphraseTooShort)
	e, _ := errs.As(err)
	if e.Params["min"] != MinPassphrase || e.Params["max"] != MaxPassphrase {
		t.Errorf("params = %v", e.Params)
	}
	_, err = m.send(strings.Repeat("a", MaxPassphrase+1))
	wantCode(t, err, ErrPassphraseTooLong)
	if _, err := m.send(strings.Repeat("ã", MaxPassphrase)); err != nil { // counted in characters
		t.Fatalf("256 characters: %v", err)
	}

	// The folder holds this ledger's file that this machine never synced: both changed.
	b := newMachine(t)
	b.openLedger("Bia")
	folderB := t.TempDir()
	writeFile(t, filepath.Join(folderB, FileName(b.ledger.ID)), []byte("x"))
	if err := b.syncer.Configure(ctx, folderB); err != nil {
		t.Fatal(err)
	}
	_, err = b.send(pass)
	wantCode(t, err, ErrBothChanged)

	// Another ledger's file, and a folder that vanished.
	c, folderC := setup(t)
	writeFile(t, filepath.Join(folderC, otherUUID+FileExt), []byte("x"))
	_, err = c.send(pass)
	wantCode(t, err, ErrFolderOtherLedger)
	os.RemoveAll(folderC)
	_, err = c.send(pass)
	wantCode(t, err, ErrFolderUnavailable)
	assertSound(t, []*machine{m, b, c}, folder, folderB)
}

func TestThePassphraseIsNeverLoggedOrStored(t *testing.T) {
	var logs bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(old) })

	secret := "tr0ub4dor&3-secret"
	m, folder := setup(t)
	m.mustSend(secret)
	m.rename("Ana 2")
	m.mustSend(secret)
	m.rename("Ana 3")
	_, err := m.send("wrong-" + secret)
	wantCode(t, err, ErrPassphraseWrong)
	if e, ok := errs.As(err); ok {
		for _, v := range e.Params {
			if s, _ := v.(string); strings.Contains(s, "secret") {
				t.Error("passphrase in the error params")
			}
		}
	}

	if strings.Contains(logs.String(), "secret") {
		t.Errorf("passphrase in the log: %s", logs.String())
	}
	registry, _ := os.ReadFile(filepath.Join(m.dataDir, "ledgers.json"))
	if bytes.Contains(registry, []byte("secret")) {
		t.Error("passphrase in ledgers.json")
	}
	files, _ := os.ReadDir(folder)
	for _, f := range files {
		b, _ := os.ReadFile(filepath.Join(folder, f.Name()))
		if bytes.Contains(b, []byte("secret")) {
			t.Error("passphrase in the sync folder")
		}
	}
	assertSound(t, []*machine{m}, folder)
}

func TestCleanTmpRemovesLeftoversOfACrash(t *testing.T) {
	m, _ := setup(t)
	tmp := m.session.Manager().TmpDir()
	if err := os.MkdirAll(tmp, 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(tmp, "snapshot-dead.db"), []byte("SQLite format 3\x00"))
	if err := m.session.Manager().CleanTmp(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(tmp); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("tmp still there: %v", err)
	}
	if err := m.session.Manager().CleanTmp(); err != nil { // nothing to clean is fine
		t.Fatal(err)
	}
}

func removeAll(t *testing.T, path string) {
	t.Helper()
	if err := os.RemoveAll(path); err != nil {
		t.Fatal(err)
	}
}
