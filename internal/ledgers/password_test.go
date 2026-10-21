package ledgers

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"financeplus/internal/db"
)

const secret = "tr0ub4dor&3-unique-marker"

// lockedSetup returns a manager with a recorded failure delay and a session.
func lockedSetup(t *testing.T) (*Manager, *Session, *[]time.Duration) {
	t.Helper()
	m := newManager(t)
	var slept []time.Duration
	m.sleep = func(_ context.Context, d time.Duration) { slept = append(slept, d) }
	s := NewSession(m)
	t.Cleanup(func() { s.Close() })
	return m, s, &slept
}

func lockedOf(t *testing.T, m *Manager, id string) bool {
	t.Helper()
	for _, e := range mustList(t, m) {
		if e.ID == id {
			return e.Locked
		}
	}
	t.Fatalf("ledger %s not listed", id)
	return false
}

func changeCounter(t *testing.T, m *Manager, id string) string {
	t.Helper()
	v, ok, err := db.ReadMetaReadOnly(ctx, m.ledgerPath(id), db.MetaChangeCounter)
	if err != nil || !ok {
		t.Fatalf("change counter: %v %v", ok, err)
	}
	return v
}

func TestHashFormatAndParameters(t *testing.T) {
	h, err := hashPassword(secret)
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(h, "$")
	if len(parts) != 6 || parts[1] != "argon2id" || parts[2] != "v=19" || parts[3] != "m=65536,t=3,p=2" {
		t.Fatalf("unexpected encoding: %q", h)
	}
	if strings.Contains(h, secret) {
		t.Fatal("hash contains the password")
	}
	h2, _ := hashPassword(secret)
	if h == h2 {
		t.Error("two hashes of the same password must differ (random salt)")
	}
	if !verifyPassword(h, secret) || verifyPassword(h, secret+"x") || verifyPassword(h, "") {
		t.Error("verify must accept only the right password")
	}
}

func TestVerifyRejectsMalformedHashes(t *testing.T) {
	good, _ := hashPassword(secret)
	for _, bad := range []string{
		"", "plain", "$argon2id$v=19$m=65536,t=3,p=2$AAAA",
		strings.Replace(good, "argon2id", "argon2i", 1),
		strings.Replace(good, "m=65536", "m=99999999", 1), // absurd memory from a tampered file
		strings.Replace(good, "t=3", "t=0", 1),
		strings.Replace(good, "$v=19", "$v=18", 1),
	} {
		if verifyPassword(bad, secret) {
			t.Errorf("malformed hash accepted: %q", bad)
		}
	}
}

func TestPasswordRules(t *testing.T) {
	_, s, _ := lockedSetup(t)
	m := s.manager
	a := mustCreate(t, m, "Ana")
	for _, tc := range []struct {
		name, pw string
		want     error
	}{
		{"empty", "", ErrPasswordTooShort},
		{"five chars", "12345", ErrPasswordTooShort},
		{"five accented chars count as characters", "ãéíõü", ErrPasswordTooShort},
		{"too long", strings.Repeat("a", MaxPasswordLength+1), ErrPasswordTooLong},
		{"six chars ok", "123456", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := s.SetPassword(ctx, a.ID, tc.pw)
			if tc.want == nil {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
			if lockedOf(t, m, a.ID) {
				t.Error("a refused password must not lock the ledger")
			}
		})
	}
}

func TestSetChangeRemoveLifecycle(t *testing.T) {
	m, s, slept := lockedSetup(t)
	a := mustCreate(t, m, "Ana")
	counter0 := changeCounter(t, m, a.ID)

	// Not set yet: change and remove have nothing to act on.
	if _, err := s.ChangePassword(ctx, a.ID, "", "newpass1"); !errors.Is(err, ErrPasswordNotSet) {
		t.Fatalf("change on unlocked: %v", err)
	}
	if _, err := s.RemovePassword(ctx, a.ID, ""); !errors.Is(err, ErrPasswordNotSet) {
		t.Fatalf("remove on unlocked: %v", err)
	}

	e, err := s.SetPassword(ctx, a.ID, "first-pass")
	if err != nil || !e.Locked {
		t.Fatalf("set: %+v %v", e, err)
	}
	if !lockedOf(t, m, a.ID) {
		t.Fatal("List should report locked")
	}
	if changeCounter(t, m, a.ID) == counter0 {
		t.Error("setting the password must bump change_counter")
	}
	if _, err := s.SetPassword(ctx, a.ID, "other-pass"); !errors.Is(err, ErrPasswordAlreadySet) {
		t.Fatalf("set twice: %v", err)
	}

	// Wrong current password: generic error, delayed, nothing changes.
	for _, wrong := range []string{"", "nope-nope", "first-pas"} {
		if _, err := s.ChangePassword(ctx, a.ID, wrong, "second-pass"); !errors.Is(err, ErrPasswordInvalid) {
			t.Fatalf("change with %q: %v", wrong, err)
		}
		if _, err := s.RemovePassword(ctx, a.ID, wrong); !errors.Is(err, ErrPasswordInvalid) {
			t.Fatalf("remove with %q: %v", wrong, err)
		}
	}
	if len(*slept) != 6 {
		t.Errorf("each failed check should wait: slept %d times", len(*slept))
	}
	for _, d := range *slept {
		if d != DefaultFailDelay {
			t.Errorf("delay = %v, want %v", d, DefaultFailDelay)
		}
	}
	if !lockedOf(t, m, a.ID) {
		t.Fatal("failed attempts must not unlock")
	}

	// A bad new password is refused (current right) and the old one stays valid.
	if _, err := s.ChangePassword(ctx, a.ID, "first-pass", "123"); !errors.Is(err, ErrPasswordTooShort) {
		t.Fatalf("change to short: %v", err)
	}
	if _, err := s.Open(ctx, a.ID, "first-pass"); err != nil {
		t.Fatalf("old password should still work: %v", err)
	}
	s.Close()

	if _, err := s.ChangePassword(ctx, a.ID, "first-pass", "second-pass"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Open(ctx, a.ID, "first-pass"); !errors.Is(err, ErrPasswordInvalid) {
		t.Fatalf("old password after change: %v", err)
	}
	if _, err := s.Open(ctx, a.ID, "second-pass"); err != nil {
		t.Fatalf("new password: %v", err)
	}

	// Remove while the ledger is the open one: it stays open and becomes unlocked.
	e, err = s.RemovePassword(ctx, a.ID, "second-pass")
	if err != nil || e.Locked || s.Current().Locked {
		t.Fatalf("remove: %+v %v", e, err)
	}
	s.Close()
	if lockedOf(t, m, a.ID) {
		t.Fatal("still locked after remove")
	}
	if _, err := s.Open(ctx, a.ID, ""); err != nil {
		t.Fatalf("open after remove needs no password: %v", err)
	}
	if _, ok, _ := db.ReadMetaReadOnly(ctx, m.ledgerPath(a.ID), db.MetaOpenPassword); ok {
		t.Error("the hash should be gone from meta")
	}
}

func TestOpenLockedLedger(t *testing.T) {
	m, s, slept := lockedSetup(t)
	a := mustCreate(t, m, "Ana")
	if _, err := s.SetPassword(ctx, a.ID, "open-sesame"); err != nil {
		t.Fatal(err)
	}
	before := mustList(t, m)[0].LastOpened

	for _, tc := range []struct {
		name, pw string
		wantErr  bool
	}{
		{"missing", "", true},
		{"wrong", "open-sesamE", true},
		{"prefix", "open", true},
		{"right", "open-sesame", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s.Close()
			n := len(*slept)
			e, err := s.Open(ctx, a.ID, tc.pw)
			if tc.wantErr {
				if !errors.Is(err, ErrPasswordInvalid) {
					t.Fatalf("err = %v", err)
				}
				if s.Current() != nil {
					t.Error("a failed check must leave nothing open")
				}
				if len(*slept) != n+1 {
					t.Error("failed open must wait the failure delay")
				}
				if !mustList(t, m)[0].LastOpened.Equal(before) {
					t.Error("a failed open must not stamp last-opened")
				}
				return
			}
			if err != nil || !e.Locked || s.Current() == nil {
				t.Fatalf("open: %+v %v", e, err)
			}
			if len(*slept) != n {
				t.Error("a correct password must not wait")
			}
		})
	}
}

func TestFailureDelayIsReallyWaitedWhenNotInjected(t *testing.T) {
	m := newManager(t)
	m.SetFailureDelay(40 * time.Millisecond)
	s := NewSession(m)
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
	m, s, _ := lockedSetup(t)
	a := mustCreate(t, m, "Ana")
	b := mustCreate(t, m, "Bruna")
	c := mustCreate(t, m, "Carla")
	if _, err := s.SetPassword(ctx, a.ID, "ana-secret"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetPassword(ctx, b.ID, "bruna-secret"); err != nil {
		t.Fatal(err)
	}

	if _, err := s.Open(ctx, b.ID, "ana-secret"); !errors.Is(err, ErrPasswordInvalid) {
		t.Fatalf("Ana's password opened Bruna's ledger: %v", err)
	}
	if _, err := s.RemovePassword(ctx, b.ID, "ana-secret"); !errors.Is(err, ErrPasswordInvalid) {
		t.Fatalf("Ana's password removed Bruna's lock: %v", err)
	}
	// An unlocked ledger ignores whatever password is passed.
	if _, err := s.Open(ctx, c.ID, "anything"); err != nil {
		t.Fatalf("unlocked ledger: %v", err)
	}
	// Switching: Ana (right password) then Bruna still asks.
	if _, err := s.Open(ctx, a.ID, "ana-secret"); err != nil {
		t.Fatal(err)
	}
	s.Close()
	if _, err := s.Open(ctx, b.ID, ""); !errors.Is(err, ErrPasswordInvalid) {
		t.Fatalf("Bruna opened without password after Ana: %v", err)
	}
	if _, err := s.Open(ctx, b.ID, "bruna-secret"); err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, e := range mustList(t, m) {
		got[e.Name] = e.Locked
	}
	if !got["Ana"] || !got["Bruna"] || got["Carla"] {
		t.Errorf("locked flags = %v", got)
	}
}

func TestLockedStateSurvivesRegistryRebuild(t *testing.T) {
	m, s, _ := lockedSetup(t)
	a := mustCreate(t, m, "Ana")
	b := mustCreate(t, m, "Bruna")
	if _, err := s.SetPassword(ctx, a.ID, "ana-secret"); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(m.registryPath()); err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, e := range mustList(t, m) {
		got[e.ID] = e.Locked
	}
	if !got[a.ID] || got[b.ID] {
		t.Fatalf("after rebuild: %v", got)
	}
	// A damaged registry file takes the same path.
	if err := os.WriteFile(m.registryPath(), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if !lockedOf(t, m, a.ID) || lockedOf(t, m, b.ID) {
		t.Fatal("lock state wrong after damaged registry")
	}
	// The registry file never stores the lock state or any secret.
	data, _ := os.ReadFile(m.registryPath())
	if strings.Contains(string(data), "argon2") || strings.Contains(string(data), "locked") {
		t.Errorf("registry leaks lock data: %s", data)
	}
}

func TestNoPlaintextInDatabaseFileOrLogs(t *testing.T) {
	var logs bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(prev) })

	m, s, _ := lockedSetup(t)
	a := mustCreate(t, m, "Ana")
	if _, err := s.SetPassword(ctx, a.ID, secret); err != nil {
		t.Fatal(err)
	}
	_, _ = s.Open(ctx, a.ID, secret+"wrong")
	if _, err := s.ChangePassword(ctx, a.ID, secret+"wrong", "other-secret"); err == nil {
		t.Fatal("expected failure")
	}
	hash, ok, err := db.ReadMetaReadOnly(ctx, m.ledgerPath(a.ID), db.MetaOpenPassword)
	if err != nil || !ok {
		t.Fatal(err)
	}
	if _, err := s.Open(ctx, a.ID, secret); err != nil {
		t.Fatal(err)
	}
	// A snapshot (VACUUM INTO) carries the hash, so the lock travels with sync.
	conn, _ := s.DB()
	snap := filepath.Join(t.TempDir(), "snap.db")
	if err := db.Backup(ctx, conn, snap); err != nil {
		t.Fatal(err)
	}
	if got, ok, _ := db.ReadMetaReadOnly(ctx, snap, db.MetaOpenPassword); !ok || got != hash {
		t.Error("snapshot should carry the hash")
	}
	s.Close() // checkpoints the WAL into the main file

	for _, p := range []string{m.ledgerPath(a.ID), m.ledgerPath(a.ID) + "-wal", snap} {
		data, err := os.ReadFile(p)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(data, []byte(secret)) {
			t.Errorf("plaintext password found in %s", filepath.Base(p))
		}
	}
	if bytes.Contains(logs.Bytes(), []byte(secret)) || bytes.Contains(logs.Bytes(), []byte(hash)) ||
		strings.Contains(logs.String(), "argon2id") {
		t.Errorf("password or hash leaked into logs:\n%s", logs.String())
	}
}
