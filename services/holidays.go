package services

import (
	"context"
	"sort"
	"time"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/db"
	"financeplus/internal/ledgers"
	"financeplus/internal/schedule/holidays"
)

// HolidayService manages the holiday calendar of the open ledger: the national holidays (computed,
// read-only), the Carnival setting and the holidays the user adds.
type HolidayService struct {
	session *ledgers.Session
	now     func() time.Time
}

// NewHolidayService returns the service over a session.
func NewHolidayService(session *ledgers.Session) *HolidayService {
	return &HolidayService{session: session, now: time.Now}
}

// HolidayView is one holiday of a year.
type HolidayView struct {
	// ID is the user's holiday id; 0 for a national one.
	ID   int64  `json:"id"`
	Date string `json:"date"` // YYYY-MM-DD, the day in the listed year
	// Key names a national holiday ("christmas"); the frontend translates it. Empty for the user's.
	Key  string `json:"key"`
	Name string `json:"name"` // the user's own name; empty for a national one
	// National holidays are read-only. Optional marks Carnival (on only when the setting is).
	National bool `json:"national"`
	Optional bool `json:"optional"`
	Yearly   bool `json:"yearly"`
}

// HolidayYearView is the holidays of one year and the Carnival setting.
type HolidayYearView struct {
	Year     int           `json:"year"`
	Carnival bool          `json:"carnival"`
	Items    []HolidayView `json:"items"`
}

// Year lists the holidays of a year (the current one when year is 0), national and the user's, by
// date. Carnival days are listed always but flagged: they count as holidays only when the setting
// is on.
func (s *HolidayService) Year(year int) (HolidayYearView, error) {
	conn, err := s.session.DB()
	if err != nil {
		return HolidayYearView{}, err
	}
	ctx := context.Background()
	if year == 0 {
		year = s.now().Year()
	}
	carnival, err := bookkeeping.CarnivalIsHoliday(ctx, conn)
	if err != nil {
		return HolidayYearView{}, err
	}
	out := HolidayYearView{Year: year, Carnival: carnival, Items: []HolidayView{}}
	for _, h := range holidays.National(year, true) {
		out.Items = append(out.Items, HolidayView{Date: h.Date, Key: h.Key, National: true, Optional: h.Optional})
	}
	user, err := db.ListHolidays(ctx, conn)
	if err != nil {
		return HolidayYearView{}, err
	}
	prefix := time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC).Format("2006")
	for _, h := range user {
		switch {
		case h.Yearly:
			out.Items = append(out.Items, HolidayView{ID: h.ID, Date: prefix + h.Date[4:], Name: h.Name, Yearly: true})
		case h.Date[:4] == prefix:
			out.Items = append(out.Items, HolidayView{ID: h.ID, Date: h.Date, Name: h.Name})
		}
	}
	sort.SliceStable(out.Items, func(i, j int) bool { return out.Items[i].Date < out.Items[j].Date })
	return out, nil
}

// HolidayInput is a holiday to add.
type HolidayInput struct {
	Date   string `json:"date"` // YYYY-MM-DD
	Name   string `json:"name"`
	Yearly bool   `json:"yearly"`
}

// Create adds a holiday of the user's and returns its id.
func (s *HolidayService) Create(in HolidayInput) (int64, error) {
	conn, err := s.session.DB()
	if err != nil {
		return 0, err
	}
	return bookkeeping.CreateHoliday(context.Background(), conn, bookkeeping.NewHoliday{Date: in.Date, Name: in.Name, Yearly: in.Yearly})
}

// Delete removes a holiday the user added.
func (s *HolidayService) Delete(id int64) error {
	conn, err := s.session.DB()
	if err != nil {
		return err
	}
	return bookkeeping.DeleteHoliday(context.Background(), conn, id)
}

// SetCarnival turns the Carnival setting on or off: whether Carnival Monday and Tuesday are
// non-business days.
func (s *HolidayService) SetCarnival(on bool) error {
	conn, err := s.session.DB()
	if err != nil {
		return err
	}
	return bookkeeping.SetCarnivalHoliday(context.Background(), conn, on)
}
