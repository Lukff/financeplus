package sync

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"financeplus/internal/ledgers"
)

// bothChanged: A and B were in step at v1; A sent v2 (delivered to B); B changed its own ledger.
func bothChanged(t *testing.T) (a, b *machine, folderA, folderB string) {
	t.Helper()
	a, b, folderA, folderB = pair(t)
	aSendsV2(t, a, b, folderA, folderB)
	b.rename("Ana (B)")
	b.write()
	if got := b.status().State; got != StateBothChanged {
		t.Fatalf("B = %s", got)
	}
	return
}

func (m *machine) choice() ChoiceInfo {
	m.t.Helper()
	c, err := m.syncer.Choice(context.Background())
	if err != nil {
		m.t.Fatal(err)
	}
	return c
}

func folderBytes(t *testing.T, folder string, m *machine) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(folder, FileName(m.ledger.ID)))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestChoiceInformation(t *testing.T) {
	_, b, _, folderB := bothChanged(t)
	when := time.Date(2026, 10, 20, 8, 30, 0, 0, time.UTC)
	p := filepath.Join(folderB, FileName(b.ledger.ID))
	if err := os.Chtimes(p, when, when); err != nil {
		t.Fatal(err)
	}
	c := b.choice()
	if !c.RemoteModifiedAt.Equal(when) || c.LocalChanges != 2 || c.NeverSyncedHere {
		t.Errorf("choice = %+v", c)
	}
	if h, _, _ := hashFile(p); c.RemoteHash != h {
		t.Error("the hash is not the folder file's")
	}
}

func TestChoiceOutsideBothChangedAsksToStartOver(t *testing.T) {
	_, b, _, _ := pair(t)
	_, err := b.syncer.Choice(context.Background())
	wantCode(t, err, ErrRemoteChangedAgain)
}

func TestKeepMineSetsTheFoldersVersionAside(t *testing.T) {
	a, b, folderA, folderB := bothChanged(t)
	previous := folderBytes(t, folderB, b)
	c := b.choice()

	out, err := b.syncer.KeepMine(context.Background(), pass, c.RemoteHash)
	if err != nil || out != OutcomeSent {
		t.Fatalf("keep mine = %q, %v", out, err)
	}
	kept := b.backups(ledgers.BackupDiscardedRemote)
	if len(kept) != 1 {
		t.Fatalf("discarded-remote backups = %v", kept)
	}
	if got, _ := os.ReadFile(kept[0]); !bytes.Equal(got, previous) {
		t.Error("the set-aside file is not the previous folder file, byte for byte")
	}
	if !strings.HasSuffix(kept[0], ".fpl.age") {
		t.Errorf("backup name = %s", kept[0])
	}
	// The folder now holds B's data, and B is in step.
	plain := decryptFolderFile(t, folderB, b.ledger.ID, pass)
	if metaOf(t, plain, "display_name") != "Ana (B)" {
		t.Error("the folder does not hold this computer's version")
	}
	if got := b.status().State; got != StateInSync {
		t.Errorf("B = %s", got)
	}
	// The other computer then sees a version it has not received.
	copyFile(t, folderB, folderA, FileName(a.ledger.ID))
	if got := a.status().State; got != StateRemoteChanged {
		t.Errorf("A = %s", got)
	}
	assertSound(t, []*machine{a, b}, folderA, folderB)
}

func TestUseFoldersVersionSetsTheLocalOneAside(t *testing.T) {
	a, b, folderA, folderB := bothChanged(t)
	c := b.choice()
	res, err := b.syncer.UseFolder(context.Background(), pass, c.RemoteHash, false)
	if err != nil || res.Outcome != OutcomeReceived {
		t.Fatalf("use folder = %+v, %v", res, err)
	}
	if b.displayName() != "Ana v2" || b.counter() != a.counter() {
		t.Errorf("B = %q counter %d", b.displayName(), b.counter())
	}
	saved := b.backups(ledgers.SnapshotDiscardedLocal)
	if len(saved) != 1 {
		t.Fatalf("discarded-local backups = %v", saved)
	}
	if got := metaOf(t, saved[0], "display_name"); got != "Ana (B)" {
		t.Errorf("the backup holds %q, want B's previous data", got)
	}
	if len(b.backups(ledgers.SnapshotBeforePull)) != 0 {
		t.Error("a before-pull backup was written too")
	}
	if got := b.status().State; got != StateInSync {
		t.Errorf("B = %s", got)
	}
	assertSound(t, []*machine{a, b}, folderA, folderB)
}

func TestTheFolderFileChangingBetweenTheScreenAndTheChoiceRefusesBoth(t *testing.T) {
	a, b, folderA, folderB := bothChanged(t)
	c := b.choice()
	// A sends again and the cloud delivers a newer file.
	a.rename("Ana v3")
	a.mustSend(pass)
	deliver(t, folderA, folderB, a)
	newer := folderBytes(t, folderB, b)
	stateBefore := b.syncState()

	_, err := b.syncer.KeepMine(context.Background(), pass, c.RemoteHash)
	wantCode(t, err, ErrRemoteChangedAgain)
	_, err = b.syncer.UseFolder(context.Background(), pass, c.RemoteHash, false)
	wantCode(t, err, ErrRemoteChangedAgain)

	if b.displayName() != "Ana (B)" || b.syncState() != stateBefore {
		t.Error("the local side changed")
	}
	if !bytes.Equal(folderBytes(t, folderB, b), newer) || len(folderNames(t, folderB)) != 1 {
		t.Error("the folder side changed")
	}
	for _, kind := range []string{ledgers.BackupDiscardedRemote, ledgers.SnapshotDiscardedLocal} {
		if len(b.backups(kind)) != 0 {
			t.Errorf("a %s backup was left", kind)
		}
	}
	assertSound(t, []*machine{b}, folderB)
}

func TestChoiceWithAnEmptyHashOrAWrongStateIsRefused(t *testing.T) {
	_, b, _, _ := pair(t) // in step, not both changed
	_, err := b.syncer.KeepMine(context.Background(), pass, "")
	wantCode(t, err, ErrRemoteChangedAgain)
	_, err = b.syncer.UseFolder(context.Background(), pass, "", false)
	wantCode(t, err, ErrRemoteChangedAgain)
	_, err = b.syncer.UseFolder(context.Background(), pass, "abc", false)
	wantCode(t, err, ErrRemoteChangedAgain)
	_, err = b.syncer.KeepMine(context.Background(), pass, "abc")
	wantCode(t, err, ErrRemoteChangedAgain)
}

func TestNeverSyncedHereWithThisLedgersFileBothChoicesWork(t *testing.T) {
	for _, choice := range []string{"keep", "use"} {
		a, folderA := setup(t)
		a.mustSend(pass)
		a.rename("Ana (A)")
		a.mustSend(pass)

		// B has its own copy of the ledger, never synced with this folder, and the file arrives.
		b := newMachine(t)
		a.cloneTo(b)
		b.rename("Ana (B)")
		folderB := t.TempDir()
		if err := b.syncer.Configure(context.Background(), folderB); err != nil {
			t.Fatal(err)
		}
		deliver(t, folderA, folderB, a)
		if got := b.status().State; got != StateBothChanged {
			t.Fatalf("%s: B = %s", choice, got)
		}
		c := b.choice()
		if !c.NeverSyncedHere {
			t.Errorf("%s: NeverSyncedHere is false", choice)
		}
		if choice == "keep" {
			if _, err := b.syncer.KeepMine(context.Background(), pass, c.RemoteHash); err != nil {
				t.Fatalf("keep: %v", err)
			}
			if b.displayName() != "Ana (B)" {
				t.Error("keep changed the local ledger")
			}
		} else {
			if _, err := b.syncer.UseFolder(context.Background(), pass, c.RemoteHash, false); err != nil {
				t.Fatalf("use: %v", err)
			}
			if b.displayName() != "Ana (A)" {
				t.Error("use did not bring the folder's ledger")
			}
		}
		if got := b.status().State; got != StateInSync {
			t.Errorf("%s: B = %s", choice, got)
		}
		assertSound(t, []*machine{a, b}, folderA, folderB)
	}
}

func TestAFolderFileThatNeverOpensCanStillBeReplacedAndIsKept(t *testing.T) {
	a, b, folderA, folderB := bothChanged(t)
	_ = a
	garbage := []byte("not an age file at all, whatever the cloud left here")
	target := filepath.Join(folderB, FileName(b.ledger.ID))
	writeFile(t, target, garbage)
	c := b.choice()

	// Using it fails cleanly: the local side keeps working.
	_, err := b.syncer.UseFolder(context.Background(), pass, c.RemoteHash, false)
	if err == nil {
		t.Fatal("a garbage file was received")
	}
	if b.displayName() != "Ana (B)" || len(b.backups(ledgers.SnapshotDiscardedLocal)) != 0 {
		t.Error("a failed use touched this side")
	}

	// Keeping mine replaces it, and the garbage is kept as the discarded-remote backup.
	if _, err := b.syncer.KeepMine(context.Background(), "a fresh passphrase", c.RemoteHash); err != nil {
		t.Fatalf("keep mine: %v", err)
	}
	kept := b.backups(ledgers.BackupDiscardedRemote)
	if len(kept) != 1 {
		t.Fatalf("backups = %v", kept)
	}
	if got, _ := os.ReadFile(kept[0]); !bytes.Equal(got, garbage) {
		t.Error("the unreadable file was not kept as it was")
	}
	decryptFolderFile(t, folderB, b.ledger.ID, "a fresh passphrase")
	assertSound(t, []*machine{b}, folderA, folderB)
}

func TestKeepMineWithTheWrongPassphraseChangesNothing(t *testing.T) {
	_, b, _, folderB := bothChanged(t)
	c := b.choice()
	before := folderBytes(t, folderB, b)
	_, err := b.syncer.KeepMine(context.Background(), "wrong passphrase", c.RemoteHash)
	wantCode(t, err, ErrPassphraseWrong)
	if !bytes.Equal(folderBytes(t, folderB, b), before) || len(b.backups(ledgers.BackupDiscardedRemote)) != 0 {
		t.Error("something was written")
	}
	assertSound(t, []*machine{b}, folderB)
}

func TestUseFolderWithAnIncompleteFileLeavesBothSidesUntouched(t *testing.T) {
	_, b, _, folderB := bothChanged(t)
	target := filepath.Join(folderB, FileName(b.ledger.ID))
	full, _ := os.ReadFile(target)
	writeFile(t, target, full[:len(full)/2])
	c := b.choice()
	stateBefore := b.syncState()
	_, err := b.syncer.UseFolder(context.Background(), pass, c.RemoteHash, false)
	wantCode(t, err, ErrRemoteIncomplete)
	if b.displayName() != "Ana (B)" || b.syncState() != stateBefore || len(b.backups(ledgers.SnapshotDiscardedLocal)) != 0 {
		t.Error("something changed")
	}
	assertSound(t, []*machine{b}, folderB)
}
