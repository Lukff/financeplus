package services

import (
	"context"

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
	Found    bool   `json:"found"`
	Date     string `json:"date"`
	Currency string `json:"currency"`
	Num      int64  `json:"num"`
	Den      int64  `json:"den"`
	Source   string `json:"source"`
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
	return RateView{
		Found:    true,
		Date:     r.Date,
		Currency: r.Currency,
		Num:      r.Num,
		Den:      r.Den,
		Source:   r.Source,
	}, nil
}
