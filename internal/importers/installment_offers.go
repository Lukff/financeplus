package importers

import (
	"context"
	"regexp"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/db"
	"financeplus/internal/errs"
	"financeplus/internal/installment"
	"financeplus/internal/textfold"
)

// Refusals of the installment decisions of a review (M4-S7).
var (
	// ErrPlanNotOffered: "criar parcelamento" was chosen for a line that does not offer it.
	ErrPlanNotOffered = errs.New("import_plan_not_offered")
	// ErrDiscountNotAMatch: the plan chosen for a discount is not one of the plans proposed for the line.
	ErrDiscountNotAMatch = errs.New("import_discount_not_a_match")
)

// InstallmentOffer is made for a card purchase line whose text carries an installment marker
// ("Parcela 3/10") and that matches no forecast: the review may create the plan from it, the current
// installment posted and the remaining ones forecast.
type InstallmentOffer struct {
	No    int
	Count int
	// Base is the description without the marker, the plan's name.
	Base string
}

// DiscountPlan is an installment plan an imported discount could belong to.
type DiscountPlan struct {
	PlanID      int64
	Description string
	PayeeName   string
	Count       int
}

// DiscountMatch is made for a credit line that reads "Desconto Antecipação <loja>": the plans of the
// card it could be the discount of. With several, the review lists them and the user chooses; without
// any the line stays an ordinary credit and gets no DiscountMatch.
type DiscountMatch struct {
	Plans []DiscountPlan
}

// "desconto antecipacao" (folded) with the merchant after it, which statements may cut short.
var discountText = regexp.MustCompile(`^desconto\s+antecipacao\s*[-:]?\s*(.*)$`)

// discountMerchant returns the merchant of a "Desconto Antecipação <loja>" line.
func discountMerchant(description string) (string, bool) {
	m := discountText.FindStringSubmatch(textfold.Fold(description))
	if m == nil {
		return "", false
	}
	return m[1], true
}

// WithNewPlans sets which lines that are created also start an installment plan from their marker, by
// PlannedLine.Index (ErrPlanNotOffered for a line that does not offer it). The plan's name, payee and
// tags are the line's.
func WithNewPlans(lines map[int]bool) CommitOption {
	return func(o *commitOptions) { o.newPlans = lines }
}

// WithDiscounts sets which lines are the discount of an installment plan, by PlannedLine.Index: the
// value is the plan, one of those proposed for the line (ErrDiscountNotAMatch otherwise). The
// discount is posted against the plan's Expenses account with its tags and payee. Lines that are not
// created ignore their entry.
func WithDiscounts(c map[int]int64) CommitOption {
	return func(o *commitOptions) { o.discounts = c }
}

// offerInstallments adds, to the new lines of a credit card, the offer to create a plan from the
// installment marker (when no forecast is the line) and the plans a discount line could belong to.
func offerInstallments(ctx context.Context, q db.Querier, accountID int64, lines []PlannedLine) error {
	acc, err := db.GetAccount(ctx, q, accountID)
	if err != nil {
		return err
	}
	if acc.Subtype != string(bookkeeping.KindCreditCard) {
		return nil
	}
	var plans []db.InstallmentPlan
	var items map[int64][]db.PlanTransaction
	for i := range lines {
		l := &lines[i]
		if l.Status != StatusNew {
			continue
		}
		if l.Line.Amount < 0 && l.Forecast == nil {
			if m, ok := installment.Parse(l.Line.Description); ok {
				l.PlanOffer = &InstallmentOffer{No: m.No, Count: m.Count, Base: m.Base}
			}
			continue
		}
		merchant, ok := discountMerchant(l.Line.Description)
		if !ok || l.Line.Amount <= 0 {
			continue
		}
		if plans == nil {
			ids, err := db.ListCardPlans(ctx, q, accountID)
			if err != nil {
				return err
			}
			items = map[int64][]db.PlanTransaction{}
			for _, id := range ids {
				p, err := db.GetInstallmentPlan(ctx, q, id)
				if err != nil {
					return err
				}
				if items[id], err = db.ListPlanTransactions(ctx, q, id, accountID); err != nil {
					return err
				}
				plans = append(plans, p)
			}
			if plans == nil {
				plans = []db.InstallmentPlan{}
			}
		}
		var m DiscountMatch
		for _, p := range plans {
			if !sameName(merchant, p.Description) || !anticipatedOn(p.ID, l.Line.Date, items[p.ID], lines) {
				continue
			}
			dp := DiscountPlan{PlanID: p.ID, Description: p.Description, Count: p.Count}
			if p.PayeeID != 0 {
				if payee, err := db.GetPayee(ctx, q, p.PayeeID); err == nil {
					dp.PayeeName = payee.Name
				}
			}
			m.Plans = append(m.Plans, dp)
		}
		if len(m.Plans) > 0 {
			l.Discount = &m
		}
	}
	return nil
}

// anticipatedOn says whether installments of the plan were billed on the day: already in the ledger,
// or on lines of this file that seem to be them.
func anticipatedOn(planID int64, date string, items []db.PlanTransaction, lines []PlannedLine) bool {
	for _, it := range items {
		if it.No > 0 && !it.Forecast && it.Date == date {
			return true
		}
	}
	for _, l := range lines {
		if l.Line.Date != date || l.Forecast == nil {
			continue
		}
		if l.Forecast.Best.PlanID == planID {
			return true
		}
		for _, a := range l.Forecast.Alternatives {
			if a.PlanID == planID {
				return true
			}
		}
	}
	return false
}

func proposesPlan(m *DiscountMatch, planID int64) bool {
	if m == nil {
		return false
	}
	for _, p := range m.Plans {
		if p.PlanID == planID {
			return true
		}
	}
	return false
}
