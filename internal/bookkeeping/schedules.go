package bookkeeping

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"financeplus/internal/currency"
	"financeplus/internal/db"
	"financeplus/internal/errs"
	"financeplus/internal/schedule"
	"financeplus/internal/schedule/businessday"
)

var (
	ErrScheduleNotFound = errs.New("schedule_not_found")
	// Params: max.
	ErrScheduleNameInvalid = errs.New("schedule_name_invalid")
	// ErrScheduleAmountInvalid: a fixed or estimated amount that is not positive, or an amount given
	// while it is "not defined yet".
	ErrScheduleAmountInvalid = errs.New("schedule_amount_invalid")
	// ErrForecastNotFound: the transaction is neither a forecast occurrence of a schedule nor a
	// one-off forecast.
	ErrForecastNotFound = errs.New("forecast_not_found")
)

const (
	AmountFixed     = "fixed"
	AmountEstimated = "estimated"
	AmountUnknown   = "unknown"
)

// ScheduleHorizonMonths is how far ahead occurrences are generated.
const ScheduleHorizonMonths = 12

// MaxScheduleNameLength is the longest schedule name, in characters.
const MaxScheduleNameLength = 80

// ScheduleInput describes a scheduled transaction: the template of one entry (from to to, like the
// entry forms), how it repeats and how its date adjusts to business days.
type ScheduleInput struct {
	Name string
	// Description is the text of every occurrence; empty uses the name.
	Description string
	Kind        EntryKind
	FromID      int64
	ToID        int64
	// AmountState is fixed, estimated or unknown; Amount is in centavos (0 when unknown).
	AmountState string
	Amount      int64
	Payee       *PayeeRef
	TagIDs      []int64
	Rule        schedule.Rule
	Adjust      businessday.Mode
	// Today is the date the core works from; it never reads the clock.
	Today string
}

func isoToday(d string) (time.Time, error) {
	t, err := time.Parse("2006-01-02", d)
	if err != nil {
		return time.Time{}, ErrInvalidDate.With("date", d)
	}
	return t, nil
}

func dayBefore(d string) string {
	t, _ := time.Parse("2006-01-02", d)
	return t.AddDate(0, 0, -1).Format("2006-01-02")
}

func horizonOf(today string) string {
	t, _ := time.Parse("2006-01-02", today)
	return t.AddDate(0, ScheduleHorizonMonths, 0).Format("2006-01-02")
}

func maxDate(a, b string) string {
	if a > b {
		return a
	}
	return b
}

type checkedSchedule struct {
	row     db.ScheduleRow
	tagRows []int64
	payeeID *int64
}

func checkSchedule(ctx context.Context, tx *sql.Tx, in ScheduleInput) (checkedSchedule, error) {
	name := strings.Join(strings.Fields(in.Name), " ")
	if name == "" || utf8.RuneCountInString(name) > MaxScheduleNameLength {
		return checkedSchedule{}, ErrScheduleNameInvalid.With("max", MaxScheduleNameLength)
	}
	desc := strings.TrimSpace(in.Description)
	if desc == "" {
		desc = name
	}
	if _, err := isoToday(in.Today); err != nil {
		return checkedSchedule{}, err
	}
	switch in.AmountState {
	case AmountFixed, AmountEstimated:
		if in.Amount <= 0 || in.Amount > MaxAmount {
			return checkedSchedule{}, ErrScheduleAmountInvalid.With("amount", in.Amount)
		}
	case AmountUnknown:
		if in.Amount != 0 {
			return checkedSchedule{}, ErrScheduleAmountInvalid.With("amount", in.Amount)
		}
	default:
		return checkedSchedule{}, ErrScheduleAmountInvalid.With("state", in.AmountState)
	}
	switch in.Adjust {
	case businessday.None, businessday.Previous, businessday.Next:
	case "":
		in.Adjust = businessday.None
	default:
		return checkedSchedule{}, schedule.ErrRuleInvalid.With("field", "adjust")
	}
	rule := in.Rule
	if rule.Start == "" {
		rule.Start = in.Today
	}
	ruleJSON, err := rule.JSON()
	if err != nil {
		return checkedSchedule{}, err
	}
	// The accounts are checked like an entry's: the same types, closed accounts refused.
	_, toID, fromID, err := buildEntry(ctx, tx, EntryInput{
		Kind: in.Kind, Amount: 1, FromQuantity: 1, ToQuantity: 1, FromID: in.FromID, ToID: in.ToID, Date: in.Today, Description: desc,
	}, 0, 0)
	if err != nil {
		return checkedSchedule{}, err
	}
	tagRows, err := entryTagIDs(ctx, tx, in.Kind, in.TagIDs)
	if err != nil {
		return checkedSchedule{}, err
	}
	c := checkedSchedule{tagRows: tagRows}
	if in.Payee != nil {
		if c.payeeID, err = resolvePayee(ctx, tx, *in.Payee); err != nil {
			return checkedSchedule{}, err
		}
	}
	c.row = db.ScheduleRow{
		Name: name, Description: desc, Kind: string(in.Kind), FromID: fromID, ToID: toID, AmountState: in.AmountState,
		Amount: in.Amount, RuleJSON: string(ruleJSON), Adjust: string(in.Adjust), TagIDs: tagRows,
	}
	if c.payeeID != nil {
		c.row.PayeeID = *c.payeeID
	}
	return c, nil
}

// forecastInput builds the forecast transaction of one occurrence: debit To, credit From, the
// amount unknown (NULL), estimated or fixed as the schedule says. On a foreign-currency account,
// s.Amount is stored in that account's currency (Quantity) and converted to the main currency for Amount.
func forecastInput(ctx context.Context, q db.Querier, s db.ScheduleRow, date string) (TransactionInput, error) {
	var debit, credit, toQty, fromQty *int64
	if s.AmountState != AmountUnknown {
		mainCur, err := db.LedgerCurrency(ctx, q)
		if err != nil {
			return TransactionInput{}, err
		}
		toAcc, err := db.GetAccount(ctx, q, s.ToID)
		if err != nil {
			return TransactionInput{}, err
		}
		fromAcc, err := db.GetAccount(ctx, q, s.FromID)
		if err != nil {
			return TransactionInput{}, err
		}
		foreignCur := ""
		if toAcc.Currency != mainCur {
			foreignCur = toAcc.Currency
		} else if fromAcc.Currency != mainCur {
			foreignCur = fromAcc.Currency
		}
		mainAmt := s.Amount
		if foreignCur != "" {
			if rate, ok, err := db.LatestRateOnOrBefore(ctx, q, mainCur, foreignCur, date); err == nil && ok {
				if conv, err := currency.Convert(s.Amount, currency.Ratio{Num: rate.Num, Den: rate.Den}); err == nil && conv > 0 {
					mainAmt = conv
				}
			}
		}
		debit, credit = Amt(mainAmt), Amt(-mainAmt)
		toV, fromV := mainAmt, mainAmt
		if toAcc.Currency != mainCur {
			toV = s.Amount
		}
		if fromAcc.Currency != mainCur {
			fromV = s.Amount
		}
		toQty, fromQty = Amt(toV), Amt(-fromV)
	}
	est := s.AmountState == AmountEstimated
	in := TransactionInput{
		Date: date, Description: s.Description, Status: StatusForecast,
		Splits: []SplitInput{
			{AccountID: s.ToID, Amount: debit, Quantity: toQty, Estimated: est},
			{AccountID: s.FromID, Amount: credit, Quantity: fromQty, Estimated: est},
		},
	}
	if s.PayeeID != 0 {
		p := s.PayeeID
		in.PayeeID = &p
	}
	return in, nil
}

// taggedIndex is the index of the split that carries the tags: the debit of an expense, the credit
// of an income; -1 for a transfer.
func taggedIndex(kind string) int {
	switch EntryKind(kind) {
	case EntryExpense:
		return 0
	case EntryIncome:
		return 1
	}
	return -1
}

// postOccurrence writes one forecast occurrence and links it to the schedule.
func postOccurrence(ctx context.Context, tx *sql.Tx, s db.ScheduleRow, nominal, date string) (int64, error) {
	in, err := forecastInput(ctx, tx, s, date)
	if err != nil {
		return 0, err
	}
	if err := validate(in); err != nil {
		return 0, err
	}
	id, err := postInTx(ctx, tx, in)
	if err != nil {
		return 0, err
	}
	if err := db.SetTransactionSchedule(ctx, tx, id, s.ID, nominal); err != nil {
		return 0, err
	}
	if i := taggedIndex(s.Kind); i >= 0 && len(s.TagIDs) > 0 {
		splits, err := db.ListTransactionSplits(ctx, tx, id)
		if err != nil {
			return 0, err
		}
		if err := db.ReplaceSplitTags(ctx, tx, splits[i].ID, s.TagIDs); err != nil {
			return 0, err
		}
	}
	return id, nil
}

func ruleOf(s db.ScheduleRow) (schedule.Rule, error) {
	return schedule.ParseJSON([]byte(s.RuleJSON))
}

// generate materializes the occurrences of a schedule after what was generated before, up to the
// horizon. Skipped occurrences and those that already have a transaction are left out.
func generate(ctx context.Context, tx *sql.Tx, s db.ScheduleRow, today string) error {
	if s.Paused {
		return nil
	}
	rule, err := ruleOf(s)
	if err != nil {
		return err
	}
	horizon := horizonOf(today)
	from := s.GeneratedThrough
	if from == "" {
		// Nothing was generated yet: start today, never in the past (a schedule created late does not
		// flood the list with overdue entries).
		from = dayBefore(maxDate(rule.Start, today))
	}
	if from >= horizon {
		return nil
	}
	nominals, err := rule.Between(from, horizon)
	if err != nil {
		return err
	}
	skips, err := db.ListScheduleSkips(ctx, tx, s.ID)
	if err != nil {
		return err
	}
	existing, err := db.ListOccurrences(ctx, tx, s.ID)
	if err != nil {
		return err
	}
	have := map[string]bool{}
	for _, o := range existing {
		have[o.Nominal] = true
	}
	for _, n := range nominals {
		if skips[n] || have[n] {
			continue
		}
		date, err := businessday.Adjust(n, businessday.Mode(s.Adjust))
		if err != nil {
			return err
		}
		if _, err := postOccurrence(ctx, tx, s, n, date); err != nil {
			return err
		}
	}
	return db.SetScheduleGeneratedThrough(ctx, tx, s.ID, horizon)
}

// CreateSchedule stores a scheduled transaction and generates its occurrences for the next 12
// months, in one database transaction. It returns the schedule id.
func CreateSchedule(ctx context.Context, conn TxBeginner, in ScheduleInput) (int64, error) {
	var id int64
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
		return generate(ctx, tx, c.row, in.Today)
	})
	if err != nil {
		return 0, err
	}
	return id, nil
}

func loadSchedule(ctx context.Context, q db.Querier, id int64) (db.ScheduleRow, error) {
	s, err := db.GetSchedule(ctx, q, id)
	if errors.Is(err, sql.ErrNoRows) {
		return db.ScheduleRow{}, ErrScheduleNotFound.With("schedule_id", id)
	}
	return s, err
}

const (
	// ScopeNext rewrites the occurrences from today on; earlier forecasts keep what they were.
	ScopeNext = "next"
	// ScopeAll also rewrites the forecasts already due and not realized.
	ScopeAll = "all"
)

// UpdateSchedule rewrites a schedule and regenerates its forecast occurrences. With ScopeNext only
// the forecasts from today on are rewritten; with ScopeAll the overdue unrealized ones too. Realized
// transactions are never touched, and skipped occurrences stay skipped.
func UpdateSchedule(ctx context.Context, conn TxBeginner, id int64, in ScheduleInput, scope string) error {
	return inTx(ctx, conn, func(tx *sql.Tx) error {
		old, err := loadSchedule(ctx, tx, id)
		if err != nil {
			return err
		}
		c, err := checkSchedule(ctx, tx, in)
		if err != nil {
			return err
		}
		c.row.ID, c.row.Paused = id, old.Paused
		occ, err := db.ListOccurrences(ctx, tx, id)
		if err != nil {
			return err
		}
		type redo struct{ nominal, date string }
		var recreate []redo
		for _, o := range occ {
			if !o.Forecast {
				continue
			}
			switch {
			case o.Nominal >= in.Today:
				if _, err := db.DeleteTransaction(ctx, tx, o.TransactionID); err != nil {
					return err
				}
			case scope == ScopeAll:
				if _, err := db.DeleteTransaction(ctx, tx, o.TransactionID); err != nil {
					return err
				}
				recreate = append(recreate, redo{o.Nominal, o.Date})
			}
		}
		// Regeneration starts again from today.
		c.row.GeneratedThrough = dayBefore(in.Today)
		if err := db.UpdateSchedule(ctx, tx, c.row); err != nil {
			return err
		}
		if err := db.ReplaceScheduleTags(ctx, tx, id, c.tagRows); err != nil {
			return err
		}
		for _, r := range recreate {
			if _, err := postOccurrence(ctx, tx, c.row, r.nominal, r.date); err != nil {
				return err
			}
		}
		return generate(ctx, tx, c.row, in.Today)
	})
}

// SetSchedulePaused pauses a schedule (its forecasts from today on are removed) or resumes it (they
// are generated again).
func SetSchedulePaused(ctx context.Context, conn TxBeginner, id int64, paused bool, today string) error {
	if _, err := isoToday(today); err != nil {
		return err
	}
	return inTx(ctx, conn, func(tx *sql.Tx) error {
		s, err := loadSchedule(ctx, tx, id)
		if err != nil {
			return err
		}
		if s.Paused == paused {
			return nil
		}
		s.Paused = paused
		if paused {
			occ, err := db.ListOccurrences(ctx, tx, id)
			if err != nil {
				return err
			}
			for _, o := range occ {
				if o.Forecast && o.Nominal >= today {
					if _, err := db.DeleteTransaction(ctx, tx, o.TransactionID); err != nil {
						return err
					}
				}
			}
			return db.UpdateSchedule(ctx, tx, s)
		}
		s.GeneratedThrough = dayBefore(today)
		if err := db.UpdateSchedule(ctx, tx, s); err != nil {
			return err
		}
		return generate(ctx, tx, s, today)
	})
}

// DeleteSchedule removes a schedule and its unrealized forecasts. Realized transactions stay,
// detached from it.
func DeleteSchedule(ctx context.Context, conn TxBeginner, id int64) error {
	return inTx(ctx, conn, func(tx *sql.Tx) error {
		if _, err := loadSchedule(ctx, tx, id); err != nil {
			return err
		}
		occ, err := db.ListOccurrences(ctx, tx, id)
		if err != nil {
			return err
		}
		for _, o := range occ {
			if o.Forecast {
				if _, err := db.DeleteTransaction(ctx, tx, o.TransactionID); err != nil {
					return err
				}
			}
		}
		return db.DeleteSchedule(ctx, tx, id)
	})
}

// TopUpSchedules generates the occurrences that fell inside the horizon since the last run, for every
// schedule that is not paused. It writes only when there is something to generate. It returns how many
// schedules were extended.
func TopUpSchedules(ctx context.Context, conn interface {
	TxBeginner
	db.Querier
}, today string) (int, error) {
	if _, err := isoToday(today); err != nil {
		return 0, err
	}
	all, err := db.ListSchedules(ctx, conn)
	if err != nil {
		return 0, err
	}
	horizon := horizonOf(today)
	var due []db.ScheduleRow
	for _, s := range all {
		if !s.Paused && s.GeneratedThrough < horizon {
			due = append(due, s)
		}
	}
	if len(due) == 0 {
		return 0, nil
	}
	err = inTx(ctx, conn, func(tx *sql.Tx) error {
		for _, s := range due {
			if err := generate(ctx, tx, s, today); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return len(due), nil
}

// SkipOccurrence removes a forecast occurrence and remembers it was skipped, so regeneration never
// brings it back.
func SkipOccurrence(ctx context.Context, conn TxBeginner, transactionID int64) error {
	return inTx(ctx, conn, func(tx *sql.Tx) error {
		o, err := forecastOrigin(ctx, tx, transactionID)
		if err != nil {
			return err
		}
		if _, err := db.DeleteTransaction(ctx, tx, transactionID); err != nil {
			return err
		}
		if o.ScheduleID == 0 || o.Nominal == "" {
			return nil // a one-off has no rule that could bring it back
		}
		return db.InsertScheduleSkip(ctx, tx, o.ScheduleID, o.Nominal)
	})
}

// DeleteOccurrence removes a forecast occurrence only: unlike a skip, editing the schedule later
// generates it again.
func DeleteOccurrence(ctx context.Context, conn TxBeginner, transactionID int64) error {
	return inTx(ctx, conn, func(tx *sql.Tx) error {
		if _, err := forecastOrigin(ctx, tx, transactionID); err != nil {
			return err
		}
		_, err := db.DeleteTransaction(ctx, tx, transactionID)
		return err
	})
}

// ScheduleEstimate is the average of the last 3 realized occurrences of a schedule, in centavos;
// ok is false when none was realized yet. Forecasts of "not defined yet" amounts use it in
// projections.
func ScheduleEstimate(ctx context.Context, q db.Querier, id int64) (avg int64, ok bool, err error) {
	amounts, err := db.RecentRealizedAmounts(ctx, q, id, 3)
	if err != nil || len(amounts) == 0 {
		return 0, false, err
	}
	var sum int64
	for _, a := range amounts {
		sum += a
	}
	return (sum + int64(len(amounts))/2) / int64(len(amounts)), true, nil
}

// ScheduleSummary is a schedule with what the list shows about it.
type ScheduleSummary struct {
	Schedule db.ScheduleRow
	Currency string
	// NextDate is the date of the next forecast occurrence from today on ("" when none).
	NextDate string
	// Overdue counts the unrealized forecasts dated before today.
	Overdue int
	// Estimate is the average of the last realized occurrences (0 when none).
	Estimate int64
}

// ListSchedules returns every schedule with its next date and overdue count as of today.
func ListSchedules(ctx context.Context, q db.Querier, today string) ([]ScheduleSummary, error) {
	mainCur, err := db.LedgerCurrency(ctx, q)
	if err != nil {
		return nil, err
	}
	rows, err := db.ListSchedules(ctx, q)
	if err != nil {
		return nil, err
	}
	accCur := map[int64]string{}
	curOf := func(id int64) string {
		if id == 0 {
			return mainCur
		}
		if c, ok := accCur[id]; ok {
			return c
		}
		if a, err := db.GetAccount(ctx, q, id); err == nil {
			accCur[id] = a.Currency
			return a.Currency
		}
		return mainCur
	}
	out := make([]ScheduleSummary, len(rows))
	for i, s := range rows {
		occ, err := db.ListOccurrences(ctx, q, s.ID)
		if err != nil {
			return nil, err
		}
		cur := mainCur
		if s.Kind == string(EntryExpense) {
			cur = curOf(s.FromID)
		} else if s.Kind == string(EntryIncome) {
			cur = curOf(s.ToID)
		}
		sum := ScheduleSummary{Schedule: s, Currency: cur}
		for _, o := range occ {
			if !o.Forecast {
				continue
			}
			if o.Date < today {
				sum.Overdue++
			} else if sum.NextDate == "" || o.Date < sum.NextDate {
				sum.NextDate = o.Date
			}
		}
		if avg, ok, err := ScheduleEstimate(ctx, q, s.ID); err != nil {
			return nil, err
		} else if ok {
			sum.Estimate = avg
		}
		out[i] = sum
	}
	return out, nil
}

// GetScheduleSummary returns one schedule as the list shows it.
func GetScheduleSummary(ctx context.Context, q db.Querier, id int64, today string) (ScheduleSummary, error) {
	if _, err := loadSchedule(ctx, q, id); err != nil {
		return ScheduleSummary{}, err
	}
	all, err := ListSchedules(ctx, q, today)
	if err != nil {
		return ScheduleSummary{}, err
	}
	for _, s := range all {
		if s.Schedule.ID == id {
			return s, nil
		}
	}
	return ScheduleSummary{}, ErrScheduleNotFound.With("schedule_id", id)
}

// DueForecasts lists the forecast occurrences of schedules dated up to `today + days`, overdue
// ones first. One-off forecasts are left out: they are not recurring bills.
func DueForecasts(ctx context.Context, q db.Querier, today string, days int) ([]db.ScheduleForecast, error) {
	t, err := isoToday(today)
	if err != nil {
		return nil, err
	}
	all, err := db.ListScheduleForecasts(ctx, q, t.AddDate(0, 0, days).Format("2006-01-02"))
	if err != nil {
		return nil, err
	}
	out := make([]db.ScheduleForecast, 0, len(all))
	for _, f := range all {
		if f.ScheduleID != 0 {
			out = append(out, f)
		}
	}
	return out, nil
}

// OccurrencePreview is a date a rule would produce.
type OccurrencePreview struct {
	Nominal string
	Date    string // adjusted to a business day when the mode says so
}

// PreviewOccurrences returns the next n dates a rule gives from today (or its start), with the
// business-day adjustment applied, without writing anything.
func PreviewOccurrences(ctx context.Context, q db.Querier, rule schedule.Rule, adjust businessday.Mode, today string, n int) ([]OccurrencePreview, error) {
	if _, err := isoToday(today); err != nil {
		return nil, err
	}
	if rule.Start == "" {
		rule.Start = today
	}
	if err := rule.Validate(); err != nil {
		return nil, err
	}
	from := dayBefore(maxDate(rule.Start, today))
	// A rule can be sparse (a leap day): look ahead in growing windows until n dates are found.
	var nominals []string
	var err error
	for years := 2; years <= 32 && len(nominals) < n; years *= 2 {
		t, _ := time.Parse("2006-01-02", from)
		if nominals, err = rule.Between(from, t.AddDate(years, 0, 0).Format("2006-01-02")); err != nil {
			return nil, err
		}
	}
	if len(nominals) > n {
		nominals = nominals[:n]
	}
	out := make([]OccurrencePreview, len(nominals))
	for i, nom := range nominals {
		date, err := businessday.Adjust(nom, adjust)
		if err != nil {
			return nil, err
		}
		out[i] = OccurrencePreview{Nominal: nom, Date: date}
	}
	return out, nil
}
