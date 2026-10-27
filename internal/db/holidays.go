package db

import (
	"context"
	"fmt"
)

// Holiday is a row of the holidays table (a holiday the user added).
type Holiday struct {
	ID     int64
	Date   string // YYYY-MM-DD; for a yearly holiday only the month and day count
	Name   string
	Yearly bool
}

// ListHolidays returns the user's holidays, ordered by month and day, then date.
func ListHolidays(ctx context.Context, q Querier) ([]Holiday, error) {
	rows, err := q.QueryContext(ctx, `SELECT id, date, name, yearly FROM holidays ORDER BY substr(date, 6), date, id`)
	if err != nil {
		return nil, fmt.Errorf("list holidays: %w", err)
	}
	defer rows.Close()
	var out []Holiday
	for rows.Next() {
		var h Holiday
		if err := rows.Scan(&h.ID, &h.Date, &h.Name, &h.Yearly); err != nil {
			return nil, fmt.Errorf("list holidays: %w", err)
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

// InsertHoliday inserts a holiday and returns its id.
func InsertHoliday(ctx context.Context, e Execer, h Holiday) (int64, error) {
	res, err := e.ExecContext(ctx, `INSERT INTO holidays (date, name, yearly) VALUES (?, ?, ?)`, h.Date, h.Name, h.Yearly)
	if err != nil {
		return 0, fmt.Errorf("insert holiday: %w", err)
	}
	return res.LastInsertId()
}

// DeleteHoliday deletes a holiday; it reports whether there was one.
func DeleteHoliday(ctx context.Context, e Execer, id int64) (bool, error) {
	res, err := e.ExecContext(ctx, `DELETE FROM holidays WHERE id = ?`, id)
	if err != nil {
		return false, fmt.Errorf("delete holiday: %w", err)
	}
	n, err := res.RowsAffected()
	return n > 0, err
}
