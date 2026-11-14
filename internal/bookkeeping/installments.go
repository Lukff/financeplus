package bookkeeping

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"

	"financeplus/internal/cards"
	"financeplus/internal/db"
	"financeplus/internal/errs"
	"financeplus/internal/installment"
)

var (
	// Params: min, max.
	ErrInstallmentCount = errs.New("installment_count_invalid")
	// ErrInstallmentAmount: total or installment amount cannot be split (zero, below one
	// centavo per installment, or below what was already posted).
	ErrInstallmentAmount = errs.New("installment_amount_invalid")
	ErrPlanNotFound      = errs.New("installment_plan_not_found")
	// ErrPlanHasPosted: realized installments cannot be rewritten. Params: number.
	ErrPlanHasPosted        = errs.New("installment_plan_has_posted")
	ErrPlanInvalidSelection = errs.New("installment_plan_invalid_selection")
	// ErrDiscountInvalid: anticipation discount is negative or larger than the anticipated total.
	ErrDiscountInvalid = errs.New("installment_discount_invalid")
)

const (
	MinInstallments = 2
	MaxInstallments = installment.MaxCount
)

// SplitTotal divides a total among n installments in centavos; the remainder goes to the first one
// (R$ 100,00 in 3 is 33,34 + 33,33 + 33,33).
func SplitTotal(total int64, n int) []int64 {
	out := make([]int64, n)
	base, rem := total/int64(n), total%int64(n)
	for i := range out {
		out[i] = base
	}
	out[0] += rem
	return out
}

// InstallmentPlanInput describes a purchase in installments on a credit card.
type InstallmentPlanInput struct {
	CardID       int64
	PurchaseDate string // YYYY-MM-DD, the date of the first installment
	Count        int
	// Total is the purchase total in centavos.
	Total       int64
	Description string
	Payee       *PayeeRef
	TagIDs      []int64
	// ExpenseID is the Expenses account (or a subaccount); 0 is the Expenses root.
	ExpenseID int64
	// Today decides which installments are already posted (date up to today) and which are
	// forecast. The core never reads the clock.
	Today string
}

// InstallmentRow is one installment of a plan, planned or stored.
type InstallmentRow struct {
	No       int
	Date     string
	Amount   int64 // centavos, positive
	Forecast bool
}

func checkPlanInput(in InstallmentPlanInput) error {
	if in.Count < MinInstallments || in.Count > MaxInstallments {
		return ErrInstallmentCount.With("count", in.Count, "min", MinInstallments, "max", MaxInstallments)
	}
	if in.Total <= 0 || in.Total < int64(in.Count) || in.Total > MaxAmount {
		return ErrInstallmentAmount.With("total", in.Total)
	}
	if !validDate(in.PurchaseDate) {
		return ErrInvalidDate.With("date", in.PurchaseDate)
	}
	if !validDate(in.Today) {
		return ErrInvalidDate.With("date", in.Today)
	}
	return nil
}

func planRows(in InstallmentPlanInput, dates []string) []InstallmentRow {
	amounts := SplitTotal(in.Total, in.Count)
	rows := make([]InstallmentRow, in.Count)
	for i := range rows {
		rows[i] = InstallmentRow{No: i + 1, Date: dates[i], Amount: amounts[i], Forecast: dates[i] > in.Today}
	}
	return rows
}

// PreviewInstallments returns the installments a purchase would create (dates by the card's
// cycle, amounts with the remainder on the first) without writing anything.
func PreviewInstallments(ctx context.Context, q db.Querier, in InstallmentPlanInput) ([]InstallmentRow, error) {
	if err := checkPlanInput(in); err != nil {
		return nil, err
	}
	cal, err := cards.LoadCalendar(ctx, q, in.CardID)
	if err != nil {
		return nil, err
	}
	dates, err := cal.InstallmentDates(in.PurchaseDate, in.Count)
	if err != nil {
		return nil, err
	}
	return planRows(in, dates), nil
}

// planWriter holds what every installment transaction of a plan shares.
type planWriter struct {
	plan        db.InstallmentPlan
	expenseID   int64
	tagIDs      []int64 // validated
	payeeID     *int64
	description string
}

// installmentDescription is the description a plan gives each installment it writes.
func installmentDescription(base string, no, count int) string {
	return fmt.Sprintf("%s - Parcela %d/%d", base, no, count)
}

// isGeneratedDescription reports whether a description still has the form a plan wrote, for any
// number and count: text the user edited or the bank's own text is never rewritten.
func isGeneratedDescription(desc, base string) bool {
	rest, ok := strings.CutPrefix(desc, base+" - Parcela ")
	if !ok {
		return false
	}
	no, count, ok := strings.Cut(rest, "/")
	return ok && isDigits(no) && isDigits(count)
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// refreshInstallmentDescriptions makes every generated description of a plan say its current number
// and count, after an operation that renumbers or resizes it (same DB transaction).
func refreshInstallmentDescriptions(ctx context.Context, tx *sql.Tx, planID int64) error {
	d, err := GetInstallmentPlan(ctx, tx, planID)
	if err != nil {
		return err
	}
	for _, it := range installmentsOf(d.Items) {
		want := installmentDescription(d.Plan.Description, it.No, d.Plan.Count)
		if it.Description == want || !isGeneratedDescription(it.Description, d.Plan.Description) {
			continue
		}
		if err := db.SetTransactionDescription(ctx, tx, it.TransactionID, want); err != nil {
			return err
		}
	}
	return nil
}

func (w planWriter) post(ctx context.Context, tx *sql.Tx, no int, date string, amount int64, status string) (int64, error) {
	desc := installmentDescription(w.description, no, w.plan.Count)
	txIn := TransactionInput{
		Date: date, Description: desc, PayeeID: w.payeeID, Status: status,
		Splits: []SplitInput{
			{AccountID: w.expenseID, Amount: Amt(amount)},
			{AccountID: w.plan.AccountID, Amount: Amt(-amount)},
		},
	}
	if err := validate(txIn); err != nil {
		return 0, err
	}
	id, err := postInTx(ctx, tx, txIn)
	if err != nil {
		return 0, err
	}
	if err := w.finish(ctx, tx, id, no); err != nil {
		return 0, err
	}
	return id, nil
}

// finish links the transaction to the plan and tags its Expenses split (the first one).
func (w planWriter) finish(ctx context.Context, tx *sql.Tx, id int64, no int) error {
	if err := db.SetTransactionPlan(ctx, tx, id, w.plan.ID, no); err != nil {
		return err
	}
	if len(w.tagIDs) == 0 {
		return nil
	}
	splits, err := db.ListTransactionSplits(ctx, tx, id)
	if err != nil {
		return err
	}
	return db.ReplaceSplitTags(ctx, tx, splits[0].ID, w.tagIDs)
}

func expenseAccount(ctx context.Context, q db.Querier, id int64) (int64, error) {
	acc, err := entryAccount(ctx, q, id, TypeExpense)
	if err != nil {
		return 0, err
	}
	if acc.Type != TypeExpense {
		return 0, ErrEntryAccountType.With("expected", TypeExpense, "found", acc.Type)
	}
	if acc.Closed {
		return 0, ErrAccountClosed.With("account_id", acc.ID)
	}
	return acc.ID, nil
}

// CreateInstallmentPlan records a purchase in installments: the plan and one transaction per
// installment, in one database transaction. Installments dated up to Today are posted, the rest are
// forecast entries. It returns the plan id.
func CreateInstallmentPlan(ctx context.Context, conn TxBeginner, in InstallmentPlanInput) (int64, error) {
	if err := checkPlanInput(in); err != nil {
		return 0, err
	}
	desc := strings.TrimSpace(in.Description)
	if desc == "" {
		return 0, ErrInstallmentAmount.With("field", "description")
	}
	var planID int64
	err := inTx(ctx, conn, func(tx *sql.Tx) error {
		if _, err := cardAccount(ctx, tx, in.CardID); err != nil {
			return err
		}
		cal, err := cards.LoadCalendar(ctx, tx, in.CardID)
		if err != nil {
			return err
		}
		dates, err := cal.InstallmentDates(in.PurchaseDate, in.Count)
		if err != nil {
			return err
		}
		expenseID, err := expenseAccount(ctx, tx, in.ExpenseID)
		if err != nil {
			return err
		}
		tagIDs, err := entryTagIDs(ctx, tx, EntryExpense, in.TagIDs)
		if err != nil {
			return err
		}
		var payeeID *int64
		if in.Payee != nil {
			if payeeID, err = resolvePayee(ctx, tx, *in.Payee); err != nil {
				return err
			}
		}
		plan := db.InstallmentPlan{
			AccountID: in.CardID, PurchaseDate: in.PurchaseDate, Count: in.Count, Total: in.Total, Description: desc,
		}
		if payeeID != nil {
			plan.PayeeID = *payeeID
		}
		if plan.ID, err = db.InsertInstallmentPlan(ctx, tx, plan); err != nil {
			return err
		}
		if err := db.ReplaceInstallmentPlanTags(ctx, tx, plan.ID, tagIDs); err != nil {
			return err
		}
		w := planWriter{plan: plan, expenseID: expenseID, tagIDs: tagIDs, payeeID: payeeID, description: desc}
		for _, r := range planRows(in, dates) {
			status := StatusPosted
			if r.Forecast {
				status = StatusForecast
			}
			if _, err := w.post(ctx, tx, r.No, r.Date, r.Amount, status); err != nil {
				return err
			}
		}
		planID = plan.ID
		return nil
	})
	if err != nil {
		return 0, err
	}
	return planID, nil
}

// loadPlan returns a plan, mapping a missing id to ErrPlanNotFound.
func loadPlan(ctx context.Context, q db.Querier, id int64) (db.InstallmentPlan, error) {
	p, err := db.GetInstallmentPlan(ctx, q, id)
	if errors.Is(err, sql.ErrNoRows) {
		return db.InstallmentPlan{}, ErrPlanNotFound.With("plan_id", id)
	}
	return p, err
}

// planWriterOf builds a planWriter using the first item's non-card split, falling back to the
// Expenses root.
func planWriterOf(ctx context.Context, q db.Querier, plan db.InstallmentPlan, items []db.PlanTransaction) (planWriter, error) {
	w := planWriter{plan: plan, tagIDs: plan.TagIDs, description: plan.Description}
	if plan.PayeeID != 0 {
		p := plan.PayeeID
		w.payeeID = &p
	}
	for _, it := range items {
		splits, err := db.ListTransactionSplits(ctx, q, it.TransactionID)
		if err != nil {
			return w, err
		}
		for _, s := range splits {
			if s.AccountID != plan.AccountID {
				w.expenseID = s.AccountID
			}
		}
		if w.expenseID != 0 {
			return w, nil
		}
	}
	root, err := db.RootAccountID(ctx, q, TypeExpense)
	w.expenseID = root
	return w, err
}

// PlanDetail is a plan with its transactions: the installments by number and the discounts.
type PlanDetail struct {
	Plan  db.InstallmentPlan
	Items []db.PlanTransaction
}

func GetInstallmentPlan(ctx context.Context, q db.Querier, id int64) (PlanDetail, error) {
	p, err := loadPlan(ctx, q, id)
	if err != nil {
		return PlanDetail{}, err
	}
	items, err := db.ListPlanTransactions(ctx, q, id, p.AccountID)
	if err != nil {
		return PlanDetail{}, err
	}
	return PlanDetail{Plan: p, Items: items}, nil
}

// installmentsOf keeps the installments (with a number) of a plan's transactions.
func installmentsOf(items []db.PlanTransaction) []db.PlanTransaction {
	var out []db.PlanTransaction
	for _, it := range items {
		if it.No > 0 {
			out = append(out, it)
		}
	}
	return out
}

// AnticipateInput anticipates installments the bank bills now, with a discount.
type AnticipateInput struct {
	PlanID  int64
	Numbers []int  // the forecast installments to anticipate
	Date    string // the day of the anticipation
	// Discount is what the bank takes off, in centavos (0 allowed).
	Discount int64
}

// AnticipateInstallments turns the chosen forecast installments into posted ones on the
// anticipation date, at their full value, and records the discount as a transaction of its own: a
// credit on the card against Expenses with the plan's tags and payee. It returns the discount
// transaction id (0 when there is no discount). There is no undo, like the bank's: deleting the
// transactions is the ordinary way back.
func AnticipateInstallments(ctx context.Context, conn TxBeginner, in AnticipateInput) (int64, error) {
	if !validDate(in.Date) {
		return 0, ErrInvalidDate.With("date", in.Date)
	}
	if len(in.Numbers) == 0 {
		return 0, ErrPlanInvalidSelection.With("plan_id", in.PlanID)
	}
	var discountID int64
	err := inTx(ctx, conn, func(tx *sql.Tx) error {
		d, err := GetInstallmentPlan(ctx, tx, in.PlanID)
		if err != nil {
			return err
		}
		byNo := map[int]db.PlanTransaction{}
		for _, it := range installmentsOf(d.Items) {
			byNo[it.No] = it
		}
		var sum int64
		seen := map[int]bool{}
		for _, n := range in.Numbers {
			it, ok := byNo[n]
			if !ok || !it.Forecast || seen[n] {
				return ErrPlanInvalidSelection.With("plan_id", in.PlanID, "number", n)
			}
			seen[n] = true
			sum += -it.Amount
		}
		if in.Discount < 0 || in.Discount > sum {
			return ErrDiscountInvalid.With("discount", in.Discount, "anticipated", sum)
		}
		for _, n := range in.Numbers {
			if err := db.SetTransactionStatusAndDate(ctx, tx, byNo[n].TransactionID, StatusPosted, in.Date); err != nil {
				return err
			}
		}
		if in.Discount == 0 {
			return nil
		}
		w, err := planWriterOf(ctx, tx, d.Plan, installmentsOf(d.Items))
		if err != nil {
			return err
		}
		txIn := TransactionInput{
			Date: in.Date, Description: "Desconto Antecipação " + d.Plan.Description, PayeeID: w.payeeID, Status: StatusPosted,
			Splits: []SplitInput{
				{AccountID: d.Plan.AccountID, Amount: Amt(in.Discount)},
				{AccountID: w.expenseID, Amount: Amt(-in.Discount)},
			},
		}
		if err := validate(txIn); err != nil {
			return err
		}
		if discountID, err = postInTx(ctx, tx, txIn); err != nil {
			return err
		}
		if err := db.SetTransactionPlan(ctx, tx, discountID, d.Plan.ID, 0); err != nil {
			return err
		}
		if len(w.tagIDs) > 0 {
			splits, err := db.ListTransactionSplits(ctx, tx, discountID)
			if err != nil {
				return err
			}
			return db.ReplaceSplitTags(ctx, tx, splits[1].ID, w.tagIDs)
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return discountID, nil
}

// CancelRemainingInstallments deletes the forecast installments of a plan, keeps the realized ones
// and marks the plan ended. It returns how many were removed.
func CancelRemainingInstallments(ctx context.Context, conn TxBeginner, planID int64) (int, error) {
	removed := 0
	err := inTx(ctx, conn, func(tx *sql.Tx) error {
		d, err := GetInstallmentPlan(ctx, tx, planID)
		if err != nil {
			return err
		}
		for _, it := range installmentsOf(d.Items) {
			if !it.Forecast {
				continue
			}
			if _, err := db.DeleteTransaction(ctx, tx, it.TransactionID); err != nil {
				return err
			}
			removed++
		}
		d.Plan.Ended = true
		return db.UpdateInstallmentPlan(ctx, tx, d.Plan)
	})
	return removed, err
}

// ResizeInstallmentPlan changes the count and total of a plan by rewriting only its forecast
// installments: the realized ones stay, the remaining total (the new total minus what is posted)
// is split among the numbers that are not posted, up to the new count. A realized installment
// beyond the new count is refused (ErrPlanHasPosted).
func ResizeInstallmentPlan(ctx context.Context, conn TxBeginner, planID int64, count int, total int64) error {
	if count < MinInstallments || count > MaxInstallments {
		return ErrInstallmentCount.With("count", count, "min", MinInstallments, "max", MaxInstallments)
	}
	return inTx(ctx, conn, func(tx *sql.Tx) error {
		d, err := GetInstallmentPlan(ctx, tx, planID)
		if err != nil {
			return err
		}
		items := installmentsOf(d.Items)
		var posted int64
		postedNo := map[int]bool{}
		for _, it := range items {
			if it.Forecast {
				continue
			}
			if it.No > count {
				return ErrPlanHasPosted.With("number", it.No)
			}
			postedNo[it.No] = true
			posted += -it.Amount
		}
		var open []int
		for n := 1; n <= count; n++ {
			if !postedNo[n] {
				open = append(open, n)
			}
		}
		remaining := total - posted
		if len(open) == 0 && remaining != 0 || len(open) > 0 && remaining < int64(len(open)) || total > MaxAmount {
			return ErrInstallmentAmount.With("total", total)
		}
		w, err := planWriterOf(ctx, tx, d.Plan, items)
		if err != nil {
			return err
		}
		for _, it := range items {
			if it.Forecast {
				if _, err := db.DeleteTransaction(ctx, tx, it.TransactionID); err != nil {
					return err
				}
			}
		}
		cal, err := cards.LoadCalendar(ctx, tx, d.Plan.AccountID)
		if err != nil {
			return err
		}
		dates, err := cal.InstallmentDates(d.Plan.PurchaseDate, count)
		if err != nil {
			return err
		}
		d.Plan.Count, d.Plan.Total, d.Plan.Ended = count, total, false
		if err := db.UpdateInstallmentPlan(ctx, tx, d.Plan); err != nil {
			return err
		}
		w.plan = d.Plan
		if len(open) > 0 {
			for i, amount := range SplitTotal(remaining, len(open)) {
				if _, err := w.post(ctx, tx, open[i], dates[open[i]-1], amount, StatusForecast); err != nil {
					return err
				}
			}
		}
		return refreshInstallmentDescriptions(ctx, tx, planID)
	})
}

// EditInstallmentsInput changes forecast installments of a plan. Nil fields are left alone.
type EditInstallmentsInput struct {
	PlanID  int64
	Numbers []int
	// Amount is the new amount of each chosen installment, in centavos.
	Amount *int64
	// TagIDs replaces the tags of the chosen installments (an empty slice clears them).
	TagIDs *[]int64
	// Payee replaces the payee (an empty reference clears it).
	Payee *PayeeRef
	// UpdatePlanDefaults also makes the tags and payee the plan's own, for installments that are
	// regenerated later ("this and the following").
	UpdatePlanDefaults bool
}

// EditInstallments rewrites forecast installments. A realized one is refused (ErrPlanHasPosted).
func EditInstallments(ctx context.Context, conn TxBeginner, in EditInstallmentsInput) error {
	if in.Amount != nil && (*in.Amount <= 0 || *in.Amount > MaxAmount) {
		return ErrInstallmentAmount.With("amount", *in.Amount)
	}
	return inTx(ctx, conn, func(tx *sql.Tx) error {
		d, err := GetInstallmentPlan(ctx, tx, in.PlanID)
		if err != nil {
			return err
		}
		byNo := map[int]db.PlanTransaction{}
		for _, it := range installmentsOf(d.Items) {
			byNo[it.No] = it
		}
		var tagRows []int64
		if in.TagIDs != nil {
			if tagRows, err = entryTagIDs(ctx, tx, EntryExpense, *in.TagIDs); err != nil {
				return err
			}
		}
		var payeeID *int64
		if in.Payee != nil {
			if payeeID, err = resolvePayee(ctx, tx, *in.Payee); err != nil {
				return err
			}
		}
		for _, n := range in.Numbers {
			it, ok := byNo[n]
			if !ok {
				return ErrPlanInvalidSelection.With("plan_id", in.PlanID, "number", n)
			}
			if !it.Forecast {
				return ErrPlanHasPosted.With("number", n)
			}
			splits, err := db.ListTransactionSplits(ctx, tx, it.TransactionID)
			if err != nil {
				return err
			}
			if in.Amount != nil {
				for _, s := range splits {
					amt := *in.Amount
					if s.AccountID == d.Plan.AccountID {
						amt = -amt
					}
					if err := db.UpdateSplitAccountAmount(ctx, tx, s.ID, s.AccountID, amt, false); err != nil {
						return err
					}
				}
			}
			if in.TagIDs != nil {
				if err := db.ReplaceSplitTags(ctx, tx, splits[0].ID, tagRows); err != nil {
					return err
				}
			}
			if in.Payee != nil {
				if err := db.SetTransactionPayee(ctx, tx, it.TransactionID, payeeID); err != nil {
					return err
				}
			}
		}
		if in.UpdatePlanDefaults {
			if in.TagIDs != nil {
				if err := db.ReplaceInstallmentPlanTags(ctx, tx, d.Plan.ID, tagRows); err != nil {
					return err
				}
			}
			if in.Payee != nil {
				d.Plan.PayeeID = 0
				if payeeID != nil {
					d.Plan.PayeeID = *payeeID
				}
			}
		}
		if in.Amount != nil {
			// The plan total follows what the installments now add up to.
			fresh, err := db.ListPlanTransactions(ctx, tx, d.Plan.ID, d.Plan.AccountID)
			if err != nil {
				return err
			}
			var total int64
			for _, it := range installmentsOf(fresh) {
				total += -it.Amount
			}
			d.Plan.Total = total
		}
		return db.UpdateInstallmentPlan(ctx, tx, d.Plan)
	})
}

// refreshPlanDates moves the forecast installments of a card's plans to the dates its (new) cycle
// gives them. Called when the closing or due day changes; amounts stay as they are.
func refreshPlanDates(ctx context.Context, tx *sql.Tx, cardID int64) error {
	cal, err := cards.LoadCalendar(ctx, tx, cardID)
	if err != nil {
		if errors.Is(err, cards.ErrCycleMissing) {
			return nil
		}
		return err
	}
	ids, err := db.ListCardPlans(ctx, tx, cardID)
	if err != nil {
		return err
	}
	for _, id := range ids {
		d, err := GetInstallmentPlan(ctx, tx, id)
		if err != nil {
			return err
		}
		dates, err := cal.InstallmentDates(d.Plan.PurchaseDate, d.Plan.Count)
		if err != nil {
			return err
		}
		for _, it := range installmentsOf(d.Items) {
			if it.Forecast && it.No <= len(dates) && it.Date != dates[it.No-1] {
				if err := db.SetTransactionDate(ctx, tx, it.TransactionID, dates[it.No-1]); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// GroupInstallmentsInput groups card transactions that are installments of one purchase.
type GroupInstallmentsInput struct {
	TransactionIDs []int64
	// Count is how many installments the purchase has; 0 reads it from the markers of the
	// descriptions ("Parcela 2/6") or, without them, uses how many were selected.
	Count int
	// Total is the purchase total; 0 is the installment amount times the count.
	Total int64
	// CreateRemaining adds the missing installments as forecasts (needs the card's cycle).
	CreateRemaining bool
	// OnlyAfter makes CreateRemaining add only the installments after the last one given, each worth
	// the last one's amount (a purchase the user joined halfway: the earlier ones were never recorded).
	OnlyAfter bool
	Today     string
}

type groupItem struct {
	id      int64
	date    string
	desc    string
	amount  int64 // positive
	marker  installment.Marker
	hasMark bool
}

// GroupAsInstallments turns posted card purchases into the installments of a new plan: the ones
// whose descriptions carry a consistent marker keep their numbers, the others are numbered by date.
// It returns the plan id.
func GroupAsInstallments(ctx context.Context, conn TxBeginner, in GroupInstallmentsInput) (int64, error) {
	if len(in.TransactionIDs) < 2 {
		return 0, ErrPlanInvalidSelection.With("selected", len(in.TransactionIDs))
	}
	var planID int64
	err := inTx(ctx, conn, func(tx *sql.Tx) error {
		var err error
		planID, err = groupInTx(ctx, tx, in)
		return err
	})
	if err != nil {
		return 0, err
	}
	return planID, nil
}

// groupInTx is GroupAsInstallments inside a transaction that is already open.
func groupInTx(ctx context.Context, tx *sql.Tx, in GroupInstallmentsInput) (int64, error) {
	var planID int64
	err := func() error {
		var (
			cardID    int64
			expenseID int64
			items     []groupItem
			first     int64
		)
		seen := map[int64]bool{}
		for _, id := range in.TransactionIDs {
			if seen[id] {
				return ErrPlanInvalidSelection.With("transaction_id", id)
			}
			seen[id] = true
			t, err := db.GetTransaction(ctx, tx, id)
			if errors.Is(err, sql.ErrNoRows) {
				return ErrTransactionNotFound.With("transaction_id", id)
			}
			if err != nil {
				return err
			}
			planOf, _, err := db.TransactionPlan(ctx, tx, id)
			if err != nil {
				return err
			}
			if t.Status != StatusPosted || planOf != 0 {
				return ErrPlanInvalidSelection.With("transaction_id", id)
			}
			splits, err := db.ListTransactionSplits(ctx, tx, id)
			if err != nil {
				return err
			}
			var card, exp *db.SplitRecord
			for i := range splits {
				acc, err := db.GetAccount(ctx, tx, splits[i].AccountID)
				if err != nil {
					return err
				}
				switch {
				case acc.Subtype == string(KindCreditCard):
					card = &splits[i]
				case acc.Type == TypeExpense:
					exp = &splits[i]
				}
			}
			if len(splits) != 2 || card == nil || exp == nil || card.Amount == nil || *card.Amount >= 0 {
				return ErrPlanInvalidSelection.With("transaction_id", id)
			}
			if cardID != 0 && cardID != card.AccountID {
				return ErrPlanInvalidSelection.With("transaction_id", id)
			}
			cardID, expenseID = card.AccountID, exp.AccountID
			it := groupItem{id: id, date: t.Date, desc: t.Description, amount: -*card.Amount}
			it.marker, it.hasMark = installment.Parse(t.Description)
			items = append(items, it)
		}
		sort.SliceStable(items, func(i, j int) bool {
			if items[i].date != items[j].date {
				return items[i].date < items[j].date
			}
			return items[i].id < items[j].id
		})
		first = items[0].id

		// Numbers: the markers when every line has one with the same count and distinct numbers,
		// else 1..k by date.
		count := in.Count
		numbers := make([]int, len(items))
		marked := true
		for i, it := range items {
			if !it.hasMark || it.marker.Count != items[0].marker.Count {
				marked = false
				break
			}
			numbers[i] = it.marker.No
		}
		if marked {
			dup := map[int]bool{}
			for _, n := range numbers {
				if dup[n] {
					marked = false
				}
				dup[n] = true
			}
		}
		if marked {
			if count == 0 {
				count = items[0].marker.Count
			}
		} else {
			for i := range numbers {
				numbers[i] = i + 1
			}
			if count == 0 {
				count = len(items)
			}
		}
		if count < MinInstallments || count > MaxInstallments {
			return ErrInstallmentCount.With("count", count, "min", MinInstallments, "max", MaxInstallments)
		}
		for _, n := range numbers {
			if n > count {
				return ErrInstallmentCount.With("count", count, "min", MinInstallments, "max", MaxInstallments)
			}
		}
		var sum int64
		for _, it := range items {
			sum += it.amount
		}
		total := in.Total
		if total == 0 {
			total = items[len(items)-1].amount * int64(count)
			if total < sum {
				total = sum
			}
		}
		if total < sum || total > MaxAmount {
			return ErrInstallmentAmount.With("total", total)
		}

		// Base description, purchase date, tags and payee come from the first line.
		desc := items[0].desc
		if items[0].hasMark {
			desc = items[0].marker.Base
		}
		if desc == "" {
			desc = items[0].desc
		}
		purchase := items[0].date
		t0, _ := db.GetTransaction(ctx, tx, first)
		splits0, err := db.ListTransactionSplits(ctx, tx, first)
		if err != nil {
			return err
		}
		var tagIDs []int64
		for _, s := range splits0 {
			if s.AccountID == expenseID {
				if tagIDs, err = db.SplitTagIDs(ctx, tx, s.ID); err != nil {
					return err
				}
			}
		}
		plan := db.InstallmentPlan{AccountID: cardID, PurchaseDate: purchase, Count: count, Total: total, Description: desc}
		if t0.PayeeID != nil {
			plan.PayeeID = *t0.PayeeID
		}
		if plan.ID, err = db.InsertInstallmentPlan(ctx, tx, plan); err != nil {
			return err
		}
		if err := db.ReplaceInstallmentPlanTags(ctx, tx, plan.ID, tagIDs); err != nil {
			return err
		}
		have := map[int]bool{}
		for i, it := range items {
			if err := db.SetTransactionPlan(ctx, tx, it.id, plan.ID, numbers[i]); err != nil {
				return err
			}
			have[numbers[i]] = true
		}
		if in.CreateRemaining {
			var open []int
			last := 0
			for _, n := range numbers {
				if n > last {
					last = n
				}
			}
			for n := 1; n <= count; n++ {
				if !have[n] && (!in.OnlyAfter || n > last) {
					open = append(open, n)
				}
			}
			if len(open) > 0 {
				cal, err := cards.LoadCalendar(ctx, tx, cardID)
				if err != nil {
					return err
				}
				// The dates run from the first installment's own position in the plan.
				base := purchase
				if numbers[0] > 1 {
					base = cardsShiftMonths(purchase, -(numbers[0] - 1))
				}
				dates, err := cal.InstallmentDates(base, count)
				if err != nil {
					return err
				}
				remaining := total - sum
				if in.OnlyAfter {
					remaining = items[len(items)-1].amount * int64(len(open))
				}
				if remaining < int64(len(open)) {
					return ErrInstallmentAmount.With("total", total)
				}
				w := planWriter{plan: plan, expenseID: expenseID, tagIDs: tagIDs, description: desc}
				if plan.PayeeID != 0 {
					p := plan.PayeeID
					w.payeeID = &p
				}
				for i, amount := range SplitTotal(remaining, len(open)) {
					date := dates[open[i]-1]
					if _, err := w.post(ctx, tx, open[i], date, amount, StatusForecast); err != nil {
						return err
					}
				}
			}
		}
		planID = plan.ID
		return refreshInstallmentDescriptions(ctx, tx, planID)
	}()
	if err != nil {
		return 0, err
	}
	return planID, nil
}

// cardsShiftMonths moves a YYYY-MM-DD date by n months, clamping the day.
func cardsShiftMonths(date string, n int) string {
	month := cards.AddMonths(cards.MonthOf(date), n)
	day := 0
	fmt.Sscanf(date[8:], "%d", &day)
	return clampDay(month, day)
}

func clampDay(month string, day int) string {
	var y, m int
	fmt.Sscanf(month, "%d-%d", &y, &m)
	last := daysInMonth(y, m)
	if day > last {
		day = last
	}
	return fmt.Sprintf("%04d-%02d-%02d", y, m, day)
}

func daysInMonth(y, m int) int {
	switch m {
	case 4, 6, 9, 11:
		return 30
	case 2:
		if y%4 == 0 && (y%100 != 0 || y%400 == 0) {
			return 29
		}
		return 28
	}
	return 31
}

// DetachInstallment takes a transaction out of its plan without deleting it. The plan's count and
// total follow what is left (the installments are renumbered by date); a plan left with nothing is
// removed. It returns the plan id (0 when nothing was left).
func DetachInstallment(ctx context.Context, conn TxBeginner, transactionID int64) (int64, error) {
	var remainingPlan int64
	err := inTx(ctx, conn, func(tx *sql.Tx) error {
		planID, _, err := db.TransactionPlan(ctx, tx, transactionID)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrTransactionNotFound.With("transaction_id", transactionID)
		}
		if err != nil {
			return err
		}
		if planID == 0 {
			return ErrPlanInvalidSelection.With("transaction_id", transactionID)
		}
		if err := db.SetTransactionPlan(ctx, tx, transactionID, 0, 0); err != nil {
			return err
		}
		d, err := GetInstallmentPlan(ctx, tx, planID)
		if err != nil {
			return err
		}
		left := installmentsOf(d.Items)
		if len(left) == 0 {
			// Discounts of a plan without installments make no sense on their own.
			for _, it := range d.Items {
				if err := db.SetTransactionPlan(ctx, tx, it.TransactionID, 0, 0); err != nil {
					return err
				}
			}
			return db.DeleteInstallmentPlan(ctx, tx, planID)
		}
		var total int64
		for i, it := range left {
			total += -it.Amount
			if err := db.SetTransactionPlan(ctx, tx, it.TransactionID, planID, i+1); err != nil {
				return err
			}
		}
		d.Plan.Count, d.Plan.Total = len(left), total
		if d.Plan.Count < 1 || total <= 0 {
			return ErrInstallmentAmount.With("total", total)
		}
		remainingPlan = planID
		if err := db.UpdateInstallmentPlan(ctx, tx, d.Plan); err != nil {
			return err
		}
		return refreshInstallmentDescriptions(ctx, tx, planID)
	})
	return remainingPlan, err
}
