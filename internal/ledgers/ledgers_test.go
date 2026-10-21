package ledgers

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/db"
)

var ctx = context.Background()

// newManager returns a manager whose clock advances one minute per call, so "last opened"
// ordering is deterministic.
func newManager(t *testing.T) *Manager {
	t.Helper()
	m := NewManager(t.TempDir())
	clock := time.Date(2026, 10, 21, 9, 0, 0, 0, time.UTC)
	m.now = func() time.Time {
		clock = clock.Add(time.Minute)
		return clock
	}
	return m
}

func mustCreate(t *testing.T, m *Manager, name string) Entry {
	t.Helper()
	e, err := m.Create(ctx, name)
	if err != nil {
		t.Fatalf("Create(%q): %v", name, err)
	}
	return e
}

func names(entries []Entry) []string {
	var out []string
	for _, e := range entries {
		out = append(out, e.Name)
	}
	return out
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestCreateSeedsADatabaseNamedAfterTheLedgerID(t *testing.T) {
	m := newManager(t)
	e := mustCreate(t, m, "  Personal ")
	if e.Name != "Personal" {
		t.Errorf("name = %q, want trimmed", e.Name)
	}
	path := filepath.Join(m.dataDir, "ledgers", e.ID+".db")
	info, err := db.Inspect(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if info.LedgerID != e.ID || info.Name != "Personal" {
		t.Errorf("file identity = %+v, entry = %+v", info, e)
	}
}

func TestCreateRejectsBadNames(t *testing.T) {
	m := newManager(t)
	mustCreate(t, m, "Family")
	tests := []struct {
		name string
		in   string
		want error
	}{
		{"empty", "", ErrNameEmpty},
		{"blank", "   ", ErrNameEmpty},
		{"too long", strings.Repeat("a", MaxNameLength+1), ErrNameTooLong},
		{"duplicate", "Family", ErrNameTaken},
		{"duplicate in another case", "fAMILY", ErrNameTaken},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := m.Create(ctx, tt.in); !errors.Is(err, tt.want) {
				t.Errorf("err = %v, want %v", err, tt.want)
			}
		})
	}
	// A multi-byte name at the limit counts characters, not bytes.
	long := ""
	for range MaxNameLength {
		long += "é"
	}
	if _, err := m.Create(ctx, long); err != nil {
		t.Errorf("name of %d characters should be accepted: %v", MaxNameLength, err)
	}
}

func TestListOrdersByLastOpenedThenName(t *testing.T) {
	m := newManager(t)
	s := NewSession(m)
	bruna := mustCreate(t, m, "Bruna")
	_ = mustCreate(t, m, "Zeca")
	_ = mustCreate(t, m, "Ana")
	if got := names(mustList(t, m)); !equal(got, []string{"Ana", "Bruna", "Zeca"}) {
		t.Fatalf("never opened, by name: %v", got)
	}
	if _, err := s.Open(ctx, bruna.ID, ""); err != nil {
		t.Fatal(err)
	}
	if got := names(mustList(t, m)); !equal(got, []string{"Bruna", "Ana", "Zeca"}) {
		t.Fatalf("after opening Bruna: %v", got)
	}
	list := mustList(t, m)
	if list[0].LastOpened.IsZero() {
		t.Error("last opened not stamped")
	}
	s.Close()
}

func mustList(t *testing.T, m *Manager) []Entry {
	t.Helper()
	l, err := m.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func TestRegistryIsRebuiltFromTheLedgersFolder(t *testing.T) {
	m := newManager(t)
	a := mustCreate(t, m, "Ana")
	mustCreate(t, m, "Bruna")
	// Debris that is not a ledger must be skipped, not break the rebuild.
	os.WriteFile(filepath.Join(m.ledgersDir(), "notes.txt"), []byte("hi"), 0o600)
	os.WriteFile(filepath.Join(m.ledgersDir(), "junk.db"), []byte("not sqlite"), 0o600)

	if err := os.Remove(m.registryPath()); err != nil {
		t.Fatal(err)
	}
	got := mustList(t, m)
	if !equal(names(got), []string{"Ana", "Bruna"}) {
		t.Fatalf("rebuilt = %v", names(got))
	}
	if got[0].ID != a.ID {
		t.Errorf("ids differ after rebuild")
	}
	if _, err := os.Stat(m.registryPath()); err != nil {
		t.Errorf("rebuilt registry was not written back: %v", err)
	}
}

func TestDamagedRegistryIsRebuilt(t *testing.T) {
	m := newManager(t)
	mustCreate(t, m, "Ana")
	os.WriteFile(m.registryPath(), []byte("{ not json"), 0o600)
	if got := mustList(t, m); !equal(names(got), []string{"Ana"}) {
		t.Fatalf("got %v", names(got))
	}
}

func TestFirstRunHasNoLedgers(t *testing.T) {
	m := newManager(t)
	if got := mustList(t, m); len(got) != 0 {
		t.Fatalf("got %v", got)
	}
}

func TestEntryWhoseFileIsGoneIsDropped(t *testing.T) {
	m := newManager(t)
	a := mustCreate(t, m, "Ana")
	mustCreate(t, m, "Bruna")
	os.Remove(m.ledgerPath(a.ID))
	if got := mustList(t, m); !equal(names(got), []string{"Bruna"}) {
		t.Fatalf("got %v", names(got))
	}
}

func TestOpenUnknownLedger(t *testing.T) {
	s := NewSession(newManager(t))
	if _, err := s.Open(ctx, "nope", ""); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v", err)
	}
	if s.Current() != nil {
		t.Error("a failed open must leave no ledger open")
	}
}

func TestRenameUpdatesRegistryAndTheFileItself(t *testing.T) {
	m := newManager(t)
	s := NewSession(m)
	a := mustCreate(t, m, "Ana")
	mustCreate(t, m, "Bruna")

	if _, err := s.Rename(ctx, a.ID, "Bruna"); !errors.Is(err, ErrNameTaken) {
		t.Errorf("rename to a taken name: %v", err)
	}
	if _, err := s.Rename(ctx, a.ID, " "); !errors.Is(err, ErrNameEmpty) {
		t.Errorf("rename to blank: %v", err)
	}
	if _, err := s.Rename(ctx, "nope", "X"); !errors.Is(err, ErrNotFound) {
		t.Errorf("rename unknown: %v", err)
	}
	// Renaming to its own name in another case is allowed.
	if _, err := s.Rename(ctx, a.ID, "ANA"); err != nil {
		t.Fatalf("own name, other case: %v", err)
	}

	e, err := s.Rename(ctx, a.ID, "Ana Maria")
	if err != nil || e.Name != "Ana Maria" {
		t.Fatalf("rename = %+v, %v", e, err)
	}
	info, _ := db.Inspect(ctx, m.ledgerPath(a.ID))
	if info.Name != "Ana Maria" {
		t.Errorf("meta display_name = %q", info.Name)
	}
	conn, _ := db.Open(ctx, m.ledgerPath(a.ID))
	defer conn.Close()
	if n, _ := db.ChangeCounter(ctx, conn); n != 2 {
		t.Errorf("change_counter = %d, want 2 (one per successful rename)", n)
	}
}

func TestRenameOfTheOpenLedgerUpdatesTheSession(t *testing.T) {
	m := newManager(t)
	s := NewSession(m)
	a := mustCreate(t, m, "Ana")
	if _, err := s.Open(ctx, a.ID, ""); err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := s.Rename(ctx, a.ID, "Ana Maria"); err != nil {
		t.Fatal(err)
	}
	if got := s.Current().Name; got != "Ana Maria" {
		t.Errorf("current name = %q", got)
	}
}

func TestDeleteKeepsAFinalBackup(t *testing.T) {
	m := newManager(t)
	s := NewSession(m)
	a := mustCreate(t, m, "Ana")
	keep := mustCreate(t, m, "Bruna")

	// Put a real transaction in Ana so the backup proves it carries data.
	if _, err := s.Open(ctx, a.ID, ""); err != nil {
		t.Fatal(err)
	}
	conn, _ := s.DB()
	expenses, _ := db.RootAccountID(ctx, conn, "expense")
	assets, _ := db.RootAccountID(ctx, conn, "asset")
	res, _ := conn.Exec(`INSERT INTO accounts (parent_id, name, type) VALUES (?, 'Bank', 'asset')`, assets)
	bank, _ := res.LastInsertId()
	if _, err := bookkeeping.PostTransaction(ctx, conn, bookkeeping.TransactionInput{
		Date: "2026-10-20", Description: "Lunch",
		Splits: []bookkeeping.SplitInput{
			{AccountID: expenses, Amount: bookkeeping.Amt(2850)},
			{AccountID: bank, Amount: bookkeeping.Amt(-2850)},
		},
	}); err != nil {
		t.Fatal(err)
	}
	s.Close()

	if err := s.Delete(ctx, a.ID, "ana"); !errors.Is(err, ErrConfirmationMismatch) {
		t.Fatalf("wrong confirmation (case differs): %v", err)
	}
	if _, err := os.Stat(m.ledgerPath(a.ID)); err != nil {
		t.Fatal("a refused delete must keep the file")
	}

	if err := s.Delete(ctx, a.ID, "Ana"); err != nil {
		t.Fatal(err)
	}
	for _, suffix := range []string{"", "-wal", "-shm"} {
		if _, err := os.Stat(m.ledgerPath(a.ID) + suffix); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("ledger file%s still there: %v", suffix, err)
		}
	}
	if got := mustList(t, m); !equal(names(got), []string{"Bruna"}) || got[0].ID != keep.ID {
		t.Errorf("registry after delete = %v", names(got))
	}

	backups, _ := filepath.Glob(filepath.Join(m.backupDir(a.ID), "*-deleted.db"))
	if len(backups) != 1 {
		t.Fatalf("backups = %v", backups)
	}
	b, err := db.Open(ctx, backups[0])
	if err != nil {
		t.Fatalf("backup does not open: %v", err)
	}
	defer b.Close()
	var n int
	b.QueryRow(`SELECT COUNT(*) FROM transactions WHERE description = 'Lunch'`).Scan(&n)
	if n != 1 {
		t.Errorf("backup lost the data (transactions found: %d)", n)
	}
	if issues, err := bookkeeping.CheckIntegrity(ctx, b); err != nil || len(issues) != 0 {
		t.Errorf("backup integrity: %v, %v", issues, err)
	}
}

func TestDeleteRefusesAnOpenLedger(t *testing.T) {
	m := newManager(t)
	s := NewSession(m)
	a := mustCreate(t, m, "Ana")
	if _, err := s.Open(ctx, a.ID, ""); err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.Delete(ctx, a.ID, "Ana"); !errors.Is(err, ErrInUse) {
		t.Fatalf("err = %v", err)
	}
	if err := s.Delete(ctx, "nope", "x"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown id: %v", err)
	}
}

func TestOneLedgerOpenAtATime(t *testing.T) {
	m := newManager(t)
	s := NewSession(m)
	a := mustCreate(t, m, "Ana")
	b := mustCreate(t, m, "Bruna")

	if _, err := s.DB(); !errors.Is(err, ErrNoLedgerOpen) {
		t.Fatalf("before any open: %v", err)
	}
	if _, err := s.Open(ctx, a.ID, ""); err != nil {
		t.Fatal(err)
	}
	dbA, _ := s.DB()
	if _, err := s.Open(ctx, b.ID, ""); err != nil {
		t.Fatal(err)
	}
	if err := dbA.PingContext(ctx); err == nil {
		t.Error("opening another ledger must close the previous connection")
	}
	if got := s.Current(); got == nil || got.ID != b.ID {
		t.Errorf("current = %+v", got)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if s.Current() != nil {
		t.Error("current after Close")
	}
	if _, err := s.DB(); !errors.Is(err, ErrNoLedgerOpen) {
		t.Errorf("after Close: %v", err)
	}
}

// Switching ledgers must never show the previous ledger's data, however the service asks for it.
func TestSwitchingLedgersShowsNoDataFromThePreviousOne(t *testing.T) {
	m := newManager(t)
	s := NewSession(m)
	a := mustCreate(t, m, "Ana")
	b := mustCreate(t, m, "Bruna")

	post := func(conn *sql.DB, description string, amount int64) {
		t.Helper()
		expenses, _ := db.RootAccountID(ctx, conn, "expense")
		income, _ := db.RootAccountID(ctx, conn, "income")
		if _, err := bookkeeping.PostTransaction(ctx, conn, bookkeeping.TransactionInput{
			Date: "2026-10-20", Description: description,
			Splits: []bookkeeping.SplitInput{
				{AccountID: expenses, Amount: bookkeeping.Amt(amount)},
				{AccountID: income, Amount: bookkeeping.Amt(-amount)},
			},
		}); err != nil {
			t.Fatal(err)
		}
	}
	descriptions := func(conn *sql.DB) []string {
		t.Helper()
		rows, err := conn.Query(`SELECT description FROM transactions ORDER BY id`)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var out []string
		for rows.Next() {
			var d string
			rows.Scan(&d)
			out = append(out, d)
		}
		return out
	}

	s.Open(ctx, a.ID, "")
	connA, _ := s.DB()
	post(connA, "only in Ana", 1000)

	s.Open(ctx, b.ID, "")
	connB, _ := s.DB()
	if got := descriptions(connB); len(got) != 0 {
		t.Fatalf("Bruna sees Ana's data: %v", got)
	}
	post(connB, "only in Bruna", 2000)
	if id, _ := db.GetMeta(ctx, connB, db.MetaLedgerID); id != b.ID {
		t.Errorf("session DB is not Bruna's ledger")
	}

	// Back to Ana: her data is intact and Bruna's is absent.
	s.Close()
	s.Open(ctx, a.ID, "")
	connA2, _ := s.DB()
	if got := descriptions(connA2); !equal(got, []string{"only in Ana"}) {
		t.Fatalf("Ana after switching back: %v", got)
	}
	s.Close()
}

// With a coarse clock two opens can land on the same instant; the later one must still sort first.
func TestLastOpenedOrderSurvivesAClockThatDoesNotAdvance(t *testing.T) {
	m := NewManager(t.TempDir())
	frozen := time.Date(2026, 10, 21, 9, 0, 0, 0, time.UTC)
	m.now = func() time.Time { return frozen }
	s := NewSession(m)
	a := mustCreate(t, m, "Ana")
	b := mustCreate(t, m, "Bruna")

	for _, id := range []string{a.ID, b.ID} {
		if _, err := s.Open(ctx, id, ""); err != nil {
			t.Fatal(err)
		}
	}
	s.Close()
	if got := names(mustList(t, m)); !equal(got, []string{"Bruna", "Ana"}) {
		t.Fatalf("order = %v", got)
	}
}
