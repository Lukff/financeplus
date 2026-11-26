package config

import (
	"errors"

	"github.com/zalando/go-keyring"

	"financeplus/internal/errs"
)

const keyringService = "FinancePlus"

var ErrKeyringUnavailable = errs.New("keyring_unavailable")

// Keyring is the OS password vault (Windows Credential Manager, macOS Keychain, the Secret Service
// on Linux) for sync passphrases: one entry per ledger per machine, account "sync:<ledger_id>", and
// nothing is stored anywhere else.
type Keyring struct{}

func (Keyring) Remember(ledgerID, passphrase string) error {
	return remember("sync:", ledgerID, passphrase)
}
func (Keyring) Recall(ledgerID string) (string, bool, error) { return recall("sync:", ledgerID) }
func (Keyring) Forget(ledgerID string) error                 { return forget("sync:", ledgerID) }
func (Keyring) Available() bool                              { return available() }

// LedgerPasswords is the same OS vault for ledger passwords: one entry per ledger per machine,
// account "ledger:<ledger_id>". It is the only place a ledger password is kept.
type LedgerPasswords struct{}

func (LedgerPasswords) Remember(ledgerID, password string) error {
	return remember("ledger:", ledgerID, password)
}
func (LedgerPasswords) Recall(ledgerID string) (string, bool, error) {
	return recall("ledger:", ledgerID)
}
func (LedgerPasswords) Forget(ledgerID string) error { return forget("ledger:", ledgerID) }
func (LedgerPasswords) Available() bool              { return available() }

// remember stores the secret, replacing any earlier one.
func remember(prefix, ledgerID, secret string) error {
	if err := keyring.Set(keyringService, prefix+ledgerID, secret); err != nil {
		return ErrKeyringUnavailable
	}
	return nil
}

// recall returns the stored secret; ok is false when none is stored.
func recall(prefix, ledgerID string) (secret string, ok bool, err error) {
	v, err := keyring.Get(keyringService, prefix+ledgerID)
	if errors.Is(err, keyring.ErrNotFound) {
		return "", false, nil
	}
	if err != nil {
		return "", false, ErrKeyringUnavailable
	}
	return v, true, nil
}

// forget removes the stored secret; having none is not an error.
func forget(prefix, ledgerID string) error {
	err := keyring.Delete(keyringService, prefix+ledgerID)
	if err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return ErrKeyringUnavailable
	}
	return nil
}

// available reports whether the OS keyring answers at all (asking for an entry that does not exist
// is enough to tell).
func available() bool {
	_, err := keyring.Get(keyringService, "probe")
	return err == nil || errors.Is(err, keyring.ErrNotFound)
}
