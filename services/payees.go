package services

import (
	"context"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/ledgers"
)

// PayeeService manages the payees (merchants and counterparties) of the open ledger.
type PayeeService struct {
	session *ledgers.Session
}

// NewPayeeService returns the service over a session.
func NewPayeeService(session *ledgers.Session) *PayeeService {
	return &PayeeService{session: session}
}

// Payee is a payee as shown on a register row, in the details panel and in pickers.
type Payee struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// PayeeItem is a payee with the number of transactions that use it.
type PayeeItem struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Uses int    `json:"uses"`
}

// MergeResult reports a merge.
type MergeResult struct {
	// Moved is the number of transactions that were re-pointed.
	Moved int `json:"moved"`
}

func payeeItem(p bookkeeping.PayeeInfo) PayeeItem {
	return PayeeItem{ID: p.ID, Name: p.Name, Uses: p.Uses}
}

// payeeRef builds the core reference from the DTO fields, or nil when neither was sent (leave
// the payee alone). An id of 0 with no name clears the payee.
func payeeRef(id *int64, name string) *bookkeeping.PayeeRef {
	if id == nil && name == "" {
		return nil
	}
	ref := bookkeeping.PayeeRef{Name: name}
	if id != nil {
		ref.ID = *id
	}
	return &ref
}

// List returns every payee with its usage count, ordered by name.
func (s *PayeeService) List() ([]PayeeItem, error) {
	conn, err := s.session.DB()
	if err != nil {
		return nil, err
	}
	all, err := bookkeeping.ListPayees(context.Background(), conn)
	if err != nil {
		return nil, err
	}
	out := make([]PayeeItem, len(all))
	for i, p := range all {
		out[i] = payeeItem(p)
	}
	return out, nil
}

// Search returns up to limit payees whose name contains query, ignoring case and accents, best
// matches first. An empty query returns the most used ones. A limit outside 1..50 means 8.
func (s *PayeeService) Search(query string, limit int) ([]PayeeItem, error) {
	conn, err := s.session.DB()
	if err != nil {
		return nil, err
	}
	if limit < 1 || limit > 50 {
		limit = 8
	}
	found, err := bookkeeping.SearchPayees(context.Background(), conn, query, limit)
	if err != nil {
		return nil, err
	}
	out := make([]PayeeItem, len(found))
	for i, p := range found {
		out[i] = payeeItem(p)
	}
	return out, nil
}

// Create adds a payee. A name already taken (ignoring case and accents) fails with
// "payee_name_taken".
func (s *PayeeService) Create(name string) (PayeeItem, error) {
	conn, err := s.session.DB()
	if err != nil {
		return PayeeItem{}, err
	}
	p, err := bookkeeping.CreatePayee(context.Background(), conn, name)
	if err != nil {
		return PayeeItem{}, err
	}
	return payeeItem(p), nil
}

// Rename changes a payee's name.
func (s *PayeeService) Rename(id int64, name string) error {
	conn, err := s.session.DB()
	if err != nil {
		return err
	}
	return bookkeeping.RenamePayee(context.Background(), conn, id, name)
}

// Delete removes a payee no transaction uses; a used one fails with "payee_in_use".
func (s *PayeeService) Delete(id int64) error {
	conn, err := s.session.DB()
	if err != nil {
		return err
	}
	return bookkeeping.DeletePayee(context.Background(), conn, id)
}

// Merge re-points every transaction of payee fromId at payee intoId and deletes fromId. The
// frontend asks for confirmation first.
func (s *PayeeService) Merge(fromId, intoId int64) (MergeResult, error) {
	conn, err := s.session.DB()
	if err != nil {
		return MergeResult{}, err
	}
	moved, err := bookkeeping.MergePayees(context.Background(), conn, fromId, intoId)
	if err != nil {
		return MergeResult{}, err
	}
	return MergeResult{Moved: moved}, nil
}
