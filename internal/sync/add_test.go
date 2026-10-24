package sync

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"financeplus/internal/db"
	"financeplus/internal/errs"
	"financeplus/internal/ledgers"
)

// addTo adds the ledger in folder to a machine that has no ledger yet.
func addTo(m *machine, folder, passphrase string, remember bool) (ledgers.Entry, error) {
	return AddFromFolder(context.Background(), m.session.Manager(), m.syncer.vault, time.Now, folder, passphrase, remember)
}

// assertNothingAdded checks that a refused add left nothing behind on the machine.
func assertNothingAdded(t *testing.T, m *machine, id string) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(m.dataDir, "ledgers", id+".db")); err == nil {
		t.Error("a ledger file was left behind")
	}
	list, err := m.session.Manager().List(context.Background())
	if err != nil || len(list) != 0 {
		t.Errorf("registry = %v, %v", list, err)
	}
	if left, _ := os.ReadDir(m.session.Manager().TmpDir()); len(left) > 0 {
		t.Errorf("tmp folder not empty: %d file(s)", len(left))
	}
}

func TestAddFromFolderKeepsTheIDAndStartsInSync(t *testing.T) {
	ctx := context.Background()
	a, folderA := setup(t)
	a.rename("Ana (from A)")
	a.mustSend(pass)

	b := newMachine(t)
	folderB := t.TempDir()
	deliver(t, folderA, folderB, a)
	entry, err := addTo(b, folderB, pass, true)
	if err != nil {
		t.Fatalf("add: %v", err)
	}
	if entry.ID != a.ledger.ID || entry.Name != "Ana (from A)" || entry.Sync == nil || !entry.Sync.AskOnClose {
		t.Fatalf("entry = %+v", entry)
	}
	if v, ok, _ := b.vault().Recall(entry.ID); !ok || v != pass {
		t.Error("the passphrase was not remembered")
	}
	if _, err := b.session.Open(ctx, entry.ID, ""); err != nil {
		t.Fatal(err)
	}
	b.ledger = entry
	if b.displayName() != "Ana (from A)" || b.counter() != a.counter() {
		t.Errorf("B = %q counter %d", b.displayName(), b.counter())
	}
	for _, table := range []string{"accounts", "transactions", "tags", "payees"} {
		if count(t, a, table) != count(t, b, table) {
			t.Errorf("%s differ", table)
		}
	}
	if st := b.status(); st.State != StateInSync || st.Folder != folderB {
		t.Errorf("status = %+v", st)
	}

	// Then B changes and sends, and A receives: the two are one livro now.
	b.rename("Ana (B)")
	if _, err := b.syncer.Send(ctx, "", false, false); err != nil { // the remembered passphrase
		t.Fatalf("B's send: %v", err)
	}
	deliver(t, folderB, folderA, b)
	a.mustReceive(pass)
	if a.displayName() != "Ana (B)" {
		t.Errorf("A = %q", a.displayName())
	}
	assertSound(t, []*machine{a, b}, folderA, folderB)
}

func TestAddingTwiceIsRefusedAndNamesTheLedger(t *testing.T) {
	a, folderA := setup(t)
	a.mustSend(pass)
	b := newMachine(t)
	folderB := t.TempDir()
	deliver(t, folderA, folderB, a)
	if _, err := addTo(b, folderB, pass, false); err != nil {
		t.Fatal(err)
	}
	// Refused before any passphrase is needed, with what the UI needs to offer opening it.
	_, err := addTo(b, folderB, "", false)
	wantCode(t, err, ledgers.ErrLedgerAlreadyHere)
	e, _ := errs.As(err)
	if e.Params["ledger_name"] != "Ana" || e.Params["ledger_id"] != a.ledger.ID {
		t.Errorf("params = %v", e.Params)
	}
	list, _ := b.session.Manager().List(context.Background())
	if len(list) != 1 {
		t.Errorf("registry = %v", list)
	}
}

func TestAddFromFolderRefusalsLeaveNothingBehind(t *testing.T) {
	a, folderA := setup(t)
	a.mustSend(pass)
	full, _ := os.ReadFile(filepath.Join(folderA, FileName(a.ledger.ID)))

	t.Run("wrong passphrase", func(t *testing.T) {
		b := newMachine(t)
		folder := t.TempDir()
		writeFile(t, filepath.Join(folder, FileName(a.ledger.ID)), full)
		_, err := addTo(b, folder, "not the passphrase", true)
		wantCode(t, err, ErrPassphraseWrong)
		if _, ok, _ := b.vault().Recall(a.ledger.ID); ok {
			t.Error("a wrong passphrase was remembered")
		}
		assertNothingAdded(t, b, a.ledger.ID)
		_, err = addTo(b, folder, "", false)
		wantCode(t, err, ErrPassphraseRequired)
	})
	t.Run("truncated file", func(t *testing.T) {
		b := newMachine(t)
		folder := t.TempDir()
		writeFile(t, filepath.Join(folder, FileName(a.ledger.ID)), full[:len(full)/2])
		_, err := addTo(b, folder, pass, false)
		wantCode(t, err, ErrRemoteIncomplete)
		assertNothingAdded(t, b, a.ledger.ID)
	})
	t.Run("schema newer than the app", func(t *testing.T) {
		n, folderN := setup(t)
		supported, _ := db.SupportedSchemaVersion()
		conn, _ := n.session.DB()
		if _, err := conn.Exec(`INSERT INTO goose_db_version (version_id, is_applied) VALUES (?, 1)`, supported+1); err != nil {
			t.Fatal(err)
		}
		n.mustSend(pass)
		b := newMachine(t)
		_, err := addTo(b, folderN, pass, false)
		wantCode(t, err, ErrSchemaTooNew)
		assertNothingAdded(t, b, n.ledger.ID)
	})
	t.Run("file name and inner ledger id differ", func(t *testing.T) {
		c, folderC := setup(t)
		c.mustSend(pass)
		other, _ := os.ReadFile(filepath.Join(folderC, FileName(c.ledger.ID)))
		b := newMachine(t)
		folder := t.TempDir()
		writeFile(t, filepath.Join(folder, FileName(a.ledger.ID)), other) // C's data under A's name
		_, err := addTo(b, folder, pass, false)
		wantCode(t, err, ErrLedgerMismatch)
		assertNothingAdded(t, b, a.ledger.ID)
	})
	t.Run("an age file that is not a ledger", func(t *testing.T) {
		b := newMachine(t)
		folder := t.TempDir()
		writeFile(t, filepath.Join(folder, FileName(a.ledger.ID)), []byte("not even age"))
		_, err := addTo(b, folder, pass, false)
		if err == nil {
			t.Fatal("garbage was added")
		}
		assertNothingAdded(t, b, a.ledger.ID)
	})
	t.Run("several ledgers' files", func(t *testing.T) {
		b := newMachine(t)
		folder := t.TempDir()
		writeFile(t, filepath.Join(folder, FileName(a.ledger.ID)), full)
		writeFile(t, filepath.Join(folder, otherUUID+FileExt), full)
		_, err := addTo(b, folder, pass, false)
		wantCode(t, err, ErrFolderSeveralLedger)
		assertNothingAdded(t, b, a.ledger.ID)
	})
	t.Run("no file", func(t *testing.T) {
		b := newMachine(t)
		folder := t.TempDir()
		writeFile(t, filepath.Join(folder, "notes.txt"), []byte("x"))
		writeFile(t, filepath.Join(folder, a.ledger.ID+" (conflicted copy).fpl.age"), full)
		_, err := addTo(b, folder, pass, false)
		wantCode(t, err, ErrRemoteMissing)
	})
	t.Run("folder rules", func(t *testing.T) {
		b := newMachine(t)
		_, err := addTo(b, filepath.Join(t.TempDir(), "missing"), pass, false)
		wantCode(t, err, ErrFolderUnavailable)
		inside := filepath.Join(b.dataDir, "sync")
		os.MkdirAll(inside, 0o700)
		writeFile(t, filepath.Join(inside, FileName(a.ledger.ID)), full)
		_, err = addTo(b, inside, pass, false)
		wantCode(t, err, ErrFolderInsideData)
		assertNothingAdded(t, b, a.ledger.ID)
	})
	t.Run("a folder another ledger on this computer already uses", func(t *testing.T) {
		b := newMachine(t)
		b.openLedger("Bia")
		folder := t.TempDir()
		if err := b.syncer.Configure(context.Background(), folder); err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(folder, FileName(a.ledger.ID)), full)
		_, err := addTo(b, folder, pass, false)
		wantCode(t, err, ErrFolderUsedByLedger)
	})
}

func TestAddedNameThatClashesGetsASuffixInsideTheFileToo(t *testing.T) {
	ctx := context.Background()
	a, folderA := setup(t) // a ledger named "Ana"
	a.mustSend(pass)
	b := newMachine(t)
	b.openLedger("ana") // same name ignoring case
	folderB := t.TempDir()
	deliver(t, folderA, folderB, a)

	entry, err := addTo(b, folderB, pass, false)
	if err != nil {
		t.Fatal(err)
	}
	if entry.Name != "Ana (2)" {
		t.Errorf("name = %q", entry.Name)
	}
	if _, err := b.session.Open(ctx, entry.ID, ""); err != nil {
		t.Fatal(err)
	}
	b.ledger = entry
	if b.displayName() != "Ana (2)" {
		t.Errorf("name in the file = %q", b.displayName())
	}
	// A third one clashes with both.
	c, folderC := setup(t)
	c.rename("Ana")
	c.mustSend(pass)
	deliver(t, folderC, folderB, c)
	// Same folder view now holds two ledgers' files, so give the third its own folder.
	only := t.TempDir()
	deliver(t, folderC, only, c)
	third, err := addTo(b, only, pass, false)
	if err != nil || third.Name != "Ana (3)" {
		t.Fatalf("third = %+v, %v", third, err)
	}
}

func TestAddingBackALedgerDeletedHere(t *testing.T) {
	ctx := context.Background()
	a, folder := setup(t)
	a.rename("Ana (apagada)")
	a.mustSend(pass)
	id := a.ledger.ID
	if err := a.session.Close(); err != nil {
		t.Fatal(err)
	}
	if err := a.session.Delete(ctx, id, "Ana (apagada)"); err != nil {
		t.Fatal(err)
	}
	entry, err := addTo(a, folder, pass, false)
	if err != nil {
		t.Fatalf("adding back the deleted ledger: %v", err)
	}
	if entry.ID != id || entry.Name != "Ana (apagada)" {
		t.Errorf("entry = %+v", entry)
	}
}

func TestConfigureTellsWhetherTheFoldersLedgerIsHere(t *testing.T) {
	ctx := context.Background()
	a, folder := setup(t)
	a.mustSend(pass)
	b := newMachine(t)
	b.openLedger("Bia")
	// The folder holds a livro that is not on this computer (b has never seen it).
	folderB := t.TempDir()
	deliver(t, folder, folderB, a)
	err := b.syncer.Configure(ctx, folderB)
	wantCode(t, err, ErrFolderOtherLedger)
	if e, _ := errs.As(err); e.Params["ledger_id"] != a.ledger.ID || e.Params["registered_here"] != false {
		t.Errorf("params = %v", e.Params)
	}
	// Once it is here, the folder is that livro's and the refusal says so.
	if _, err := addTo(b, folderB, pass, false); err != nil {
		t.Fatal(err)
	}
	wantCode(t, b.syncer.Configure(ctx, folderB), ErrFolderUsedByLedger)
}
