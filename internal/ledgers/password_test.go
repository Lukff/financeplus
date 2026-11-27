package ledgers

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"

	"financeplus/internal/config"
	"financeplus/internal/db"
)

const secret = "tr0ub4dor&3-unique-marker"

// memVault stands in for the OS keyring.
type memVault struct {
	entries     map[string]string
	unavailable bool
}

func newMemVault() *memVault { return &memVault{entries: map[string]string{}} }

func (v *memVault) Remember(id, p string) error {
	if v.unavailable {
		return config.ErrKeyringUnavailable
	}
	v.entries[id] = p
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

// lockedSetup returns a manager with a keyring and a recorded failure delay, and a session.
func lockedSetup(t *testing.T) (*Manager, *Session, *memVault, *[]time.Duration) {
	t.Helper()
	m := newManager(t)
	v := newMemVault()
	m.SetVault(v)
	var slept []time.Duration
	m.sleep = func(_ context.Context, d time.Duration) { slept = append(slept, d) }
	s := NewSession(m)
	t.Cleanup(func() { s.Close() })
	return m, s, v, &slept
}

func entryOf(t *testing.T, m *Manager, id string) Entry {
	t.Helper()
	for _, e := range mustList(t, m) {
		if e.ID == id {
			return e
		}
	}
	t.Fatalf("ledger %s not listed", id)
	return Entry{}
}

func changeCounter(t *testing.T, m *Manager, id string) string {
	t.Helper()
	v, ok, err := db.ReadMetaReadOnly(ctx, m.ledgerPath(id), db.MetaChangeCounter)
	if err != nil || !ok {
		t.Fatalf("change counter: %v %v", ok, err)
	}
	return v
}

func TestPasswordRules(t *testing.T) {
	_, s, _, _ := lockedSetup(t)
	a := mustCreate(t, s.Manager(), "Ana")
	cases := []struct {
		name, pw string
		want     error
	}{
		{"empty", "", ErrPasswordTooShort},
		{"seven", "1234567", ErrPasswordTooShort},
		{"seven accented", "açãoéíó", ErrPasswordTooShort},
		{"eight", "12345678", nil},
		{"too long", strings.Repeat("x", MaxPasswordLength+1), ErrPasswordTooLong},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := s.SetPassword(ctx, a.ID, c.pw)
			if c.want == nil {
				if err != nil {
					t.Fatal(err)
				}
				if _, err := s.RemovePassword(ctx, a.ID, c.pw); err != nil {
					t.Fatal(err)
				}
				return
			}
			if !errors.Is(err, c.want) {
				t.Errorf("err = %v, want %v", err, c.want)
			}
		})
	}
}

func TestSetChangeRemoveLifecycle(t *testing.T) {
	m, s, v, slept := lockedSetup(t)
	a := mustCreate(t, m, "Ana")
	before := changeCounter(t, m, a.ID)

	e, err := s.SetPassword(ctx, a.ID, "first-one")
	if err != nil {
		t.Fatal(err)
	}
	if !e.HasPassword || !e.AskPassword || !e.Locked {
		t.Errorf("after set = %+v", e)
	}
	if v.entries[a.ID] != "first-one" {
		t.Errorf("keyring = %q", v.entries[a.ID])
	}
	if !entryOf(t, m, a.ID).Locked {
		t.Error("List does not show the lock")
	}
	if _, err := s.SetPassword(ctx, a.ID, "another-one"); !errors.Is(err, ErrPasswordAlreadySet) {
		t.Errorf("set twice = %v", err)
	}

	if _, err := s.ChangePassword(ctx, a.ID, "wrong-one", "second-one"); !errors.Is(err, ErrPasswordInvalid) {
		t.Errorf("change with a wrong current = %v", err)
	}
	if len(*slept) != 1 {
		t.Errorf("failure delays = %d, want 1", len(*slept))
	}
	if _, err := s.ChangePassword(ctx, a.ID, "first-one", "short"); !errors.Is(err, ErrPasswordTooShort) {
		t.Errorf("change to a short one = %v", err)
	}
	if _, err := s.ChangePassword(ctx, a.ID, "first-one", "second-one"); err != nil {
		t.Fatal(err)
	}
	if v.entries[a.ID] != "second-one" {
		t.Errorf("keyring after change = %q", v.entries[a.ID])
	}

	if _, err := s.RemovePassword(ctx, a.ID, "first-one"); !errors.Is(err, ErrPasswordInvalid) {
		t.Errorf("remove with the old one = %v", err)
	}
	e, err = s.RemovePassword(ctx, a.ID, "second-one")
	if err != nil {
		t.Fatal(err)
	}
	if e.HasPassword || e.AskPassword || e.Locked {
		t.Errorf("after remove = %+v", e)
	}
	if _, ok := v.entries[a.ID]; ok {
		t.Error("keyring entry left after remove")
	}
	if _, err := s.RemovePassword(ctx, a.ID, "second-one"); !errors.Is(err, ErrPasswordNotSet) {
		t.Errorf("remove twice = %v", err)
	}
	if _, err := s.ChangePassword(ctx, a.ID, "x", "second-one"); !errors.Is(err, ErrPasswordNotSet) {
		t.Errorf("change without one = %v", err)
	}
	// The password is not ledger data: nothing was written to the ledger file.
	if after := changeCounter(t, m, a.ID); after != before {
		t.Errorf("change counter %s -> %s", before, after)
	}
}

func TestOpenAsksOnlyWhenThisMachineAsks(t *testing.T) {
	m, s, _, slept := lockedSetup(t)
	a := mustCreate(t, m, "Ana")
	if _, err := s.SetPassword(ctx, a.ID, "open-sesame"); err != nil {
		t.Fatal(err)
	}
	for _, typed := range []string{"", "wrong-one"} {
		if _, err := s.Open(ctx, a.ID, typed); !errors.Is(err, ErrPasswordInvalid) {
			t.Errorf("open with %q = %v", typed, err)
		}
	}
	if s.Current() != nil {
		t.Error("a failed open left a ledger open")
	}
	if len(*slept) != 2 {
		t.Errorf("failure delays = %d, want 2", len(*slept))
	}
	e, err := s.Open(ctx, a.ID, "open-sesame")
	if err != nil || e.PasswordLost {
		t.Fatalf("open = %+v, %v", e, err)
	}
	s.Close()

	// Turning asking off lowers the lock: it needs the current password.
	if _, err := s.SetAskPassword(ctx, a.ID, false, "wrong-one"); !errors.Is(err, ErrPasswordInvalid) {
		t.Errorf("ask off with a wrong one = %v", err)
	}
	e, err = s.SetAskPassword(ctx, a.ID, false, "open-sesame")
	if err != nil {
		t.Fatal(err)
	}
	if !e.HasPassword || e.AskPassword || e.Locked {
		t.Errorf("ask off = %+v", e)
	}
	if _, err := s.Open(ctx, a.ID, ""); err != nil {
		t.Errorf("open with asking off = %v", err)
	}
	s.Close()
	if e, err = s.SetAskPassword(ctx, a.ID, true, ""); err != nil || !e.Locked {
		t.Errorf("ask on = %+v, %v", e, err)
	}
	b := mustCreate(t, m, "Bruna")
	if _, err := s.SetAskPassword(ctx, b.ID, true, ""); !errors.Is(err, ErrPasswordNotSet) {
		t.Errorf("ask on without a password = %v", err)
	}
}

// A current password is compared, never checked against the length rules, so a stricter rule can
// never lock a ledger out.
func TestCurrentPasswordIsNeverRefusedForItsLength(t *testing.T) {
	m, s, v, _ := lockedSetup(t)
	a := mustCreate(t, m, "Ana")
	if _, err := s.SetPassword(ctx, a.ID, "long-enough"); err != nil {
		t.Fatal(err)
	}
	v.entries[a.ID] = "short" // as if set under an older rule
	if _, err := s.Open(ctx, a.ID, "short"); err != nil {
		t.Errorf("open = %v", err)
	}
	if _, err := s.RemovePassword(ctx, a.ID, "short"); err != nil {
		t.Errorf("remove = %v", err)
	}
}

func TestPasswordMissingFromTheKeyring(t *testing.T) {
	m, s, v, _ := lockedSetup(t)
	local := mustCreate(t, m, "Local")
	synced := mustCreate(t, m, "Synced")
	for _, e := range []Entry{local, synced} {
		if _, err := s.SetPassword(ctx, e.ID, "open-sesame"); err != nil {
			t.Fatal(err)
		}
	}
	if err := m.SetSync(ctx, synced.ID, &SyncState{Folder: t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	v.entries = map[string]string{} // the vault was cleared

	// Never synced: nothing to check against, so it opens, says so and forgets the marker.
	e, err := s.Open(ctx, local.ID, "")
	if err != nil || !e.PasswordLost || e.HasPassword {
		t.Errorf("open local = %+v, %v", e, err)
	}
	if entryOf(t, m, local.ID).HasPassword {
		t.Error("the marker of a never-synced ledger survived")
	}
	// Synced: it opens too, but the marker stays; the folder file can confirm the password later.
	e, err = s.Open(ctx, synced.ID, "")
	if err != nil || !e.PasswordLost || !e.HasPassword {
		t.Errorf("open synced = %+v, %v", e, err)
	}
	if !entryOf(t, m, synced.ID).HasPassword {
		t.Error("the marker of a synced ledger was dropped")
	}
	s.Close()
	if _, err := s.ChangePassword(ctx, synced.ID, "open-sesame", "new-secret"); !errors.Is(err, ErrPasswordLost) {
		t.Errorf("change with nothing stored = %v", err)
	}
}

func TestPasswordMissingWithAskingOff(t *testing.T) {
	m, s, v, _ := lockedSetup(t)
	a := mustCreate(t, m, "Ana")
	if _, err := s.SetPassword(ctx, a.ID, "open-sesame"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetAskPassword(ctx, a.ID, false, "open-sesame"); err != nil {
		t.Fatal(err)
	}
	delete(v.entries, a.ID)
	e, err := s.Open(ctx, a.ID, "")
	if err != nil || !e.PasswordLost || e.HasPassword {
		t.Errorf("open = %+v, %v", e, err)
	}
}

// A keyring that does not answer while a ledger has a password fails closed: the ledger does not
// open silently, whatever this machine's asking setting is.
func TestUnavailableKeyringFailsClosed(t *testing.T) {
	m, s, v, _ := lockedSetup(t)
	asked := mustCreate(t, m, "Asked")
	quiet := mustCreate(t, m, "Quiet")
	plain := mustCreate(t, m, "Plain")
	for _, e := range []Entry{asked, quiet} {
		if _, err := s.SetPassword(ctx, e.ID, "open-sesame"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.SetAskPassword(ctx, quiet.ID, false, "open-sesame"); err != nil {
		t.Fatal(err)
	}
	v.unavailable = true
	for _, e := range []Entry{asked, quiet} {
		if _, err := s.Open(ctx, e.ID, "open-sesame"); !errors.Is(err, config.ErrKeyringUnavailable) {
			t.Errorf("open %s = %v", e.Name, err)
		}
	}
	if _, err := s.Open(ctx, plain.ID, ""); err != nil {
		t.Errorf("a ledger without a password needs no keyring: %v", err)
	}
	if _, err := s.SetPassword(ctx, plain.ID, "open-sesame"); !errors.Is(err, config.ErrKeyringUnavailable) {
		t.Errorf("set without a keyring = %v", err)
	}
	if entryOf(t, m, plain.ID).HasPassword {
		t.Error("a failed set left a marker")
	}
}

func TestFailureDelayIsReallyWaitedWhenNotInjected(t *testing.T) {
	m := newManager(t)
	m.SetVault(newMemVault())
	m.SetFailureDelay(40 * time.Millisecond)
	s := NewSession(m)
	t.Cleanup(func() { s.Close() })
	a := mustCreate(t, m, "Ana")
	if _, err := s.SetPassword(ctx, a.ID, "open-sesame"); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if _, err := s.Open(ctx, a.ID, "wrong-one"); !errors.Is(err, ErrPasswordInvalid) {
		t.Fatal(err)
	}
	if time.Since(start) < 40*time.Millisecond {
		t.Error("the answer came before the delay")
	}
}

func TestPasswordsNeverMixBetweenLedgers(t *testing.T) {
	m, s, _, _ := lockedSetup(t)
	a := mustCreate(t, m, "Ana")
	b := mustCreate(t, m, "Bruna")
	c := mustCreate(t, m, "Carla")
	if _, err := s.SetPassword(ctx, a.ID, "ana-secret"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetPassword(ctx, b.ID, "bruna-secret"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Open(ctx, a.ID, "bruna-secret"); !errors.Is(err, ErrPasswordInvalid) {
		t.Errorf("A with B's password = %v", err)
	}
	if _, err := s.Open(ctx, b.ID, "bruna-secret"); err != nil {
		t.Errorf("B = %v", err)
	}
	if _, err := s.Open(ctx, c.ID, ""); err != nil {
		t.Errorf("C without a password = %v", err)
	}
	if entryOf(t, m, c.ID).Locked {
		t.Error("C shows a lock")
	}
}

func TestRebuiltRegistryFindsPasswordsInTheKeyring(t *testing.T) {
	m, s, _, _ := lockedSetup(t)
	a := mustCreate(t, m, "Ana")
	b := mustCreate(t, m, "Bruna")
	if _, err := s.SetPassword(ctx, a.ID, "open-sesame"); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(m.registryPath()); err != nil {
		t.Fatal(err)
	}
	if !entryOf(t, m, a.ID).Locked || entryOf(t, m, b.ID).Locked {
		t.Error("rebuilt registry lost or invented a lock")
	}
}

func TestDeleteForgetsThePassword(t *testing.T) {
	m, s, v, _ := lockedSetup(t)
	a := mustCreate(t, m, "Ana")
	if _, err := s.SetPassword(ctx, a.ID, "open-sesame"); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(ctx, a.ID, "Ana"); err != nil {
		t.Fatal(err)
	}
	if _, ok := v.entries[a.ID]; ok {
		t.Error("keyring entry left after delete")
	}
}

// Old ledgers kept the Argon2id hash in meta; opening one drops it and does not ask for it.
func TestOldOpenPasswordHashIsDropped(t *testing.T) {
	m, s, _, _ := lockedSetup(t)
	a := mustCreate(t, m, "Ana")
	os.Remove(m.ledgerPath(a.ID))
	conn, err := db.MigrateUpTo(ctx, m.ledgerPath(a.ID), 21)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SetMeta(ctx, conn, db.MetaLedgerID, a.ID); err != nil {
		t.Fatal(err)
	}
	if err := db.SetMeta(ctx, conn, db.MetaDisplayName, "Ana"); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(`INSERT INTO meta(key, value) VALUES ('open_password_hash', '$argon2id$old')`); err != nil {
		t.Fatal(err)
	}
	conn.Close()
	if _, err := s.Open(ctx, a.ID, ""); err != nil {
		t.Fatalf("open = %v", err)
	}
	s.Close()
	if _, ok, _ := db.ReadMetaReadOnly(ctx, m.ledgerPath(a.ID), "open_password_hash"); ok {
		t.Error("the old hash is still in meta")
	}
}

func TestNoPlaintextInLedgerRegistryOrLogs(t *testing.T) {
	var logs bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(prev) })

	m, s, _, _ := lockedSetup(t)
	a := mustCreate(t, m, "Ana")
	if _, err := s.SetPassword(ctx, a.ID, secret); err != nil {
		t.Fatal(err)
	}
	_, _ = s.Open(ctx, a.ID, secret+"wrong")
	if _, err := s.Open(ctx, a.ID, secret); err != nil {
		t.Fatal(err)
	}
	s.Close()
	for _, p := range []string{m.ledgerPath(a.ID), m.ledgerPath(a.ID) + "-wal", m.registryPath()} {
		data, err := os.ReadFile(p)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(data, []byte(secret)) {
			t.Errorf("plaintext password found in %s", p)
		}
	}
	if strings.Contains(logs.String(), secret) {
		t.Error("plaintext password found in the logs")
	}
}
