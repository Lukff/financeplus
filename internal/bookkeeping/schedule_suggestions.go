package bookkeeping

import (
	"context"
	"database/sql"
	"errors"

	"financeplus/internal/db"
	"financeplus/internal/errs"
	"financeplus/internal/schedule"
)

// ErrSuggestionNotDismissed: the suggestion was not dismissed, so there is nothing to bring back.
var ErrSuggestionNotDismissed = errs.New("suggestion_not_dismissed")

// DetectSchedules looks for recurring charges in the posted history: series that repeat at a regular
// interval and are not scheduled yet, nor dismissed. It only reads.
func DetectSchedules(ctx context.Context, q db.Querier, today string) ([]schedule.Suggestion, error) {
	if _, err := isoToday(today); err != nil {
		return nil, err
	}
	rows, err := db.ListDetectionRows(ctx, q)
	if err != nil {
		return nil, err
	}
	txns := make([]schedule.Txn, len(rows))
	for i, r := range rows {
		t := schedule.Txn{ID: r.TransactionID, Date: r.Date, Amount: r.Amount, PayeeID: r.PayeeID, Description: r.Description, Kind: r.Kind}
		if r.Kind == string(EntryExpense) {
			t.FromID, t.ToID = r.RealID, r.CounterpartID
		} else {
			t.FromID, t.ToID = r.CounterpartID, r.RealID
		}
		txns[i] = t
	}
	schedules, err := db.ListSchedules(ctx, q)
	if err != nil {
		return nil, err
	}
	opts := schedule.DetectOptions{Today: today, Dismissed: map[string]bool{}}
	for _, s := range schedules {
		opts.Covered = append(opts.Covered, schedule.Covered{PayeeID: s.PayeeID, Description: s.Description, Kind: s.Kind})
	}
	dismissed, err := db.ListDismissals(ctx, q)
	if err != nil {
		return nil, err
	}
	for _, d := range dismissed {
		opts.Dismissed[d.Key] = true
	}
	return schedule.Detect(txns, opts), nil
}

// DismissSuggestion remembers that the user does not want a suggestion; it never comes back until
// restored.
func DismissSuggestion(ctx context.Context, conn TxBeginner, key, label string) error {
	if key == "" {
		return ErrSuggestionNotDismissed.With("key", key)
	}
	return inTx(ctx, conn, func(tx *sql.Tx) error { return db.InsertDismissal(ctx, tx, key, label) })
}

// RestoreSuggestion brings a dismissed suggestion back.
func RestoreSuggestion(ctx context.Context, conn TxBeginner, key string) error {
	return inTx(ctx, conn, func(tx *sql.Tx) error {
		ok, err := db.DeleteDismissal(ctx, tx, key)
		if err != nil {
			return err
		}
		if !ok {
			return ErrSuggestionNotDismissed.With("key", key)
		}
		return nil
	})
}

// DismissedSuggestions lists the suggestions the user turned down, newest first.
func DismissedSuggestions(ctx context.Context, q db.Querier) ([]db.Dismissal, error) {
	return db.ListDismissals(ctx, q)
}

// CreateScheduleFromSuggestion creates the schedule a suggestion proposed (possibly edited by the
// user) and links the past occurrences it covers to it, in one database transaction. Linking moves
// no money: the transactions keep their dates and amounts. Occurrences that are not posted, already
// belong to a schedule or a plan, or fall on a date already linked are left alone. It returns the
// schedule id and how many past transactions were linked.
func CreateScheduleFromSuggestion(ctx context.Context, conn TxBeginner, in ScheduleInput, transactionIDs []int64) (int64, int, error) {
	var (
		id     int64
		linked int
	)
	err := inTx(ctx, conn, func(tx *sql.Tx) error {
		c, err := checkSchedule(ctx, tx, in)
		if err != nil {
			return err
		}
		if id, err = db.InsertSchedule(ctx, tx, c.row); err != nil {
			return err
		}
		if err := db.ReplaceScheduleTags(ctx, tx, id, c.tagRows); err != nil {
			return err
		}
		c.row.ID = id
		taken := map[string]bool{}
		for _, txID := range transactionIDs {
			t, err := db.GetTransaction(ctx, tx, txID)
			if errors.Is(err, sql.ErrNoRows) {
				continue
			}
			if err != nil {
				return err
			}
			scheduleID, _, _, err := db.TransactionSchedule(ctx, tx, txID)
			if err != nil {
				return err
			}
			planID, _, err := db.TransactionPlan(ctx, tx, txID)
			if err != nil {
				return err
			}
			if t.Status != StatusPosted || scheduleID != 0 || planID != 0 || taken[t.Date] {
				continue
			}
			taken[t.Date] = true
			if err := db.SetTransactionSchedule(ctx, tx, txID, id, t.Date); err != nil {
				return err
			}
			linked++
		}
		cal, err := HolidayCalendar(ctx, tx)
		if err != nil {
			return err
		}
		return generate(ctx, tx, c.row, in.Today, cal)
	})
	if err != nil {
		return 0, 0, err
	}
	return id, linked, nil
}
