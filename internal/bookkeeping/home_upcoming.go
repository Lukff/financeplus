package bookkeeping

import (
	"context"
	"errors"
	"sort"

	"financeplus/internal/cards"
	"financeplus/internal/db"
)

const (
	HomeUpcomingForecast  = "forecast"
	HomeUpcomingStatement = "statement"
)

// HomeUpcomingWindowDays is how far ahead the Home looks for bills.
const HomeUpcomingWindowDays = 90

const MaxHomeUpcoming = 20

// HomeUpcomingItem is a bill coming up: a scheduled forecast with a known amount or the due date of
// a card statement. Amount is positive centavos.
type HomeUpcomingItem struct {
	Kind        string // HomeUpcomingForecast or HomeUpcomingStatement
	Date        string // YYYY-MM-DD
	Description string
	Amount      int64
	// Currency is Amount's currency: the forecast's real account's (a card statement is always in
	// the main currency).
	Currency string
	// Estimated says the amount is a guess: an estimated forecast or a statement not closed yet.
	Estimated bool
	// Flow is the schedule kind of a forecast ("expense", "income", "transfer"); empty for a statement.
	Flow          string
	TransactionID int64  // forecast
	ScheduleID    int64  // forecast
	AccountID     int64  // the card, for a statement
	Month         string // closing month of a statement, YYYY-MM
}

// HomeUpcoming returns the next `limit` bills from `today` (inclusive) on, oldest first: forecasts of
// schedules whose amount is known (unknown ones and overdue ones are left out) and the due dates
// of unpaid card statements within HomeUpcomingWindowDays. It is read only. limit <= 0 means 5.
func HomeUpcoming(ctx context.Context, q db.Querier, today string, limit int) ([]HomeUpcomingItem, error) {
	if _, err := isoToday(today); err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 5
	}
	limit = min(limit, MaxHomeUpcoming)
	until, err := cards.AddDays(today, HomeUpcomingWindowDays)
	if err != nil {
		return nil, err
	}
	out := []HomeUpcomingItem{}

	forecasts, err := db.ListScheduleForecasts(ctx, q, until)
	if err != nil {
		return nil, err
	}
	for _, f := range forecasts {
		if f.Unknown || f.Date < today {
			continue
		}
		desc := f.Description
		if f.PayeeName != "" {
			desc = f.PayeeName
		}
		out = append(out, HomeUpcomingItem{
			Kind: HomeUpcomingForecast, Date: f.Date, Description: desc, Amount: f.Amount, Currency: f.Currency, Estimated: f.Estimated,
			Flow: f.Kind, TransactionID: f.TransactionID, ScheduleID: f.ScheduleID,
		})
	}

	cardRows, err := db.ListCreditCards(ctx, q)
	if err != nil {
		return nil, err
	}
	from := cards.AddMonths(cards.MonthOf(today), -1)
	to := cards.AddMonths(cards.MonthOf(until), 1)
	for _, c := range cardRows {
		sts, err := cards.StatementsFromTo(ctx, q, c.ID, from, to, today)
		if errors.Is(err, cards.ErrCycleMissing) || errors.Is(err, cards.ErrNotACard) {
			continue // a card without a cycle has no due date to show
		}
		if err != nil {
			return nil, err
		}
		for _, st := range sts {
			amount := st.Remaining + st.Forecast
			if st.Due < today || st.Due > until || amount <= 0 {
				continue
			}
			out = append(out, HomeUpcomingItem{
				Kind: HomeUpcomingStatement, Date: st.Due, Description: c.Name, Amount: amount,
				Estimated: st.State == cards.StateOpen || st.Forecast > 0, AccountID: c.ID, Month: st.Month,
			})
		}
	}

	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Date != out[j].Date {
			return out[i].Date < out[j].Date
		}
		if out[i].Kind != out[j].Kind {
			return out[i].Kind < out[j].Kind
		}
		return out[i].TransactionID+out[i].AccountID < out[j].TransactionID+out[j].AccountID
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}
