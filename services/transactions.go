package services

import (
	"context"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/ledgers"
)

type TransactionService struct {
	session *ledgers.Session
}

func NewTransactionService(session *ledgers.Session) *TransactionService {
	return &TransactionService{session: session}
}

type SplitDetail struct {
	ID          int64  `json:"id"`
	AccountID   int64  `json:"accountId"`
	AccountPath string `json:"accountPath"`
	// AccountType is asset, liability, income, expense or equity.
	AccountType     string `json:"accountType"`
	AccountCurrency string `json:"accountCurrency"`
	// Amount is raw minor units in the main currency, debit positive, credit negative; null on a forecast without one.
	Amount *int64 `json:"amount"`
	// Quantity is raw minor units in the account's currency, debit positive, credit negative.
	Quantity *int64 `json:"quantity"`
	// Side is "debit" (amount > 0) or "credit" (amount < 0); empty when Amount is null.
	Side      string `json:"side"`
	Estimated bool   `json:"estimated"`
	Memo      string `json:"memo"`
	// ReconcileState is "none", "cleared" or "reconciled"; ReconcileDate is YYYY-MM-DD or empty.
	ReconcileState string `json:"reconcileState"`
	ReconcileDate  string `json:"reconcileDate"`
	// Tags are the split's tags, ordered by path (at most one per tree).
	Tags []TagRef `json:"tags"`
}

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
	PayeeID   int64  `json:"payeeId"`
	PayeeName string `json:"payeeName"`
	// ScheduleID and ScheduleName name the schedule the transaction belongs to (0 and empty for none).
	ScheduleID   int64         `json:"scheduleId"`
	ScheduleName string        `json:"scheduleName"`
	SplitCount   int           `json:"splitCount"`
	Splits       []SplitDetail `json:"splits"`
}

// SplitInput is the desired state of one split. Id 0 adds a split; an existing id keeps that
// split (and its reconcile state unless account or amount change).
type SplitInput struct {
	ID        int64 `json:"id"`
	AccountID int64 `json:"accountId"`
	// Amount is raw minor units in the main currency: debit positive, credit negative; never zero.
	Amount int64 `json:"amount"`
	// Quantity is raw minor units in the account's currency; null defaults to Amount on main-currency accounts.
	Quantity *int64 `json:"quantity"`
	Memo     string `json:"memo"`
	// TagIDs replace the split's tags (null or [] = none; at most one per tree, else
	// "tag_same_tree"). Only Income/Expenses splits take tags.
	TagIDs []int64 `json:"tagIds"`
}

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
		out[i] = bookkeeping.SplitEdit{ID: s.ID, AccountID: s.AccountID, Amount: s.Amount, Quantity: s.Quantity, Memo: s.Memo,
			TagIDs: s.TagIDs}
	}
	return out
}

func transactionDetail(d bookkeeping.TransactionDetail) TransactionDetail {
	out := TransactionDetail{
		ID: d.ID, Date: d.Date, Description: d.Description, Notes: d.Notes, Status: d.Status,
		ScheduleID: d.ScheduleID, ScheduleName: d.ScheduleName,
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
			AccountCurrency: s.AccountCurrency, Amount: s.Amount, Quantity: s.Quantity,
			Estimated: s.Estimated, Memo: s.Memo, ReconcileState: s.ReconcileState,
			Tags: tagRefs(s.Tags),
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

func (s *TransactionService) Create(in TransactionInput) (int64, error) {
	conn, err := s.session.DB()
	if err != nil {
		return 0, err
	}
	return bookkeeping.CreateTransaction(context.Background(), conn, bookkeeping.NewTransaction{
		Header: in.header(), Splits: in.edits(),
	})
}
