package services

import (
	"context"
	"time"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/ledgers"
)

// HomeService answers the Home screen: balances, net worth, the month so far and what still needs
// a category. It asks the session for the database on every call.
type HomeService struct {
	session *ledgers.Session
	now     func() time.Time
}

// NewHomeService returns the service over a session.
func NewHomeService(session *ledgers.Session) *HomeService {
	return &HomeService{session: session, now: time.Now}
}

// HomeAccountView is a real account on the Home summary (natural sign).
type HomeAccountView struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Group   string `json:"group"`
	Subtype string `json:"subtype"`
	Balance int64  `json:"balance"`
}

// HomeSummaryView is the Home summary. Amounts are int64 centavos; only posted entries count.
type HomeSummaryView struct {
	Assets           []HomeAccountView `json:"assets"`
	Liabilities      []HomeAccountView `json:"liabilities"`
	AssetsTotal      int64             `json:"assetsTotal"`
	LiabilitiesTotal int64             `json:"liabilitiesTotal"`
	NetWorth         int64             `json:"netWorth"`
	// MonthStart and Today (YYYY-MM-DD, the machine's local date) delimit the month to date.
	MonthStart string `json:"monthStart"`
	Today      string `json:"today"`
	Income     int64  `json:"income"`
	Expenses   int64  `json:"expenses"`
	Result     int64  `json:"result"`
	// UncategorizedCount counts entries without a category; UncategorizedAccountId is the real
	// account with the most of them (0 when none) and UncategorizedInAccount how many.
	UncategorizedCount     int   `json:"uncategorizedCount"`
	UncategorizedAccountID int64 `json:"uncategorizedAccountId"`
	UncategorizedInAccount int   `json:"uncategorizedInAccount"`
}

func homeAccounts(in []bookkeeping.HomeAccount) []HomeAccountView {
	out := make([]HomeAccountView, len(in))
	for i, a := range in {
		out[i] = HomeAccountView{ID: a.ID, Name: a.Name, Group: a.Group, Subtype: a.Subtype, Balance: a.Balance}
	}
	return out
}

// Summary returns the Home summary of the open ledger for the machine's local date.
func (s *HomeService) Summary() (HomeSummaryView, error) {
	conn, err := s.session.DB()
	if err != nil {
		return HomeSummaryView{}, err
	}
	h, err := bookkeeping.Home(context.Background(), conn, s.now().Format("2006-01-02"))
	if err != nil {
		return HomeSummaryView{}, err
	}
	return HomeSummaryView{
		Assets: homeAccounts(h.Assets), Liabilities: homeAccounts(h.Liabilities),
		AssetsTotal: h.AssetsTotal, LiabilitiesTotal: h.LiabilitiesTotal, NetWorth: h.NetWorth,
		MonthStart: h.MonthStart, Today: h.Today, Income: h.Income, Expenses: h.Expenses, Result: h.Result,
		UncategorizedCount: h.UncategorizedCount, UncategorizedAccountID: h.UncategorizedAccountID,
		UncategorizedInAccount: h.UncategorizedInAccount,
	}, nil
}
