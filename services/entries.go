package services

import (
	"context"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/ledgers"
)

// EntryService records everyday entries (spent, received, transferred) in the open ledger. Each
// one becomes a balanced two-split transaction in internal/bookkeeping.
type EntryService struct {
	session *ledgers.Session
}

// NewEntryService returns the service over a session.
func NewEntryService(session *ledgers.Session) *EntryService {
	return &EntryService{session: session}
}

// EntryInput is the simple "from → to" form.
type EntryInput struct {
	// Kind is "expense", "income" or "transfer".
	Kind string `json:"kind"`
	// Amount is in centavos and always positive.
	Amount int64 `json:"amount"`
	// FromID and ToID are account ids; 0 means the default (the Expenses root as the To of an
	// expense, the Income root as the From of an income).
	FromID int64 `json:"fromId"`
	ToID   int64 `json:"toId"`
	// Date is YYYY-MM-DD. Time is HH:MM or empty.
	Date        string `json:"date"`
	Time        string `json:"time"`
	Description string `json:"description"`
	Notes       string `json:"notes"`
}

// Create records an entry and returns the new transaction id.
func (s *EntryService) Create(in EntryInput) (int64, error) {
	conn, err := s.session.DB()
	if err != nil {
		return 0, err
	}
	e := bookkeeping.EntryInput{
		Kind: bookkeeping.EntryKind(in.Kind), Amount: in.Amount, FromID: in.FromID, ToID: in.ToID,
		Date: in.Date, Description: in.Description, Notes: in.Notes,
	}
	if in.Time != "" {
		e.Time = &in.Time
	}
	return bookkeeping.PostEntry(context.Background(), conn, e)
}
