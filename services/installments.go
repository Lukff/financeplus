package services

import (
	"context"
	"time"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/cards"
	"financeplus/internal/db"
	"financeplus/internal/ledgers"
)

// InstallmentService handles purchases in installments on a credit card: creating them, seeing the
// plan, anticipating installments with a discount, editing or cancelling the ones still to come and
// grouping installments that were imported before any plan existed.
type InstallmentService struct {
	session *ledgers.Session
	now     func() time.Time
}

// NewInstallmentService returns the service over a session.
func NewInstallmentService(session *ledgers.Session) *InstallmentService {
	return &InstallmentService{session: session, now: time.Now}
}

func (s *InstallmentService) today() string { return s.now().Format("2006-01-02") }

// InstallmentInput is a purchase in installments.
type InstallmentInput struct {
	CardID       int64  `json:"cardId"`
	PurchaseDate string `json:"purchaseDate"` // YYYY-MM-DD, the date of the first installment
	Count        int    `json:"count"`
	// Total is the purchase total in centavos (the frontend turns "per installment" into it).
	Total       int64  `json:"total"`
	Description string `json:"description"`
	// PayeeID and PayeeName set the payee like an entry does; both omitted means none.
	PayeeID   *int64  `json:"payeeId"`
	PayeeName string  `json:"payeeName"`
	TagIDs    []int64 `json:"tagIds"`
	// ExpenseID is the Expenses account; 0 is the Expenses root.
	ExpenseID int64 `json:"expenseId"`
}

func (in InstallmentInput) toBookkeeping(today string) bookkeeping.InstallmentPlanInput {
	return bookkeeping.InstallmentPlanInput{
		CardID: in.CardID, PurchaseDate: in.PurchaseDate, Count: in.Count, Total: in.Total, Description: in.Description,
		Payee: payeeRef(in.PayeeID, in.PayeeName), TagIDs: in.TagIDs, ExpenseID: in.ExpenseID, Today: today,
	}
}

// InstallmentRowView is one installment as it would be (or is) recorded.
type InstallmentRowView struct {
	No   int    `json:"no"`
	Date string `json:"date"`
	// Month is the closing month (YYYY-MM) of the fatura it is billed in.
	Month    string `json:"month"`
	Amount   int64  `json:"amount"`
	Forecast bool   `json:"forecast"`
}

// Preview shows the installments a purchase would create, with their dates and the fatura each one
// falls in, without writing anything.
func (s *InstallmentService) Preview(in InstallmentInput) ([]InstallmentRowView, error) {
	conn, err := s.session.DB()
	if err != nil {
		return nil, err
	}
	ctx := context.Background()
	rows, err := bookkeeping.PreviewInstallments(ctx, conn, in.toBookkeeping(s.today()))
	if err != nil {
		return nil, err
	}
	cal, err := cards.LoadCalendar(ctx, conn, in.CardID)
	if err != nil {
		return nil, err
	}
	out := make([]InstallmentRowView, len(rows))
	for i, r := range rows {
		month, _ := cal.StatementOf(r.Date)
		out[i] = InstallmentRowView{No: r.No, Date: r.Date, Month: month, Amount: r.Amount, Forecast: r.Forecast}
	}
	return out, nil
}

// Create records the purchase and returns the plan id.
func (s *InstallmentService) Create(in InstallmentInput) (int64, error) {
	conn, err := s.session.DB()
	if err != nil {
		return 0, err
	}
	return bookkeeping.CreateInstallmentPlan(context.Background(), conn, in.toBookkeeping(s.today()))
}

// PlanItemView is a transaction of a plan: an installment (No > 0) or the discount (No = 0).
type PlanItemView struct {
	TransactionID int64  `json:"transactionId"`
	No            int    `json:"no"`
	Date          string `json:"date"`
	// Month is the closing month of the fatura it is billed in; empty when the card has no cycle.
	Month       string `json:"month"`
	Description string `json:"description"`
	Forecast    bool   `json:"forecast"`
	// Amount is positive: what the installment costs, or what the discount took off.
	Amount int64 `json:"amount"`
}

// PlanView is a plan with its installments and discounts.
type PlanView struct {
	ID           int64   `json:"id"`
	CardID       int64   `json:"cardId"`
	CardName     string  `json:"cardName"`
	PurchaseDate string  `json:"purchaseDate"`
	Count        int     `json:"count"`
	Total        int64   `json:"total"`
	Description  string  `json:"description"`
	Ended        bool    `json:"ended"`
	TagIDs       []int64 `json:"tagIds"`
	PayeeID      int64   `json:"payeeId"`
	PayeeName    string  `json:"payeeName"`
	// Paid is what the posted installments add up to, Left what the forecast ones add up to, and
	// DiscountTotal what the anticipation discounts took off.
	Paid          int64          `json:"paid"`
	Left          int64          `json:"left"`
	DiscountTotal int64          `json:"discountTotal"`
	Installments  []PlanItemView `json:"installments"`
	Discounts     []PlanItemView `json:"discounts"`
}

func (s *InstallmentService) planView(ctx context.Context, q db.Querier, id int64) (PlanView, error) {
	d, err := bookkeeping.GetInstallmentPlan(ctx, q, id)
	if err != nil {
		return PlanView{}, err
	}
	v := PlanView{
		ID: d.Plan.ID, CardID: d.Plan.AccountID, PurchaseDate: d.Plan.PurchaseDate, Count: d.Plan.Count, Total: d.Plan.Total,
		Description: d.Plan.Description, Ended: d.Plan.Ended, TagIDs: d.Plan.TagIDs, PayeeID: d.Plan.PayeeID,
		Installments: []PlanItemView{}, Discounts: []PlanItemView{},
	}
	if v.TagIDs == nil {
		v.TagIDs = []int64{}
	}
	if acc, err := db.GetAccount(ctx, q, d.Plan.AccountID); err == nil {
		v.CardName = acc.Name
	}
	if d.Plan.PayeeID != 0 {
		if p, err := bookkeeping.GetPayee(ctx, q, d.Plan.PayeeID); err == nil {
			v.PayeeName = p.Name
		}
	}
	cal, calErr := cards.LoadCalendar(ctx, q, d.Plan.AccountID)
	for _, it := range d.Items {
		item := PlanItemView{TransactionID: it.TransactionID, No: it.No, Date: it.Date, Description: it.Description, Forecast: it.Forecast}
		if calErr == nil {
			item.Month, _ = cal.StatementOf(it.Date)
		}
		if it.No == 0 {
			item.Amount = it.Amount
			v.DiscountTotal += it.Amount
			v.Discounts = append(v.Discounts, item)
			continue
		}
		item.Amount = -it.Amount
		if it.Forecast {
			v.Left += item.Amount
		} else {
			v.Paid += item.Amount
		}
		v.Installments = append(v.Installments, item)
	}
	return v, nil
}

// Plan returns a plan with its installments and discounts.
func (s *InstallmentService) Plan(planID int64) (PlanView, error) {
	conn, err := s.session.DB()
	if err != nil {
		return PlanView{}, err
	}
	return s.planView(context.Background(), conn, planID)
}

// PlanRef says which plan, and which installment of it, a transaction is (zeros when none).
type PlanRef struct {
	PlanID int64 `json:"planId"`
	// No is zero for the discount of a plan.
	No    int `json:"no"`
	Count int `json:"count"`
}

// PlanOf returns the plan a transaction belongs to.
func (s *InstallmentService) PlanOf(transactionID int64) (PlanRef, error) {
	conn, err := s.session.DB()
	if err != nil {
		return PlanRef{}, err
	}
	ctx := context.Background()
	planID, no, err := db.TransactionPlan(ctx, conn, transactionID)
	if err != nil {
		return PlanRef{}, bookkeeping.ErrTransactionNotFound.With("transaction_id", transactionID)
	}
	ref := PlanRef{PlanID: planID, No: no}
	if planID != 0 {
		if p, err := db.GetInstallmentPlan(ctx, conn, planID); err == nil {
			ref.Count = p.Count
		}
	}
	return ref, nil
}

// AnticipateInput anticipates installments the bank bills now.
type AnticipateInput struct {
	PlanID  int64  `json:"planId"`
	Numbers []int  `json:"numbers"`
	Date    string `json:"date"` // YYYY-MM-DD, the day of the anticipation
	// Discount is what the bank took off, in centavos; 0 for none.
	Discount int64 `json:"discount"`
}

// Anticipate turns the chosen forecast installments into posted ones on the anticipation date, at
// their full value, and records the discount as its own transaction. It returns that transaction's
// id (0 when there is no discount).
func (s *InstallmentService) Anticipate(in AnticipateInput) (int64, error) {
	conn, err := s.session.DB()
	if err != nil {
		return 0, err
	}
	return bookkeeping.AnticipateInstallments(context.Background(), conn, bookkeeping.AnticipateInput{
		PlanID: in.PlanID, Numbers: in.Numbers, Date: in.Date, Discount: in.Discount,
	})
}

// CancelRemaining deletes the installments still to come and keeps the realized ones. It returns how
// many were removed.
func (s *InstallmentService) CancelRemaining(planID int64) (int, error) {
	conn, err := s.session.DB()
	if err != nil {
		return 0, err
	}
	return bookkeeping.CancelRemainingInstallments(context.Background(), conn, planID)
}

// Resize changes the count and total of a plan by rewriting only the installments still to come.
func (s *InstallmentService) Resize(planID int64, count int, total int64) error {
	conn, err := s.session.DB()
	if err != nil {
		return err
	}
	return bookkeeping.ResizeInstallmentPlan(context.Background(), conn, planID, count, total)
}

// EditInput changes the installments still to come.
type EditInput struct {
	PlanID int64 `json:"planId"`
	// Number is the installment the change starts at; Scope is "one" (only that one) or "following"
	// (that one and every later one still to come).
	Number int    `json:"number"`
	Scope  string `json:"scope"`
	// Amount is the new amount of each, in centavos; null leaves it alone.
	Amount *int64 `json:"amount"`
	// TagIDs replaces the tags (an array, [] clears); null leaves them alone.
	TagIDs *[]int64 `json:"tagIds"`
	// PayeeID and PayeeName replace the payee like an entry does; both omitted leaves it alone.
	PayeeID   *int64 `json:"payeeId"`
	PayeeName string `json:"payeeName"`
}

// Edit changes one installment still to come, or that one and the following ones.
func (s *InstallmentService) Edit(in EditInput) error {
	conn, err := s.session.DB()
	if err != nil {
		return err
	}
	ctx := context.Background()
	d, err := bookkeeping.GetInstallmentPlan(ctx, conn, in.PlanID)
	if err != nil {
		return err
	}
	var numbers []int
	for _, it := range d.Items {
		if it.No == 0 {
			continue
		}
		if it.No == in.Number || in.Scope == "following" && it.No >= in.Number && it.Forecast {
			numbers = append(numbers, it.No)
		}
	}
	return bookkeeping.EditInstallments(ctx, conn, bookkeeping.EditInstallmentsInput{
		PlanID: in.PlanID, Numbers: numbers, Amount: in.Amount, TagIDs: in.TagIDs,
		Payee: payeeRef(in.PayeeID, in.PayeeName), UpdatePlanDefaults: in.Scope == "following",
	})
}

// GroupInput groups card transactions that are installments of one purchase.
type GroupInput struct {
	TransactionIDs []int64 `json:"transactionIds"`
	// Count and Total are 0 to read them from the markers of the descriptions and the amounts.
	Count           int   `json:"count"`
	Total           int64 `json:"total"`
	CreateRemaining bool  `json:"createRemaining"`
}

// Group turns posted card purchases into the installments of a new plan and returns its id.
func (s *InstallmentService) Group(in GroupInput) (int64, error) {
	conn, err := s.session.DB()
	if err != nil {
		return 0, err
	}
	return bookkeeping.GroupAsInstallments(context.Background(), conn, bookkeeping.GroupInstallmentsInput{
		TransactionIDs: in.TransactionIDs, Count: in.Count, Total: in.Total, CreateRemaining: in.CreateRemaining, Today: s.today(),
	})
}

// Detach takes a transaction out of its plan without deleting it; the plan follows what is left.
// It returns the plan id, or 0 when the plan was removed.
func (s *InstallmentService) Detach(transactionID int64) (int64, error) {
	conn, err := s.session.DB()
	if err != nil {
		return 0, err
	}
	return bookkeeping.DetachInstallment(context.Background(), conn, transactionID)
}
