package importers

import (
	"context"
	"sort"
	"strings"
	"time"

	"financeplus/internal/db"
	"financeplus/internal/errs"
	"financeplus/internal/installment"
	"financeplus/internal/textfold"
)

// ErrForecastNotAMatch: the forecast the review chose for a line is not one the plan proposed for it.
var ErrForecastNotAMatch = errs.New("import_forecast_not_a_match")

// Matching defaults (M4-S7): a schedule's forecast matches a line within this many days of its date,
// and an estimated amount within this percentage; an installment forecast matches by its marker
// whatever the date, because an anticipated installment arrives months before its forecast date.
const (
	ForecastDateWindowDays = 7
	ForecastTolerancePct   = 10
)

// Confidence of a match to a forecast.
const (
	MatchHigh = "high"
	MatchLow  = "low"
)

// ForecastCandidate is a forecast transaction an imported line could replace.
type ForecastCandidate struct {
	TransactionID int64
	Date          string
	Description   string
	PayeeName     string
	// Amount is the raw amount on the account (debit positive); nil while it is not defined yet.
	Amount    *int64
	Estimated bool
	// ScheduleID is set for the occurrence of a scheduled transaction; PlanID, InstallmentNo and
	// InstallmentCount for an installment of a plan.
	ScheduleID       int64
	PlanID           int64
	InstallmentNo    int
	InstallmentCount int
}

// ForecastMatch is the forecast a new line seems to be: the best candidate, the others that fit as
// well, and how sure the match is. Nothing is merged without the user's choice.
type ForecastMatch struct {
	Best         ForecastCandidate
	Alternatives []ForecastCandidate
	// Confidence is "high" (payee, amount and date agree, or the installment marker and amount do) or
	// "low" (a payee that is not recognized, or an estimated amount).
	Confidence string
	// Anticipated is set when an installment arrives more than the date window away from its forecast
	// date: the bank billed it before it was due.
	Anticipated bool
}

func forecastGapDays(a, b string) int {
	ta, err1 := time.Parse("2006-01-02", a)
	tb, err2 := time.Parse("2006-01-02", b)
	if err1 != nil || err2 != nil {
		return 1 << 30
	}
	d := int(ta.Sub(tb).Hours() / 24)
	if d < 0 {
		d = -d
	}
	return d
}

func absInt64(n int64) int64 {
	if n < 0 {
		return -n
	}
	return n
}

// sameName compares merchant names the way statements truncate them: equal, or one starting with
// the other (from 4 letters on), ignoring case and accents.
func sameName(a, b string) bool {
	a, b = strings.TrimSpace(textfold.Fold(a)), strings.TrimSpace(textfold.Fold(b))
	if a == "" || b == "" {
		return false
	}
	if a == b {
		return true
	}
	short, long := a, b
	if len(short) > len(long) {
		short, long = long, short
	}
	return len(short) >= 4 && strings.HasPrefix(long, short)
}

type scored struct {
	c     db.ForecastCandidate
	score int
	gap   int
	high  bool
}

// evaluate says whether a candidate fits a line and how well.
func evaluate(l PlannedLine, c db.ForecastCandidate) (scored, bool) {
	sign := 1
	if l.Line.Amount < 0 {
		sign = -1
	}
	if c.ExpectedSign != sign {
		return scored{}, false
	}
	gap := forecastGapDays(l.Line.Date, c.Date)
	s := scored{c: c, gap: gap}
	if c.PlanID != 0 {
		m, ok := installment.Parse(l.Line.Description)
		if !ok || m.No != c.PlanNo || m.Count != c.PlanCount || c.Amount == nil || absInt64(*c.Amount) != absInt64(l.Line.Amount) {
			return scored{}, false
		}
		if !sameName(m.Base, c.PlanName) && !sameName(m.Base, c.PayeeName) {
			return scored{}, false
		}
		s.score, s.high = 5, true
		return s, true
	}
	if gap > ForecastDateWindowDays {
		return scored{}, false
	}
	amountOK := true
	switch {
	case c.Amount == nil:
		// A value not defined yet: any amount fits.
	case absInt64(*c.Amount) == absInt64(l.Line.Amount):
		s.score += 2
	case c.Estimated && absInt64(absInt64(*c.Amount)-absInt64(l.Line.Amount))*100 <= absInt64(*c.Amount)*ForecastTolerancePct:
		s.score++
	default:
		return scored{}, false
	}
	payeeOK := l.Payee.PayeeID != 0 && l.Payee.PayeeID == c.PayeeID
	if payeeOK {
		s.score += 2
	}
	if gap <= 2 {
		s.score++
	}
	s.high = payeeOK && amountOK
	return s, true
}

func toCandidate(c db.ForecastCandidate) ForecastCandidate {
	return ForecastCandidate{
		TransactionID: c.TransactionID, Date: c.Date, Description: c.Description, PayeeName: c.PayeeName, Amount: c.Amount,
		Estimated: c.Estimated, ScheduleID: c.ScheduleID, PlanID: c.PlanID, InstallmentNo: c.PlanNo, InstallmentCount: c.PlanCount,
	}
}

// matchForecasts proposes, for every new line, the forecast of the account it seems to be. A
// forecast is proposed as the best match of one line only (file order decides), though it may show
// as an alternative of others.
func matchForecasts(ctx context.Context, q db.Querier, accountID int64, lines []PlannedLine) error {
	cands, err := db.ListForecastCandidates(ctx, q, accountID)
	if err != nil || len(cands) == 0 {
		return err
	}
	claimed := map[int64]bool{}
	for i := range lines {
		l := &lines[i]
		// A line that looks like a manual entry (same amount, near date) is looked at too: the
		// installments of one purchase all have the same amount, so an installment already posted
		// makes the next ones look like duplicates.
		if l.Status != StatusNew && l.Status != StatusPossibleDuplicate {
			continue
		}
		var fits []scored
		for _, c := range cands {
			if s, ok := evaluate(*l, c); ok {
				fits = append(fits, s)
			}
		}
		sort.SliceStable(fits, func(a, b int) bool {
			if fits[a].score != fits[b].score {
				return fits[a].score > fits[b].score
			}
			if fits[a].gap != fits[b].gap {
				return fits[a].gap < fits[b].gap
			}
			return fits[a].c.TransactionID < fits[b].c.TransactionID
		})
		best := -1
		for k, f := range fits {
			if !claimed[f.c.TransactionID] {
				best = k
				break
			}
		}
		if best < 0 {
			continue
		}
		// Only a marker-backed installment match overrides the "possible duplicate" guess.
		if l.Status == StatusPossibleDuplicate && fits[best].c.PlanID == 0 {
			continue
		}
		claimed[fits[best].c.TransactionID] = true
		if l.Status == StatusPossibleDuplicate {
			l.Status, l.MatchTransactionID, l.Default = StatusNew, 0, ActionCreate
		}
		m := &ForecastMatch{Best: toCandidate(fits[best].c), Confidence: MatchLow}
		if fits[best].high {
			m.Confidence = MatchHigh
		}
		m.Anticipated = fits[best].c.PlanID != 0 && fits[best].gap > ForecastDateWindowDays
		for k, f := range fits {
			if k == best || claimed[f.c.TransactionID] || f.score != fits[best].score || len(m.Alternatives) >= 4 {
				continue
			}
			m.Alternatives = append(m.Alternatives, toCandidate(f.c))
		}
		if len(m.Alternatives) > 0 {
			m.Confidence = MatchLow // several equal candidates: the user chooses
		}
		l.Forecast = m
	}
	return nil
}

// WithForecasts sets which lines replace a forecast, by PlannedLine.Index: the value is the forecast
// transaction. The forecast must be the best match of the line or one of its alternatives
// (ErrForecastNotAMatch otherwise) and no forecast may serve two lines. Lines that are not created
// ignore their entry.
func WithForecasts(c map[int]int64) CommitOption {
	return func(o *commitOptions) { o.forecasts = c }
}

// overdueForecasts lists the forecasts of the account dated before the statement's end by more than
// the matching window that no line of the file is proposed to replace.
func overdueForecasts(ctx context.Context, q db.Querier, accountID int64, lines []PlannedLine, periodEnd string) ([]ForecastCandidate, error) {
	cands, err := db.ListForecastCandidates(ctx, q, accountID)
	if err != nil || len(cands) == 0 {
		return nil, err
	}
	proposed := map[int64]bool{}
	for _, l := range lines {
		if l.Forecast != nil {
			proposed[l.Forecast.Best.TransactionID] = true
			for _, a := range l.Forecast.Alternatives {
				proposed[a.TransactionID] = true
			}
		}
	}
	limit := shiftDate(periodEnd, -ForecastDateWindowDays)
	var out []ForecastCandidate
	for _, c := range cands {
		if c.Date < limit && !proposed[c.TransactionID] {
			out = append(out, toCandidate(c))
		}
	}
	return out, nil
}
