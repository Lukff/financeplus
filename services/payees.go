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

// PayeeAlias is a text pattern that points imported lines at a payee.
type PayeeAlias struct {
	ID int64 `json:"id"`
	// Pattern is stored normalized: lowercase, whitespace collapsed, no installment suffix.
	Pattern string `json:"pattern"`
	// MatchType is "equals", "starts_with" or "contains".
	MatchType string `json:"matchType"`
	PayeeID   int64  `json:"payeeId"`
	PayeeName string `json:"payeeName"`
	// CreatedFromBatchID is the import that created the alias, 0 when it was added by hand.
	CreatedFromBatchID int64 `json:"createdFromBatchId"`
}

// PayeeAliasInput is the editable part of an alias.
type PayeeAliasInput struct {
	Pattern   string `json:"pattern"`
	MatchType string `json:"matchType"`
	PayeeID   int64  `json:"payeeId"`
}

func aliasDTO(a bookkeeping.AliasInfo) PayeeAlias {
	return PayeeAlias{
		ID: a.ID, Pattern: a.Pattern, MatchType: string(a.MatchType), PayeeID: a.PayeeID,
		PayeeName: a.PayeeName, CreatedFromBatchID: a.CreatedFromBatchID,
	}
}

func aliasInput(in PayeeAliasInput) bookkeeping.AliasInput {
	return bookkeeping.AliasInput{Pattern: in.Pattern, MatchType: bookkeeping.MatchType(in.MatchType), PayeeID: in.PayeeID}
}

// ListAliases returns every alias, oldest first.
func (s *PayeeService) ListAliases() ([]PayeeAlias, error) {
	conn, err := s.session.DB()
	if err != nil {
		return nil, err
	}
	all, err := bookkeeping.ListAliases(context.Background(), conn)
	if err != nil {
		return nil, err
	}
	out := make([]PayeeAlias, len(all))
	for i, a := range all {
		out[i] = aliasDTO(a)
	}
	return out, nil
}

// CreateAlias adds an alias. Fails with "payee_alias_pattern_empty", "payee_alias_pattern_too_long",
// "payee_alias_match_invalid", "payee_alias_exists" or "payee_not_found".
func (s *PayeeService) CreateAlias(in PayeeAliasInput) (PayeeAlias, error) {
	conn, err := s.session.DB()
	if err != nil {
		return PayeeAlias{}, err
	}
	a, err := bookkeeping.CreateAlias(context.Background(), conn, aliasInput(in))
	if err != nil {
		return PayeeAlias{}, err
	}
	return aliasDTO(a), nil
}

// UpdateAlias changes an alias's pattern, match type and payee. Past transactions are not touched.
func (s *PayeeService) UpdateAlias(id int64, in PayeeAliasInput) (PayeeAlias, error) {
	conn, err := s.session.DB()
	if err != nil {
		return PayeeAlias{}, err
	}
	a, err := bookkeeping.UpdateAlias(context.Background(), conn, id, aliasInput(in))
	if err != nil {
		return PayeeAlias{}, err
	}
	return aliasDTO(a), nil
}

// DeleteAlias removes an alias. Past transactions keep their payee.
func (s *PayeeService) DeleteAlias(id int64) error {
	conn, err := s.session.DB()
	if err != nil {
		return err
	}
	return bookkeeping.DeleteAlias(context.Background(), conn, id)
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
