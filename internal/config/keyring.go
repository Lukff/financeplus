package config

import (
	"errors"

	"github.com/zalando/go-keyring"

	"financeplus/internal/errs"
)

// keyringService is the service name under which the app's secrets live in the OS keyring.
const keyringService = "FinancePlus"

// ErrKeyringUnavailable: this computer has no usable password vault (or it refused the request).
var ErrKeyringUnavailable = errs.New("keyring_unavailable")

// Keyring is the OS password vault (Windows Credential Manager, macOS Keychain, the Secret Service
// on Linux). It holds one entry per ledger per machine, account "sync:<ledger_id>", and nothing is
// stored anywhere else.
type Keyring struct{}

func syncAccount(ledgerID string) string { return "sync:" + ledgerID }

// Remember stores the ledger's sync passphrase, replacing any earlier one.
func (Keyring) Remember(ledgerID, passphrase string) error {
	if err := keyring.Set(keyringService, syncAccount(ledgerID), passphrase); err != nil {
		return ErrKeyringUnavailable
	}
	return nil
}

// Recall returns the remembered passphrase; ok is false when none is stored.
func (Keyring) Recall(ledgerID string) (passphrase string, ok bool, err error) {
	v, err := keyring.Get(keyringService, syncAccount(ledgerID))
	if errors.Is(err, keyring.ErrNotFound) {
		return "", false, nil
	}
	if err != nil {
		return "", false, ErrKeyringUnavailable
	}
	return v, true, nil
}

// Forget removes the remembered passphrase; having none is not an error.
func (Keyring) Forget(ledgerID string) error {
	err := keyring.Delete(keyringService, syncAccount(ledgerID))
	if err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return ErrKeyringUnavailable
	}
	return nil
}

// Available reports whether the OS keyring answers at all (asking for an entry that does not exist
// is enough to tell).
func (Keyring) Available() bool {
	_, err := keyring.Get(keyringService, "probe")
	return err == nil || errors.Is(err, keyring.ErrNotFound)
}
