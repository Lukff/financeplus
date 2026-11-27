package reports

import (
	"context"
	"errors"
	"sort"

	"financeplus/internal/cards"
	"financeplus/internal/currency"
	"financeplus/internal/dates"
	"financeplus/internal/db"
	"financeplus/internal/errs"
)

// ErrHorizonInvalid: the horizon is not 3, 6 or 12 months. Params: months.
var ErrHorizonInvalid = errs.New("report_horizon_invalid")

const (
	EventForecast  = "forecast"
	EventStatement = "statement"
)

const (
	PendingNoAmount = "no_amount"
	// PendingOverdue is a forecast dated before today that never matched a real entry.
	PendingOverdue = "overdue"
	// PendingStatementOverdue is a statement whose due date has passed with part of it unpaid by
	// any linked payment (it may have been paid without being linked).
	PendingStatementOverdue = "statement_overdue"
)

const (
	PayerLastPayment = "last_payment"
	PayerChosen      = "chosen"
)

const (
	// scheduledPaymentGraceDays is how many days after a statement's due date a scheduled transfer
	// into the card still counts as that statement's payment.
	scheduledPaymentGraceDays = 7
	// overdueStatementDays is how far back an unpaid statement past its due date is still listed.
	overdueStatementDays = cards.PaymentWindowDays
)

// CashAccount is an asset account the cash flow can include. Balance is today's posted balance.
type CashAccount struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Currency    string `json:"currency"`
	Group       string `json:"group"`
	Balance     int64  `json:"balance"`
	Selected    bool   `json:"selected"`
	MissingRate bool   `json:"missingRate,omitempty"`
}

// CashFlowPoint is the projected balance of the selected accounts at the end of a day. The first
// point (Kind "start") is today's posted balance before any projected event; "event" points follow
// each day with events; the last (Kind "end") is the horizon's last day.
type CashFlowPoint struct {
	Date    string `json:"date"`
	Balance int64  `json:"balance"`
	Kind    string `json:"kind"`
}

// CashFlowEvent is one dated movement of the projection. Amount is signed from the point of view
// of the selected accounts (negative leaves them); Balance is the running balance after it.
type CashFlowEvent struct {
	Date        string `json:"date"`
	Kind        string `json:"kind"`
	Description string `json:"description"`
	AccountID   int64  `json:"accountId"`
	AccountName string `json:"accountName"`
	Amount      int64  `json:"amount"`
	Estimated   bool   `json:"estimated"`
	Balance     int64  `json:"balance"`
	// TransactionID, ScheduleID and InstallmentPlanID link a forecast to where it can be fixed.
	TransactionID     int64 `json:"transactionId"`
	ScheduleID        int64 `json:"scheduleId"`
	InstallmentPlanID int64 `json:"installmentPlanId"`
	// CardAccountID and Month identify the statement of an EventStatement.
	CardAccountID int64  `json:"cardAccountId"`
	Month         string `json:"month"`
	// PaysCardID is the card a forecast transfer pays (it replaced that statement's estimate).
	PaysCardID int64 `json:"paysCardId"`
}

// CashFlowLowest is the lowest projected balance and its first day.
type CashFlowLowest struct {
	Date    string `json:"date"`
	Balance int64  `json:"balance"`
}

// CashFlowPending is something the projection does not count but the user should look at.
type CashFlowPending struct {
	Kind              string `json:"kind"`
	Date              string `json:"date"`
	Description       string `json:"description"`
	AccountID         int64  `json:"accountId"`
	AccountName       string `json:"accountName"`
	TransactionID     int64  `json:"transactionId"`
	ScheduleID        int64  `json:"scheduleId"`
	InstallmentPlanID int64  `json:"installmentPlanId"`
	// CardAccountID and Month identify the statement of a PendingStatementOverdue; Amount is what
	// is still unpaid of it (nil for the forecasts, which have none).
	CardAccountID int64  `json:"cardAccountId"`
	Month         string `json:"month"`
	Amount        *int64 `json:"amount"`
}

// CashFlowCard is a credit card whose statements the projection considered.
type CashFlowCard struct {
	AccountID int64  `json:"accountId"`
	Name      string `json:"name"`
	// PayerAccountID is the account the statements leave from (0 when unknown); PayerSource says
	// where it came from ("last_payment", "chosen" or "").
	PayerAccountID   int64  `json:"payerAccountId"`
	PayerAccountName string `json:"payerAccountName"`
	PayerSource      string `json:"payerSource"`
	// PayerSelected is false when the payer is not among the selected accounts, so its statements
	// are not cash of this selection.
	PayerSelected bool `json:"payerSelected"`
	// NeedsPayerAccount: the card has a statement to pay, no payment ever linked to an account and
	// no account chosen, so its statements are left out until the caller passes one.
	NeedsPayerAccount bool `json:"needsPayerAccount"`
	// CycleMissing: the card has no closing or due day, so it has no statements to project.
	CycleMissing bool `json:"cycleMissing"`
}

// CashFlowStatement is one statement with something left to pay inside the horizon.
type CashFlowStatement struct {
	CardAccountID int64  `json:"cardAccountId"`
	CardName      string `json:"cardName"`
	Month         string `json:"month"`
	Due           string `json:"due"`
	// Expected is the posted charges plus the forecast ones of the cycle; Paid the linked payments;
	// ToPay is Expected minus Paid.
	Expected  int64 `json:"expected"`
	Paid      int64 `json:"paid"`
	ToPay     int64 `json:"toPay"`
	Estimated bool  `json:"estimated"`
	// ReplacedByScheduled: a scheduled transfer into the card near the due date stands for the
	// statement, so the estimate is not counted.
	ReplacedByScheduled bool `json:"replacedByScheduled"`
	Counted             bool `json:"counted"`
}

// CashFlowResult is the projected cash flow of the selected accounts. It is a projection: nothing
// in it is real until it happens.
type CashFlowResult struct {
	Today         string `json:"today"`
	End           string `json:"end"`
	HorizonMonths int    `json:"horizonMonths"`
	// Accounts are the cash accounts to choose from; Selected marks the ones in this projection.
	Accounts     []CashAccount   `json:"accounts"`
	StartBalance int64           `json:"startBalance"`
	Points       []CashFlowPoint `json:"points"`
	Events       []CashFlowEvent `json:"events"`
	Lowest       CashFlowLowest  `json:"lowest"`
	// FirstNegativeDate is the first day the balance is below zero, "" when it never is.
	FirstNegativeDate     string              `json:"firstNegativeDate"`
	Pending               []CashFlowPending   `json:"pending"`
	Cards                 []CashFlowCard      `json:"cards"`
	Statements            []CashFlowStatement `json:"statements"`
	MissingRateCurrencies []string            `json:"missingRateCurrencies,omitempty"`
}

type CashFlowOptions struct {
	// Payers maps a card id to the asset account its statements are paid from, for cards that
	// never had a payment (see CashFlowCard.NeedsPayerAccount). It wins over the last payment.
	Payers map[int64]int64
}

// CashFlow projects the balance of the cash accounts over the next horizonMonths (3, 6 or 12).
//
//   - Cash accounts are the asset accounts that are not placeholders (a credit card is a
//     liability, so never one); by default every one that is open and visible or holds a balance,
//     like the Home summary. f.AccountIDs narrow it to those accounts and their descendants; the
//     range and tag fields of the filter are ignored.
//   - The starting balance is the posted balance of those accounts, forecast entries never in it
//     (the same figure as bookkeeping.Home). Events are dated from today to today plus the
//     horizon, inclusive.
//   - Forecast entries with an amount that touch a selected account are events (a flagged
//     estimate when the amount is estimated). A forecast between two selected accounts nets to
//     zero and is no event.
//   - Each card statement with something left to pay and a due date inside the horizon is one
//     outflow at the due date: posted charges plus forecast ones of the cycle, minus the linked
//     payments, out of the account of the card's last payment (or opts.Payers). A card with no
//     payer is reported with NeedsPayerAccount and left out. A known-amount forecast transfer into
//     the card between the statement's closing date and a week past its due date replaces the
//     estimate (the transfer itself is the event).
//   - Not counted but listed in Pending: forecasts without an amount, forecasts dated before today
//     that never matched, and statements past their due date with an unpaid remainder.
//
// Read-only. today is the machine's local date.
func CashFlow(ctx context.Context, q db.Querier, f Filter, horizonMonths int, today string, opts CashFlowOptions) (CashFlowResult, error) {
	if !dates.Valid(today) {
		return CashFlowResult{}, ErrTodayInvalid.With("date", today)
	}
	if horizonMonths != 3 && horizonMonths != 6 && horizonMonths != 12 {
		return CashFlowResult{}, ErrHorizonInvalid.With("months", horizonMonths)
	}
	chosen := dedupe(f.AccountIDs)
	wanted := append([]int64(nil), chosen...)
	for _, id := range opts.Payers {
		wanted = append(wanted, id)
	}
	types, err := db.AccountTypes(ctx, q, wanted)
	if err != nil {
		return CashFlowResult{}, err
	}
	for _, id := range wanted {
		if types[id] != "asset" {
			return CashFlowResult{}, ErrUnknownAccount.With("account_id", id)
		}
	}

	accs, err := db.ListCashAccounts(ctx, q)
	if err != nil {
		return CashFlowResult{}, err
	}
	byID := make(map[int64]db.CashAccountRow, len(accs))
	children := map[int64][]int64{}
	for _, a := range accs {
		byID[a.ID] = a
		children[a.ParentID] = append(children[a.ParentID], a.ID)
	}
	selected := map[int64]bool{}
	if len(chosen) == 0 {
		for _, a := range accs {
			if !a.Placeholder && ((!a.Hidden && !a.Closed) || a.Raw != 0) {
				selected[a.ID] = true
			}
		}
	} else {
		var walk func(id int64)
		walk = func(id int64) {
			if a, ok := byID[id]; ok && !a.Placeholder {
				selected[id] = true
			}
			for _, c := range children[id] {
				walk(c)
			}
		}
		for _, id := range chosen {
			walk(id)
		}
	}

	mainCur, err := db.LedgerCurrency(ctx, q)
	if err != nil {
		return CashFlowResult{}, err
	}
	rates := newCFPaymentsRateCache(ctx, q, mainCur, today)
	missingSet := map[string]bool{}

	res := CashFlowResult{Today: today, HorizonMonths: horizonMonths, End: dates.AddMonthsClamped(today, horizonMonths),
		Accounts: []CashAccount{}, Points: []CashFlowPoint{}, Events: []CashFlowEvent{},
		Pending: []CashFlowPending{}, Cards: []CashFlowCard{}, Statements: []CashFlowStatement{}}
	for _, a := range accs {
		if a.Placeholder || !(selected[a.ID] || (!a.Hidden && !a.Closed) || a.Raw != 0) {
			continue
		}
		ca := CashAccount{ID: a.ID, Name: a.Name, Currency: a.Currency, Group: a.Group, Balance: a.Raw, Selected: selected[a.ID]}
		mainVal, counted, err := rates.convert(a.Raw, a.Currency)
		if err != nil {
			return CashFlowResult{}, err
		}
		if !counted && a.Raw != 0 {
			ca.MissingRate = true
			if selected[a.ID] {
				missingSet[a.Currency] = true
			}
		}
		res.Accounts = append(res.Accounts, ca)
		if selected[a.ID] && counted {
			res.StartBalance += mainVal
		}
	}

	cardRows, err := db.ListCreditCards(ctx, q)
	if err != nil {
		return CashFlowResult{}, err
	}
	cardName := make(map[int64]string, len(cardRows))
	asked := make([]int64, 0, len(selected)+len(cardRows))
	for id := range selected {
		asked = append(asked, id)
	}
	sort.Slice(asked, func(i, j int) bool { return asked[i] < asked[j] })
	for _, c := range cardRows {
		cardName[c.ID] = c.Name
		asked = append(asked, c.ID)
	}
	accountName := func(id int64) string {
		if a, ok := byID[id]; ok {
			return a.Name
		}
		return cardName[id]
	}

	var events []CashFlowEvent
	var pending []CashFlowPending

	splits, err := db.ListForecastSplits(ctx, q, asked, res.End)
	if err != nil {
		return CashFlowResult{}, err
	}
	for i := 0; i < len(splits); {
		j := i
		for j < len(splits) && splits[j].TransactionID == splits[i].TransactionID {
			j++
		}
		group := splits[i:j]
		i = j
		ev, pend, err := forecastGroupItem(group, today, selected, rates, missingSet, accountName)
		if err != nil {
			return CashFlowResult{}, err
		}
		if pend != nil {
			pending = append(pending, *pend)
		} else if ev != nil {
			events = append(events, *ev)
		}
	}

	graceEnd, _ := cards.AddDays(res.End, scheduledPaymentGraceDays)
	payments, err := db.ListForecastCardPayments(ctx, q, today, graceEnd)
	if err != nil {
		return CashFlowResult{}, err
	}
	payers, err := db.CardLastPayers(ctx, q)
	if err != nil {
		return CashFlowResult{}, err
	}
	overdueFrom, _ := cards.AddDays(today, -overdueStatementDays)
	for _, card := range cardRows {
		info := CashFlowCard{AccountID: card.ID, Name: card.Name}
		if p, ok := opts.Payers[card.ID]; ok {
			info.PayerAccountID, info.PayerSource = p, PayerChosen
		} else if p, ok := payers[card.ID]; ok {
			info.PayerAccountID, info.PayerSource = p, PayerLastPayment
		}
		if info.PayerAccountID != 0 {
			info.PayerAccountName = accountName(info.PayerAccountID)
			info.PayerSelected = selected[info.PayerAccountID]
		}
		openMonth, err := cards.StatementMonthOf(ctx, q, card.ID, today)
		if errors.Is(err, cards.ErrCycleMissing) {
			info.CycleMissing = true
			res.Cards = append(res.Cards, info)
			continue
		}
		if err != nil {
			return CashFlowResult{}, err
		}
		sts, err := cards.StatementsFromTo(ctx, q, card.ID, cards.AddMonths(openMonth, -2), cards.MonthOf(res.End), today)
		if err != nil {
			return CashFlowResult{}, err
		}
		for _, st := range sts {
			toPay := st.Total + st.Forecast - st.Paid
			if toPay <= 0 {
				continue
			}
			if st.Due < today {
				if st.Due >= overdueFrom {
					amount := toPay
					pending = append(pending, CashFlowPending{Kind: PendingStatementOverdue, Date: st.Due,
						AccountID: card.ID, AccountName: card.Name, CardAccountID: card.ID, Month: st.Month, Amount: &amount})
				}
				continue
			}
			if st.Due > res.End {
				continue
			}
			windowStart, _ := cards.AddDays(st.End, 1)
			windowEnd, _ := cards.AddDays(st.Due, scheduledPaymentGraceDays)
			replaced := false
			for _, p := range payments {
				if p.CardID == card.ID && p.Amount != nil && *p.Amount > 0 && p.Date >= windowStart && p.Date <= windowEnd {
					replaced = true
					break
				}
			}
			stmt := CashFlowStatement{CardAccountID: card.ID, CardName: card.Name, Month: st.Month, Due: st.Due,
				Expected: st.Total + st.Forecast, Paid: st.Paid, ToPay: toPay,
				Estimated: st.State == cards.StateOpen || st.Forecast != 0, ReplacedByScheduled: replaced}
			switch {
			case replaced:
			case info.PayerAccountID == 0:
				info.NeedsPayerAccount = true
			case info.PayerSelected:
				stmt.Counted = true
				events = append(events, CashFlowEvent{Date: st.Due, Kind: EventStatement, Description: card.Name,
					AccountID: info.PayerAccountID, AccountName: info.PayerAccountName, Amount: -toPay,
					Estimated: stmt.Estimated, CardAccountID: card.ID, Month: st.Month})
			}
			res.Statements = append(res.Statements, stmt)
		}
		res.Cards = append(res.Cards, info)
	}
	// A forecast transfer that stands for a statement says so.
	for i, e := range events {
		if e.Kind != EventForecast {
			continue
		}
		for _, p := range payments {
			if p.TransactionID == e.TransactionID {
				events[i].PaysCardID = p.CardID
				break
			}
		}
	}

	sort.SliceStable(events, func(i, j int) bool {
		a, b := events[i], events[j]
		if a.Date != b.Date {
			return a.Date < b.Date
		}
		if a.Kind != b.Kind {
			return a.Kind < b.Kind // forecast before statement
		}
		return a.TransactionID < b.TransactionID
	})
	sort.SliceStable(pending, func(i, j int) bool {
		if pending[i].Date != pending[j].Date {
			return pending[i].Date < pending[j].Date
		}
		return pending[i].TransactionID < pending[j].TransactionID
	})
	res.Pending = append(res.Pending, pending...)

	bal := res.StartBalance
	res.Points = append(res.Points, CashFlowPoint{Date: today, Balance: bal, Kind: "start"})
	res.Lowest = CashFlowLowest{Date: today, Balance: bal}
	if bal < 0 {
		res.FirstNegativeDate = today
	}
	for i := 0; i < len(events); {
		j := i
		for j < len(events) && events[j].Date == events[i].Date {
			bal += events[j].Amount
			events[j].Balance = bal
			j++
		}
		res.Points = append(res.Points, CashFlowPoint{Date: events[i].Date, Balance: bal, Kind: "event"})
		if bal < res.Lowest.Balance {
			res.Lowest = CashFlowLowest{Date: events[i].Date, Balance: bal}
		}
		if bal < 0 && res.FirstNegativeDate == "" {
			res.FirstNegativeDate = events[i].Date
		}
		i = j
	}
	if last := res.Points[len(res.Points)-1]; last.Date != res.End {
		res.Points = append(res.Points, CashFlowPoint{Date: res.End, Balance: bal, Kind: "end"})
	}
	res.Events = append(res.Events, events...)
	for cur := range missingSet {
		res.MissingRateCurrencies = append(res.MissingRateCurrencies, cur)
	}
	sort.Strings(res.MissingRateCurrencies)
	return res, nil
}

func forecastPending(kind string, s db.ForecastSplitRow, account int64, name string) CashFlowPending {
	return CashFlowPending{Kind: kind, Date: s.Date, Description: s.Description, AccountID: account, AccountName: name,
		TransactionID: s.TransactionID, ScheduleID: s.ScheduleID, InstallmentPlanID: s.InstallmentPlanID}
}

func forecastGroupItem(
	group []db.ForecastSplitRow,
	today string,
	selected map[int64]bool,
	rates *cfRateCache,
	missingSet map[string]bool,
	accountName func(int64) string,
) (*CashFlowEvent, *CashFlowPending, error) {
	head := group[0]
	var (
		net         int64
		hasSelected bool
		hasNull     bool
		estimated   bool
		acc         int64
		accAbs      int64 = -1
	)
	for _, s := range group {
		if selected[s.AccountID] {
			hasSelected = true
			if s.Amount != nil {
				val := *s.Amount
				if s.Currency != rates.mainCur && s.Quantity != nil {
					conv, ok, err := rates.convert(*s.Quantity, s.Currency)
					if err != nil {
						return nil, nil, err
					}
					if !ok {
						missingSet[s.Currency] = true
						continue
					}
					val = conv
				}
				net += val
				estimated = estimated || s.Estimated
				if abs := absInt(val); abs > accAbs {
					acc, accAbs = s.AccountID, abs
				}
			}
		}
		if s.Amount == nil {
			hasNull = true
			if acc == 0 {
				acc = s.AccountID
			}
		}
	}
	if acc == 0 {
		acc = head.AccountID
	}
	switch {
	case head.Date < today:
		p := forecastPending(PendingOverdue, head, acc, accountName(acc))
		return nil, &p, nil
	case hasNull:
		p := forecastPending(PendingNoAmount, head, acc, accountName(acc))
		return nil, &p, nil
	case hasSelected && net != 0:
		return &CashFlowEvent{Date: head.Date, Kind: EventForecast, Description: head.Description,
			AccountID: acc, AccountName: accountName(acc), Amount: net, Estimated: estimated,
			TransactionID: head.TransactionID, ScheduleID: head.ScheduleID, InstallmentPlanID: head.InstallmentPlanID}, nil, nil
	}
	return nil, nil, nil
}

func absInt(n int64) int64 {
	if n < 0 {
		return -n
	}
	return n
}

type cfRateCache struct {
	ctx     context.Context
	q       db.Querier
	mainCur string
	date    string
	cache   map[string]*currency.Ratio
}

func newCFPaymentsRateCache(ctx context.Context, q db.Querier, mainCur, date string) *cfRateCache {
	return &cfRateCache{ctx: ctx, q: q, mainCur: mainCur, date: date, cache: map[string]*currency.Ratio{}}
}

func (c *cfRateCache) convert(amount int64, cur string) (int64, bool, error) {
	if cur == c.mainCur {
		return amount, true, nil
	}
	ratio, seen := c.cache[cur]
	if !seen {
		pr, ok, err := db.LatestRateOnOrBefore(c.ctx, c.q, c.mainCur, cur, c.date)
		if err != nil {
			return 0, false, err
		}
		if ok {
			ratio = &currency.Ratio{Num: pr.Num, Den: pr.Den}
		}
		c.cache[cur] = ratio
	}
	if ratio == nil {
		return 0, false, nil
	}
	conv, err := currency.Convert(amount, *ratio)
	return conv, true, err
}
