package services

import (
	"context"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/ledgers"
)

type EntryService struct {
	session *ledgers.Session
}

func NewEntryService(session *ledgers.Session) *EntryService {
	return &EntryService{session: session}
}

type EntryInput struct {
	// Kind is "expense", "income" or "transfer".
	Kind string `json:"kind"`
	// Amount is in the ledger's main currency minor units and always positive.
	Amount int64 `json:"amount"`
	// FromQuantity and ToQuantity are non-negative minor units in the respective account's currency
	// (0 defaults to Amount for main-currency accounts).
	FromQuantity int64 `json:"fromQuantity"`
	ToQuantity   int64 `json:"toQuantity"`
	// FromID and ToID are account ids; 0 means the default (the Expenses root as the To of an
	// expense, the Income root as the From of an income).
	FromID int64 `json:"fromId"`
	ToID   int64 `json:"toId"`
	// Date is YYYY-MM-DD. Time is HH:MM or empty.
	Date        string `json:"date"`
	Time        string `json:"time"`
	Description string `json:"description"`
	Notes       string `json:"notes"`
	// TagIDs tag the Income/Expenses split (any number, at most one per tree, else
	// "tag_same_tree"). Omitted/null leaves the existing tags alone on an edit (and tags nothing on
	// create); an array replaces the current tags ([] clears them). Transfers take no tags.
	TagIDs []int64 `json:"tagIds"`
	// PayeeID and PayeeName set the payee: PayeeID picks an existing one; otherwise PayeeName is
	// reused if a payee with that name exists (ignoring case and accents) or created on the fly.
	// Both omitted leaves the payee alone on an edit (and none on create); PayeeID 0 with no
	// name clears it.
	PayeeID   *int64 `json:"payeeId"`
	PayeeName string `json:"payeeName"`
	// ConfirmReconciled lets an edit (RegisterService.Update) change the account or amount of
	// reconciled splits; without it the call fails with "reconciled_split". Ignored on create.
	ConfirmReconciled bool `json:"confirmReconciled"`
	// Forecast writes (or keeps) a one-off forecast; on an edit of one, false posts it. AmountState
	// is "fixed" (or empty), "estimated" or "unknown" (Amount 0). A posted entry cannot become a
	// forecast ("invalid_status").
	Forecast    bool   `json:"forecast,omitempty"`
	AmountState string `json:"amountState,omitempty"`
}

func (in EntryInput) toBookkeeping() bookkeeping.EntryInput {
	e := bookkeeping.EntryInput{
		Kind: bookkeeping.EntryKind(in.Kind), Amount: in.Amount,
		FromQuantity: in.FromQuantity, ToQuantity: in.ToQuantity,
		FromID: in.FromID, ToID: in.ToID,
		Date: in.Date, Description: in.Description, Notes: in.Notes,
	}
	if in.Time != "" {
		t := in.Time
		e.Time = &t
	}
	if in.TagIDs != nil {
		e.TagIDs = in.TagIDs
	}
	e.Payee = payeeRef(in.PayeeID, in.PayeeName)
	e.ConfirmReconciled = in.ConfirmReconciled
	e.Forecast, e.AmountState = in.Forecast, in.AmountState
	return e
}

func (s *EntryService) Create(in EntryInput) (int64, error) {
	conn, err := s.session.DB()
	if err != nil {
		return 0, err
	}
	e := in.toBookkeeping()
	return bookkeeping.PostEntry(context.Background(), conn, e)
}
