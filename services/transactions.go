package services

import (
	"context"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/ledgers"
)

// TransactionService reads and rewrites whole transactions, including multi-split ones, in the
// open ledger.
type TransactionService struct {
	session *ledgers.Session
}

// NewTransactionService returns the service over a session.
func NewTransactionService(session *ledgers.Session) *TransactionService {
	return &TransactionService{session: session}
}

// SplitDetail is one split of a transaction.
type SplitDetail struct {
	ID          int64  `json:"id"`
	AccountID   int64  `json:"accountId"`
	AccountPath string `json:"accountPath"`
	// AccountType is asset, liability, income, expense or equity.
	AccountType string `json:"accountType"`
	// Amount is raw centavos, debit positive, credit negative; null on a forecast without one.
	Amount *int64 `json:"amount"`
	// Side is "debit" (amount > 0) or "credit" (amount < 0); empty when Amount is null.
	Side      string `json:"side"`
	Estimated bool   `json:"estimated"`
	Memo      string `json:"memo"`
	// ReconcileState is "none", "cleared" or "reconciled"; ReconcileDate is YYYY-MM-DD or empty.
	ReconcileState string   `json:"reconcileState"`
	ReconcileDate  string   `json:"reconcileDate"`
	CategoryTag    *TagRef  `json:"categoryTag"`
	OtherTags      []TagRef `json:"otherTags"`
}

// TransactionDetail is a full transaction.
type TransactionDetail struct {
	ID   int64  `json:"id"`
	Date string `json:"date"`
	// Time is HH:MM or empty.
	Time        string `json:"time"`
	Description string `json:"description"`
	Notes       string `json:"notes"`
	// Status is "posted" or "forecast"; only posted transactions can be edited.
	Status string `json:"status"`
	// PayeeID is 0 and PayeeName empty when there is none.
	PayeeID    int64         `json:"payeeId"`
	PayeeName  string        `json:"payeeName"`
	SplitCount int           `json:"splitCount"`
	Splits     []SplitDetail `json:"splits"`
}

// SplitInput is the desired state of one split. Id 0 adds a split; an existing id keeps that
// split (and its reconcile state unless account or amount change).
type SplitInput struct {
	ID        int64 `json:"id"`
	AccountID int64 `json:"accountId"`
	// Amount is raw centavos: debit positive, credit negative; never zero.
	Amount int64  `json:"amount"`
	Memo   string `json:"memo"`
	// CategoryTagID (null/0 = none) and OtherTagIDs replace the split's tags. Only
	// Income/Expenses splits take tags.
	CategoryTagID *int64  `json:"categoryTagId"`
	OtherTagIDs   []int64 `json:"otherTagIds"`
}

// TransactionInput is a whole transaction as the details panel sends it.
type TransactionInput struct {
	Date string `json:"date"`
	// Time is HH:MM or empty.
	Time        string       `json:"time"`
	Description string       `json:"description"`
	Notes       string       `json:"notes"`
	Splits      []SplitInput `json:"splits"`
	// PayeeID and PayeeName set the payee: PayeeID picks an existing one; otherwise PayeeName is
	// reused if a payee with that name exists (ignoring case and accents) or created on the fly.
	// Both omitted leaves the payee alone on an edit (and none on create); PayeeID 0 with no
	// name clears it.
	PayeeID   *int64 `json:"payeeId"`
	PayeeName string `json:"payeeName"`

	// ConfirmReconciled lets an update change or remove reconciled splits; without it the call
	// fails with code "reconciled_split" (params: transaction_id, split_ids). Ignored on create.
	ConfirmReconciled bool `json:"confirmReconciled"`
}

func (in TransactionInput) header() bookkeeping.TransactionHeader {
	h := bookkeeping.TransactionHeader{Date: in.Date, Description: in.Description, Notes: in.Notes,
		Payee: payeeRef(in.PayeeID, in.PayeeName)}
	if in.Time != "" {
		t := in.Time
		h.Time = &t
	}
	return h
}

func (in TransactionInput) edits() []bookkeeping.SplitEdit {
	out := make([]bookkeeping.SplitEdit, len(in.Splits))
	for i, s := range in.Splits {
		e := bookkeeping.SplitEdit{ID: s.ID, AccountID: s.AccountID, Amount: s.Amount, Memo: s.Memo,
			OtherTagIDs: s.OtherTagIDs}
		if s.CategoryTagID != nil {
			e.CategoryTagID = *s.CategoryTagID
		}
		out[i] = e
	}
	return out
}

func transactionDetail(d bookkeeping.TransactionDetail) TransactionDetail {
	out := TransactionDetail{
		ID: d.ID, Date: d.Date, Description: d.Description, Notes: d.Notes, Status: d.Status,
		SplitCount: len(d.Splits), Splits: make([]SplitDetail, 0, len(d.Splits)),
	}
	if d.Time != nil {
		out.Time = *d.Time
	}
	if d.PayeeID != nil {
		out.PayeeID = *d.PayeeID
		out.PayeeName = d.PayeeName
	}
	for _, s := range d.Splits {
		sd := SplitDetail{
			ID: s.ID, AccountID: s.AccountID, AccountPath: s.AccountPath, AccountType: s.AccountType,
			Amount: s.Amount, Estimated: s.Estimated, Memo: s.Memo, ReconcileState: s.ReconcileState,
			OtherTags: tagRefs(s.OtherTags),
		}
		if s.Amount != nil {
			sd.Side = "credit"
			if *s.Amount > 0 {
				sd.Side = "debit"
			}
		}
		if s.ReconcileDate != nil {
			sd.ReconcileDate = *s.ReconcileDate
		}
		if s.CategoryTag != nil {
			r := tagRef(*s.CategoryTag)
			sd.CategoryTag = &r
		}
		out.Splits = append(out.Splits, sd)
	}
	return out
}

// Get returns a transaction with all its splits, ordered by split id.
func (s *TransactionService) Get(id int64) (TransactionDetail, error) {
	conn, err := s.session.DB()
	if err != nil {
		return TransactionDetail{}, err
	}
	d, err := bookkeeping.GetTransactionDetail(context.Background(), conn, id)
	if err != nil {
		return TransactionDetail{}, err
	}
	return transactionDetail(d), nil
}

// Update rewrites a posted transaction: header and the full list of splits. It must balance
// (error "unbalanced_transaction", params sum and remaining).
func (s *TransactionService) Update(id int64, in TransactionInput) error {
	conn, err := s.session.DB()
	if err != nil {
		return err
	}
	return bookkeeping.UpdateTransactionSplits(context.Background(), conn, id, bookkeeping.SplitsUpdate{
		Header: in.header(), Splits: in.edits(), ConfirmReconciled: in.ConfirmReconciled,
	})
}

// Create records a new multi-split transaction and returns its id.
func (s *TransactionService) Create(in TransactionInput) (int64, error) {
	conn, err := s.session.DB()
	if err != nil {
		return 0, err
	}
	return bookkeeping.CreateTransaction(context.Background(), conn, bookkeeping.NewTransaction{
		Header: in.header(), Splits: in.edits(),
	})
}
