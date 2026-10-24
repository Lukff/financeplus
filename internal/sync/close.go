package sync

import "context"

// ShouldAskOnClose decides whether closing a ledger (closing it, switching to another or quitting
// the app) should ask to send first. It asks only when sync is configured for the ledger, "Perguntar
// ao fechar" is on and the ledger changed since the last send or receive here, or was never
// sent from here at all. A folder problem does not suppress the question: it shows up as the send's
// error, so the user is never left believing their changes are safe.
func ShouldAskOnClose(configured, askOnClose, syncedHere bool, changeCounter, syncedChangeCounter int64) bool {
	if !configured || !askOnClose {
		return false
	}
	return !syncedHere || changeCounter != syncedChangeCounter
}

// AskOnClose applies ShouldAskOnClose to the open ledger. No ledger open, or sync off, is false.
func (s *Syncer) AskOnClose(ctx context.Context) (bool, error) {
	e := s.session.Current()
	if e == nil {
		return false, nil
	}
	st, err := s.manager().SyncOf(ctx, e.ID)
	if err != nil {
		return false, err
	}
	if st == nil {
		return false, nil
	}
	counter, err := s.session.ChangeCounter(ctx)
	if err != nil {
		return false, err
	}
	return ShouldAskOnClose(true, st.AskOnClose, st.SyncedRemoteHash != "", counter, st.SyncedChangeCounter), nil
}
