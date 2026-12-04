package sync

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"filippo.io/age"

	"financeplus/internal/db"
	"financeplus/internal/db/dbtest"
	"financeplus/internal/errs"
	"financeplus/internal/ledgers"
)

// pair builds the usual starting point: A has sent v1, B holds the same ledger and has received v1.
func pair(t *testing.T) (a, b *machine, folderA, folderB string) {
	t.Helper()
	a, folderA = setup(t)
	a.mustSend(pass)
	b = newMachine(t)
	a.cloneTo(b)
	folderB = t.TempDir()
	if err := b.syncer.Configure(context.Background(), folderB); err != nil {
		t.Fatal(err)
	}
	deliver(t, folderA, folderB, a)
	b.markReceived(folderB)
	if got := b.status().State; got != StateInSync {
		t.Fatalf("B before = %s", got)
	}
	return
}

// deliver is the cloud copying A's current folder file into B's view.
func deliver(t *testing.T, from, to string, owner *machine) {
	t.Helper()
	copyFile(t, from, to, FileName(owner.ledger.ID))
}

func (m *machine) receive(passphrase string) (ReceiveResult, error) {
	return m.syncer.Receive(context.Background(), passphrase, false)
}

func (m *machine) mustReceive(passphrase string) ReceiveResult {
	m.t.Helper()
	res, err := m.receive(passphrase)
	if err != nil || res.Outcome != OutcomeReceived {
		m.t.Fatalf("receive = %+v, %v", res, err)
	}
	return res
}

func (m *machine) displayName() string {
	m.t.Helper()
	conn, err := m.session.DB()
	if err != nil {
		m.t.Fatal(err)
	}
	v, err := db.GetMeta(context.Background(), conn, db.MetaDisplayName)
	if err != nil {
		m.t.Fatal(err)
	}
	return v
}

func (m *machine) backups(kind string) []string {
	m.t.Helper()
	files, _ := filepath.Glob(filepath.Join(m.dataDir, "backups", m.ledger.ID, "*-"+kind+".*"))
	return files
}

func count(t *testing.T, m *machine, table string) int {
	t.Helper()
	conn, err := m.session.DB()
	if err != nil {
		t.Fatal(err)
	}
	var n int
	if err := conn.QueryRow("SELECT COUNT(*) FROM " + table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// aSendsV2 makes A change the ledger, send, and the cloud deliver it to B.
func aSendsV2(t *testing.T, a, b *machine, folderA, folderB string) {
	t.Helper()
	a.rename("Ana v2")
	a.mustSend(pass)
	deliver(t, folderA, folderB, a)
}

func TestReceiveReplacesTheLocalLedger(t *testing.T) {
	a, b, folderA, folderB := pair(t)
	aSendsV2(t, a, b, folderA, folderB)
	if got := b.status().State; got != StateRemoteChanged {
		t.Fatalf("B = %s", got)
	}
	b.mustReceive(pass)
	if b.displayName() != "Ana v2" || b.counter() != a.counter() {
		t.Errorf("B = %q counter %d, A counter %d", b.displayName(), b.counter(), a.counter())
	}
	for _, table := range []string{"accounts", "transactions", "splits", "tags", "payees"} {
		if count(t, a, table) != count(t, b, table) {
			t.Errorf("%s differ", table)
		}
	}
	if len(b.backups(ledgers.SnapshotBeforePull)) != 1 {
		t.Errorf("before-pull backups = %v", b.backups(ledgers.SnapshotBeforePull))
	}
	if st := b.status(); st.State != StateInSync || st.LocalChanges != 0 {
		t.Errorf("B after = %+v", st)
	}
	// The services keep reading through the session: a new write works on the received ledger.
	b.write()
	if got := b.status().State; got != StateLocalChanges {
		t.Errorf("B after a write = %s", got)
	}
	assertSound(t, []*machine{a, b}, folderA, folderB)
}

func TestReceiveWithNothingToReceive(t *testing.T) {
	_, b, _, folderB := pair(t)
	res, err := b.receive(pass)
	if err != nil || res.Outcome != OutcomeInSync {
		t.Fatalf("receive = %+v, %v", res, err)
	}
	if len(b.backups(ledgers.SnapshotBeforePull)) != 0 {
		t.Error("a backup was written for nothing")
	}
	assertSound(t, []*machine{b}, folderB)
}

func TestReceiveRefusals(t *testing.T) {
	t.Run("only local changed", func(t *testing.T) {
		_, b, _, folderB := pair(t)
		b.rename("Ana local")
		_, err := b.receive(pass)
		wantCode(t, err, ErrLocalChanges)
		if b.displayName() != "Ana local" {
			t.Error("local ledger touched")
		}
		assertSound(t, []*machine{b}, folderB)
	})
	t.Run("both changed", func(t *testing.T) {
		a, b, folderA, folderB := pair(t)
		aSendsV2(t, a, b, folderA, folderB)
		b.rename("Ana local")
		_, err := b.receive(pass)
		wantCode(t, err, ErrBothChanged)
		if b.displayName() != "Ana local" || len(b.backups(ledgers.SnapshotBeforePull)) != 0 {
			t.Error("something was touched")
		}
		assertSound(t, []*machine{b}, folderB)
	})
	t.Run("not configured", func(t *testing.T) {
		n := newMachine(t)
		n.openLedger("Ana")
		_, err := n.receive(pass)
		wantCode(t, err, ErrNotConfigured)
	})
	t.Run("never sent", func(t *testing.T) {
		m, folder := setup(t)
		_, err := m.receive(pass)
		wantCode(t, err, ErrRemoteMissing)
		assertSound(t, []*machine{m}, folder)
	})
	t.Run("file gone after a sync", func(t *testing.T) {
		_, b, _, folderB := pair(t)
		os.Remove(filepath.Join(folderB, FileName(b.ledger.ID)))
		_, err := b.receive(pass)
		wantCode(t, err, ErrRemoteMissing)
	})
	t.Run("another ledger's file in the folder", func(t *testing.T) {
		_, b, _, folderB := pair(t)
		writeFile(t, filepath.Join(folderB, otherUUID+FileExt), []byte("x"))
		_, err := b.receive(pass)
		wantCode(t, err, ErrFolderOtherLedger)
	})
	t.Run("folder unreachable", func(t *testing.T) {
		_, b, _, folderB := pair(t)
		os.RemoveAll(folderB)
		_, err := b.receive(pass)
		wantCode(t, err, ErrFolderUnavailable)
		if b.displayName() != "Ana" {
			t.Error("local ledger touched")
		}
	})
}

func TestHalfSyncedFileIsIncompleteAndTheFullOneThenWorks(t *testing.T) {
	a, b, folderA, folderB := pair(t)
	aSendsV2(t, a, b, folderA, folderB)
	target := filepath.Join(folderB, FileName(b.ledger.ID))
	full, _ := os.ReadFile(target)
	stateBefore := b.syncState()

	flipped := bytes.Clone(full)
	flipped[len(flipped)-5] ^= 0xff
	cases := map[string][]byte{
		"zero bytes":         {},
		"cut in the header":  full[:60],
		"header only":        full[:headerLength(t, full)],
		"cut in the payload": full[:len(full)/2],
		"last bytes missing": full[:len(full)-10],
		"one flipped byte":   flipped,
	}
	for name, content := range cases {
		writeFile(t, target, content)
		_, err := b.receive(pass)
		if !errors.Is(err, ErrRemoteIncomplete) {
			t.Errorf("%s: err = %v, want sync_remote_incomplete", name, err)
		}
		if b.syncState() != stateBefore {
			t.Errorf("%s: the stored state changed", name)
		}
		if b.displayName() != "Ana" || len(b.backups(ledgers.SnapshotBeforePull)) != 0 {
			t.Errorf("%s: the local ledger was touched", name)
		}
		assertSound(t, []*machine{b}, folderB)
	}

	writeFile(t, target, full) // the rest of the file arrives
	b.mustReceive(pass)
	if b.displayName() != "Ana v2" {
		t.Error("the full file was not received")
	}
	assertSound(t, []*machine{a, b}, folderA, folderB)
}

// headerLength is the length of the age header (up to and including the line with the MAC), i.e.
// the file with no payload at all.
func headerLength(t *testing.T, enc []byte) int {
	t.Helper()
	i := bytes.Index(enc, []byte("\n--- "))
	if i < 0 {
		t.Fatal("no header MAC line")
	}
	end := bytes.IndexByte(enc[i+1:], '\n')
	return i + 1 + end + 1
}

func TestReceiveWithTheWrongPassphrase(t *testing.T) {
	a, b, folderA, folderB := pair(t)
	aSendsV2(t, a, b, folderA, folderB)
	stateBefore := b.syncState()
	_, err := b.receive("not the passphrase")
	wantCode(t, err, ErrPassphraseWrong)
	_, err = b.receive("") // nothing remembered: the passphrase is required
	wantCode(t, err, ErrPassphraseRequired)
	if b.syncState() != stateBefore || b.displayName() != "Ana" {
		t.Error("state or ledger changed")
	}
	assertSound(t, []*machine{b}, folderB)
}

func TestSchemaNewerThanTheAppIsRefusedBeforeReplacing(t *testing.T) {
	a, b, folderA, folderB := pair(t)
	supported, err := db.SupportedSchemaVersion()
	if err != nil {
		t.Fatal(err)
	}
	conn, _ := a.session.DB()
	if _, err := conn.Exec(`INSERT INTO goose_db_version (version_id, is_applied) VALUES (?, 1)`, supported+1); err != nil {
		t.Fatal(err)
	}
	aSendsV2(t, a, b, folderA, folderB)

	_, err = b.receive(pass)
	wantCode(t, err, ErrSchemaTooNew)
	e, _ := errs.As(err)
	if e.Params["found"] != supported+1 || e.Params["supported"] != supported {
		t.Errorf("params = %v", e.Params)
	}
	if b.displayName() != "Ana" || len(b.backups(ledgers.SnapshotBeforePull)) != 0 {
		t.Error("the local ledger was touched")
	}
	assertSound(t, []*machine{b}, folderB)
}

func TestAnOlderAppNeverReplacesANewerFolderFile(t *testing.T) {
	ctx := context.Background()
	a, b, folderA, folderB := pair(t)
	supported, err := db.SupportedSchemaVersion()
	if err != nil {
		t.Fatal(err)
	}
	conn, _ := a.session.DB()
	if _, err := conn.Exec(`INSERT INTO goose_db_version (version_id, is_applied) VALUES (?, 1)`, supported+1); err != nil {
		t.Fatal(err)
	}
	aSendsV2(t, a, b, folderA, folderB)
	b.rename("Ana on the older app")
	file := filepath.Join(folderB, FileName(b.ledger.ID))
	delivered, _ := os.ReadFile(file)
	choice, err := b.syncer.Choice(ctx)
	if err != nil {
		t.Fatal(err)
	}

	_, err = b.syncer.UseFolder(ctx, pass, choice.RemoteHash, false)
	wantCode(t, err, ErrSchemaTooNew)
	if err := b.session.AdoptPassword(ctx, b.ledger.ID, pass); err != nil {
		t.Fatal(err)
	}
	for _, typed := range []string{pass, ""} { // typed, and taken from the keyring
		_, err = b.syncer.KeepMine(ctx, typed, choice.RemoteHash)
		wantCode(t, err, ErrSchemaTooNew)
	}

	if now, _ := os.ReadFile(file); !bytes.Equal(now, delivered) {
		t.Error("the newer folder file was replaced")
	}
	if b.displayName() != "Ana on the older app" || len(b.backups(ledgers.BackupDiscardedRemote)) != 0 {
		t.Error("the older computer was touched")
	}
	assertSound(t, []*machine{b}, folderB)
}

func TestAnotherLedgersFileUnderThisLedgersNameIsRefused(t *testing.T) {
	a, b, folderA, folderB := pair(t)
	aSendsV2(t, a, b, folderA, folderB)
	c, folderC := setup(t)
	c.mustSend(pass)
	// The cloud delivers C's file under B's ledger file name.
	other, _ := os.ReadFile(filepath.Join(folderC, FileName(c.ledger.ID)))
	writeFile(t, filepath.Join(folderB, FileName(b.ledger.ID)), other)

	_, err := b.receive(pass)
	wantCode(t, err, ErrLedgerMismatch)
	if b.displayName() != "Ana" || len(b.backups(ledgers.SnapshotBeforePull)) != 0 {
		t.Error("the local ledger was touched")
	}
	assertSound(t, []*machine{b, c}, folderB, folderC)
}

func TestAnAgeFileThatIsNotALedgerIsCorrupt(t *testing.T) {
	_, b, _, folderB := pair(t)
	var enc bytes.Buffer
	rec, _ := age.NewScryptRecipient(pass)
	rec.SetWorkFactor(10)
	w, err := age.Encrypt(&enc, rec)
	if err != nil {
		t.Fatal(err)
	}
	w.Write([]byte("this is not a SQLite database, just text"))
	w.Close()
	writeFile(t, filepath.Join(folderB, FileName(b.ledger.ID)), enc.Bytes())

	_, err = b.receive(pass)
	wantCode(t, err, ErrRemoteCorrupt)
	if b.displayName() != "Ana" {
		t.Error("the local ledger was touched")
	}
	assertSound(t, []*machine{b}, folderB)
}

func TestAReceivedLedgerThatFailsTheIntegrityCheckIsCorrupt(t *testing.T) {
	a, b, folderA, folderB := pair(t)
	conn, _ := a.session.DB()
	// A split with no transaction: an orphan row the integrity check reports.
	if _, err := conn.Exec(`PRAGMA foreign_keys = OFF`); err != nil {
		t.Skip("cannot build a broken ledger here:", err)
	}
	defer conn.Exec(`PRAGMA foreign_keys = ON`)
	_, err := conn.Exec(`INSERT INTO splits (transaction_id, account_id, amount) VALUES (999, 1, 100)`)
	if err != nil {
		t.Skip("cannot build a broken ledger here:", err)
	}
	a.rename("Ana broken")
	a.mustSend(pass)
	deliver(t, folderA, folderB, a)
	_, err = b.receive(pass)
	e, ok := errs.As(err)
	if !ok || e.Code != "sync_remote_corrupt" || e.Params["count"] == nil {
		t.Fatalf("err = %v", err)
	}
	if b.displayName() != "Ana" {
		t.Error("the local ledger was touched")
	}
}

func TestFailureAtTheReplaceLeavesTheLocalLedgerUntouched(t *testing.T) {
	a, b, folderA, folderB := pair(t)
	aSendsV2(t, a, b, folderA, folderB)
	stateBefore := b.syncState()
	b.syncer.hooks.beforeReplace = func(src string) {
		_ = os.WriteFile(src, nil, 0o600)
	}
	_, err := b.receive(pass)
	wantCode(t, err, ledgers.ErrReplaceFailed)
	if b.displayName() != "Ana" {
		t.Errorf("the local ledger changed to %q", b.displayName())
	}
	if b.syncState() != stateBefore {
		t.Errorf("the stored state changed")
	}
	if len(b.backups(ledgers.SnapshotBeforePull)) != 1 {
		t.Errorf("the backup is missing")
	}
	assertSound(t, []*machine{b}, folderB)

	b.syncer.hooks.beforeReplace = nil
	b.mustReceive(pass)
	if b.displayName() != "Ana v2" {
		t.Errorf("retry display name = %q, want Ana v2", b.displayName())
	}
	b.write() // the session still works on the received ledger
}

func TestUncheckpointedWalBeforeTheReplaceLeavesOnlyTheReceivedData(t *testing.T) {
	a, b, folderA, folderB := pair(t)
	aSendsV2(t, a, b, folderA, folderB)
	b.write() // uncheckpointed WAL frames on the open DB before UseFolder replaces it
	choice, err := b.syncer.Choice(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.syncer.UseFolder(context.Background(), pass, choice.RemoteHash, false); err != nil {
		t.Fatal(err)
	}
	if b.displayName() != "Ana v2" || b.counter() != a.counter() {
		t.Errorf("B = %q counter %d", b.displayName(), b.counter())
	}
	assertSound(t, []*machine{a, b}, folderA, folderB)
}

func TestAClockTwoDaysBehindChangesNothing(t *testing.T) {
	a, b, folderA, folderB := pair(t)
	aSendsV2(t, a, b, folderA, folderB)
	b.syncer.now = func() time.Time { return time.Now().Add(-48 * time.Hour) }
	old := time.Now().Add(-72 * time.Hour)
	if err := os.Chtimes(filepath.Join(folderB, FileName(b.ledger.ID)), old, old); err != nil {
		t.Fatal(err)
	}
	b.mustReceive(pass)
	if b.displayName() != "Ana v2" {
		t.Error("not received")
	}
	if got := b.status().State; got != StateInSync {
		t.Errorf("state = %s", got)
	}
}

// Whether a computer asks for the password to open is its own setting: turning it off on A changes
// nothing the receive brings to B.
func TestAskingForThePasswordDoesNotTravel(t *testing.T) {
	ctx := context.Background()
	a, b, folderA, folderB := pair(t)
	if _, err := a.session.SetAskPassword(ctx, a.ledger.ID, false, pass); err != nil {
		t.Fatal(err)
	}
	aSendsV2(t, a, b, folderA, folderB)
	b.mustReceive(pass)
	if !b.entry().Locked {
		t.Error("B stopped asking for the password")
	}
	if _, err := b.session.Open(ctx, b.ledger.ID, pass); err != nil {
		t.Errorf("reopen on B = %v", err)
	}
}

func TestReceiveDoesNotLeaveTheLedgerInTheTmpFolder(t *testing.T) {
	a, b, folderA, folderB := pair(t)
	aSendsV2(t, a, b, folderA, folderB)
	b.mustReceive(pass)
	left, _ := os.ReadDir(b.session.Manager().TmpDir())
	for _, f := range left {
		if strings.HasSuffix(f.Name(), ".db") || strings.HasSuffix(f.Name(), ".age") {
			t.Errorf("leftover %s", f.Name())
		}
	}
}

// A file a development build left in the folder is refused for what it is, not as corrupt.
func TestAPreReleaseFileInTheFolderIsNotCalledCorrupt(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "dev.db")
	conn, err := db.Create(ctx, path, "Ana")
	if err != nil {
		t.Fatal(err)
	}
	conn.Close()
	dbtest.MakePreRelease(t, path)
	if _, err := verifyReceived(ctx, path, "any"); !errors.Is(err, db.ErrPreReleaseLedger) {
		t.Errorf("verifyReceived = %v, want ErrPreReleaseLedger", err)
	}
}

func TestAnOlderSchemaInTheFolderIsMigratedOnTheCopy(t *testing.T) {
	ctx := context.Background()
	_, b, _, folderB := pair(t)
	older, err := db.SupportedSchemaVersion()
	if err != nil {
		t.Fatal(err)
	}
	// The file the other computer (an older app) left in the folder.
	oldPath := filepath.Join(t.TempDir(), "old.db")
	conn, err := db.MigrateUpTo(ctx, oldPath, older)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMeta(ctx, conn, db.MetaLedgerID, b.ledger.ID)
	db.SetMeta(ctx, conn, db.MetaDisplayName, "Ana (older app)")
	db.SetMeta(ctx, conn, db.MetaChangeCounter, "7")
	conn.Close()
	plain, _ := os.ReadFile(oldPath)

	var enc bytes.Buffer
	rec, _ := age.NewScryptRecipient(pass)
	rec.SetWorkFactor(10)
	w, err := age.Encrypt(&enc, rec)
	if err != nil {
		t.Fatal(err)
	}
	w.Write(plain)
	w.Close()
	writeFile(t, filepath.Join(folderB, FileName(b.ledger.ID)), enc.Bytes())

	dbtest.NewerApp(t)
	supported, _ := db.SupportedSchemaVersion()
	b.mustReceive(pass)
	if b.displayName() != "Ana (older app)" || b.counter() != 7 {
		t.Errorf("B = %q counter %d", b.displayName(), b.counter())
	}
	live, _ := b.session.DB()
	var version int64
	if err := live.QueryRow(`SELECT MAX(version_id) FROM goose_db_version WHERE is_applied = 1`).Scan(&version); err != nil || version != supported {
		t.Errorf("schema after = %d (%v), want %d", version, err, supported)
	}
	if got := b.status().State; got != StateInSync {
		t.Errorf("state = %s", got)
	}
	assertSound(t, []*machine{b}, folderB)
}

// Once the received file is in place the ledger is received: a failure to store the sync state
// afterwards must not report the receive as failed (the screens would keep the old ledger's data).
func TestAStateWriteFailureAfterTheReplaceStillReceives(t *testing.T) {
	a, b, folderA, folderB := pair(t)
	aSendsV2(t, a, b, folderA, folderB)
	b.syncer.hooks.beforeState = func() error { return errBoom }
	res := b.mustReceive(pass)
	if res.Outcome != OutcomeReceived {
		t.Errorf("outcome = %s", res.Outcome)
	}
	if b.displayName() != "Ana v2" || b.counter() != a.counter() {
		t.Errorf("B = %q counter %d", b.displayName(), b.counter())
	}
	b.write() // the session works on the received file
}
