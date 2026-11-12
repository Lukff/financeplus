package services

import (
	"context"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/ledgers"
)

// PreferenceService exposes the personal preferences stored in the open ledger (theme, content
// width, remembered choices). The ledger works as the person's profile, so they follow it to
// every machine through sync.
type PreferenceService struct {
	session *ledgers.Session
}

func NewPreferenceService(session *ledgers.Session) *PreferenceService {
	return &PreferenceService{session: session}
}

// All returns every preference stored in the open ledger, by key. One never set is absent.
func (s *PreferenceService) All() (map[string]string, error) {
	conn, err := s.session.DB()
	if err != nil {
		return nil, err
	}
	return bookkeeping.Preferences(context.Background(), conn)
}

// Set stores one preference and returns the value now in force. An unknown key is
// "preference_unknown", a bad value "preference_invalid". It counts as a change of the ledger
// only when the value really differs from the stored one.
func (s *PreferenceService) Set(key, value string) (string, error) {
	conn, err := s.session.DB()
	if err != nil {
		return "", err
	}
	return bookkeeping.SetPreference(context.Background(), conn, key, value)
}
