package sync

import (
	"bytes"
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"financeplus/internal/ledgers"
)

func (m *machine) vault() *memVault { return m.syncer.vault.(*memVault) }

func (m *machine) sendRemembering(passphrase string) {
	m.t.Helper()
	if out, err := m.syncer.Send(context.Background(), passphrase, false, true); err != nil || out != OutcomeSent {
		m.t.Fatalf("send = %q, %v", out, err)
	}
}

func TestRememberedPassphraseIsStoredOnlyAfterTheSendWorked(t *testing.T) {
	m, folder := setup(t)
	// A failed first send (passphrase too short) stores nothing.
	_, err := m.syncer.Send(context.Background(), "short", false, true)
	wantCode(t, err, ErrPassphraseTooShort)
	if _, ok, _ := m.vault().Recall(m.ledger.ID); ok {
		t.Fatal("a passphrase was stored by a failed send")
	}
	// Not asked to remember: nothing stored either.
	m.mustSend(pass)
	if _, ok, _ := m.vault().Recall(m.ledger.ID); ok {
		t.Fatal("a passphrase was stored without being asked")
	}
	m.rename("Ana 2")
	m.sendRemembering(pass)
	if v, ok, _ := m.vault().Recall(m.ledger.ID); !ok || v != pass {
		t.Errorf("remembered = %q, %v", v, ok)
	}
	if info, _ := m.syncer.Passphrase(); !info.Available || !info.Remembered {
		t.Errorf("info = %+v", info)
	}

	// Used without asking, from then on, for send and receive.
	m.rename("Ana 3")
	if out, err := m.syncer.Send(context.Background(), "", false, false); err != nil || out != OutcomeSent {
		t.Fatalf("send with the remembered one = %q, %v", out, err)
	}
	decryptFolderFile(t, folder, m.ledger.ID, pass)
	assertSound(t, []*machine{m}, folder)
}

func TestWithNothingRememberedAnEmptyPassphraseIsRequired(t *testing.T) {
	m, folder := setup(t)
	m.mustSend(pass)
	m.rename("Ana 2")
	_, err := m.syncer.Send(context.Background(), "", false, false)
	wantCode(t, err, ErrPassphraseRequired)
	if got := m.status().State; got != StateLocalChanges {
		t.Errorf("state = %s", got)
	}
	assertSound(t, []*machine{m}, folder)
}

func TestForgetAndDisableClearTheEntry(t *testing.T) {
	m, folder := setup(t)
	m.sendRemembering(pass)
	if err := m.syncer.Forget(); err != nil {
		t.Fatal(err)
	}
	if info, _ := m.syncer.Passphrase(); info.Remembered {
		t.Error("still remembered after Forget")
	}
	m.rename("Ana 2")
	m.sendRemembering(pass)
	if err := m.syncer.Disable(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := m.vault().Recall(m.ledger.ID); ok {
		t.Error("still remembered after disabling sync")
	}
	assertSound(t, []*machine{m}, folder)
}

func TestTwoLedgersNeverShareAnEntry(t *testing.T) {
	m, folder := setup(t)
	m.sendRemembering(pass)
	v := m.vault()
	if err := v.Remember("some-other-ledger", "another passphrase"); err != nil {
		t.Fatal(err)
	}
	m.rename("Ana 2")
	m.sendRemembering(pass)
	if got, _, _ := v.Recall("some-other-ledger"); got != "another passphrase" {
		t.Errorf("the other ledger's entry became %q", got)
	}
	if err := m.syncer.Forget(); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := v.Recall("some-other-ledger"); !ok {
		t.Error("forgetting this ledger removed the other one's entry")
	}
	assertSound(t, []*machine{m}, folder)
}

func TestSyncWorksWhenTheVaultIsUnavailable(t *testing.T) {
	m, folder := setup(t)
	m.vault().unavailable = true
	if info, err := m.syncer.Passphrase(); err != nil || info.Available || info.Remembered {
		t.Errorf("info = %+v, %v", info, err)
	}
	// Asking to remember does not break the send: the passphrase is simply asked again next time.
	m.sendRemembering(pass)
	decryptFolderFile(t, folder, m.ledger.ID, pass)
	m.rename("Ana 2")
	_, err := m.syncer.Send(context.Background(), "", false, false)
	wantCode(t, err, ErrPassphraseRequired)
	m.mustSend(pass)
	if err := m.syncer.Disable(context.Background()); err != nil {
		t.Errorf("disable with a broken vault: %v", err)
	}
	assertSound(t, []*machine{m}, folder)
}

func TestChangeOnAThenBWithTheOldRememberedPassphrase(t *testing.T) {
	a, b, folderA, folderB := pair(t)
	a.vault().Remember(a.ledger.ID, pass)
	b.vault().Remember(b.ledger.ID, pass)

	newPass := "the brand new passphrase"
	if err := a.syncer.ChangePassphrase(context.Background(), "", newPass, false); err != nil {
		t.Fatalf("change on A: %v", err)
	}
	// A's entry followed, and the folder opens only with the new one.
	if v, _, _ := a.vault().Recall(a.ledger.ID); v != newPass {
		t.Errorf("A's entry = %q", v)
	}
	decryptFolderFile(t, folderA, a.ledger.ID, newPass)
	if got := a.status().State; got != StateInSync {
		t.Errorf("A = %s", got)
	}
	deliver(t, folderA, folderB, a)

	// B still remembers the old one: the receive fails and the entry is kept.
	_, err := b.syncer.Receive(context.Background(), "", false)
	wantCode(t, err, ErrPassphraseWrong)
	if v, _, _ := b.vault().Recall(b.ledger.ID); v != pass {
		t.Errorf("B's entry changed to %q after a failure", v)
	}
	if b.displayName() != "Ana" || len(b.backups(ledgers.SnapshotBeforePull)) != 0 {
		t.Error("B was touched")
	}
	// Typing the new one receives and replaces the entry (even without asking to remember again).
	if res, err := b.syncer.Receive(context.Background(), newPass, false); err != nil || res.Outcome != OutcomeReceived {
		t.Fatalf("receive with the new one = %+v, %v", res, err)
	}
	if v, _, _ := b.vault().Recall(b.ledger.ID); v != newPass {
		t.Errorf("B's entry = %q, want the new one", v)
	}
	// And from then on the remembered one is used without asking.
	b.rename("Ana (B)")
	if out, err := b.syncer.Send(context.Background(), "", false, false); err != nil || out != OutcomeSent {
		t.Fatalf("B's send = %q, %v", out, err)
	}
	assertSound(t, []*machine{a, b}, folderA, folderB)
}

func TestChangeAskedWithTheWrongCurrentPassphraseOrABadNewOne(t *testing.T) {
	m, folder := setup(t)
	m.mustSend(pass)
	before, _ := os.ReadFile(filepath.Join(folder, FileName(m.ledger.ID)))
	err := m.syncer.ChangePassphrase(context.Background(), "wrong one here", "a good new passphrase", false)
	wantCode(t, err, ErrPassphraseWrong)
	err = m.syncer.ChangePassphrase(context.Background(), pass, "short", false)
	wantCode(t, err, ErrPassphraseTooShort)
	err = m.syncer.ChangePassphrase(context.Background(), "", "a good new passphrase", false)
	wantCode(t, err, ErrPassphraseRequired) // nothing remembered and none typed
	if after, _ := os.ReadFile(filepath.Join(folder, FileName(m.ledger.ID))); !bytes.Equal(before, after) {
		t.Error("a refused change wrote something")
	}
	assertSound(t, []*machine{m}, folder)
}

func TestChangeIsAllowedWithLocalChangesAndRefusedInOtherStates(t *testing.T) {
	ctx := context.Background()
	// local_changes: allowed, and the local changes go with it.
	m, folder := setup(t)
	m.mustSend(pass)
	m.rename("Ana 2")
	if err := m.syncer.ChangePassphrase(ctx, pass, "another new passphrase", false); err != nil {
		t.Fatal(err)
	}
	plain := decryptFolderFile(t, folder, m.ledger.ID, "another new passphrase")
	if metaOf(t, plain, "display_name") != "Ana 2" {
		t.Error("the changed ledger was not sent with the new passphrase")
	}
	if got := m.status().State; got != StateInSync {
		t.Errorf("state = %s", got)
	}

	// remote_changed: refused with that state's code.
	a, b, folderA, folderB := pair(t)
	aSendsV2(t, a, b, folderA, folderB)
	err := b.syncer.ChangePassphrase(ctx, pass, "yet another passphrase", false)
	wantCode(t, err, ErrRemoteChanged)
	// both_changed
	b.rename("Ana (B)")
	err = b.syncer.ChangePassphrase(ctx, pass, "yet another passphrase", false)
	wantCode(t, err, ErrBothChanged)
	// not sent yet: there is no file to change
	n, _ := setup(t)
	err = n.syncer.ChangePassphrase(ctx, pass, "yet another passphrase", false)
	wantCode(t, err, ErrRemoteMissing)
	assertSound(t, []*machine{a, b}, folderA, folderB)
}

func TestTheRememberedPassphraseIsNeverLoggedOrWrittenOutsideTheVault(t *testing.T) {
	var logs bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(old) })

	secret := "vault-secret-phrase"
	m, folder := setup(t)
	m.sendRemembering(secret)
	m.rename("Ana 2")
	if _, err := m.syncer.Send(context.Background(), "", false, false); err != nil {
		t.Fatal(err)
	}
	if err := m.syncer.ChangePassphrase(context.Background(), "", "second-vault-secret", true); err != nil {
		t.Fatal(err)
	}
	m.vault().unavailable = true
	m.rename("Ana 3")
	if _, err := m.syncer.Send(context.Background(), "second-vault-secret", false, true); err != nil { // the vault refuses; the send stands
		t.Fatal(err)
	}
	m.vault().unavailable = false

	registry, _ := os.ReadFile(filepath.Join(m.dataDir, "ledgers.json"))
	ledgerFile, _ := os.ReadFile(filepath.Join(m.dataDir, "ledgers", m.ledger.ID+".db"))
	var folderBytes []byte
	files, _ := os.ReadDir(folder)
	for _, f := range files {
		b, _ := os.ReadFile(filepath.Join(folder, f.Name()))
		folderBytes = append(folderBytes, b...)
	}
	for name, content := range map[string][]byte{"log": logs.Bytes(), "ledgers.json": registry, "database": ledgerFile, "sync folder": folderBytes} {
		if strings.Contains(string(content), "secret") {
			t.Errorf("a passphrase leaked into the %s", name)
		}
	}
	assertSound(t, []*machine{m}, folder)
}
