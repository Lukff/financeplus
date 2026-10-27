package bookkeeping

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"unicode/utf8"

	"financeplus/internal/db"
	"financeplus/internal/errs"
	"financeplus/internal/schedule/holidays"
)

// Domain errors of the holiday calendar (M4-S5).
var (
	// ErrHolidayDuplicate: the holiday is already there (the same date, the same month and day when
	// yearly, or a date a yearly holiday already covers).
	ErrHolidayDuplicate = errs.New("holiday_duplicate")
	// ErrHolidayDateInvalid: not a YYYY-MM-DD date.
	ErrHolidayDateInvalid = errs.New("holiday_date_invalid")
	// ErrHolidayNameInvalid: the name is empty or too long.
	ErrHolidayNameInvalid = errs.New("holiday_name_invalid")
	// ErrHolidayNotFound: the holiday does not exist.
	ErrHolidayNotFound = errs.New("holiday_not_found")
)

// MaxHolidayNameLength is the longest holiday name, in characters.
const MaxHolidayNameLength = 80

const carnivalKey = "carnival_holidays"

// NewHoliday is a holiday to add.
type NewHoliday struct {
	Date   string // YYYY-MM-DD; for a yearly holiday the year only says where it starts
	Name   string
	Yearly bool
}

// CreateHoliday adds a holiday of the user's. The same holiday twice is refused.
func CreateHoliday(ctx context.Context, conn TxBeginner, in NewHoliday) (int64, error) {
	name := strings.Join(strings.Fields(in.Name), " ")
	if name == "" || utf8.RuneCountInString(name) > MaxHolidayNameLength {
		return 0, ErrHolidayNameInvalid.With("max", MaxHolidayNameLength)
	}
	if !validDate(in.Date) {
		return 0, ErrHolidayDateInvalid.With("date", in.Date)
	}
	var id int64
	err := inTx(ctx, conn, func(tx *sql.Tx) error {
		existing, err := db.ListHolidays(ctx, tx)
		if err != nil {
			return err
		}
		for _, h := range existing {
			sameDay := h.Date == in.Date
			sameMonthDay := h.Date[5:] == in.Date[5:]
			// Two one-offs on one date; an existing yearly one covering the day (new one yearly or
			// not); a new yearly one that would include an existing one-off's date.
			if (!h.Yearly && !in.Yearly && sameDay) || (h.Yearly && sameMonthDay) || (!h.Yearly && in.Yearly && sameDay) {
				return ErrHolidayDuplicate.With("date", in.Date)
			}
		}
		id, err = db.InsertHoliday(ctx, tx, db.Holiday{Date: in.Date, Name: name, Yearly: in.Yearly})
		return err
	})
	if err != nil {
		return 0, err
	}
	return id, nil
}

// DeleteHoliday removes a holiday the user added.
func DeleteHoliday(ctx context.Context, conn TxBeginner, id int64) error {
	return inTx(ctx, conn, func(tx *sql.Tx) error {
		ok, err := db.DeleteHoliday(ctx, tx, id)
		if err != nil {
			return err
		}
		if !ok {
			return ErrHolidayNotFound.With("holiday_id", id)
		}
		return nil
	})
}

// CarnivalIsHoliday reports the setting that makes Carnival Monday and Tuesday non-business days
// (off by default).
func CarnivalIsHoliday(ctx context.Context, q db.Querier) (bool, error) {
	v, err := db.GetMeta(ctx, q, carnivalKey)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil // never set: off
	}
	return v == "1", err
}

// SetCarnivalHoliday turns the Carnival setting on or off. It lives in the ledger, so it travels
// with it.
func SetCarnivalHoliday(ctx context.Context, conn TxBeginner, on bool) error {
	return inTx(ctx, conn, func(tx *sql.Tx) error {
		v := "0"
		if on {
			v = "1"
		}
		return db.SetMeta(ctx, tx, carnivalKey, v)
	})
}

// HolidayCalendar builds the business-day calendar of the open ledger: the national holidays, the
// Carnival setting and the user's holidays.
func HolidayCalendar(ctx context.Context, q db.Querier) (holidays.Calendar, error) {
	carnival, err := CarnivalIsHoliday(ctx, q)
	if err != nil {
		return holidays.Calendar{}, err
	}
	list, err := db.ListHolidays(ctx, q)
	if err != nil {
		return holidays.Calendar{}, err
	}
	cal := holidays.Calendar{Carnival: carnival}
	for _, h := range list {
		cal.User = append(cal.User, holidays.User{Date: h.Date, Name: h.Name, Yearly: h.Yearly})
	}
	return cal, nil
}
