package services

import (
	"context"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/db"
	"financeplus/internal/ledgers"
)

type RateService struct {
	session *ledgers.Session
}

func NewRateService(session *ledgers.Session) *RateService {
	return &RateService{session: session}
}

type RateView struct {
	ID       int64  `json:"id"`
	Found    bool   `json:"found"`
	Date     string `json:"date"`
	Currency string `json:"currency"`
	Num      int64  `json:"num"`
	Den      int64  `json:"den"`
	Source   string `json:"source"`
}

func rateView(r db.PriceRow) RateView {
	return RateView{
		ID:       r.ID,
		Found:    true,
		Date:     r.Date,
		Currency: r.Currency,
		Num:      r.Num,
		Den:      r.Den,
		Source:   r.Source,
	}
}

// Latest returns the newest manual or entry-derived exchange rate for currency on or before date.
func (s *RateService) Latest(currency, date string) (RateView, error) {
	conn, err := s.session.DB()
	if err != nil {
		return RateView{}, err
	}
	ctx := context.Background()
	mainCur, err := db.LedgerCurrency(ctx, conn)
	if err != nil {
		return RateView{}, err
	}
	if currency == "" || currency == mainCur {
		return RateView{}, nil
	}
	r, ok, err := db.LatestRateOnOrBefore(ctx, conn, mainCur, currency, date)
	if err != nil || !ok {
		return RateView{}, err
	}
	return rateView(r), nil
}

// List returns all manual and entry-derived exchange rates, newest first.
func (s *RateService) List() ([]RateView, error) {
	conn, err := s.session.DB()
	if err != nil {
		return nil, err
	}
	rows, err := bookkeeping.ListRates(context.Background(), conn)
	if err != nil {
		return nil, err
	}
	out := make([]RateView, len(rows))
	for i, r := range rows {
		out[i] = rateView(r)
	}
	return out, nil
}

// Create stores a new manual exchange rate (rate is major units of main currency per 1 unit of cur).
func (s *RateService) Create(date, cur, rate string) (int64, error) {
	conn, err := s.session.DB()
	if err != nil {
		return 0, err
	}
	return bookkeeping.AddRate(context.Background(), conn, date, cur, rate)
}

// Delete removes a manual exchange rate by id.
func (s *RateService) Delete(id int64) error {
	conn, err := s.session.DB()
	if err != nil {
		return err
	}
	return bookkeeping.DeleteRate(context.Background(), conn, id)
}
