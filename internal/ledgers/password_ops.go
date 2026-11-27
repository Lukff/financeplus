package ledgers

import (
	"context"
	"errors"
	"log/slog"

	"financeplus/internal/config"
)

// SetVault sets the keyring that holds ledger passwords. Without one, setting a password fails with
// the vault's unavailable error and a ledger marked as having one cannot be checked.
func (m *Manager) SetVault(v Vault) { m.vault = v }

// Vault returns the keyring that holds ledger passwords (nil when none was set). Sync uses the same
// entry to encrypt the ledger's folder file.
func (m *Manager) Vault() Vault { return m.vault }

// AdoptPassword stores a password that just opened or encrypted the ledger's folder file as the
// ledger's password here, and marks the ledger as having one (asking for it, if it had none before).
// A keyring that refuses leaves the marker as it was: the password is asked for again next time.
func (m *Manager) AdoptPassword(ctx context.Context, id, password string) error {
	if m.vault == nil {
		return errVaultMissing
	}
	if err := m.vault.Remember(id, password); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	entries, err := m.load(ctx)
	if err != nil {
		return err
	}
	i := indexOf(entries, id)
	if i < 0 {
		return ErrNotFound.With("id", id)
	}
	if entries[i].HasPassword {
		return nil
	}
	entries[i].HasPassword, entries[i].AskPassword = true, true
	return m.save(entries)
}

// AdoptPassword is Manager.AdoptPassword that also updates the open ledger's entry, so the screens
// see the new marker without reopening it.
func (s *Session) AdoptPassword(ctx context.Context, id, password string) error {
	if err := s.manager.AdoptPassword(ctx, id, password); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current != nil && s.current.ID == id && !s.current.HasPassword {
		s.current.HasPassword, s.current.AskPassword, s.current.Locked = true, true, true
	}
	return nil
}

// synced reports whether the ledger's folder file exists as this machine last saw it: its password
// then also encrypts that file.
func synced(e *Entry) bool { return e.Sync != nil && e.Sync.SyncedRemoteHash != "" }

// checkCurrent compares typed with the stored password of entry. A missing entry on a ledger that
// never synced clears the marker (nothing to check against, the file is not encrypted anyway) and
// fails with ErrPasswordLost; on a synced ledger the marker stays, since the folder file can still
// confirm the password later.
func (m *Manager) checkCurrent(e *Entry, typed string) error {
	if m.vault == nil {
		return errVaultMissing
	}
	stored, ok, err := m.vault.Recall(e.ID)
	if err != nil {
		return err
	}
	if !ok {
		if e.Sync == nil {
			e.HasPassword, e.AskPassword = false, false
		}
		return ErrPasswordLost
	}
	if !samePassword(stored, typed) {
		return ErrPasswordInvalid
	}
	return nil
}

// errVaultMissing stands in for an unavailable keyring when no vault was set (tests, tools).
var errVaultMissing = config.ErrKeyringUnavailable

// passwordOp runs fn on the registry entry of id and saves it when fn succeeds, or when it fails
// with ErrPasswordLost (the marker it cleared must stick). A failed check waits the failure delay
// afterwards, with no lock held.
func (s *Session) passwordOp(ctx context.Context, id string, fn func(e *Entry) error) (Entry, error) {
	entry, err := s.passwordOpLocked(ctx, id, fn)
	s.manager.penalize(ctx, err)
	return entry, err
}

func (s *Session) passwordOpLocked(ctx context.Context, id string, fn func(e *Entry) error) (Entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.manager
	m.mu.Lock()
	defer m.mu.Unlock()
	entries, err := m.load(ctx)
	if err != nil {
		return Entry{}, err
	}
	i := indexOf(entries, id)
	if i < 0 {
		return Entry{}, ErrNotFound.With("id", id)
	}
	ferr := fn(&entries[i])
	if ferr != nil && !errors.Is(ferr, ErrPasswordLost) {
		return Entry{}, ferr
	}
	if err := m.save(entries); err != nil {
		return Entry{}, err
	}
	entry := withLock(entries[i])
	if s.current != nil && s.current.ID == id {
		s.current.HasPassword, s.current.AskPassword, s.current.Locked = entry.HasPassword, entry.AskPassword, entry.Locked
	}
	return entry, ferr
}

// SetPassword gives a ledger without one a password, stores it in the keyring and turns on asking
// for it on this machine. A synced ledger is refused (ledger_password_synced): its folder file has
// to be written again encrypted, which sync does.
func (s *Session) SetPassword(ctx context.Context, id, password string) (Entry, error) {
	m := s.manager
	return s.passwordOp(ctx, id, func(e *Entry) error {
		if e.HasPassword {
			return ErrPasswordAlreadySet
		}
		if synced(e) {
			return ErrPasswordSynced
		}
		if err := checkPasswordRules(password); err != nil {
			return err
		}
		if m.vault == nil {
			return errVaultMissing
		}
		if err := m.vault.Remember(e.ID, password); err != nil {
			return err
		}
		e.HasPassword, e.AskPassword = true, true
		return nil
	})
}

// ChangePassword replaces the password; the current one is required.
func (s *Session) ChangePassword(ctx context.Context, id, current, password string) (Entry, error) {
	m := s.manager
	return s.passwordOp(ctx, id, func(e *Entry) error {
		if !e.HasPassword {
			return ErrPasswordNotSet
		}
		if synced(e) {
			return ErrPasswordSynced
		}
		if err := m.checkCurrent(e, current); err != nil {
			return err
		}
		if err := checkPasswordRules(password); err != nil {
			return err
		}
		return m.vault.Remember(e.ID, password)
	})
}

// RemovePassword removes the ledger's password; the current one is required.
func (s *Session) RemovePassword(ctx context.Context, id, current string) (Entry, error) {
	m := s.manager
	return s.passwordOp(ctx, id, func(e *Entry) error {
		if !e.HasPassword {
			return ErrPasswordNotSet
		}
		if synced(e) {
			return ErrPasswordSynced
		}
		if err := m.checkCurrent(e, current); err != nil {
			return err
		}
		if err := m.vault.Forget(e.ID); err != nil {
			return err
		}
		e.HasPassword, e.AskPassword = false, false
		return nil
	})
}

// DropPassword removes the ledger's password without asking for it. Sync calls it once the folder
// file no longer needs one: the unencrypted form was written, or the user accepted that the password
// was removed on another computer. A keyring that refuses to forget is only logged.
func (s *Session) DropPassword(ctx context.Context, id string) (Entry, error) {
	m := s.manager
	return s.passwordOpLocked(ctx, id, func(e *Entry) error {
		if m.vault != nil {
			if err := m.vault.Forget(e.ID); err != nil {
				slog.Warn("could not forget a removed ledger password", "ledger_id", e.ID)
			}
		}
		e.HasPassword, e.AskPassword = false, false
		return nil
	})
}

// SetAskPassword turns asking for the password on this machine on or off. Turning it off lowers
// the lock, so it needs the current password; turning it on needs none.
func (s *Session) SetAskPassword(ctx context.Context, id string, ask bool, current string) (Entry, error) {
	m := s.manager
	return s.passwordOp(ctx, id, func(e *Entry) error {
		if !e.HasPassword {
			return ErrPasswordNotSet
		}
		if !ask {
			if err := m.checkCurrent(e, current); err != nil {
				return err
			}
		}
		e.AskPassword = ask
		return nil
	})
}

// forgetPassword drops a deleted ledger's keyring entry; a vault that does not answer is only logged.
func (m *Manager) forgetPassword(id string) {
	if m.vault == nil {
		return
	}
	if err := m.vault.Forget(id); err != nil {
		slog.Warn("could not forget the password of a deleted ledger", "ledger_id", id)
	}
}
