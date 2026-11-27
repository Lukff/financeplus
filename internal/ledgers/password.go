package ledgers

import (
	"crypto/subtle"
	"unicode/utf8"

	"financeplus/internal/errs"
)

// A ledger password is kept only in this machine's OS keyring (Vault), never in the ledger file,
// the registry or the logs. On open it is an app lock, not encryption: the database file stays
// readable on disk. The registry only records that the ledger has one and whether this machine
// asks for it.
const (
	// MinPasswordLength is the shortest accepted new password, in characters. The current password
	// is never checked against it, so a rule change cannot lock anyone out.
	MinPasswordLength = 8
	// MaxPasswordLength bounds the input, in characters.
	MaxPasswordLength = 256
)

// Password errors. ErrPasswordInvalid is deliberately the only code for every failed check
// (wrong, empty or missing password): it reveals nothing else.
var (
	ErrPasswordInvalid    = errs.New("ledger_password_invalid")
	ErrPasswordTooShort   = errs.New("ledger_password_too_short")
	ErrPasswordTooLong    = errs.New("ledger_password_too_long")
	ErrPasswordAlreadySet = errs.New("ledger_password_already_set")
	ErrPasswordNotSet     = errs.New("ledger_password_not_set")
	// ErrPasswordLost: the ledger has a password but this machine's keyring no longer holds it, so
	// there is nothing to check against. The caller tells the user to set it again.
	ErrPasswordLost = errs.New("ledger_password_lost")
	// ErrPasswordSynced: the password of a ledger whose folder file exists also encrypts that file,
	// so it is changed from the sync screen, with the ledger open, where the change is sent at once.
	ErrPasswordSynced = errs.New("ledger_password_synced")
)

// Vault is the OS keyring holding one password per ledger on this machine.
type Vault interface {
	Remember(ledgerID, password string) error
	Recall(ledgerID string) (password string, ok bool, err error)
	Forget(ledgerID string) error
	Available() bool
}

func checkPasswordRules(p string) error {
	n := utf8.RuneCountInString(p)
	if n < MinPasswordLength {
		return ErrPasswordTooShort.With("min", MinPasswordLength)
	}
	if n > MaxPasswordLength {
		return ErrPasswordTooLong.With("max", MaxPasswordLength)
	}
	return nil
}

func samePassword(stored, typed string) bool {
	return subtle.ConstantTimeCompare([]byte(stored), []byte(typed)) == 1
}
