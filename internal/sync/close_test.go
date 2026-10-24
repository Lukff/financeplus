package sync

import (
	"context"
	"testing"
)

func TestShouldAskOnClose(t *testing.T) {
	tests := []struct {
		name                        string
		configured, ask, syncedHere bool
		counter, syncedCounter      int64
		want                        bool
	}{
		{"sync off", false, true, true, 5, 3, false},
		{"sync off and never synced", false, true, false, 5, 0, false},
		{"setting off", true, false, true, 5, 3, false},
		{"setting off and never synced", true, false, false, 5, 0, false},
		{"nothing changed", true, true, true, 3, 3, false},
		{"local changes", true, true, true, 5, 3, true},
		{"never sent from here, even with counter zero", true, true, false, 0, 0, true},
		{"never sent from here with changes", true, true, false, 7, 0, true},
		{"restored to an older counter still counts as changed", true, true, true, 2, 3, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := ShouldAskOnClose(tc.configured, tc.ask, tc.syncedHere, tc.counter, tc.syncedCounter); got != tc.want {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestAskOnCloseFollowsTheLedgerAndTheSetting(t *testing.T) {
	ctx := context.Background()
	m, folder := setup(t)
	ask := func() bool {
		got, err := m.syncer.AskOnClose(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if !ask() {
		t.Error("a livro never sent from here must ask")
	}
	m.mustSend(pass)
	if ask() {
		t.Error("asked with nothing changed")
	}
	m.rename("Ana 2")
	if !ask() {
		t.Error("did not ask with local changes")
	}
	if err := m.syncer.SetAskOnClose(ctx, false); err != nil {
		t.Fatal(err)
	}
	if ask() {
		t.Error("asked with the setting off")
	}
	// A folder problem does not suppress the question.
	if err := m.syncer.SetAskOnClose(ctx, true); err != nil {
		t.Fatal(err)
	}
	removeAll(t, folder)
	if !ask() {
		t.Error("a missing folder suppressed the question")
	}
	if err := m.syncer.Disable(ctx); err != nil {
		t.Fatal(err)
	}
	if ask() {
		t.Error("asked with sync off")
	}
	n := newMachine(t) // no ledger open
	if got, err := n.syncer.AskOnClose(ctx); err != nil || got {
		t.Errorf("no ledger open = %v, %v", got, err)
	}
}

// TestCloseCycleBetweenTwoComputers is the daily routine: change, close with a send; on the other
// computer receive, change, close with a send; back on the first, receive. Both end in step.
func TestCloseCycleBetweenTwoComputers(t *testing.T) {
	ctx := context.Background()
	a, b, folderA, folderB := pair(t)

	a.rename("Ana (A)")
	if ok, _ := a.syncer.AskOnClose(ctx); !ok {
		t.Fatal("A: no question with changes")
	}
	a.mustSend(pass) // "Enviar" in the close dialog
	if ok, _ := a.syncer.AskOnClose(ctx); ok {
		t.Fatal("A: still asking after the send")
	}
	deliver(t, folderA, folderB, a)

	b.mustReceive(pass)
	if ok, _ := b.syncer.AskOnClose(ctx); ok {
		t.Fatal("B: asking right after a receive")
	}
	b.rename("Ana (B)")
	if ok, _ := b.syncer.AskOnClose(ctx); !ok {
		t.Fatal("B: no question with changes")
	}
	b.mustSend(pass)
	deliver(t, folderB, folderA, b)

	a.mustReceive(pass)
	if a.displayName() != "Ana (B)" || b.displayName() != "Ana (B)" {
		t.Errorf("A = %q, B = %q", a.displayName(), b.displayName())
	}
	for name, m := range map[string]*machine{"A": a, "B": b} {
		if got := m.status().State; got != StateInSync {
			t.Errorf("%s = %s", name, got)
		}
	}
	assertSound(t, []*machine{a, b}, folderA, folderB)
}
