package db

import (
	"context"
	"database/sql"
	"fmt"
)

type ScheduleRow struct {
	ID          int64
	Name        string
	Description string
	Kind        string // expense | income | transfer
	FromID      int64
	ToID        int64
	AmountState string // fixed | estimated | unknown
	Amount      int64  // 0 when unknown
	PayeeID     int64  // 0 for none
	RuleJSON    string
	Adjust      string // none | previous | next
	Paused      bool
	// GeneratedThrough is the last date occurrences were generated up to; empty before the first run.
	GeneratedThrough string
	TagIDs           []int64
}

func nullInt(v int64) any {
	if v == 0 {
		return nil
	}
	return v
}

// InsertSchedule inserts a schedule (without tags) and returns its id.
func InsertSchedule(ctx context.Context, e Execer, s ScheduleRow) (int64, error) {
	res, err := e.ExecContext(ctx, `
		INSERT INTO scheduled_transactions
		  (name, description, kind, from_account_id, to_account_id, amount_state, amount, payee_id, rule, adjust, paused, generated_through)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		s.Name, s.Description, s.Kind, s.FromID, s.ToID, s.AmountState, nullInt(s.Amount), nullInt(s.PayeeID),
		s.RuleJSON, s.Adjust, s.Paused, s.GeneratedThrough)
	if err != nil {
		return 0, fmt.Errorf("insert schedule: %w", err)
	}
	return res.LastInsertId()
}

// UpdateSchedule rewrites every field of a schedule but its tags.
func UpdateSchedule(ctx context.Context, e Execer, s ScheduleRow) error {
	_, err := e.ExecContext(ctx, `
		UPDATE scheduled_transactions SET name = ?, description = ?, kind = ?, from_account_id = ?, to_account_id = ?,
		  amount_state = ?, amount = ?, payee_id = ?, rule = ?, adjust = ?, paused = ?, generated_through = ?
		WHERE id = ?`,
		s.Name, s.Description, s.Kind, s.FromID, s.ToID, s.AmountState, nullInt(s.Amount), nullInt(s.PayeeID),
		s.RuleJSON, s.Adjust, s.Paused, s.GeneratedThrough, s.ID)
	return wrapErr("update schedule", err)
}

func SetScheduleGeneratedThrough(ctx context.Context, e Execer, id int64, date string) error {
	_, err := e.ExecContext(ctx, `UPDATE scheduled_transactions SET generated_through = ? WHERE id = ?`, date, id)
	return wrapErr("set generated through", err)
}

func ReplaceScheduleTags(ctx context.Context, e Execer, scheduleID int64, tagIDs []int64) error {
	if _, err := e.ExecContext(ctx, `DELETE FROM scheduled_transaction_tags WHERE schedule_id = ?`, scheduleID); err != nil {
		return fmt.Errorf("clear schedule tags: %w", err)
	}
	for _, t := range tagIDs {
		if _, err := e.ExecContext(ctx, `INSERT INTO scheduled_transaction_tags (schedule_id, tag_id) VALUES (?, ?)`, scheduleID, t); err != nil {
			return fmt.Errorf("insert schedule tag: %w", err)
		}
	}
	return nil
}

const scheduleColumns = `id, name, description, kind, from_account_id, to_account_id, amount_state, COALESCE(amount, 0),
	COALESCE(payee_id, 0), rule, adjust, paused, generated_through`

func scanSchedule(row interface{ Scan(...any) error }) (ScheduleRow, error) {
	var s ScheduleRow
	err := row.Scan(&s.ID, &s.Name, &s.Description, &s.Kind, &s.FromID, &s.ToID, &s.AmountState, &s.Amount,
		&s.PayeeID, &s.RuleJSON, &s.Adjust, &s.Paused, &s.GeneratedThrough)
	return s, err
}

func scheduleTags(ctx context.Context, q Querier, id int64) ([]int64, error) {
	rows, err := q.QueryContext(ctx, `SELECT tag_id FROM scheduled_transaction_tags WHERE schedule_id = ? ORDER BY tag_id`, id)
	if err != nil {
		return nil, fmt.Errorf("schedule tags: %w", err)
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var t int64
		if err := rows.Scan(&t); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// GetSchedule returns a schedule with its tags; a missing id wraps sql.ErrNoRows.
func GetSchedule(ctx context.Context, q Querier, id int64) (ScheduleRow, error) {
	s, err := scanSchedule(q.QueryRowContext(ctx, `SELECT `+scheduleColumns+` FROM scheduled_transactions WHERE id = ?`, id))
	if err != nil {
		return ScheduleRow{}, fmt.Errorf("get schedule %d: %w", id, err)
	}
	s.TagIDs, err = scheduleTags(ctx, q, id)
	return s, err
}

// ListSchedules returns every schedule with its tags, by name.
func ListSchedules(ctx context.Context, q Querier) ([]ScheduleRow, error) {
	rows, err := q.QueryContext(ctx, `SELECT `+scheduleColumns+` FROM scheduled_transactions ORDER BY name COLLATE NOCASE, id`)
	if err != nil {
		return nil, fmt.Errorf("list schedules: %w", err)
	}
	var out []ScheduleRow
	for rows.Next() {
		s, err := scanSchedule(rows)
		if err != nil {
			rows.Close()
			return nil, fmt.Errorf("list schedules: %w", err)
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	for i := range out {
		if out[i].TagIDs, err = scheduleTags(ctx, q, out[i].ID); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// DeleteSchedule deletes a schedule; its transactions stay, detached.
func DeleteSchedule(ctx context.Context, e Execer, id int64) error {
	_, err := e.ExecContext(ctx, `DELETE FROM scheduled_transactions WHERE id = ?`, id)
	return wrapErr("delete schedule", err)
}

func InsertScheduleSkip(ctx context.Context, e Execer, scheduleID int64, nominal string) error {
	_, err := e.ExecContext(ctx, `INSERT OR IGNORE INTO scheduled_skips (schedule_id, nominal) VALUES (?, ?)`, scheduleID, nominal)
	return wrapErr("insert schedule skip", err)
}

func ListScheduleSkips(ctx context.Context, q Querier, scheduleID int64) (map[string]bool, error) {
	rows, err := q.QueryContext(ctx, `SELECT nominal FROM scheduled_skips WHERE schedule_id = ?`, scheduleID)
	if err != nil {
		return nil, fmt.Errorf("list schedule skips: %w", err)
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		out[n] = true
	}
	return out, rows.Err()
}

type Occurrence struct {
	TransactionID int64
	Nominal       string
	Date          string
	Forecast      bool
	// Amount is the absolute amount of the To split (0 when unknown).
	Amount int64
}

// ListOccurrences returns the transactions a schedule generated, by nominal date.
func ListOccurrences(ctx context.Context, q Querier, scheduleID int64) ([]Occurrence, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT t.id, COALESCE(t.schedule_nominal, ''), t.date, t.status = 'forecast',
		       COALESCE((SELECT MAX(ABS(s.quantity)) FROM splits s JOIN accounts a ON a.id = s.account_id
		                 WHERE s.transaction_id = t.id AND a.type IN ('asset', 'liability')), 0)
		FROM transactions t WHERE t.schedule_id = ? ORDER BY t.schedule_nominal, t.id`, scheduleID)
	if err != nil {
		return nil, fmt.Errorf("list occurrences: %w", err)
	}
	defer rows.Close()
	var out []Occurrence
	for rows.Next() {
		var o Occurrence
		if err := rows.Scan(&o.TransactionID, &o.Nominal, &o.Date, &o.Forecast, &o.Amount); err != nil {
			return nil, fmt.Errorf("list occurrences: %w", err)
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

func SetTransactionSchedule(ctx context.Context, e Execer, transactionID, scheduleID int64, nominal string) error {
	_, err := e.ExecContext(ctx, `UPDATE transactions SET schedule_id = ?, schedule_nominal = ? WHERE id = ?`,
		nullInt(scheduleID), nominalOrNil(nominal), transactionID)
	return wrapErr("set transaction schedule", err)
}

func nominalOrNil(n string) any {
	if n == "" {
		return nil
	}
	return n
}

// ForecastOrigin is where a transaction comes from: its schedule and nominal date, its installment
// plan (zero values for none), and whether it is a forecast.
type ForecastOrigin struct {
	ScheduleID int64
	Nominal    string
	PlanID     int64
	Forecast   bool
}

// TransactionOrigin returns the ForecastOrigin of a transaction (sql.ErrNoRows when it does not exist).
func TransactionOrigin(ctx context.Context, q Querier, transactionID int64) (ForecastOrigin, error) {
	var (
		o           ForecastOrigin
		sched, plan sql.NullInt64
		n           sql.NullString
	)
	err := q.QueryRowContext(ctx, `SELECT schedule_id, schedule_nominal, installment_plan_id, status = 'forecast'
		FROM transactions WHERE id = ?`, transactionID).Scan(&sched, &n, &plan, &o.Forecast)
	if err != nil {
		return ForecastOrigin{}, fmt.Errorf("transaction origin: %w", err)
	}
	o.ScheduleID, o.Nominal, o.PlanID = sched.Int64, n.String, plan.Int64
	return o, nil
}

// TransactionSchedule returns the schedule and nominal date of a transaction (zero values for none).
func TransactionSchedule(ctx context.Context, q Querier, transactionID int64) (scheduleID int64, nominal string, forecast bool, err error) {
	var id sql.NullInt64
	var n sql.NullString
	err = q.QueryRowContext(ctx, `SELECT schedule_id, schedule_nominal, status = 'forecast' FROM transactions WHERE id = ?`, transactionID).
		Scan(&id, &n, &forecast)
	if err != nil {
		return 0, "", false, fmt.Errorf("transaction schedule: %w", err)
	}
	return id.Int64, n.String, forecast, nil
}

func SetSplitAmount(ctx context.Context, e Execer, splitID int64, amount, quantity int64, estimated bool) error {
	_, err := e.ExecContext(ctx, `UPDATE splits SET amount = ?, quantity = ?, amount_estimated = ? WHERE id = ?`,
		amount, quantity, estimated, splitID)
	return wrapErr("set split amount", err)
}

type ScheduleForecast struct {
	TransactionID int64
	ScheduleID    int64
	Nominal       string
	Date          string
	Description   string
	PayeeName     string
	// Amount is the absolute amount in the real account's currency (0 while unknown); Estimated says it is a guess.
	Amount    int64
	Currency  string
	Unknown   bool
	Estimated bool
	Kind      string
}

// ListScheduleForecasts returns the forecast transactions of schedules, and the one-off forecasts
// (no schedule, no installment plan), dated up to `until` (inclusive), oldest first, overdue ones
// included. A one-off's ScheduleID is 0 and its Kind comes from its accounts.
func ListScheduleForecasts(ctx context.Context, q Querier, until string) ([]ScheduleForecast, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT t.id, COALESCE(t.schedule_id, 0), COALESCE(t.schedule_nominal, ''), t.date, t.description, COALESCE(p.name, ''),
		       COALESCE((SELECT MAX(ABS(s.quantity)) FROM splits s JOIN accounts a ON a.id = s.account_id
		                 WHERE s.transaction_id = t.id AND a.type IN ('asset', 'liability')), 0),
		       COALESCE((SELECT a.currency FROM splits s JOIN accounts a ON a.id = s.account_id
		                 WHERE s.transaction_id = t.id AND a.type IN ('asset', 'liability')
		                 ORDER BY s.id LIMIT 1), ''),
		       EXISTS (SELECT 1 FROM splits s WHERE s.transaction_id = t.id AND s.amount IS NULL),
		       EXISTS (SELECT 1 FROM splits s WHERE s.transaction_id = t.id AND s.amount_estimated = 1),
		       COALESCE(sc.kind, CASE
		           WHEN EXISTS (SELECT 1 FROM splits s JOIN accounts a ON a.id = s.account_id
		                        WHERE s.transaction_id = t.id AND a.type = 'expense') THEN 'expense'
		           WHEN EXISTS (SELECT 1 FROM splits s JOIN accounts a ON a.id = s.account_id
		                        WHERE s.transaction_id = t.id AND a.type = 'income') THEN 'income'
		           ELSE 'transfer' END)
		FROM transactions t
		LEFT JOIN scheduled_transactions sc ON sc.id = t.schedule_id
		LEFT JOIN payees p ON p.id = t.payee_id
		WHERE t.status = 'forecast' AND t.date <= ?
		  AND (t.schedule_id IS NOT NULL OR t.installment_plan_id IS NULL)
		ORDER BY t.date, t.id`, until)
	if err != nil {
		return nil, fmt.Errorf("list schedule forecasts: %w", err)
	}
	defer rows.Close()
	var out []ScheduleForecast
	for rows.Next() {
		var f ScheduleForecast
		if err := rows.Scan(&f.TransactionID, &f.ScheduleID, &f.Nominal, &f.Date, &f.Description, &f.PayeeName,
			&f.Amount, &f.Currency, &f.Unknown, &f.Estimated, &f.Kind); err != nil {
			return nil, fmt.Errorf("list schedule forecasts: %w", err)
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// RecentRealizedAmounts returns the absolute quantities (in the real account's currency) of a
// schedule's last realized occurrences, newest first.
func RecentRealizedAmounts(ctx context.Context, q Querier, scheduleID int64, limit int) ([]int64, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT MAX(ABS(s.quantity)) FROM transactions t
		JOIN splits s ON s.transaction_id = t.id
		JOIN accounts a ON a.id = s.account_id
		WHERE t.schedule_id = ? AND t.status = 'posted' AND a.type IN ('asset', 'liability')
		GROUP BY t.id ORDER BY t.date DESC, t.id DESC LIMIT ?`, scheduleID, limit)
	if err != nil {
		return nil, fmt.Errorf("recent realized amounts: %w", err)
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var a int64
		if err := rows.Scan(&a); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}
