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
	// CategoryTagID and OtherTagIDs tag the Income/Expenses split. Both omitted/null leaves
	// existing tags alone on an edit (and tags nothing on create); if either is sent, both
	// replace the current tags (null/0 category clears it, [] clears the others). Transfers
	// take no tags.
	CategoryTagID *int64  `json:"categoryTagId"`
	OtherTagIDs   []int64 `json:"otherTagIds"`
	// PayeeID and PayeeName set the payee: PayeeID picks an existing one; otherwise PayeeName is
	// reused if a payee with that name exists (ignoring case and accents) or created on the fly.
	// Both omitted leaves the payee alone on an edit (and none on create); PayeeID 0 with no
	// name clears it.
	PayeeID   *int64 `json:"payeeId"`
	PayeeName string `json:"payeeName"`
	// ConfirmReconciled lets an edit (RegisterService.Update) change the account or amount of
	// reconciled splits; without it the call fails with "reconciled_split". Ignored on create.
	ConfirmReconciled bool `json:"confirmReconciled"`
}

// toBookkeeping converts the DTO to the core input.
func (in EntryInput) toBookkeeping() bookkeeping.EntryInput {
	e := bookkeeping.EntryInput{
		Kind: bookkeeping.EntryKind(in.Kind), Amount: in.Amount, FromID: in.FromID, ToID: in.ToID,
		Date: in.Date, Description: in.Description, Notes: in.Notes,
	}
	if in.Time != "" {
		t := in.Time
		e.Time = &t
	}
	if in.CategoryTagID != nil || in.OtherTagIDs != nil {
		et := &bookkeeping.EntryTags{OtherTagIDs: in.OtherTagIDs}
		if in.CategoryTagID != nil {
			et.CategoryTagID = *in.CategoryTagID
		}
		e.Tags = et
	}
	e.Payee = payeeRef(in.PayeeID, in.PayeeName)
	e.ConfirmReconciled = in.ConfirmReconciled
	return e
}

// Create records an entry and returns the new transaction id.
func (s *EntryService) Create(in EntryInput) (int64, error) {
	conn, err := s.session.DB()
	if err != nil {
		return 0, err
	}
	e := in.toBookkeeping()
	return bookkeeping.PostEntry(context.Background(), conn, e)
}
