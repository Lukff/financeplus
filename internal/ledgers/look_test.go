package ledgers

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"financeplus/internal/db"
)

func TestCleanLook(t *testing.T) {
	for _, c := range []struct {
		in, want Look
		bad      bool
	}{
		{in: Look{}, want: Look{}},
		{in: Look{"violet", "user"}, want: Look{}},
		{in: Look{"green", "store"}, want: Look{"green", "store"}},
		{in: Look{Color: "red"}, bad: true},
		{in: Look{Icon: "skull"}, bad: true},
	} {
		got, err := cleanLook(c.in)
		if errors.Is(err, ErrLookInvalid) != c.bad || got != c.want {
			t.Errorf("cleanLook(%v) = %v, %v", c.in, got, err)
		}
	}
	if got := knownLook("green", "from-a-newer-version"); got != (Look{Color: "green"}) {
		t.Errorf("knownLook = %v", got)
	}
}

func TestLookIsKeptInTheLedgerAndTheRegistry(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	m := NewManager(dir)
	s := NewSession(m)
	e, err := m.CreateProfile(ctx, "Casa", "", Look{"green", "house"})
	if err != nil {
		t.Fatal(err)
	}
	listed := func() Look {
		t.Helper()
		all, err := m.List(ctx)
		if err != nil || len(all) != 1 {
			t.Fatalf("list: %v %v", all, err)
		}
		return Look{all[0].Color, all[0].Icon}
	}
	inFile := func() Look {
		t.Helper()
		info, err := db.Inspect(ctx, m.ledgerPath(e.ID))
		if err != nil {
			t.Fatal(err)
		}
		return Look{info.Color, info.Icon}
	}
	if listed() != (Look{"green", "house"}) || inFile() != listed() {
		t.Fatalf("after create: %v / %v", listed(), inFile())
	}

	if _, err := s.SetLook(ctx, e.ID, Look{"pink", "plane"}); err != nil {
		t.Fatal(err)
	}
	if listed() != (Look{"pink", "plane"}) || inFile() != listed() {
		t.Fatalf("after set while closed: %v / %v", listed(), inFile())
	}

	// A replaced ledger (receive, restore) brings its own look.
	other, err := m.CreateProfile(ctx, "Outro", "", Look{"cyan", "baby"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Open(ctx, e.ID, ""); err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	src := filepath.Join(t.TempDir(), "copy.db")
	conn, err := db.Open(ctx, m.ledgerPath(other.ID))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Backup(ctx, conn, src); err != nil {
		t.Fatal(err)
	}
	conn.Close()
	if err := s.ReplaceCurrent(ctx, src); err != nil {
		t.Fatal(err)
	}
	if cur := s.Current(); cur.Color != "cyan" || cur.Icon != "baby" {
		t.Fatalf("open entry after replace: %v", cur)
	}
	all, err := m.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, got := range all {
		if got.Color != "cyan" || got.Icon != "baby" {
			t.Fatalf("registry after replace: %v", got)
		}
	}
}
