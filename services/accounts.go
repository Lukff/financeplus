package services

import (
	"context"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/ledgers"
)

type AccountService struct {
	session *ledgers.Session
}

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
	Currency    string `json:"currency"`
	Placeholder bool   `json:"placeholder"`
	Hidden      bool   `json:"hidden"`
	Closed      bool   `json:"closed"`
	Root        bool   `json:"root"`
	Depth       int    `json:"depth"`
	// ClosingDay and DueDay are a credit card's cycle days (1 to 31); 0 when not set.
	ClosingDay int `json:"closingDay"`
	DueDay     int `json:"dueDay"`
	// Balance is the account's own balance in its currency; Total adds same-currency descendants.
	Balance     int64  `json:"balance"`
	Total       int64  `json:"total"`
	MainBalance *int64 `json:"mainBalance"`
	MissingRate bool   `json:"missingRate,omitempty"`
}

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
			ID: n.ID, Name: n.Name, Type: n.Type, Subtype: n.Subtype, Currency: n.Currency,
			Placeholder: n.Placeholder, Hidden: n.Hidden, Closed: n.Closed, Root: n.Root, Depth: n.Depth,
			Balance: n.Balance, Total: n.Total, MainBalance: n.MainBalance, MissingRate: n.MissingRate,
			ClosingDay: n.ClosingDay, DueDay: n.DueDay,
		}
		if n.ParentID != nil {
			v.ParentID = *n.ParentID
		}
		out[i] = v
	}
	return out, nil
}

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

type NewAccountInput struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
	// ParentID places the account under an existing account of the same type; 0 follows the
	// suggestion.
	ParentID int64 `json:"parentId"`
	// GroupName names the group created on demand (only used when the suggested group is missing).
	GroupName string `json:"groupName"`
	// Currency is the ISO 4217 code for the account; empty defaults to the ledger's main currency.
	Currency string `json:"currency"`
	// ClosingDay and DueDay set a credit card's cycle (both, or neither; 1 to 31).
	ClosingDay int `json:"closingDay"`
	DueDay     int `json:"dueDay"`
	// OpeningBalance is in the account's currency, natural terms (what you hold or owe); 0 records nothing.
	OpeningBalance int64 `json:"openingBalance"`
	// OpeningMainAmount is the natural equivalent in the ledger's main currency when OpeningBalance
	// is non-zero on a foreign-currency account.
	OpeningMainAmount *int64 `json:"openingMainAmount"`
	OpeningDate       string `json:"openingDate"` // YYYY-MM-DD
	// OpeningDescription and OpeningAccountName are shown in the register, so the frontend supplies
	// them in the user's language.
	OpeningDescription string `json:"openingDescription"`
	OpeningAccountName string `json:"openingAccountName"`
}

func (s *AccountService) Create(in NewAccountInput) (int64, error) {
	conn, err := s.session.DB()
	if err != nil {
		return 0, err
	}
	n := bookkeeping.NewAccount{
		Name: in.Name, Kind: bookkeeping.Kind(in.Kind), GroupName: in.GroupName, Currency: in.Currency,
		ClosingDay: in.ClosingDay, DueDay: in.DueDay, OpeningMainAmount: in.OpeningMainAmount,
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

type OpeningBalanceView struct {
	AccountID int64  `json:"accountId"`
	Currency  string `json:"currency"`
	// Exists is false when the account has no opening balance; transactionId, amount, date and
	// reconciled are then zero values.
	Exists        bool  `json:"exists"`
	TransactionID int64 `json:"transactionId"`
	// Amount is in the account's currency, natural terms (what you hold or owe).
	Amount int64 `json:"amount"`
	// MainAmount is in the ledger's main currency, natural terms.
	MainAmount int64  `json:"mainAmount"`
	Date       string `json:"date"` // YYYY-MM-DD
	// Reconciled: the entry is reconciled with a statement and cannot be adjusted.
	Reconciled bool `json:"reconciled"`
	// EarliestDate is the date of the earliest other posted entry of the account, "" when none.
	EarliestDate string `json:"earliestDate"`
	// Balance is the account's current balance in its currency (natural terms), as in the tree.
	Balance int64 `json:"balance"`
}

// OpeningBalance fails unless accountID is a real account.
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
		AccountID: o.AccountID, Currency: o.Currency, Exists: o.Exists, TransactionID: o.TransactionID,
		Amount: o.Amount, MainAmount: o.MainAmount, Date: o.Date,
		Reconciled: o.Reconciled, EarliestDate: o.EarliestDate, Balance: o.Balance,
	}, nil
}

type OpeningBalanceInput struct {
	AccountID int64 `json:"accountId"`
	// Amount is in the account's currency, natural terms; 0 removes the opening balance.
	Amount int64 `json:"amount"`
	// MainAmount is the natural equivalent in the ledger's main currency when Amount is non-zero
	// on a foreign-currency account.
	MainAmount *int64 `json:"mainAmount"`
	Date       string `json:"date"` // YYYY-MM-DD
	// OpeningDescription and OpeningAccountName are used only when the entry (or the opening
	// balances account) is created, so the frontend supplies them in the user's language.
	OpeningDescription string `json:"openingDescription"`
	OpeningAccountName string `json:"openingAccountName"`
}

type OpeningBalanceResult struct {
	// Outcome is created | updated | removed | unchanged.
	Outcome       string `json:"outcome"`
	TransactionID int64  `json:"transactionId"`
}

func (s *AccountService) SetOpeningBalance(in OpeningBalanceInput) (OpeningBalanceResult, error) {
	conn, err := s.session.DB()
	if err != nil {
		return OpeningBalanceResult{}, err
	}
	r, err := bookkeeping.SetOpeningBalance(context.Background(), conn, bookkeeping.OpeningBalanceInput{
		AccountID: in.AccountID, Amount: in.Amount, MainAmount: in.MainAmount, Date: in.Date,
		Description: in.OpeningDescription, OpeningAccountName: in.OpeningAccountName,
	})
	if err != nil {
		return OpeningBalanceResult{}, err
	}
	return OpeningBalanceResult{Outcome: r.Outcome, TransactionID: r.TransactionID}, nil
}

// SetCurrency changes an account's currency while it has no splits.
func (s *AccountService) SetCurrency(id int64, cur string) error {
	conn, err := s.session.DB()
	if err != nil {
		return err
	}
	return bookkeeping.SetAccountCurrency(context.Background(), conn, id, cur)
}

// SetCardSettings sets a credit card's closing and due days (1..31; passing 0 for both clears them).
func (s *AccountService) SetCardSettings(id int64, closingDay, dueDay int) error {
	conn, err := s.session.DB()
	if err != nil {
		return err
	}
	return bookkeeping.SetCardSettings(context.Background(), conn, id, closingDay, dueDay)
}

// Rename rejects root accounts.
func (s *AccountService) Rename(id int64, name string) error {
	conn, err := s.session.DB()
	if err != nil {
		return err
	}
	return bookkeeping.RenameAccount(context.Background(), conn, id, name)
}

// Move requires parentID to have the same account type.
func (s *AccountService) Move(id, parentID int64) error {
	conn, err := s.session.DB()
	if err != nil {
		return err
	}
	return bookkeeping.MoveAccount(context.Background(), conn, id, parentID)
}

func (s *AccountService) SetHidden(id int64, hidden bool) error {
	conn, err := s.session.DB()
	if err != nil {
		return err
	}
	return bookkeeping.SetAccountHidden(context.Background(), conn, id, hidden)
}

// SetPlaceholder marks an account as a container that takes no entries; refused while it has entries.
func (s *AccountService) SetPlaceholder(id int64, placeholder bool) error {
	conn, err := s.session.DB()
	if err != nil {
		return err
	}
	return bookkeeping.SetAccountPlaceholder(context.Background(), conn, id, placeholder)
}

// SetClosed refuses to close an account with a non-zero balance.
func (s *AccountService) SetClosed(id int64, closed bool) error {
	conn, err := s.session.DB()
	if err != nil {
		return err
	}
	return bookkeeping.SetAccountClosed(context.Background(), conn, id, closed)
}

// Delete requires the account to have no entries and no children.
func (s *AccountService) Delete(id int64) error {
	conn, err := s.session.DB()
	if err != nil {
		return err
	}
	return bookkeeping.DeleteAccount(context.Background(), conn, id)
}
