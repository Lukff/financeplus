package sync

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"financeplus/internal/db"
	"financeplus/internal/ledgers"
)

// mirror is the cloud bringing B's view of the folder in step with A's for this ledger, whichever
// form A's folder holds: present names are copied, absent ones removed.
func mirror(t *testing.T, from, to, ledgerID string) {
	t.Helper()
	for _, name := range []string{FileName(ledgerID), PlainFileName(ledgerID)} {
		if _, err := os.Stat(filepath.Join(from, name)); err == nil {
			copyFile(t, from, to, name)
		} else if err := os.Remove(filepath.Join(to, name)); err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}
}

func isSQLite(t *testing.T, path string) bool {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return bytes.HasPrefix(b, []byte("SQLite format 3\x00"))
}

func (m *machine) sendPlain() {
	m.t.Helper()
	if out, err := m.syncer.SendUnencrypted(context.Background(), false); err != nil || out != OutcomeSent {
		m.t.Fatalf("send unencrypted = %q, %v", out, err)
	}
}

// plainPair: A sent its ledger without a password unencrypted; B holds it and received it.
func plainPair(t *testing.T) (a, b *machine, folderA, folderB string) {
	t.Helper()
	a, folderA = setup(t)
	a.sendPlain()
	b = newMachine(t)
	a.cloneTo(b)
	folderB = t.TempDir()
	if err := b.syncer.Configure(context.Background(), folderB); err != nil {
		t.Fatal(err)
	}
	mirror(t, folderA, folderB, a.ledger.ID)
	content, err := os.ReadFile(filepath.Join(folderB, PlainFileName(a.ledger.ID)))
	if err != nil {
		t.Fatal(err)
	}
	b.markSynced(content)
	return
}

// Sending without a password is an explicit choice; the form then sticks without asking.
func TestSendUnencryptedWritesThePlainFormAndLaterSendsKeepIt(t *testing.T) {
	m, folder := setup(t)
	m.sendPlain()
	if names := folderNames(t, folder); len(names) != 1 || names[0] != PlainFileName(m.ledger.ID) {
		t.Fatalf("folder = %v", names)
	}
	if !isSQLite(t, filepath.Join(folder, PlainFileName(m.ledger.ID))) {
		t.Error("the unencrypted form is not the ledger file")
	}
	if st := m.status(); st.State != StateInSync || !st.Plain {
		t.Errorf("status = %+v", st)
	}
	if m.entry().HasPassword || len(m.vault().entries) != 0 {
		t.Error("an unencrypted send gave the ledger a password")
	}

	m.rename("Ana 2")
	if out, err := m.send(""); err != nil || out != OutcomeSent {
		t.Fatalf("later send = %q, %v", out, err)
	}
	if names := folderNames(t, folder); len(names) != 1 || names[0] != PlainFileName(m.ledger.ID) {
		t.Fatalf("folder after the later send = %v", names)
	}
	if got := metaOf(t, filepath.Join(folder, PlainFileName(m.ledger.ID)), db.MetaDisplayName); got != "Ana 2" {
		t.Errorf("sent name = %q", got)
	}
	assertSound(t, []*machine{m})
}

func TestALedgerWithAPasswordIsNeverSentUnencrypted(t *testing.T) {
	m, folder := setup(t)
	if _, err := m.session.SetPassword(context.Background(), m.ledger.ID, pass); err != nil {
		t.Fatal(err)
	}
	_, err := m.syncer.SendUnencrypted(context.Background(), false)
	wantCode(t, err, ledgers.ErrPasswordAlreadySet)
	if names := folderNames(t, folder); len(names) != 0 {
		t.Errorf("folder = %v", names)
	}
}

func TestAnUnencryptedLedgerTravelsWithoutAPassword(t *testing.T) {
	a, b, folderA, folderB := plainPair(t)
	a.rename("Ana v2")
	if _, err := a.send(""); err != nil {
		t.Fatal(err)
	}
	mirror(t, folderA, folderB, a.ledger.ID)
	if st := b.status(); st.State != StateRemoteChanged || !st.Plain {
		t.Fatalf("B = %+v", st)
	}
	b.mustReceive("")
	if b.displayName() != "Ana v2" || b.entry().HasPassword {
		t.Errorf("B after = %q, password %v", b.displayName(), b.entry().HasPassword)
	}
	assertSound(t, []*machine{a, b})
}

// Removing the password of a synced ledger writes the unencrypted form, sets the old one aside and
// only then drops the password; the other computer must say yes before following.
func TestRemovingThePasswordOfASyncedLedger(t *testing.T) {
	ctx := context.Background()
	a, b, folderA, folderB := pair(t)
	if err := b.session.Manager().AdoptPassword(ctx, b.ledger.ID, pass); err != nil {
		t.Fatal(err)
	}
	wantCode(t, a.syncer.RemovePassphrase(ctx, ""), ErrPassphraseRequired)
	wantCode(t, a.syncer.RemovePassphrase(ctx, "not the password"), ErrPassphraseWrong)
	if names := folderNames(t, folderA); len(names) != 1 || names[0] != FileName(a.ledger.ID) {
		t.Fatalf("a refused removal changed the folder: %v", names)
	}

	if err := a.syncer.RemovePassphrase(ctx, pass); err != nil {
		t.Fatal(err)
	}
	if names := folderNames(t, folderA); len(names) != 1 || names[0] != PlainFileName(a.ledger.ID) {
		t.Fatalf("folder = %v", names)
	}
	if a.entry().HasPassword || len(a.vault().entries) != 0 {
		t.Error("A still has the password")
	}
	if kept := a.backups(ledgers.BackupDiscardedRemote); len(kept) != 1 || filepath.Ext(kept[0]) != ".age" {
		t.Errorf("old form kept = %v", kept)
	}
	if st := a.status(); st.State != StateInSync || !st.Plain {
		t.Errorf("A = %+v", st)
	}

	// B, where the ledger still has its password, is asked before anything changes.
	mirror(t, folderA, folderB, a.ledger.ID)
	before := b.counter()
	_, err := b.receive("")
	wantCode(t, err, ErrPasswordRemoved)
	if !b.entry().HasPassword || b.counter() != before || len(b.backups(ledgers.SnapshotBeforePull)) != 0 {
		t.Fatal("a refused receive changed B")
	}
	if _, err := b.syncer.Receive(ctx, "", true); err != nil {
		t.Fatalf("accepted receive: %v", err)
	}
	if b.entry().HasPassword || len(b.vault().entries) != 0 {
		t.Error("B kept the password after accepting")
	}
	if st := b.status(); st.State != StateInSync || !st.Plain {
		t.Errorf("B = %+v", st)
	}
	assertSound(t, []*machine{a, b})
}

// Giving a password to an unencrypted synced ledger writes the encrypted form; the other computer
// is asked for the password, which it then keeps.
func TestSettingAPasswordOnAnUnencryptedSyncedLedger(t *testing.T) {
	ctx := context.Background()
	a, b, folderA, folderB := plainPair(t)
	wantCode(t, a.syncer.SetPassphrase(ctx, "short"), ErrPassphraseTooShort)
	if err := a.syncer.SetPassphrase(ctx, pass); err != nil {
		t.Fatal(err)
	}
	if names := folderNames(t, folderA); len(names) != 1 || names[0] != FileName(a.ledger.ID) {
		t.Fatalf("folder = %v", names)
	}
	decryptFolderFile(t, folderA, a.ledger.ID, pass)
	if e := a.entry(); !e.HasPassword || a.vault().entries[a.ledger.ID] != pass {
		t.Errorf("A entry = %+v", e)
	}
	kept := a.backups(ledgers.BackupDiscardedRemote)
	if len(kept) != 1 || filepath.Ext(kept[0]) != ".db" {
		t.Fatalf("old form kept = %v", kept)
	}
	listed := false
	for _, info := range a.listBackups() {
		listed = listed || (info.Kind == ledgers.BackupDiscardedRemote && !info.Encrypted && info.Readable)
	}
	if !listed {
		t.Error("the unencrypted old form is not listed as a readable backup")
	}
	wantCode(t, a.syncer.SetPassphrase(ctx, pass), ledgers.ErrPasswordAlreadySet)

	mirror(t, folderA, folderB, a.ledger.ID)
	_, err := b.receive("")
	wantCode(t, err, ErrPassphraseRequired)
	b.mustReceive(pass)
	if !b.entry().HasPassword {
		t.Error("B did not keep the password")
	}
	assertSound(t, []*machine{a, b}, folderA, folderB)
}

// An unencrypted file replacing the folder file of a ledger with a password is never taken without
// a yes, and a yes still runs every check of a receive.
func TestASwappedUnencryptedFileIsNotTakenSilently(t *testing.T) {
	ctx := context.Background()
	a, folderA := setup(t)
	a.mustSend(pass)
	other := newMachine(t)
	other.openLedger("Someone else")
	conn, err := other.session.DB()
	if err != nil {
		t.Fatal(err)
	}
	swapped := filepath.Join(folderA, PlainFileName(a.ledger.ID))
	if err := db.Backup(ctx, conn, swapped); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(folderA, FileName(a.ledger.ID))); err != nil {
		t.Fatal(err)
	}
	_, err = a.receive("")
	wantCode(t, err, ErrPasswordRemoved)
	_, err = a.syncer.Receive(ctx, "", true)
	wantCode(t, err, ErrLedgerMismatch)
	if !a.entry().HasPassword || a.displayName() != "Ana" {
		t.Error("a refused file changed the ledger or its password")
	}
	assertSound(t, []*machine{a})
}

func TestBothFormsInTheFolderAreAnError(t *testing.T) {
	m, folder := setup(t)
	m.mustSend(pass)
	writeFile(t, filepath.Join(folder, PlainFileName(m.ledger.ID)), []byte("x"))
	if got := m.status().State; got != StateFolderBothForms {
		t.Fatalf("state = %s", got)
	}
	m.rename("Ana 2")
	_, err := m.send("")
	wantCode(t, err, ErrFolderBothForms)
	_, err = m.receive("")
	wantCode(t, err, ErrFolderBothForms)
	err = m.syncer.RemovePassphrase(context.Background(), pass)
	wantCode(t, err, ErrFolderBothForms)
	// Another ledger's file is still another ledger's, whichever form it has.
	if names := otherLedgerFiles(mustReadDir(t, folder), m.ledger.ID); len(names) != 0 {
		t.Errorf("own forms counted as other ledgers: %v", names)
	}
}

// A rewrite interrupted after the new form and the state were saved leaves both forms: the send
// itself is complete, and the status says so until the user removes one.
func TestAnInterruptedRewriteLeavesBothFormsAndACompleteSend(t *testing.T) {
	m, folder := setup(t)
	m.mustSend(pass)
	m.syncer.hooks.beforeOldForm = func() error { return errBoom }
	if err := m.syncer.RemovePassphrase(context.Background(), pass); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(folder, PlainFileName(m.ledger.ID)))
	if err != nil {
		t.Fatal(err)
	}
	if m.syncState().SyncedRemoteHash != hashBytes(b) {
		t.Error("the state does not describe the new form")
	}
	if _, err := os.Stat(filepath.Join(folder, FileName(m.ledger.ID))); err != nil {
		t.Error("the old form was touched")
	}
	if got := m.status().State; got != StateFolderBothForms {
		t.Errorf("state = %s", got)
	}
	// Once the user removes the old form, everything is in step again.
	if err := os.Remove(filepath.Join(folder, FileName(m.ledger.ID))); err != nil {
		t.Fatal(err)
	}
	if got := m.status().State; got != StateInSync {
		t.Errorf("state after removing the old form = %s", got)
	}
	assertSound(t, []*machine{m})
}

// The other form appearing while the new one is written is a send from elsewhere: nothing changes.
func TestTheOtherFormAppearingDuringARewriteChangesNothing(t *testing.T) {
	m, folder := setup(t)
	m.mustSend(pass)
	m.syncer.hooks.beforeRename = func() {
		writeFile(t, filepath.Join(folder, PlainFileName(m.ledger.ID)), []byte("from elsewhere"))
	}
	err := m.syncer.RemovePassphrase(context.Background(), pass)
	wantCode(t, err, ErrRemoteChanged)
	if !m.entry().HasPassword {
		t.Error("a refused rewrite dropped the password")
	}
	b, _ := os.ReadFile(filepath.Join(folder, PlainFileName(m.ledger.ID)))
	if string(b) != "from elsewhere" {
		t.Error("the other form was overwritten")
	}
}

func TestAddFromFolderWithTheUnencryptedForm(t *testing.T) {
	a, folderA := setup(t)
	a.sendPlain()
	b := newMachine(t)
	folderB := t.TempDir()
	mirror(t, folderA, folderB, a.ledger.ID)
	entry, err := addTo(b, folderB, "", false)
	if err != nil {
		t.Fatalf("add: %v", err)
	}
	if entry.ID != a.ledger.ID || entry.HasPassword || entry.Locked {
		t.Errorf("entry = %+v", entry)
	}
	if _, err := b.session.Open(context.Background(), entry.ID, ""); err != nil {
		t.Fatal(err)
	}
	b.ledger = entry
	if st := b.status(); st.State != StateInSync || !st.Plain {
		t.Errorf("status = %+v", st)
	}
}

// The picker cannot give a synced ledger a password: its folder file has to be written again.
func TestThePickerDoesNotSetAPasswordOnASyncedLedger(t *testing.T) {
	m, _ := setup(t)
	m.sendPlain()
	_, err := m.session.SetPassword(context.Background(), m.ledger.ID, pass)
	wantCode(t, err, ledgers.ErrPasswordSynced)
}

func mustReadDir(t *testing.T, folder string) []os.DirEntry {
	t.Helper()
	files, err := os.ReadDir(folder)
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// The open ledger's entry follows the password a send gave it, so the screens see it at once.
func TestASendThatGivesAPasswordUpdatesTheOpenEntry(t *testing.T) {
	m, _ := setup(t)
	m.sendPlain()
	if err := m.syncer.SetPassphrase(context.Background(), pass); err != nil {
		t.Fatal(err)
	}
	if cur := m.session.Current(); cur == nil || !cur.HasPassword {
		t.Errorf("current = %+v", cur)
	}
}
