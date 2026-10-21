package services

import (
	"context"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/ledgers"
)

// BatchService edits, deletes and summarizes many transactions at once in the open ledger. Every
// write is all-or-nothing in one database transaction.
type BatchService struct {
	session *ledgers.Session
}

// NewBatchService returns the service over a session.
func NewBatchService(session *ledgers.Session) *BatchService {
	return &BatchService{session: session}
}

// BatchCategory sets the Category tag of the Income/Expenses splits; TagID 0 clears it.
type BatchCategory struct {
	TagID int64 `json:"tagId"`
}

// BatchCounterpart moves the other side of simple transactions, seen from the register of
// RegisterAccountID, to AccountID.
type BatchCounterpart struct {
	RegisterAccountID int64 `json:"registerAccountId"`
	AccountID         int64 `json:"accountId"`
}

// BatchChangesInput is what to change; every field is optional.
type BatchChangesInput struct {
	// Category is null to leave categories alone.
	Category     *BatchCategory `json:"category"`
	AddTagIDs    []int64        `json:"addTagIds"`
	RemoveTagIDs []int64        `json:"removeTagIds"`
	// Counterpart is null to leave accounts alone. Only simple (two-split) transactions can take
	// it, and the new account must be of the same kind as the old one.
	Counterpart *BatchCounterpart `json:"counterpart"`
	// Date is YYYY-MM-DD; empty leaves dates alone.
	Date string `json:"date"`
	// Description replaces the descriptions; empty leaves them alone.
	Description string `json:"description"`
	// PayeeID and PayeeName set the payee like TransactionInput: both omitted leaves it alone,
	// PayeeID 0 with no name clears it, a name is reused or created.
	PayeeID   *int64 `json:"payeeId"`
	PayeeName string `json:"payeeName"`
	// ConfirmReconciled lets the batch move reconciled splits to another account; without it the
	// call fails with "batch_reconciled".
	ConfirmReconciled bool `json:"confirmReconciled"`
}

func (in BatchChangesInput) changes() bookkeeping.BatchChanges {
	ch := bookkeeping.BatchChanges{
		AddTagIDs: in.AddTagIDs, RemoveTagIDs: in.RemoveTagIDs,
		Payee: payeeRef(in.PayeeID, in.PayeeName), ConfirmReconciled: in.ConfirmReconciled,
	}
	if in.Category != nil {
		ch.Category = &bookkeeping.CategoryChange{TagID: in.Category.TagID}
	}
	if in.Counterpart != nil {
		ch.Counterpart = &bookkeeping.CounterpartChange{
			RegisterAccountID: in.Counterpart.RegisterAccountID, AccountID: in.Counterpart.AccountID}
	}
	if in.Date != "" {
		d := in.Date
		ch.Date = &d
	}
	if in.Description != "" {
		d := in.Description
		ch.Description = &d
	}
	return ch
}

// BatchResult reports how many transactions a write touched.
type BatchResult struct {
	Count int `json:"count"`
}

// Update applies the changes to every listed transaction, or to none: on any problem the call
// fails and nothing is written. Refusals that name transactions ("batch_not_found",
// "batch_not_posted", "batch_not_simple", "batch_counterpart_type", "batch_tags_not_applicable",
// "batch_tag_exclusive", "batch_reconciled") carry the params transaction_ids (ids, at most 50)
// and count.
func (s *BatchService) Update(transactionIDs []int64, in BatchChangesInput) (BatchResult, error) {
	conn, err := s.session.DB()
	if err != nil {
		return BatchResult{}, err
	}
	n, err := bookkeeping.BatchUpdate(context.Background(), conn, transactionIDs, in.changes())
	return BatchResult{Count: n}, err
}

// Delete removes every listed transaction, or none. Transactions with reconciled splits need
// confirmReconciled ("batch_reconciled" otherwise). The frontend asks for confirmation first.
func (s *BatchService) Delete(transactionIDs []int64, confirmReconciled bool) (BatchResult, error) {
	conn, err := s.session.DB()
	if err != nil {
		return BatchResult{}, err
	}
	n, err := bookkeeping.BatchDelete(context.Background(), conn, transactionIDs, confirmReconciled)
	return BatchResult{Count: n}, err
}

// BatchSummary is the count and total of a selection as seen in one account's register.
type BatchSummary struct {
	// Count is how many of the ids are in that register; Missing how many are not.
	Count   int `json:"count"`
	Missing int `json:"missing"`
	// Total sums the lines' Amount column (natural sign: money in is positive for an asset, debt
	// added is positive for a liability, spending is positive in an expense account).
	Total int64 `json:"total"`
}

// Summary counts the transactions and totals them for the account's register.
func (s *BatchService) Summary(accountID int64, transactionIDs []int64) (BatchSummary, error) {
	conn, err := s.session.DB()
	if err != nil {
		return BatchSummary{}, err
	}
	sum, err := bookkeeping.SummarizeSelection(context.Background(), conn, accountID, transactionIDs)
	if err != nil {
		return BatchSummary{}, err
	}
	return BatchSummary{Count: sum.Count, Missing: sum.Missing, Total: sum.Total}, nil
}
