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

func (m *machine) vault() *memVault { return m.session.Manager().Vault().(*memVault) }

func (m *machine) entry() ledgers.Entry {
	m.t.Helper()
	l, err := m.session.Manager().List(context.Background())
	if err != nil {
		m.t.Fatal(err)
	}
	for _, e := range l {
		if e.ID == m.ledger.ID {
			return e
		}
	}
	m.t.Fatal("ledger not listed")
	return ledgers.Entry{}
}

// The first send of a ledger without a password gives it one: the typed passphrase becomes the
// ledger password, stored only after the send worked.
func TestTheFirstSendGivesTheLedgerItsPassword(t *testing.T) {
	m, folder := setup(t)
	_, err := m.syncer.Send(context.Background(), "", false)
	wantCode(t, err, ErrPassphraseRequired)
	_, err = m.syncer.Send(context.Background(), "short", false)
	wantCode(t, err, ErrPassphraseTooShort)
	if _, ok, _ := m.vault().Recall(m.ledger.ID); ok || m.entry().HasPassword {
		t.Fatal("a failed send stored a password")
	}
	m.mustSend(pass)
	if v, ok, _ := m.vault().Recall(m.ledger.ID); !ok || v != pass {
		t.Errorf("keyring = %q, %v", v, ok)
	}
	if e := m.entry(); !e.HasPassword || !e.AskPassword {
		t.Errorf("entry = %+v", e)
	}
	if info, _ := m.syncer.Passphrase(); !info.Available || !info.Remembered {
		t.Errorf("info = %+v", info)
	}

	// Used without asking, from then on.
	m.rename("Ana 2")
	if out, err := m.syncer.Send(context.Background(), "", false); err != nil || out != OutcomeSent {
		t.Fatalf("send with the ledger password = %q, %v", out, err)
	}
	decryptFolderFile(t, folder, m.ledger.ID, pass)
	assertSound(t, []*machine{m}, folder)
}

// A ledger that already has a password sends its first file with it, without asking.
func TestALedgerWithAPasswordSendsWithIt(t *testing.T) {
	m, folder := setup(t)
	if _, err := m.session.SetPassword(context.Background(), m.ledger.ID, pass); err != nil {
		t.Fatal(err)
	}
	if out, err := m.syncer.Send(context.Background(), "", false); err != nil || out != OutcomeSent {
		t.Fatalf("send = %q, %v", out, err)
	}
	decryptFolderFile(t, folder, m.ledger.ID, pass)
	assertSound(t, []*machine{m}, folder)
}

// A password missing from the keyring is asked once, checked against the folder file and stored.
func TestAPasswordMissingFromTheKeyringIsAskedAndStored(t *testing.T) {
	m, folder := setup(t)
	m.mustSend(pass)
	delete(m.vault().entries, m.ledger.ID)
	m.rename("Ana 2")
	_, err := m.syncer.Send(context.Background(), "", false)
	wantCode(t, err, ErrPassphraseRequired)
	_, err = m.syncer.Send(context.Background(), "not the password", false)
	wantCode(t, err, ErrPassphraseWrong)
	if _, ok, _ := m.vault().Recall(m.ledger.ID); ok {
		t.Fatal("a wrong password was stored")
	}
	m.mustSend(pass)
	if v, _, _ := m.vault().Recall(m.ledger.ID); v != pass {
		t.Errorf("keyring = %q", v)
	}
	assertSound(t, []*machine{m}, folder)
}

// Turning sync off keeps the password: it belongs to the ledger, not to the folder file.
func TestDisableKeepsTheLedgerPassword(t *testing.T) {
	m, folder := setup(t)
	m.mustSend(pass)
	if err := m.syncer.Disable(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := m.vault().Recall(m.ledger.ID); !ok || !m.entry().HasPassword {
		t.Error("disabling sync dropped the ledger password")
	}
	assertSound(t, []*machine{m}, folder)
}

func TestTwoLedgersNeverShareAnEntry(t *testing.T) {
	m, folder := setup(t)
	v := m.vault()
	if err := v.Remember("some-other-ledger", "another passphrase"); err != nil {
		t.Fatal(err)
	}
	m.mustSend(pass)
	if got, _, _ := v.Recall("some-other-ledger"); got != "another passphrase" {
		t.Errorf("the other ledger's entry became %q", got)
	}
	assertSound(t, []*machine{m}, folder)
}

func TestSyncWorksWhenTheKeyringIsUnavailable(t *testing.T) {
	m, folder := setup(t)
	m.vault().unavailable = true
	if info, err := m.syncer.Passphrase(); err != nil || info.Available || info.Remembered {
		t.Errorf("info = %+v, %v", info, err)
	}
	// The send stands; the password is simply asked again next time.
	m.mustSend(pass)
	decryptFolderFile(t, folder, m.ledger.ID, pass)
	m.rename("Ana 2")
	_, err := m.syncer.Send(context.Background(), "", false)
	wantCode(t, err, ErrPassphraseRequired)
	m.mustSend(pass)
	if err := m.syncer.Disable(context.Background()); err != nil {
		t.Errorf("disable with a broken keyring: %v", err)
	}
	assertSound(t, []*machine{m}, folder)
}

func TestChangeOnAThenBWithTheOldPassword(t *testing.T) {
	a, b, folderA, folderB := pair(t)
	a.vault().Remember(a.ledger.ID, pass)
	b.vault().Remember(b.ledger.ID, pass)

	newPass := "the brand new passphrase"
	if err := a.syncer.ChangePassphrase(context.Background(), pass, newPass); err != nil {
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

	// B still holds the old one: the receive fails and the entry is kept.
	_, err := b.syncer.Receive(context.Background(), "", false)
	wantCode(t, err, ErrPassphraseWrong)
	if v, _, _ := b.vault().Recall(b.ledger.ID); v != pass {
		t.Errorf("B's entry changed to %q after a failure", v)
	}
	if b.displayName() != "Ana" || len(b.backups(ledgers.SnapshotBeforePull)) != 0 {
		t.Error("B was touched")
	}
	// Typing the new one receives and replaces the entry.
	if res, err := b.syncer.Receive(context.Background(), newPass, false); err != nil || res.Outcome != OutcomeReceived {
		t.Fatalf("receive with the new one = %+v, %v", res, err)
	}
	if v, _, _ := b.vault().Recall(b.ledger.ID); v != newPass {
		t.Errorf("B's entry = %q, want the new one", v)
	}
	// And from then on it is used without asking.
	b.rename("Ana (B)")
	if out, err := b.syncer.Send(context.Background(), "", false); err != nil || out != OutcomeSent {
		t.Fatalf("B's send = %q, %v", out, err)
	}
	assertSound(t, []*machine{a, b}, folderA, folderB)
}

func TestChangeAskedWithTheWrongCurrentPassphraseOrABadNewOne(t *testing.T) {
	m, folder := setup(t)
	m.mustSend(pass)
	before, _ := os.ReadFile(filepath.Join(folder, FileName(m.ledger.ID)))
	err := m.syncer.ChangePassphrase(context.Background(), "wrong one here", "a good new passphrase")
	wantCode(t, err, ErrPassphraseWrong)
	err = m.syncer.ChangePassphrase(context.Background(), pass, "short")
	wantCode(t, err, ErrPassphraseTooShort)
	err = m.syncer.ChangePassphrase(context.Background(), "", "a good new passphrase")
	wantCode(t, err, ErrPassphraseRequired)
	if after, _ := os.ReadFile(filepath.Join(folder, FileName(m.ledger.ID))); !bytes.Equal(before, after) {
		t.Error("a refused change wrote something")
	}
	if v, _, _ := m.vault().Recall(m.ledger.ID); v != pass {
		t.Errorf("a refused change touched the keyring: %q", v)
	}
	assertSound(t, []*machine{m}, folder)
}

func TestChangeIsAllowedWithLocalChangesAndRefusedInOtherStates(t *testing.T) {
	ctx := context.Background()
	// local_changes: allowed, and the local changes go with it.
	m, folder := setup(t)
	m.mustSend(pass)
	m.rename("Ana 2")
	if err := m.syncer.ChangePassphrase(ctx, pass, "another new passphrase"); err != nil {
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
	err := b.syncer.ChangePassphrase(ctx, pass, "yet another passphrase")
	wantCode(t, err, ErrRemoteChanged)
	// both_changed
	b.rename("Ana (B)")
	err = b.syncer.ChangePassphrase(ctx, pass, "yet another passphrase")
	wantCode(t, err, ErrBothChanged)
	// not sent yet: there is no file to change
	n, _ := setup(t)
	err = n.syncer.ChangePassphrase(ctx, pass, "yet another passphrase")
	wantCode(t, err, ErrRemoteMissing)
	assertSound(t, []*machine{a, b}, folderA, folderB)
}

// Once the folder file exists, the picker's change and remove point to the sync screen.
func TestThePickerDoesNotChangeTheSyncedPassword(t *testing.T) {
	ctx := context.Background()
	m, folder := setup(t)
	m.mustSend(pass)
	_, err := m.session.ChangePassword(ctx, m.ledger.ID, pass, "another new passphrase")
	wantCode(t, err, ledgers.ErrPasswordSynced)
	_, err = m.session.RemovePassword(ctx, m.ledger.ID, pass)
	wantCode(t, err, ledgers.ErrPasswordSynced)
	if v, _, _ := m.vault().Recall(m.ledger.ID); v != pass {
		t.Errorf("keyring = %q", v)
	}
	assertSound(t, []*machine{m}, folder)
}

func TestTheLedgerPasswordIsNeverLoggedOrWrittenOutsideTheKeyring(t *testing.T) {
	var logs bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(old) })

	secret := "vault-secret-phrase"
	m, folder := setup(t)
	m.mustSend(secret)
	m.rename("Ana 2")
	if _, err := m.syncer.Send(context.Background(), "", false); err != nil {
		t.Fatal(err)
	}
	if err := m.syncer.ChangePassphrase(context.Background(), secret, "second-vault-secret"); err != nil {
		t.Fatal(err)
	}
	m.vault().unavailable = true
	m.rename("Ana 3")
	if _, err := m.syncer.Send(context.Background(), "second-vault-secret", false); err != nil { // the keyring refuses; the send stands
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

// A receive on a computer where the ledger has no password asks for it, and the one that decrypted
// the file becomes the ledger password here, asked to open.
func TestAReceiveWithoutAPasswordHereAdoptsIt(t *testing.T) {
	a, b, folderA, folderB := pair(t)
	delete(b.vault().entries, b.ledger.ID)
	b.clearPasswordMarker() // as after an add on a computer whose keyring refused
	aSendsV2(t, a, b, folderA, folderB)
	_, err := b.syncer.Receive(context.Background(), "", false)
	wantCode(t, err, ErrPassphraseRequired)
	b.mustReceive(pass)
	if v, ok, _ := b.vault().Recall(b.ledger.ID); !ok || v != pass {
		t.Errorf("keyring = %q, %v", v, ok)
	}
	if e := b.entry(); !e.HasPassword || !e.AskPassword {
		t.Errorf("entry = %+v", e)
	}
	assertSound(t, []*machine{a, b}, folderA, folderB)
}

// clearPasswordMarker drops the ledger's password marker from this machine's registry.
func (m *machine) clearPasswordMarker() {
	m.t.Helper()
	path := filepath.Join(m.dataDir, "ledgers.json")
	data, err := os.ReadFile(path)
	if err != nil {
		m.t.Fatal(err)
	}
	data = bytes.ReplaceAll(data, []byte(`"hasPassword": true,`), nil)
	data = bytes.ReplaceAll(data, []byte(`"askPassword": true,`), nil)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		m.t.Fatal(err)
	}
	if m.entry().HasPassword {
		m.t.Fatal("marker still there")
	}
}

// A machine without a keyring keeps using an encrypted ledger: the password is asked at every
// receive and nothing is stored, so the ledger here stays without the "has password" marker.
func TestReceiveAndAddWithoutAKeyringAskEveryTime(t *testing.T) {
	a, folderA := setup(t)
	a.mustSend(pass)

	b := newMachine(t)
	b.session.Manager().Vault().(*memVault).unavailable = true
	folderB := t.TempDir()
	deliver(t, folderA, folderB, a)
	_, err := addTo(b, folderB, "", false)
	wantCode(t, err, ErrPassphraseRequired)
	entry, err := addTo(b, folderB, pass, false)
	if err != nil {
		t.Fatalf("add: %v", err)
	}
	if entry.HasPassword || entry.Locked {
		t.Errorf("entry = %+v", entry)
	}
	if _, err := b.session.Open(context.Background(), entry.ID, ""); err != nil {
		t.Fatal(err)
	}
	b.ledger = entry

	aSendsV2(t, a, b, folderA, folderA)
	deliver(t, folderA, folderB, a)
	_, err = b.receive("")
	wantCode(t, err, ErrPassphraseRequired)
	b.mustReceive(pass)
	if b.entry().HasPassword || len(b.vault().entries) != 0 {
		t.Error("a machine without a keyring stored the password")
	}
	b.rename("Ana (B)")
	_, err = b.send("")
	wantCode(t, err, ErrPassphraseRequired)
	b.mustSend(pass)
	assertSound(t, []*machine{a, b}, folderA, folderB)
}
