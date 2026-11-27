package services

import (
	"context"
	"time"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/cards"
	"financeplus/internal/db"
	"financeplus/internal/ledgers"
)

type HomeService struct {
	session *ledgers.Session
	now     func() time.Time
}

func NewHomeService(session *ledgers.Session) *HomeService {
	return &HomeService{session: session, now: time.Now}
}

// HomeAccountView balances use natural signs.
type HomeAccountView struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Currency    string `json:"currency"`
	Group       string `json:"group"`
	Subtype     string `json:"subtype"`
	Balance     int64  `json:"balance"`
	MainBalance *int64 `json:"mainBalance"`
	MissingRate bool   `json:"missingRate,omitempty"`
	// Statement is the open statement of a credit card with its cycle set; nil otherwise.
	Statement *HomeStatementView `json:"statement"`
}

type HomeStatementView struct {
	Total int64  `json:"total"`
	Due   string `json:"due"` // YYYY-MM-DD
	End   string `json:"end"` // closing date, YYYY-MM-DD
}

// HomeSummaryView is the Home summary. Amounts are int64 centavos; only posted entries count.
type HomeSummaryView struct {
	Assets                []HomeAccountView `json:"assets"`
	Liabilities           []HomeAccountView `json:"liabilities"`
	AssetsTotal           int64             `json:"assetsTotal"`
	LiabilitiesTotal      int64             `json:"liabilitiesTotal"`
	NetWorth              int64             `json:"netWorth"`
	MissingRateCurrencies []string          `json:"missingRateCurrencies,omitempty"`
	// MonthStart and Today (YYYY-MM-DD, the machine's local date) delimit the month to date.
	MonthStart string `json:"monthStart"`
	Today      string `json:"today"`
	Income     int64  `json:"income"`
	Expenses   int64  `json:"expenses"`
	Result     int64  `json:"result"`
	// UntaggedCount counts transactions with an Income/Expenses split that has no tags (the
	// to-review list); UntaggedAccountID is the real account with the most untagged splits (0 when
	// none) and UntaggedInAccount how many.
	UntaggedCount     int   `json:"untaggedCount"`
	UntaggedAccountID int64 `json:"untaggedAccountId"`
	UntaggedInAccount int   `json:"untaggedInAccount"`
}

func homeAccounts(ctx context.Context, q db.Querier, in []bookkeeping.HomeAccount, today string) []HomeAccountView {
	out := make([]HomeAccountView, len(in))
	for i, a := range in {
		out[i] = HomeAccountView{
			ID: a.ID, Name: a.Name, Currency: a.Currency, Group: a.Group, Subtype: a.Subtype,
			Balance: a.Balance, MainBalance: a.MainBalance, MissingRate: a.MissingRate,
		}
		if a.Subtype == "credit_card" {
			// A card without a cycle (or any other trouble) simply shows no statement line.
			if st, err := cards.OpenStatement(ctx, q, a.ID, today); err == nil {
				out[i].Statement = &HomeStatementView{Total: st.Total, Due: st.Due, End: st.End}
			}
		}
	}
	return out
}

func (s *HomeService) Summary() (HomeSummaryView, error) {
	conn, err := s.session.DB()
	if err != nil {
		return HomeSummaryView{}, err
	}
	ctx, today := context.Background(), s.now().Format("2006-01-02")
	h, err := bookkeeping.Home(ctx, conn, today)
	if err != nil {
		return HomeSummaryView{}, err
	}
	return HomeSummaryView{
		Assets: homeAccounts(ctx, conn, h.Assets, today), Liabilities: homeAccounts(ctx, conn, h.Liabilities, today),
		AssetsTotal: h.AssetsTotal, LiabilitiesTotal: h.LiabilitiesTotal, NetWorth: h.NetWorth,
		MissingRateCurrencies: h.MissingRateCurrencies,
		MonthStart:            h.MonthStart, Today: h.Today, Income: h.Income, Expenses: h.Expenses, Result: h.Result,
		UntaggedCount: h.UntaggedCount, UntaggedAccountID: h.UntaggedAccountID,
		UntaggedInAccount: h.UntaggedInAccount,
	}, nil
}
