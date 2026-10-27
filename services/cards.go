package services

import (
	"context"
	"time"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/cards"
	"financeplus/internal/ledgers"
)

// CardService answers the credit card questions of the open ledger: the card's statements (faturas)
// and what is inside each one.
type CardService struct {
	session *ledgers.Session
	now     func() time.Time
}

// NewCardService returns the service over a session.
func NewCardService(session *ledgers.Session) *CardService {
	return &CardService{session: session, now: time.Now}
}

// StatementView is one fatura. Amounts are centavos: what the fatura owes.
type StatementView struct {
	Month string `json:"month"` // closing month, YYYY-MM
	Start string `json:"start"` // first date of the period
	End   string `json:"end"`   // closing date
	Due   string `json:"due"`
	// State is open | closed.
	State           string `json:"state"`
	Total           int64  `json:"total"`
	Forecast        int64  `json:"forecast"`
	ForecastCount   int    `json:"forecastCount"`
	ForecastUnknown int    `json:"forecastUnknown"`
	PostedCount     int    `json:"postedCount"`
	// Paid is what the linked payments add up to and Remaining is Total - Paid (negative: the
	// payments went over). PaymentState is "" | partial | paid.
	Paid         int64  `json:"paid"`
	PaidCount    int    `json:"paidCount"`
	Remaining    int64  `json:"remaining"`
	PaymentState string `json:"paymentState"`
	// BankClosing is the closing date an imported invoice stated when it differs from the
	// computed one; empty otherwise.
	BankClosing string `json:"bankClosing"`
	// DaysLeft is the days from today to the closing date (0 on the closing day); only meaningful
	// for an open statement.
	DaysLeft int `json:"daysLeft"`
}

// StatementsView is a card's statements: the open one, the previews after it and the closed ones.
type StatementsView struct {
	AccountID  int64           `json:"accountId"`
	ClosingDay int             `json:"closingDay"`
	DueDay     int             `json:"dueDay"`
	Open       StatementView   `json:"open"`
	Future     []StatementView `json:"future"`
	Closed     []StatementView `json:"closed"`
}

func statementView(s cards.Statement, today time.Time) StatementView {
	v := StatementView{
		Month: s.Month, Start: s.Start, End: s.End, Due: s.Due, State: s.State, Total: s.Total,
		Forecast: s.Forecast, ForecastCount: s.ForecastCount, ForecastUnknown: s.ForecastUnknown,
		PostedCount: s.PostedCount, BankClosing: s.BankClosing,
		Paid: s.Paid, PaidCount: s.PaidCount, Remaining: s.Remaining, PaymentState: s.PaymentState,
	}
	if end, err := time.Parse("2006-01-02", s.End); err == nil {
		v.DaysLeft = int(end.Sub(time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.UTC)).Hours() / 24)
	}
	return v
}

// Statements returns the faturas of a credit card. A card without closing and due day answers
// card_cycle_missing; any other account answers card_not_a_card.
func (s *CardService) Statements(accountID int64) (StatementsView, error) {
	conn, err := s.session.DB()
	if err != nil {
		return StatementsView{}, err
	}
	today := s.now()
	ov, err := cards.StatementsOverview(context.Background(), conn, accountID, today.Format("2006-01-02"))
	if err != nil {
		return StatementsView{}, err
	}
	out := StatementsView{
		AccountID: accountID, ClosingDay: ov.Settings.ClosingDay, DueDay: ov.Settings.DueDay,
		Open: statementView(ov.Open, today), Future: []StatementView{}, Closed: []StatementView{},
	}
	for _, st := range ov.Future {
		out.Future = append(out.Future, statementView(st, today))
	}
	for _, st := range ov.Closed {
		out.Closed = append(out.Closed, statementView(st, today))
	}
	return out, nil
}

// StatementRowView is a transaction inside a fatura. Amount is in the card's natural sign (a
// purchase positive, a refund or payment negative) and nil on a forecast with no amount yet.
type StatementRowView struct {
	TransactionID int64  `json:"transactionId"`
	Date          string `json:"date"`
	Time          string `json:"time"`
	Description   string `json:"description"`
	Payee         string `json:"payee"`
	Amount        *int64 `json:"amount"`
	Forecast      bool   `json:"forecast"`
	Payment       bool   `json:"payment"`
	// InstallmentPlanID, InstallmentNo and InstallmentCount make it "parcela No de Count" (zeros for none).
	InstallmentPlanID int64 `json:"installmentPlanId"`
	InstallmentNo     int   `json:"installmentNo"`
	InstallmentCount  int   `json:"installmentCount"`
	// ScheduleID is the scheduled transaction it comes from (0 for none).
	ScheduleID int64 `json:"scheduleId"`
}

// StatementRows lists what is in one fatura (by closing month, YYYY-MM), oldest first, forecast
// rows included.
func (s *CardService) StatementRows(accountID int64, month string) ([]StatementRowView, error) {
	conn, err := s.session.DB()
	if err != nil {
		return nil, err
	}
	rows, err := cards.StatementRows(context.Background(), conn, accountID, month)
	if err != nil {
		return nil, err
	}
	out := make([]StatementRowView, len(rows))
	for i, r := range rows {
		out[i] = StatementRowView{
			TransactionID: r.TransactionID, Date: r.Date, Time: r.Time, Description: r.Description,
			Payee: r.Payee, Amount: r.Amount, Forecast: r.Forecast, Payment: r.Payment,
			InstallmentPlanID: r.InstallmentPlanID, InstallmentNo: r.InstallmentNo, InstallmentCount: r.InstallmentCount, ScheduleID: r.ScheduleID,
		}
	}
	return out, nil
}

// PaymentView is a transfer linked to, or suggested for, a fatura. Amount is positive.
type PaymentView struct {
	TransactionID int64  `json:"transactionId"`
	Date          string `json:"date"`
	Description   string `json:"description"`
	Amount        int64  `json:"amount"`
}

func paymentViews(in []cards.Payment) []PaymentView {
	out := make([]PaymentView, len(in))
	for i, p := range in {
		out[i] = PaymentView{TransactionID: p.TransactionID, Date: p.Date, Description: p.Description, Amount: p.Amount}
	}
	return out
}

// PayStatementInput is the payment of a fatura.
type PayStatementInput struct {
	CardID int64 `json:"cardId"`
	// Month is the fatura's closing month, YYYY-MM.
	Month string `json:"month"`
	// FromID is the bank account the money leaves.
	FromID int64  `json:"fromId"`
	Date   string `json:"date"` // YYYY-MM-DD
	// Amount is in centavos: the remaining total for a full payment, less for a partial one.
	Amount int64 `json:"amount"`
	// Description is shown in the registers, so the frontend supplies it in the user's language.
	Description string `json:"description"`
}

// Pay posts the payment of a fatura as a transfer from a bank account to the card and links it to
// the fatura. It returns the transaction id.
func (s *CardService) Pay(in PayStatementInput) (int64, error) {
	conn, err := s.session.DB()
	if err != nil {
		return 0, err
	}
	return bookkeeping.PayStatement(context.Background(), conn, bookkeeping.PayStatementInput{
		CardID: in.CardID, Month: in.Month, FromID: in.FromID, Date: in.Date, Amount: in.Amount, Description: in.Description,
	})
}

// StatementPayments lists the payments linked to a fatura, oldest first.
func (s *CardService) StatementPayments(accountID int64, month string) ([]PaymentView, error) {
	conn, err := s.session.DB()
	if err != nil {
		return nil, err
	}
	pays, err := cards.StatementPayments(context.Background(), conn, accountID, month)
	if err != nil {
		return nil, err
	}
	return paymentViews(pays), nil
}

// SuggestedPayments lists transfers into the card that could be attached to a fatura. Nothing is
// linked by asking.
func (s *CardService) SuggestedPayments(accountID int64, month string) ([]PaymentView, error) {
	conn, err := s.session.DB()
	if err != nil {
		return nil, err
	}
	pays, err := cards.SuggestedPayments(context.Background(), conn, accountID, month)
	if err != nil {
		return nil, err
	}
	return paymentViews(pays), nil
}

// LinkPayment attaches an existing transfer into the card to a fatura.
func (s *CardService) LinkPayment(accountID int64, month string, transactionID int64) error {
	conn, err := s.session.DB()
	if err != nil {
		return err
	}
	return bookkeeping.LinkStatementPayment(context.Background(), conn, accountID, month, transactionID)
}

// UnlinkPayment detaches a payment from its fatura; the transfer stays.
func (s *CardService) UnlinkPayment(transactionID int64) error {
	conn, err := s.session.DB()
	if err != nil {
		return err
	}
	return bookkeeping.UnlinkStatementPayment(context.Background(), conn, transactionID)
}
