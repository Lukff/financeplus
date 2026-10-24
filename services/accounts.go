package services

import (
	"context"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/ledgers"
)

// AccountService manages the accounts of the open ledger. It asks the session for the database on
// every call and keeps no handle of its own.
type AccountService struct {
	session *ledgers.Session
}

// NewAccountService returns the service over a session.
func NewAccountService(session *ledgers.Session) *AccountService {
	return &AccountService{session: session}
}

// AccountView is one row of the account tree, in tree order. Balances use natural signs: what an
// asset holds, what a liability owes, what an expense spent, what an income earned. Only posted
// entries count.
type AccountView struct {
	ID          int64  `json:"id"`
	ParentID    int64  `json:"parentId"` // 0 for the five root accounts
	Name        string `json:"name"`
	Type        string `json:"type"` // asset | liability | income | expense | equity
	Subtype     string `json:"subtype"`
	Placeholder bool   `json:"placeholder"`
	Hidden      bool   `json:"hidden"`
	Closed      bool   `json:"closed"`
	Root        bool   `json:"root"`
	Depth       int    `json:"depth"`
	// ClosingDay and DueDay are a credit card's cycle days (1 to 31); 0 when not set.
	ClosingDay int `json:"closingDay"`
	DueDay     int `json:"dueDay"`
	// Balance is the account's own balance in centavos; Total adds everything below it.
	Balance int64 `json:"balance"`
	Total   int64 `json:"total"`
}

// List returns every account of the open ledger in tree order.
func (s *AccountService) List() ([]AccountView, error) {
	conn, err := s.session.DB()
	if err != nil {
		return nil, err
	}
	nodes, err := bookkeeping.ListAccounts(context.Background(), conn)
	if err != nil {
		return nil, err
	}
	out := make([]AccountView, len(nodes))
	for i, n := range nodes {
		v := AccountView{
			ID: n.ID, Name: n.Name, Type: n.Type, Subtype: n.Subtype, Placeholder: n.Placeholder,
			Hidden: n.Hidden, Closed: n.Closed, Root: n.Root, Depth: n.Depth, Balance: n.Balance, Total: n.Total,
			ClosingDay: n.ClosingDay, DueDay: n.DueDay,
		}
		if n.ParentID != nil {
			v.ParentID = *n.ParentID
		}
		out[i] = v
	}
	return out, nil
}

// SuggestionView is where a new account of some kind should go.
type SuggestionView struct {
	Kind    string `json:"kind"`
	Type    string `json:"type"`
	Subtype string `json:"subtype"`
	RootID  int64  `json:"rootId"`
	// GroupKey is the container the account goes into ("bank", "credit_card", ...), empty when it
	// goes straight under the root. GroupID is that container when it exists, else 0 (it is
	// created with the account).
	GroupKey string `json:"groupKey"`
	GroupID  int64  `json:"groupId"`
}

// Suggest proposes the type, subtype and place for an account of the given kind.
func (s *AccountService) Suggest(kind string) (SuggestionView, error) {
	conn, err := s.session.DB()
	if err != nil {
		return SuggestionView{}, err
	}
	sug, err := bookkeeping.SuggestAccount(context.Background(), conn, bookkeeping.Kind(kind))
	if err != nil {
		return SuggestionView{}, err
	}
	return SuggestionView{
		Kind: string(sug.Kind), Type: sug.Type, Subtype: sug.Subtype, RootID: sug.RootID,
		GroupKey: sug.GroupKey, GroupID: sug.GroupID,
	}, nil
}

// NewAccountInput describes an account to create.
type NewAccountInput struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
	// ParentID places the account under an existing account of the same type; 0 follows the
	// suggestion.
	ParentID int64 `json:"parentId"`
	// GroupName names the group created on demand (only used when the suggested group is missing).
	GroupName string `json:"groupName"`
	// ClosingDay and DueDay set a credit card's cycle (both, or neither; 1 to 31).
	ClosingDay int `json:"closingDay"`
	DueDay     int `json:"dueDay"`
	// OpeningBalance is in centavos, natural terms (what you hold or owe); 0 records nothing.
	OpeningBalance int64  `json:"openingBalance"`
	OpeningDate    string `json:"openingDate"` // YYYY-MM-DD
	// OpeningDescription and OpeningAccountName are shown in the register, so the frontend supplies
	// them in the user's language.
	OpeningDescription string `json:"openingDescription"`
	OpeningAccountName string `json:"openingAccountName"`
}

// Create creates an account and records its opening balance, if any. It returns the new id.
func (s *AccountService) Create(in NewAccountInput) (int64, error) {
	conn, err := s.session.DB()
	if err != nil {
		return 0, err
	}
	n := bookkeeping.NewAccount{
		Name: in.Name, Kind: bookkeeping.Kind(in.Kind), GroupName: in.GroupName,
		ClosingDay: in.ClosingDay, DueDay: in.DueDay,
		OpeningDate: in.OpeningDate, OpeningDescription: in.OpeningDescription, OpeningAccountName: in.OpeningAccountName,
	}
	if in.ParentID != 0 {
		n.ParentID = &in.ParentID
	}
	if in.OpeningBalance != 0 {
		n.OpeningBalance = &in.OpeningBalance
	}
	return bookkeeping.CreateAccount(context.Background(), conn, n)
}

// OpeningBalanceView is an account's opening balance as the adjust dialog shows it (M2-S14).
type OpeningBalanceView struct {
	AccountID int64 `json:"accountId"`
	// Exists is false when the account has no opening balance; transactionId, amount, date and
	// reconciled are then zero values.
	Exists        bool  `json:"exists"`
	TransactionID int64 `json:"transactionId"`
	// Amount is in centavos, natural terms (what you hold or owe).
	Amount int64  `json:"amount"`
	Date   string `json:"date"` // YYYY-MM-DD
	// Reconciled: the entry is reconciled with a statement and cannot be adjusted.
	Reconciled bool `json:"reconciled"`
	// EarliestDate is the date of the earliest other posted entry of the account, "" when none.
	EarliestDate string `json:"earliestDate"`
	// Balance is the account's current balance in centavos (natural terms), as in the tree.
	Balance int64 `json:"balance"`
}

// OpeningBalance returns the opening balance of a real account, or that it has none.
func (s *AccountService) OpeningBalance(accountID int64) (OpeningBalanceView, error) {
	conn, err := s.session.DB()
	if err != nil {
		return OpeningBalanceView{}, err
	}
	o, err := bookkeeping.GetOpeningBalance(context.Background(), conn, accountID)
	if err != nil {
		return OpeningBalanceView{}, err
	}
	return OpeningBalanceView{
		AccountID: o.AccountID, Exists: o.Exists, TransactionID: o.TransactionID, Amount: o.Amount, Date: o.Date,
		Reconciled: o.Reconciled, EarliestDate: o.EarliestDate, Balance: o.Balance,
	}, nil
}

// OpeningBalanceInput sets an account's opening balance.
type OpeningBalanceInput struct {
	AccountID int64 `json:"accountId"`
	// Amount is in centavos, natural terms; 0 removes the opening balance.
	Amount int64  `json:"amount"`
	Date   string `json:"date"` // YYYY-MM-DD
	// OpeningDescription and OpeningAccountName are used only when the entry (or the opening
	// balances account) is created, so the frontend supplies them in the user's language.
	OpeningDescription string `json:"openingDescription"`
	OpeningAccountName string `json:"openingAccountName"`
}

// OpeningBalanceResult reports what SetOpeningBalance did.
type OpeningBalanceResult struct {
	// Outcome is created | updated | removed | unchanged.
	Outcome       string `json:"outcome"`
	TransactionID int64  `json:"transactionId"`
}

// SetOpeningBalance sets, changes or removes (amount 0) an account's opening balance.
func (s *AccountService) SetOpeningBalance(in OpeningBalanceInput) (OpeningBalanceResult, error) {
	conn, err := s.session.DB()
	if err != nil {
		return OpeningBalanceResult{}, err
	}
	r, err := bookkeeping.SetOpeningBalance(context.Background(), conn, bookkeeping.OpeningBalanceInput{
		AccountID: in.AccountID, Amount: in.Amount, Date: in.Date,
		Description: in.OpeningDescription, OpeningAccountName: in.OpeningAccountName,
	})
	if err != nil {
		return OpeningBalanceResult{}, err
	}
	return OpeningBalanceResult{Outcome: r.Outcome, TransactionID: r.TransactionID}, nil
}

// SetCardSettings sets a credit card's closing and due day (both zero clears them).
func (s *AccountService) SetCardSettings(id int64, closingDay, dueDay int) error {
	conn, err := s.session.DB()
	if err != nil {
		return err
	}
	return bookkeeping.SetCardSettings(context.Background(), conn, id, closingDay, dueDay)
}

// Rename renames an account. Root accounts are fixed.
func (s *AccountService) Rename(id int64, name string) error {
	conn, err := s.session.DB()
	if err != nil {
		return err
	}
	return bookkeeping.RenameAccount(context.Background(), conn, id, name)
}

// Move moves an account under another parent of the same type.
func (s *AccountService) Move(id, parentID int64) error {
	conn, err := s.session.DB()
	if err != nil {
		return err
	}
	return bookkeeping.MoveAccount(context.Background(), conn, id, parentID)
}

// SetHidden hides an account from everyday views, or shows it again.
func (s *AccountService) SetHidden(id int64, hidden bool) error {
	conn, err := s.session.DB()
	if err != nil {
		return err
	}
	return bookkeeping.SetAccountHidden(context.Background(), conn, id, hidden)
}

// SetPlaceholder marks an account as a container that takes no entries, or undoes it. Refused
// while the account has entries.
func (s *AccountService) SetPlaceholder(id int64, placeholder bool) error {
	conn, err := s.session.DB()
	if err != nil {
		return err
	}
	return bookkeeping.SetAccountPlaceholder(context.Background(), conn, id, placeholder)
}

// SetClosed closes an account or reopens it. Closing is refused with a non-zero balance.
func (s *AccountService) SetClosed(id int64, closed bool) error {
	conn, err := s.session.DB()
	if err != nil {
		return err
	}
	return bookkeeping.SetAccountClosed(context.Background(), conn, id, closed)
}

// Delete deletes an account that has no entries and no children.
func (s *AccountService) Delete(id int64) error {
	conn, err := s.session.DB()
	if err != nil {
		return err
	}
	return bookkeeping.DeleteAccount(context.Background(), conn, id)
}
