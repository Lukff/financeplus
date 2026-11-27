package bookkeeping_test

import (
	"context"
	"errors"
	"maps"
	"testing"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/db"
)

func TestSetPreferenceValidation(t *testing.T) {
	ctx := context.Background()
	f := newSchedFixture(t)
	tests := []struct {
		name, key, value string
		want             string
		wantErr          error
	}{
		{"theme dark", "theme", "dark", "dark", nil},
		{"theme system", "theme", "system", "system", nil},
		{"theme invalid", "theme", "blue", "", bookkeeping.ErrPreferenceInvalid},
		{"theme empty", "theme", "", "", bookkeeping.ErrPreferenceInvalid},
		{"locale pt-BR", "locale", "pt-BR", "pt-BR", nil},
		{"locale en", "locale", "en", "en", nil},
		{"locale invalid", "locale", "fr", "", bookkeeping.ErrPreferenceInvalid},
		{"locale empty", "locale", "", "", bookkeeping.ErrPreferenceInvalid},
		{"width full", "content_width", "full", "full", nil},
		{"width invalid", "content_width", "wide", "", bookkeeping.ErrPreferenceInvalid},
		{"unknown key", "sidebar", "collapsed", "", bookkeeping.ErrPreferenceUnknown},
		{"meta key is not a preference", "ledger_id", "x", "", bookkeeping.ErrPreferenceUnknown},
		{"pay from", "pay_from.12", "7", "7", nil},
		{"pay from normalized", "pay_from.12", "007", "7", nil},
		{"pay from zero", "pay_from.12", "0", "", bookkeeping.ErrPreferenceInvalid},
		{"pay from text", "pay_from.12", "abc", "", bookkeeping.ErrPreferenceInvalid},
		{"pay from bad card id", "pay_from.x", "7", "", bookkeeping.ErrPreferenceUnknown},
		{"pay from card id zero", "pay_from.0", "7", "", bookkeeping.ErrPreferenceUnknown},
		{"last accounts", "quick_entry.last_accounts", `{"transfer":{"to":3,"from":2},"expense":{"from":1}}`,
			`{"expense":{"from":1},"transfer":{"from":2,"to":3}}`, nil},
		{"last accounts unknown kind", "quick_entry.last_accounts", `{"card":{"from":1}}`, "", bookkeeping.ErrPreferenceInvalid},
		{"last accounts negative", "quick_entry.last_accounts", `{"expense":{"from":-1}}`, "", bookkeeping.ErrPreferenceInvalid},
		{"last accounts not json", "quick_entry.last_accounts", `nope`, "", bookkeeping.ErrPreferenceInvalid},
		{"last accounts null", "quick_entry.last_accounts", `null`, "", bookkeeping.ErrPreferenceInvalid},
		{"command bar recents", "command_bar.recent", `{"search":["account:3"],"command":["go:/contas","new:expense"]}`,
			`{"command":["go:/contas","new:expense"],"search":["account:3"]}`, nil},
		{"command bar unknown mode", "command_bar.recent", `{"tags":["x"]}`, "", bookkeeping.ErrPreferenceInvalid},
		{"command bar empty id", "command_bar.recent", `{"command":[""]}`, "", bookkeeping.ErrPreferenceInvalid},
		{"command bar too many", "command_bar.recent", `{"command":["a","b","c","d","e","f","g","h","i"]}`, "", bookkeeping.ErrPreferenceInvalid},
		{"command bar not json", "command_bar.recent", `[]`, "", bookkeeping.ErrPreferenceInvalid},
		{"shortcuts", "shortcuts", `{"search":"ctrl+shift+f","entry.new":"","go:/contas":"alt+2"}`,
			`{"entry.new":"","go:/contas":"alt+2","search":"ctrl+shift+f"}`, nil},
		{"shortcuts bare key", "shortcuts", `{"import":"/"}`, `{"import":"/"}`, nil},
		{"shortcuts bad key spec", "shortcuts", `{"import":"ctrl+"}`, "", bookkeeping.ErrPreferenceInvalid},
		{"shortcuts modifier only", "shortcuts", `{"import":"ctrl"}`, "", bookkeeping.ErrPreferenceInvalid},
		{"shortcuts uppercase spec", "shortcuts", `{"import":"Ctrl+I"}`, "", bookkeeping.ErrPreferenceInvalid},
		{"shortcuts bad id", "shortcuts", `{"Bad Id":"x"}`, "", bookkeeping.ErrPreferenceInvalid},
		{"shortcuts not an object", "shortcuts", `["x"]`, "", bookkeeping.ErrPreferenceInvalid},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := bookkeeping.SetPreference(ctx, f.conn, tc.key, tc.value)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("err = %v, want %v", err, tc.wantErr)
				}
				return
			}
			if err != nil || got != tc.want {
				t.Fatalf("got %q, %v; want %q", got, err, tc.want)
			}
			all, err := bookkeeping.Preferences(ctx, f.conn)
			if err != nil || all[tc.key] != tc.want {
				t.Fatalf("stored = %q, %v; want %q", all[tc.key], err, tc.want)
			}
		})
	}
}

func TestSetPreferenceCountsOnlyRealChanges(t *testing.T) {
	ctx := context.Background()
	f := newSchedFixture(t)
	counter := func() int64 {
		n, err := db.ChangeCounter(ctx, f.conn)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	start := counter()
	steps := []struct {
		value string
		delta int64
	}{
		{"dark", 1},  // first write
		{"dark", 0},  // same value: no change
		{"light", 1}, // different value
		{"light", 0},
	}
	total := int64(0)
	for _, s := range steps {
		before := counter()
		if _, err := bookkeeping.SetPreference(ctx, f.conn, "theme", s.value); err != nil {
			t.Fatal(err)
		}
		if got := counter() - before; got != s.delta {
			t.Errorf("setting %q moved the counter by %d, want %d", s.value, got, s.delta)
		}
		total += s.delta
	}
	if counter() != start+total {
		t.Errorf("counter = %d, want %d", counter(), start+total)
	}
	// A refused write never touches the counter.
	before := counter()
	_, _ = bookkeeping.SetPreference(ctx, f.conn, "theme", "blue")
	_, _ = bookkeeping.SetPreference(ctx, f.conn, "nope", "x")
	if counter() != before {
		t.Error("a refused preference moved the counter")
	}
	// A canonical-equal value (reordered JSON) is also unchanged.
	if _, err := bookkeeping.SetPreference(ctx, f.conn, "quick_entry.last_accounts", `{"transfer":{"from":2,"to":3}}`); err != nil {
		t.Fatal(err)
	}
	before = counter()
	if _, err := bookkeeping.SetPreference(ctx, f.conn, "quick_entry.last_accounts", `{"transfer":{"to":3,"from":2}}`); err != nil || counter() != before {
		t.Errorf("same JSON in another order changed the counter (%v)", err)
	}
}

func TestPreferencesReadsAreFreeAndIgnoreOtherMeta(t *testing.T) {
	ctx := context.Background()
	f := newSchedFixture(t)
	before, _ := db.ChangeCounter(ctx, f.conn)
	got, err := bookkeeping.Preferences(ctx, f.conn)
	if err != nil || len(got) != 0 {
		t.Fatalf("fresh ledger preferences = %v, %v", got, err)
	}
	// Corrupt or unknown stored values are left out instead of failing the read.
	for k, v := range map[string]string{"pref.theme": "neon", "pref.mystery": "1", "pref.content_width": "full"} {
		if err := db.SetMeta(ctx, f.conn, k, v); err != nil {
			t.Fatal(err)
		}
	}
	got, err = bookkeeping.Preferences(ctx, f.conn)
	if err != nil || !maps.Equal(got, map[string]string{"content_width": "full"}) {
		t.Fatalf("preferences = %v, %v", got, err)
	}
	if after, _ := db.ChangeCounter(ctx, f.conn); after != before {
		t.Errorf("reading moved the counter %d -> %d", before, after)
	}
}
