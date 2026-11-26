package config

import (
	"errors"
	"testing"

	"github.com/zalando/go-keyring"
)

func TestRememberRecallForget(t *testing.T) {
	keyring.MockInit()
	var k Keyring
	if !k.Available() {
		t.Fatal("mock keyring reported unavailable")
	}
	if _, ok, err := k.Recall("a"); ok || err != nil {
		t.Fatalf("empty recall = %v, %v", ok, err)
	}
	if err := k.Remember("a", "first one"); err != nil {
		t.Fatal(err)
	}
	if err := k.Remember("b", "second one"); err != nil {
		t.Fatal(err)
	}
	// Two ledgers never share or overwrite an entry.
	if v, ok, _ := k.Recall("a"); !ok || v != "first one" {
		t.Errorf("a = %q, %v", v, ok)
	}
	if v, ok, _ := k.Recall("b"); !ok || v != "second one" {
		t.Errorf("b = %q, %v", v, ok)
	}
	if err := k.Remember("a", "changed"); err != nil {
		t.Fatal(err)
	}
	if v, _, _ := k.Recall("a"); v != "changed" {
		t.Errorf("a after replace = %q", v)
	}
	if err := k.Forget("a"); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := k.Recall("a"); ok {
		t.Error("a still remembered")
	}
	if v, ok, _ := k.Recall("b"); !ok || v != "second one" {
		t.Error("forgetting a touched b")
	}
	if err := k.Forget("a"); err != nil {
		t.Errorf("forgetting nothing: %v", err)
	}
}

func TestUnavailableKeyring(t *testing.T) {
	keyring.MockInitWithError(errors.New("no secret service"))
	t.Cleanup(keyring.MockInit)
	var k Keyring
	if k.Available() {
		t.Error("reported available")
	}
	if err := k.Remember("a", "x"); !errors.Is(err, ErrKeyringUnavailable) {
		t.Errorf("remember = %v", err)
	}
	if _, _, err := k.Recall("a"); !errors.Is(err, ErrKeyringUnavailable) {
		t.Errorf("recall = %v", err)
	}
	if err := k.Forget("a"); !errors.Is(err, ErrKeyringUnavailable) {
		t.Errorf("forget = %v", err)
	}
}

func TestLedgerPasswordsAreSeparateFromSyncPassphrases(t *testing.T) {
	keyring.MockInit()
	var sync Keyring
	var pw LedgerPasswords
	if err := sync.Remember("a", "sync secret"); err != nil {
		t.Fatal(err)
	}
	if err := pw.Remember("a", "ledger secret"); err != nil {
		t.Fatal(err)
	}
	if v, _, _ := sync.Recall("a"); v != "sync secret" {
		t.Errorf("sync = %q", v)
	}
	if v, _, _ := pw.Recall("a"); v != "ledger secret" {
		t.Errorf("ledger = %q", v)
	}
	if err := pw.Forget("a"); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := pw.Recall("a"); ok {
		t.Error("ledger password still there after Forget")
	}
	if _, ok, _ := sync.Recall("a"); !ok {
		t.Error("forgetting the ledger password removed the sync passphrase")
	}
}
