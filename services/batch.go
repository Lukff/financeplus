package services

import (
	"context"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/ledgers"
)

// BatchService executes batch updates and deletions atomically in one database transaction.
type BatchService struct {
	session *ledgers.Session
}

func NewBatchService(session *ledgers.Session) *BatchService {
	return &BatchService{session: session}
}

// BatchCounterpart moves the other side of simple transactions, seen from the register of
// RegisterAccountID, to AccountID.
type BatchCounterpart struct {
	RegisterAccountID int64 `json:"registerAccountId"`
	AccountID         int64 `json:"accountId"`
}

// BatchChangesInput is what to change; every field is optional.
type BatchChangesInput struct {
	// AddTagIDs and RemoveTagIDs change the tags of the Income/Expenses splits. An added tag may
	// not share a tree with another added tag ("tag_same_tree") nor with a tag a split keeps
	// ("batch_tag_same_tree"); to swap a tag for another of its tree, remove the old one too.
	AddTagIDs    []int64 `json:"addTagIds"`
	RemoveTagIDs []int64 `json:"removeTagIds"`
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

type BatchResult struct {
	Count int `json:"count"`
}

// Update applies the changes atomically to all listed transactions. Refusals naming transactions
// ("batch_not_found", "batch_not_posted", "batch_not_simple", "batch_counterpart_type",
// "batch_tags_not_applicable", "batch_tag_same_tree", "batch_reconciled") carry params
// transaction_ids (at most 50) and count.
func (s *BatchService) Update(transactionIDs []int64, in BatchChangesInput) (BatchResult, error) {
	conn, err := s.session.DB()
	if err != nil {
		return BatchResult{}, err
	}
	n, err := bookkeeping.BatchUpdate(context.Background(), conn, transactionIDs, in.changes())
	return BatchResult{Count: n}, err
}

// Delete removes all listed transactions atomically. Reconciled splits require confirmReconciled
// ("batch_reconciled" otherwise).
func (s *BatchService) Delete(transactionIDs []int64, confirmReconciled bool) (BatchResult, error) {
	conn, err := s.session.DB()
	if err != nil {
		return BatchResult{}, err
	}
	n, err := bookkeeping.BatchDelete(context.Background(), conn, transactionIDs, confirmReconciled)
	return BatchResult{Count: n}, err
}

type BatchSummary struct {
	// Count is how many of the ids are in that register; Missing how many are not.
	Count   int `json:"count"`
	Missing int `json:"missing"`
	// Total sums the lines' Amount column (natural sign: money in is positive for an asset, debt
	// added is positive for a liability, spending is positive in an expense account).
	Total int64 `json:"total"`
}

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
