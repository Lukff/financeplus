package services

import (
	"context"
	"time"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/db"
	"financeplus/internal/ledgers"
	"financeplus/internal/schedule"
	"financeplus/internal/schedule/businessday"
)

// ScheduleService manages the scheduled transactions of the open ledger (what repeats: rent, salary,
// subscriptions, bills) and their forecast occurrences.
type ScheduleService struct {
	session *ledgers.Session
	now     func() time.Time
}

// NewScheduleService returns the service over a session.
func NewScheduleService(session *ledgers.Session) *ScheduleService {
	return &ScheduleService{session: session, now: time.Now}
}

func (s *ScheduleService) today() string { return s.now().Format("2006-01-02") }

// ScheduleInput is a scheduled transaction: the template of one entry, how it repeats and how its
// date adjusts to business days.
type ScheduleInput struct {
	Name string `json:"name"`
	// Description is the text of every occurrence; empty uses the name.
	Description string `json:"description"`
	// Kind is "expense", "income" or "transfer"; FromID and ToID are as in an entry (0 is the root of
	// Expenses or Income).
	Kind   string `json:"kind"`
	FromID int64  `json:"fromId"`
	ToID   int64  `json:"toId"`
	// AmountState is "fixed", "estimated" or "unknown"; Amount is in centavos (0 when unknown).
	AmountState string `json:"amountState"`
	Amount      int64  `json:"amount"`
	// PayeeID and PayeeName set the payee like an entry does; both omitted means none.
	PayeeID   *int64  `json:"payeeId"`
	PayeeName string  `json:"payeeName"`
	TagIDs    []int64 `json:"tagIds"`
	// Rule says when it repeats (see internal/schedule); its Start is the first date it may fall on.
	Rule schedule.Rule `json:"rule"`
	// Adjust is "none", "previous" or "next": what to do when the date is not a business day.
	Adjust string `json:"adjust"`
}

func (in ScheduleInput) toBookkeeping(today string) bookkeeping.ScheduleInput {
	return bookkeeping.ScheduleInput{
		Name: in.Name, Description: in.Description, Kind: bookkeeping.EntryKind(in.Kind), FromID: in.FromID, ToID: in.ToID,
		AmountState: in.AmountState, Amount: in.Amount, Payee: payeeRef(in.PayeeID, in.PayeeName), TagIDs: in.TagIDs,
		Rule: in.Rule, Adjust: businessday.Mode(in.Adjust), Today: today,
	}
}

// ScheduleView is a scheduled transaction as the lists show it.
type ScheduleView struct {
	ID          int64         `json:"id"`
	Name        string        `json:"name"`
	Description string        `json:"description"`
	Kind        string        `json:"kind"`
	FromID      int64         `json:"fromId"`
	ToID        int64         `json:"toId"`
	AmountState string        `json:"amountState"`
	Amount      int64         `json:"amount"`
	PayeeID     int64         `json:"payeeId"`
	PayeeName   string        `json:"payeeName"`
	TagIDs      []int64       `json:"tagIds"`
	Rule        schedule.Rule `json:"rule"`
	Adjust      string        `json:"adjust"`
	Paused      bool          `json:"paused"`
	// NextDate is the date of the next forecast occurrence from today on ("" when none).
	NextDate string `json:"nextDate"`
	// Overdue counts the forecasts dated before today that were not realized.
	Overdue int `json:"overdue"`
	// Estimate is the average of the last realized occurrences, in centavos (0 when none): what an
	// amount that is not defined yet counts as in projections.
	Estimate int64 `json:"estimate"`
}

func scheduleView(ctx context.Context, q db.Querier, sum bookkeeping.ScheduleSummary) (ScheduleView, error) {
	rule, err := schedule.ParseJSON([]byte(sum.Schedule.RuleJSON))
	if err != nil {
		return ScheduleView{}, err
	}
	s := sum.Schedule
	v := ScheduleView{
		ID: s.ID, Name: s.Name, Description: s.Description, Kind: s.Kind, FromID: s.FromID, ToID: s.ToID,
		AmountState: s.AmountState, Amount: s.Amount, PayeeID: s.PayeeID, TagIDs: s.TagIDs, Rule: rule, Adjust: s.Adjust,
		Paused: s.Paused, NextDate: sum.NextDate, Overdue: sum.Overdue, Estimate: sum.Estimate,
	}
	if v.TagIDs == nil {
		v.TagIDs = []int64{}
	}
	if s.PayeeID != 0 {
		if p, err := bookkeeping.GetPayee(ctx, q, s.PayeeID); err == nil {
			v.PayeeName = p.Name
		}
	}
	return v, nil
}

// List returns every scheduled transaction with its next date and overdue count.
func (s *ScheduleService) List() ([]ScheduleView, error) {
	conn, err := s.session.DB()
	if err != nil {
		return nil, err
	}
	ctx := context.Background()
	sums, err := bookkeeping.ListSchedules(ctx, conn, s.today())
	if err != nil {
		return nil, err
	}
	out := make([]ScheduleView, len(sums))
	for i, sum := range sums {
		if out[i], err = scheduleView(ctx, conn, sum); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// Get returns one scheduled transaction.
func (s *ScheduleService) Get(id int64) (ScheduleView, error) {
	conn, err := s.session.DB()
	if err != nil {
		return ScheduleView{}, err
	}
	ctx := context.Background()
	sum, err := bookkeeping.GetScheduleSummary(ctx, conn, id, s.today())
	if err != nil {
		return ScheduleView{}, err
	}
	return scheduleView(ctx, conn, sum)
}

// Create stores a scheduled transaction, generates its forecasts for the next 12 months and returns
// its id.
func (s *ScheduleService) Create(in ScheduleInput) (int64, error) {
	conn, err := s.session.DB()
	if err != nil {
		return 0, err
	}
	return bookkeeping.CreateSchedule(context.Background(), conn, in.toBookkeeping(s.today()))
}

// Update rewrites a scheduled transaction and regenerates its forecasts. Scope "next" rewrites the
// forecasts from today on; "all" also the overdue ones not yet realized. Realized transactions are
// never touched.
func (s *ScheduleService) Update(id int64, in ScheduleInput, scope string) error {
	conn, err := s.session.DB()
	if err != nil {
		return err
	}
	if scope != bookkeeping.ScopeAll {
		scope = bookkeeping.ScopeNext
	}
	return bookkeeping.UpdateSchedule(context.Background(), conn, id, in.toBookkeeping(s.today()), scope)
}

// SetPaused pauses a scheduled transaction (its forecasts from today on are removed) or resumes it.
func (s *ScheduleService) SetPaused(id int64, paused bool) error {
	conn, err := s.session.DB()
	if err != nil {
		return err
	}
	return bookkeeping.SetSchedulePaused(context.Background(), conn, id, paused, s.today())
}

// Delete removes a scheduled transaction and its unrealized forecasts; what was realized stays.
func (s *ScheduleService) Delete(id int64) error {
	conn, err := s.session.DB()
	if err != nil {
		return err
	}
	return bookkeeping.DeleteSchedule(context.Background(), conn, id)
}

// TopUp generates the occurrences that came inside the 12-month horizon since the last time, and
// reports how many scheduled transactions it extended. It writes only when something is due.
func (s *ScheduleService) TopUp() (int, error) {
	conn, err := s.session.DB()
	if err != nil {
		return 0, err
	}
	return bookkeeping.TopUpSchedules(context.Background(), conn, s.today())
}

// DateView is a date a rule would give: the nominal one and the one it lands on.
type DateView struct {
	Nominal  string `json:"nominal"`
	Date     string `json:"date"`
	Adjusted bool   `json:"adjusted"`
}

// Preview returns the next n dates of a rule, with the business-day adjustment, without writing.
func (s *ScheduleService) Preview(rule schedule.Rule, adjust string, n int) ([]DateView, error) {
	conn, err := s.session.DB()
	if err != nil {
		return nil, err
	}
	if n < 1 || n > 24 {
		n = 6
	}
	rows, err := bookkeeping.PreviewOccurrences(context.Background(), conn, rule, businessday.Mode(adjust), s.today(), n)
	if err != nil {
		return nil, err
	}
	out := make([]DateView, len(rows))
	for i, r := range rows {
		out[i] = DateView{Nominal: r.Nominal, Date: r.Date, Adjusted: r.Nominal != r.Date}
	}
	return out, nil
}

// DueView is a forecast occurrence of a scheduled transaction that is coming up or overdue.
type DueView struct {
	TransactionID int64  `json:"transactionId"`
	ScheduleID    int64  `json:"scheduleId"`
	Nominal       string `json:"nominal"`
	Date          string `json:"date"`
	Description   string `json:"description"`
	Payee         string `json:"payee"`
	Kind          string `json:"kind"`
	// Amount is positive; Unknown says there is none yet (Estimate then says what it counts as).
	Amount    int64 `json:"amount"`
	Unknown   bool  `json:"unknown"`
	Estimated bool  `json:"estimated"`
	Estimate  int64 `json:"estimate"`
	// Overdue is true when the date is before today.
	Overdue bool `json:"overdue"`
}

// Due lists the forecast occurrences up to `days` ahead (30 for the Agendados screen), overdue ones
// first.
func (s *ScheduleService) Due(days int) ([]DueView, error) {
	conn, err := s.session.DB()
	if err != nil {
		return nil, err
	}
	ctx := context.Background()
	today := s.today()
	rows, err := bookkeeping.DueForecasts(ctx, conn, today, days)
	if err != nil {
		return nil, err
	}
	estimates := map[int64]int64{}
	out := make([]DueView, len(rows))
	for i, r := range rows {
		v := DueView{
			TransactionID: r.TransactionID, ScheduleID: r.ScheduleID, Nominal: r.Nominal, Date: r.Date, Description: r.Description,
			Payee: r.PayeeName, Kind: r.Kind, Amount: r.Amount, Unknown: r.Unknown, Estimated: r.Estimated, Overdue: r.Date < today,
		}
		if r.Unknown {
			if _, ok := estimates[r.ScheduleID]; !ok {
				avg, _, err := bookkeeping.ScheduleEstimate(ctx, conn, r.ScheduleID)
				if err != nil {
					return nil, err
				}
				estimates[r.ScheduleID] = avg
			}
			v.Estimate = estimates[r.ScheduleID]
		}
		out[i] = v
	}
	return out, nil
}

// RealizeInput turns a forecast occurrence into the real transaction.
type RealizeInput struct {
	TransactionID int64  `json:"transactionId"`
	Date          string `json:"date"`   // YYYY-MM-DD
	Amount        int64  `json:"amount"` // centavos, > 0
}

// Realize posts a forecast occurrence with the real date and amount.
func (s *ScheduleService) Realize(in RealizeInput) error {
	conn, err := s.session.DB()
	if err != nil {
		return err
	}
	return bookkeeping.RealizeForecast(context.Background(), conn, bookkeeping.RealizeInput{
		TransactionID: in.TransactionID, Date: in.Date, Amount: in.Amount,
	})
}

// Skip removes a forecast occurrence for good: regenerating the schedule never brings it back.
func (s *ScheduleService) Skip(transactionID int64) error {
	conn, err := s.session.DB()
	if err != nil {
		return err
	}
	return bookkeeping.SkipOccurrence(context.Background(), conn, transactionID)
}

// DeleteOccurrence removes a forecast occurrence only; editing the schedule later generates it again.
func (s *ScheduleService) DeleteOccurrence(transactionID int64) error {
	conn, err := s.session.DB()
	if err != nil {
		return err
	}
	return bookkeeping.DeleteOccurrence(context.Background(), conn, transactionID)
}

// OccurrenceInput changes one forecast occurrence ("mudar só esta"); empty or null fields stay.
type OccurrenceInput struct {
	TransactionID int64    `json:"transactionId"`
	Date          string   `json:"date"`
	Amount        *int64   `json:"amount"`
	TagIDs        *[]int64 `json:"tagIds"`
}

// UpdateOccurrence changes the date, amount or tags of one forecast occurrence.
func (s *ScheduleService) UpdateOccurrence(in OccurrenceInput) error {
	conn, err := s.session.DB()
	if err != nil {
		return err
	}
	return bookkeeping.UpdateOccurrence(context.Background(), conn, bookkeeping.UpdateOccurrenceInput{
		TransactionID: in.TransactionID, Date: in.Date, Amount: in.Amount, TagIDs: in.TagIDs,
	})
}

// ScheduleSuggestionView is a series of charges that repeats, offered as a scheduled transaction.
type ScheduleSuggestionView struct {
	// Key identifies it to dismiss it.
	Key         string `json:"key"`
	PayeeID     int64  `json:"payeeId"`
	PayeeName   string `json:"payeeName"`
	Description string `json:"description"`
	Kind        string `json:"kind"`
	FromID      int64  `json:"fromId"`
	ToID        int64  `json:"toId"`
	// Interval is weekly, monthly or yearly. AmountState is fixed or estimated (Amount is then the
	// average), in centavos.
	Interval    string        `json:"interval"`
	AmountState string        `json:"amountState"`
	Amount      int64         `json:"amount"`
	Rule        schedule.Rule `json:"rule"`
	Adjust      string        `json:"adjust"`
	// Next is the date the rule gives after the last occurrence.
	Next       string `json:"next"`
	Confidence string `json:"confidence"`
	// TransactionIDs are the past occurrences it covers; Count says how many.
	TransactionIDs []int64 `json:"transactionIds"`
	Count          int     `json:"count"`
}

// Suggestions looks for recurring charges in the history that are not scheduled or dismissed. It only
// reads: nothing is created until the user asks.
func (s *ScheduleService) Suggestions() ([]ScheduleSuggestionView, error) {
	conn, err := s.session.DB()
	if err != nil {
		return nil, err
	}
	ctx := context.Background()
	found, err := bookkeeping.DetectSchedules(ctx, conn, s.today())
	if err != nil {
		return nil, err
	}
	out := make([]ScheduleSuggestionView, len(found))
	for i, f := range found {
		v := ScheduleSuggestionView{
			Key: f.Key, PayeeID: f.PayeeID, Description: f.Description, Kind: f.Kind, FromID: f.FromID, ToID: f.ToID,
			Interval: f.Interval, AmountState: f.AmountState, Amount: f.Amount, Rule: f.Rule, Adjust: f.Adjust, Next: f.Next,
			Confidence: f.Confidence, TransactionIDs: f.TransactionIDs, Count: len(f.TransactionIDs),
		}
		if f.PayeeID != 0 {
			if p, err := bookkeeping.GetPayee(ctx, conn, f.PayeeID); err == nil {
				v.PayeeName = p.Name
			}
		}
		out[i] = v
	}
	return out, nil
}

// CreateFromSuggestion creates the scheduled transaction a suggestion proposed (as the user left it)
// and links the past occurrences it covers; no money moves. It returns the schedule id and how many
// past transactions were linked.
func (s *ScheduleService) CreateFromSuggestion(in ScheduleInput, transactionIDs []int64) (CreatedFromSuggestion, error) {
	conn, err := s.session.DB()
	if err != nil {
		return CreatedFromSuggestion{}, err
	}
	id, linked, err := bookkeeping.CreateScheduleFromSuggestion(context.Background(), conn, in.toBookkeeping(s.today()), transactionIDs)
	if err != nil {
		return CreatedFromSuggestion{}, err
	}
	return CreatedFromSuggestion{ScheduleID: id, Linked: linked}, nil
}

// CreatedFromSuggestion is what creating a schedule from a suggestion did.
type CreatedFromSuggestion struct {
	ScheduleID int64 `json:"scheduleId"`
	Linked     int   `json:"linked"`
}

// DismissedView is a suggestion the user turned down.
type DismissedView struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

// Dismiss remembers that the user does not want a suggestion; the label is what it was called.
func (s *ScheduleService) Dismiss(key, label string) error {
	conn, err := s.session.DB()
	if err != nil {
		return err
	}
	return bookkeeping.DismissSuggestion(context.Background(), conn, key, label)
}

// Restore brings a dismissed suggestion back.
func (s *ScheduleService) Restore(key string) error {
	conn, err := s.session.DB()
	if err != nil {
		return err
	}
	return bookkeeping.RestoreSuggestion(context.Background(), conn, key)
}

// Dismissed lists the suggestions the user turned down, newest first.
func (s *ScheduleService) Dismissed() ([]DismissedView, error) {
	conn, err := s.session.DB()
	if err != nil {
		return nil, err
	}
	rows, err := bookkeeping.DismissedSuggestions(context.Background(), conn)
	if err != nil {
		return nil, err
	}
	out := make([]DismissedView, len(rows))
	for i, r := range rows {
		out[i] = DismissedView{Key: r.Key, Label: r.Label}
	}
	return out, nil
}
