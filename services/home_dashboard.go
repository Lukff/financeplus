package services

import (
	"context"

	"financeplus/internal/bookkeeping"
)

// Layout returns the ids of the dashboard cards the Home shows, in order: the default layout when
// the user never customized it. It lives in the ledger, so it travels with it.
func (s *HomeService) Layout() ([]string, error) {
	conn, err := s.session.DB()
	if err != nil {
		return nil, err
	}
	return bookkeeping.HomeLayout(context.Background(), conn)
}

// SetLayout stores the visible dashboard cards in order (unknown and repeated ids are dropped) and
// returns the layout now in force. It counts as a change of the ledger only when it differs from
// the current one. More than bookkeeping.MaxHomeLayoutIDs ids is "home_layout_invalid".
func (s *HomeService) SetLayout(ids []string) ([]string, error) {
	conn, err := s.session.DB()
	if err != nil {
		return nil, err
	}
	return bookkeeping.SetHomeLayout(context.Background(), conn, ids)
}

// UpcomingView is one bill coming up on the Home: a scheduled forecast with a known amount
// (kind "forecast") or the due date of a card statement (kind "statement"). Amount is positive.
type UpcomingView struct {
	Kind          string `json:"kind"`
	Date          string `json:"date"` // YYYY-MM-DD
	Description   string `json:"description"`
	Amount        int64  `json:"amount"`
	Currency      string `json:"currency"` // Amount's currency; "" means the main one
	Estimated     bool   `json:"estimated"`
	Flow          string `json:"flow"` // forecast only: expense, income or transfer
	TransactionID int64  `json:"transactionId"`
	ScheduleID    int64  `json:"scheduleId"`
	AccountID     int64  `json:"accountId"` // the card, for a statement
	Month         string `json:"month"`     // closing month of a statement
}

// Upcoming returns the next limit bills (forecasts with a known amount and card statement due
// dates, 90 days ahead), oldest first. limit <= 0 means 5. Read only.
func (s *HomeService) Upcoming(limit int) ([]UpcomingView, error) {
	conn, err := s.session.DB()
	if err != nil {
		return nil, err
	}
	rows, err := bookkeeping.HomeUpcoming(context.Background(), conn, s.now().Format("2006-01-02"), limit)
	if err != nil {
		return nil, err
	}
	out := make([]UpcomingView, len(rows))
	for i, r := range rows {
		out[i] = UpcomingView{Kind: r.Kind, Date: r.Date, Description: r.Description, Amount: r.Amount, Currency: r.Currency, Estimated: r.Estimated,
			Flow: r.Flow, TransactionID: r.TransactionID, ScheduleID: r.ScheduleID, AccountID: r.AccountID, Month: r.Month}
	}
	return out, nil
}

// HiddenTrees returns the root tag ids of the trees without a budget that the spending card
// leaves out. Empty by default: every tree is shown. It lives in the ledger.
func (s *HomeService) HiddenTrees() ([]int64, error) {
	conn, err := s.session.DB()
	if err != nil {
		return nil, err
	}
	return bookkeeping.HomeHiddenTrees(context.Background(), conn)
}

// SetHiddenTrees stores the hidden root tag ids (repeated and non-positive ids are dropped) and
// returns the set now in force. More than bookkeeping.MaxHomeHiddenTrees ids is
// "home_hidden_trees_invalid".
func (s *HomeService) SetHiddenTrees(ids []int64) ([]int64, error) {
	conn, err := s.session.DB()
	if err != nil {
		return nil, err
	}
	return bookkeeping.SetHomeHiddenTrees(context.Background(), conn, ids)
}
