package cards

import (
	"context"
	"database/sql"
	"errors"
	"sort"

	"financeplus/internal/db"
)

// Statement states. A statement is open until its closing date has passed; payment (M4-S2) makes
// it paid.
const (
	StateOpen   = "open"
	StateClosed = "closed"
)

// Payment states of a statement.
const (
	PaymentPartial = "partial"
	PaymentPaid    = "paid"
)

// PaymentWindowDays is how long after its due date a transfer into the card is still suggested as
// the payment of a statement.
const PaymentWindowDays = 45

// FutureMonths is how many statements after the open one get a preview.
const FutureMonths = 12

// Statement is one fatura of a card. Amounts are centavos in the card's natural sign: what the
// statement owes (a purchase raises it, a refund lowers it).
type Statement struct {
	Month string // closing month, YYYY-MM
	Start string // first date of the period
	End   string // closing date, last date of the period
	Due   string
	State string
	// Total is what posted purchases (minus refunds and fees credited) add up to; payments are
	// never part of it.
	Total int64
	// Forecast is the forecast entries that have an amount, kept apart from Total.
	Forecast int64
	// ForecastCount counts all forecast rows, ForecastUnknown those still without an amount.
	ForecastCount   int
	ForecastUnknown int
	PostedCount     int
	// Paid is what the linked payments add up to; Remaining is Total - Paid (negative when the
	// payments went over, a credit on the card). PaymentState is "" with no payment, "partial" when
	// they cover less than Total and "paid" when they cover it all.
	Paid         int64
	PaidCount    int
	Remaining    int64
	PaymentState string
	// BankClosing is the closing date an imported invoice stated when it differs from the one the
	// card's closing day computes; empty otherwise.
	BankClosing string
}

// Overview is a card's statements: the open one, the previews after it and the closed ones.
type Overview struct {
	AccountID  int64
	Settings   Settings
	Open       Statement
	Future     []Statement // oldest first, only months with something forecast
	Closed     []Statement // newest first, only months with something in them
	TodayMonth string
}

// LoadCalendar reads a card's settings and stated dates. It returns ErrNotACard for an account
// that is not a credit card and ErrCycleMissing when its days are not set.
func LoadCalendar(ctx context.Context, q db.Querier, accountID int64) (Calendar, error) {
	acc, err := db.GetAccount(ctx, q, accountID)
	if errors.Is(err, sql.ErrNoRows) {
		return Calendar{}, ErrNotACard.With("account_id", accountID)
	}
	if err != nil {
		return Calendar{}, err
	}
	if acc.Subtype != "credit_card" {
		return Calendar{}, ErrNotACard.With("account_id", accountID)
	}
	rows, err := db.ListCardStatements(ctx, q, accountID)
	if err != nil {
		return Calendar{}, err
	}
	actual := make(map[string]Actual, len(rows))
	for m, r := range rows {
		actual[m] = Actual{Closing: r.ClosingDate, Due: r.DueDate}
	}
	c := Calendar{Settings: Settings{ClosingDay: acc.ClosingDay, DueDay: acc.DueDay}, Actual: actual}
	if c.Settings.Missing() {
		return c, ErrCycleMissing.With("account_id", accountID)
	}
	return c, nil
}

func (c Calendar) build(ctx context.Context, q db.Querier, accountID int64, month, today string, paid map[string]db.StatementPaid) (Statement, error) {
	start, end := c.Period(month)
	t, err := db.CardPeriodTotals(ctx, q, accountID, start, end)
	if err != nil {
		return Statement{}, err
	}
	st := Statement{
		Month: month, Start: start, End: end, Due: c.Due(month),
		State: StateClosed,
		// Raw credits are negative: a purchase is a negative card split, the statement owes the
		// opposite.
		Total: -t.Posted, Forecast: -t.Forecast,
		ForecastCount: t.ForecastCount, ForecastUnknown: t.ForecastUnknown, PostedCount: t.PostedCount,
	}
	if end >= today {
		st.State = StateOpen
	}
	p := paid[month]
	st.Paid, st.PaidCount, st.Remaining = p.Amount, p.Count, st.Total-p.Amount
	switch {
	case p.Count == 0:
	case p.Amount >= st.Total:
		st.PaymentState = PaymentPaid
	default:
		st.PaymentState = PaymentPartial
	}
	if a, ok := c.Actual[month]; ok && a.Closing != "" {
		y, m := parseMonth(month)
		if computed := dayIn(y, m, c.Settings.ClosingDay); computed != a.Closing {
			st.BankClosing = a.Closing
		}
	}
	return st, nil
}

// StatementFor builds one statement of a card by its closing month.
func StatementFor(ctx context.Context, q db.Querier, accountID int64, month, today string) (Statement, error) {
	c, err := LoadCalendar(ctx, q, accountID)
	if err != nil {
		return Statement{}, err
	}
	paid, err := db.ListStatementPaid(ctx, q, accountID)
	if err != nil {
		return Statement{}, err
	}
	return c.build(ctx, q, accountID, month, today, paid)
}

// OpenStatement returns just the open statement of a card as of `today`, for places that do not
// need the whole overview (the Home summary).
func OpenStatement(ctx context.Context, q db.Querier, accountID int64, today string) (Statement, error) {
	c, err := LoadCalendar(ctx, q, accountID)
	if err != nil {
		return Statement{}, err
	}
	month, err := c.StatementOf(today)
	if err != nil {
		return Statement{}, err
	}
	paid, err := db.ListStatementPaid(ctx, q, accountID)
	if err != nil {
		return Statement{}, err
	}
	st, err := c.build(ctx, q, accountID, month, today, paid)
	st.State = StateOpen
	return st, err
}

// StatementsOverview returns a card's statements as of `today` (YYYY-MM-DD).
func StatementsOverview(ctx context.Context, q db.Querier, accountID int64, today string) (Overview, error) {
	c, err := LoadCalendar(ctx, q, accountID)
	if err != nil {
		return Overview{}, err
	}
	openMonth, err := c.StatementOf(today)
	if err != nil {
		return Overview{}, err
	}
	paid, err := db.ListStatementPaid(ctx, q, accountID)
	if err != nil {
		return Overview{}, err
	}
	// The statement of today is open even if a stated closing date moved it earlier than today.
	ov := Overview{AccountID: accountID, Settings: c.Settings, TodayMonth: openMonth}
	if ov.Open, err = c.build(ctx, q, accountID, openMonth, today, paid); err != nil {
		return Overview{}, err
	}
	ov.Open.State = StateOpen

	first, last, err := db.CardDateRange(ctx, q, accountID)
	if err != nil {
		return Overview{}, err
	}
	if first == "" {
		return ov, nil
	}
	// Previews: months after the open one up to the horizon or the last forecast, whichever
	// comes first.
	for i := 1; i <= FutureMonths; i++ {
		m := AddMonths(openMonth, i)
		if start, _ := c.Period(m); start > last {
			break
		}
		st, err := c.build(ctx, q, accountID, m, today, paid)
		if err != nil {
			return Overview{}, err
		}
		if st.ForecastCount > 0 {
			st.State = StateOpen
			ov.Future = append(ov.Future, st)
		}
	}
	// Closed: from the statement of the first transaction up to the one before the open one.
	firstMonth, err := c.StatementOf(first)
	if err != nil {
		return Overview{}, err
	}
	for m := AddMonths(openMonth, -1); m >= firstMonth; m = AddMonths(m, -1) {
		st, err := c.build(ctx, q, accountID, m, today, paid)
		if err != nil {
			return Overview{}, err
		}
		if st.PostedCount+st.ForecastCount > 0 {
			ov.Closed = append(ov.Closed, st)
		}
	}
	sort.SliceStable(ov.Closed, func(i, j int) bool { return ov.Closed[i].Month > ov.Closed[j].Month })
	return ov, nil
}

// Row is a transaction listed inside a statement. Amount is in the card's natural sign (a
// purchase positive, a refund or payment negative); nil on a forecast without an amount.
type Row struct {
	TransactionID int64
	Date          string
	Time          string
	Description   string
	Payee         string
	Amount        *int64
	Forecast      bool
	Payment       bool
	// InstallmentPlanID, InstallmentNo and InstallmentCount tie it to an installment plan (zeros for none).
	InstallmentPlanID int64
	InstallmentNo     int
	InstallmentCount  int
	// ScheduleID is the scheduled transaction it comes from (0 for none).
	ScheduleID int64
}

// StatementRows lists the transactions of one statement, oldest first, forecast rows included.
func StatementRows(ctx context.Context, q db.Querier, accountID int64, month string) ([]Row, error) {
	c, err := LoadCalendar(ctx, q, accountID)
	if err != nil {
		return nil, err
	}
	start, end := c.Period(month)
	items, err := db.CardPeriodRows(ctx, q, accountID, start, end)
	if err != nil {
		return nil, err
	}
	out := make([]Row, len(items))
	for i, it := range items {
		r := Row{
			TransactionID: it.TransactionID, Date: it.Date, Time: it.Time, Description: it.Description,
			Payee: it.Payee, Forecast: it.Forecast, Payment: it.Payment,
			InstallmentPlanID: it.InstallmentPlanID, InstallmentNo: it.InstallmentNo, InstallmentCount: it.InstallmentCount,
			ScheduleID: it.ScheduleID,
		}
		if it.Amount != nil {
			v := -*it.Amount
			r.Amount = &v
		}
		out[i] = r
	}
	return out, nil
}

// Payment is a transfer linked to (or suggested for) a statement. Amount is positive.
type Payment struct {
	TransactionID int64
	Date          string
	Description   string
	Amount        int64
}

// StatementPayments lists the payments linked to a statement, oldest first. They can be dated after
// the statement's closing date, so they are not among its rows.
func StatementPayments(ctx context.Context, q db.Querier, accountID int64, month string) ([]Payment, error) {
	if _, err := LoadCalendar(ctx, q, accountID); err != nil {
		return nil, err
	}
	items, err := db.ListLinkedPayments(ctx, q, accountID, month)
	if err != nil {
		return nil, err
	}
	out := make([]Payment, len(items))
	for i, it := range items {
		out[i] = Payment{TransactionID: it.TransactionID, Date: it.Date, Description: it.Description, Amount: it.Amount}
	}
	return out, nil
}

// StatementsFromTo builds a card's statements for the closing months fromMonth..toMonth (YYYY-MM,
// inclusive, oldest first) as of `today`, loading the calendar and the paid amounts once. A
// statement is open while its closing date has not passed (see Statement.State). Months without
// anything in them are included; callers decide what is worth showing. It returns ErrNotACard or
// ErrCycleMissing like LoadCalendar.
func StatementsFromTo(ctx context.Context, q db.Querier, accountID int64, fromMonth, toMonth, today string) ([]Statement, error) {
	c, err := LoadCalendar(ctx, q, accountID)
	if err != nil {
		return nil, err
	}
	paid, err := db.ListStatementPaid(ctx, q, accountID)
	if err != nil {
		return nil, err
	}
	var out []Statement
	for m := fromMonth; m <= toMonth; m = AddMonths(m, 1) {
		st, err := c.build(ctx, q, accountID, m, today, paid)
		if err != nil {
			return nil, err
		}
		out = append(out, st)
	}
	return out, nil
}

// StatementMonthOf returns the closing month of the statement a date falls in, for a card whose
// cycle is set.
func StatementMonthOf(ctx context.Context, q db.Querier, accountID int64, date string) (string, error) {
	c, err := LoadCalendar(ctx, q, accountID)
	if err != nil {
		return "", err
	}
	return c.StatementOf(date)
}

// SuggestedPayments lists the transfers into the card, not linked to any statement, dated between
// the statement's closing date and PaymentWindowDays after its due date. Nothing is linked by it.
func SuggestedPayments(ctx context.Context, q db.Querier, accountID int64, month string) ([]Payment, error) {
	c, err := LoadCalendar(ctx, q, accountID)
	if err != nil {
		return nil, err
	}
	until, err := AddDays(c.Due(month), PaymentWindowDays)
	if err != nil {
		return nil, err
	}
	items, err := db.ListPaymentCandidates(ctx, q, accountID, c.Closing(month), until)
	if err != nil {
		return nil, err
	}
	out := []Payment{}
	for _, it := range items {
		if it.LinkedMonth == "" {
			out = append(out, Payment{TransactionID: it.TransactionID, Date: it.Date, Description: it.Description, Amount: it.Amount})
		}
	}
	return out, nil
}
