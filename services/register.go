package services

import (
	"context"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/db"
	"financeplus/internal/ledgers"
)

type RegisterService struct {
	session *ledgers.Session
}

func NewRegisterService(session *ledgers.Session) *RegisterService {
	return &RegisterService{session: session}
}

// RegisterQuery selects a page of the register. Empty strings and nil pointers do not filter.
type RegisterQuery struct {
	AccountID int64 `json:"accountId"`
	// DateFrom and DateTo are YYYY-MM-DD, inclusive.
	DateFrom string `json:"dateFrom"`
	DateTo   string `json:"dateTo"`
	// Text matches description or notes, ignoring case and accents.
	Text string `json:"text"`
	// AmountMin and AmountMax are centavos on the absolute amount; null means no bound.
	AmountMin *int64 `json:"amountMin"`
	AmountMax *int64 `json:"amountMax"`
	// TagID keeps transactions tagged with this tag or any descendant; null/0 means no filter.
	TagID *int64 `json:"tagId"`
	// PayeeID keeps transactions of this payee; null/0 means no filter.
	PayeeID *int64 `json:"payeeId"`
	// Untagged keeps only transactions with an Income/Expenses split that has no tags.
	Untagged bool `json:"untagged"`
	// Reconcile keeps entries in this state: "none", "cleared" or "reconciled"; empty is all.
	Reconcile string `json:"reconcile"`
	// ImportBatchID keeps transactions this import batch created or linked as a transfer; null/0
	// means no filter.
	ImportBatchID *int64 `json:"importBatchId"`
	// InstallmentPlanID keeps the transactions of one installment plan; null/0 means no filter.
	InstallmentPlanID *int64 `json:"installmentPlanId"`
	// ScheduleID keeps the transactions of one schedule; null/0 means no filter.
	ScheduleID *int64 `json:"scheduleId"`
	// Limit is 1..500; Offset is the number of rows to skip from the newest.
	Limit  int `json:"limit"`
	Offset int `json:"offset"`
}

func (q RegisterQuery) filter() db.RegisterFilter {
	f := db.RegisterFilter{Text: q.Text, AmountMin: q.AmountMin, AmountMax: q.AmountMax,
		Untagged: q.Untagged, Reconcile: q.Reconcile}
	if q.TagID != nil && *q.TagID != 0 {
		f.TagID = q.TagID
	}
	if q.DateFrom != "" {
		f.DateFrom = &q.DateFrom
	}
	if q.DateTo != "" {
		f.DateTo = &q.DateTo
	}
	if q.PayeeID != nil && *q.PayeeID != 0 {
		f.PayeeID = q.PayeeID
	}
	if q.ImportBatchID != nil && *q.ImportBatchID != 0 {
		f.ImportBatchID = q.ImportBatchID
	}
	if q.InstallmentPlanID != nil && *q.InstallmentPlanID != 0 {
		f.InstallmentPlanID = q.InstallmentPlanID
	}
	if q.ScheduleID != nil && *q.ScheduleID != 0 {
		f.ScheduleID = q.ScheduleID
	}
	return f
}

type RegisterSelection struct {
	// TransactionIDs are in register order (newest first).
	TransactionIDs []int64 `json:"transactionIds"`
	Count          int     `json:"count"`
	// Total is the sum of the lines' Amount column (natural sign for the account).
	Total int64 `json:"total"`
}

// SelectAll returns the ids and the total of every transaction matching the query's filters;
// Limit and Offset are ignored.
func (s *RegisterService) SelectAll(q RegisterQuery) (RegisterSelection, error) {
	conn, err := s.session.DB()
	if err != nil {
		return RegisterSelection{}, err
	}
	sel, err := bookkeeping.SelectRegister(context.Background(), conn, q.AccountID, q.filter())
	if err != nil {
		return RegisterSelection{}, err
	}
	return RegisterSelection{TransactionIDs: sel.TransactionIDs, Count: len(sel.TransactionIDs), Total: sel.Total}, nil
}

// RegisterEntry is one register line. Amount and Balance are in natural terms for the account
// (money in is positive for an asset, debt owed is positive for a liability); the raw
// debit-positive values are also given.
type RegisterEntry struct {
	TransactionID int64  `json:"transactionId"`
	Date          string `json:"date"`
	// Time is HH:MM or empty.
	Time        string `json:"time"`
	Description string `json:"description"`
	Notes       string `json:"notes"`
	// CounterpartID is the other account, 0 when Multiple. CounterpartName is its display path.
	CounterpartID   int64  `json:"counterpartId"`
	CounterpartName string `json:"counterpartName"`
	// Multiple is true when the transaction touches more than one other account.
	Multiple bool `json:"multiple"`
	// Payee is null when the transaction has none.
	Payee *Payee `json:"payee"`
	// SplitCount is the number of splits; only 2 can be edited with the simple form.
	SplitCount int   `json:"splitCount"`
	Amount     int64 `json:"amount"`
	Balance    int64 `json:"balance"`
	RawAmount  int64 `json:"rawAmount"`
	MainAmount int64 `json:"mainAmount"`
	RawBalance int64 `json:"rawBalance"`
	// Tags are the distinct tags on the transaction's splits, ordered by path.
	Tags []TagRef `json:"tags"`
	// Untagged flags an Income/Expenses split without tags.
	Untagged bool `json:"untagged"`
	// ReconcileState is "none", "cleared" or "reconciled" for the account's splits in the
	// transaction (a mix reads as cleared); ReconcileDate is YYYY-MM-DD or empty.
	ReconcileState string `json:"reconcileState"`
	ReconcileDate  string `json:"reconcileDate"`
	// InstallmentPlanID, InstallmentNo and InstallmentCount make the line "parcela No de Count" of a
	// plan (zeros when it is not an installment; No is zero for the plan's discount).
	InstallmentPlanID int64 `json:"installmentPlanId"`
	InstallmentNo     int   `json:"installmentNo"`
	InstallmentCount  int   `json:"installmentCount"`
	// ScheduleID and ScheduleName name the schedule the transaction belongs to (0 and empty for none).
	ScheduleID   int64  `json:"scheduleId"`
	ScheduleName string `json:"scheduleName"`
}

// RegisterPage holds entries newest first and the total matching the filter.
type RegisterPage struct {
	Entries []RegisterEntry `json:"entries"`
	Total   int             `json:"total"`
}

func (s *RegisterService) List(q RegisterQuery) (RegisterPage, error) {
	conn, err := s.session.DB()
	if err != nil {
		return RegisterPage{}, err
	}
	f := q.filter()
	page, err := bookkeeping.Register(context.Background(), conn, q.AccountID,
		bookkeeping.RegisterQuery{Filter: f, Limit: q.Limit, Offset: q.Offset})
	if err != nil {
		return RegisterPage{}, err
	}
	out := RegisterPage{Total: page.Total, Entries: make([]RegisterEntry, 0, len(page.Entries))}
	for _, e := range page.Entries {
		re := RegisterEntry{
			TransactionID: e.TransactionID, Date: e.Date, Description: e.Description, Notes: e.Notes,
			CounterpartID: e.CounterpartID, CounterpartName: e.CounterpartName, Multiple: e.Multiple,
			SplitCount: e.SplitCount, Amount: e.Amount, Balance: e.Balance,
			RawAmount: e.RawAmount, MainAmount: e.MainAmount, RawBalance: e.RawBalance,
			Untagged: e.Untagged, Tags: tagRefs(e.Tags), ReconcileState: e.ReconcileState,
			InstallmentPlanID: e.InstallmentPlanID, InstallmentNo: e.InstallmentNo, InstallmentCount: e.InstallmentCount,
			ScheduleID: e.ScheduleID, ScheduleName: e.ScheduleName,
		}
		if e.ReconcileDate != nil {
			re.ReconcileDate = *e.ReconcileDate
		}
		if e.PayeeID != 0 {
			re.Payee = &Payee{ID: e.PayeeID, Name: e.PayeeName}
		}
		if e.Time != nil {
			re.Time = *e.Time
		}
		out.Entries = append(out.Entries, re)
	}
	return out, nil
}

// Update rewrites a simple transaction; changing the account or amount of a reconciled split
// fails with "reconciled_split" unless confirmReconciled is set.
func (s *RegisterService) Update(transactionID int64, in EntryInput) error {
	conn, err := s.session.DB()
	if err != nil {
		return err
	}
	e := in.toBookkeeping()
	return bookkeeping.UpdateTransaction(context.Background(), conn, transactionID, e)
}

// Delete fails with "reconciled_split" when the transaction has reconciled splits unless
// confirmReconciled is true.
func (s *RegisterService) Delete(transactionID int64, confirmReconciled bool) error {
	conn, err := s.session.DB()
	if err != nil {
		return err
	}
	return bookkeeping.DeleteTransaction(context.Background(), conn, transactionID, confirmReconciled)
}

// UpcomingEntry is a forecast entry of an account (Amount is null while it is not known yet).
type UpcomingEntry struct {
	TransactionID int64  `json:"transactionId"`
	Date          string `json:"date"`
	Description   string `json:"description"`
	Payee         string `json:"payee"`
	Amount        *int64 `json:"amount"`
	// Estimated says Amount is a guess.
	Estimated bool `json:"estimated"`
	// InstallmentPlanID, InstallmentNo and InstallmentCount make it "parcela No de Count" (zeros
	// when it is not an installment).
	InstallmentPlanID int64 `json:"installmentPlanId"`
	InstallmentNo     int   `json:"installmentNo"`
	InstallmentCount  int   `json:"installmentCount"`
	// ScheduleID is the scheduled transaction it comes from (0 for none).
	ScheduleID int64 `json:"scheduleId"`
}

// Upcoming lists the account's forecast entries, oldest first. They never take part in the balance.
func (s *RegisterService) Upcoming(accountID int64) ([]UpcomingEntry, error) {
	conn, err := s.session.DB()
	if err != nil {
		return nil, err
	}
	rows, err := bookkeeping.Upcoming(context.Background(), conn, accountID)
	if err != nil {
		return nil, err
	}
	out := make([]UpcomingEntry, len(rows))
	for i, r := range rows {
		out[i] = UpcomingEntry{
			TransactionID: r.TransactionID, Date: r.Date, Description: r.Description, Payee: r.PayeeName,
			Amount: r.Amount, Estimated: r.Estimated, InstallmentPlanID: r.InstallmentPlanID,
			InstallmentNo: r.InstallmentNo, InstallmentCount: r.InstallmentCount, ScheduleID: r.ScheduleID,
		}
	}
	return out, nil
}

// AllEntriesQuery selects a page of the all-accounts list. Empty strings and nil pointers do not filter.
type AllEntriesQuery struct {
	// Text matches description, notes or payee name, ignoring case and accents.
	Text string `json:"text"`
	// Amount (centavos, positive) matches the amount moved; with Text, either one keeps a row.
	Amount *int64 `json:"amount"`
	// DateFrom and DateTo are YYYY-MM-DD, inclusive.
	DateFrom string `json:"dateFrom"`
	DateTo   string `json:"dateTo"`
	// TagID keeps transactions with an Income/Expenses split tagged with this tag or any descendant,
	// counting only those splits; null/0 means no filter.
	TagID *int64 `json:"tagId"`
	// Untagged keeps transactions with an untagged Income/Expenses split, counting only those splits.
	Untagged bool `json:"untagged"`
	// PayeeID keeps transactions of this payee; null/0 means no filter.
	PayeeID *int64 `json:"payeeId"`
	// AccountID keeps transactions touching this account; null/0 means no filter.
	AccountID *int64 `json:"accountId"`
	// Limit is 1..500; Offset is the number of rows to skip from the newest.
	Limit  int `json:"limit"`
	Offset int `json:"offset"`
}

// AllEntry is one posted transaction of the all-accounts list.
type AllEntry struct {
	TransactionID int64  `json:"transactionId"`
	Date          string `json:"date"`
	// Time is HH:MM or empty.
	Time        string `json:"time"`
	Description string `json:"description"`
	Notes       string `json:"notes"`
	// Payee is null when the transaction has none.
	Payee *Payee `json:"payee"`
	// Tags are the distinct tags on the counted Income/Expenses splits, ordered by path.
	Tags []TagRef `json:"tags"`
	// Untagged flags an Income/Expenses split without tags.
	Untagged bool `json:"untagged"`
	// AccountIDs and AccountNames are the real accounts touched, money out first.
	AccountIDs   []int64  `json:"accountIds"`
	AccountNames []string `json:"accountNames"`
	// Amount is the negated sum of the counted Income/Expenses splits: spending is negative, income
	// positive. A transfer (Transfer true) carries the absolute amount moved instead.
	Amount   int64 `json:"amount"`
	Transfer bool  `json:"transfer"`
	// InstallmentPlanID, InstallmentNo and InstallmentCount make the line "parcela No de Count" of a
	// plan (zeros when it is not an installment; No is zero for the plan's discount).
	InstallmentPlanID int64 `json:"installmentPlanId"`
	InstallmentNo     int   `json:"installmentNo"`
	InstallmentCount  int   `json:"installmentCount"`
	// ScheduleID and ScheduleName name the schedule the transaction belongs to (0 and empty for none).
	ScheduleID   int64  `json:"scheduleId"`
	ScheduleName string `json:"scheduleName"`
}

// AllEntriesPage holds entries newest first, the number matching the filter and Sum, the total of
// Amount over every matching non-transfer entry (not only this page).
type AllEntriesPage struct {
	Entries []AllEntry `json:"entries"`
	Total   int        `json:"total"`
	Sum     int64      `json:"sum"`
}

// All lists the posted transactions across every account, one row per transaction.
func (s *RegisterService) All(q AllEntriesQuery) (AllEntriesPage, error) {
	conn, err := s.session.DB()
	if err != nil {
		return AllEntriesPage{}, err
	}
	f := db.AllEntriesFilter{Text: q.Text, Untagged: q.Untagged}
	if q.Amount != nil && *q.Amount > 0 {
		f.Amount = q.Amount
	}
	if q.DateFrom != "" {
		f.DateFrom = &q.DateFrom
	}
	if q.DateTo != "" {
		f.DateTo = &q.DateTo
	}
	if q.TagID != nil && *q.TagID != 0 {
		f.TagID = q.TagID
	}
	if q.PayeeID != nil && *q.PayeeID != 0 {
		f.PayeeID = q.PayeeID
	}
	if q.AccountID != nil && *q.AccountID != 0 {
		f.AccountID = q.AccountID
	}
	page, err := bookkeeping.AllEntries(context.Background(), conn,
		bookkeeping.AllEntriesQuery{Filter: f, Limit: q.Limit, Offset: q.Offset})
	if err != nil {
		return AllEntriesPage{}, err
	}
	out := AllEntriesPage{Total: page.Total, Sum: page.Sum, Entries: make([]AllEntry, 0, len(page.Entries))}
	for _, e := range page.Entries {
		ae := AllEntry{
			TransactionID: e.TransactionID, Date: e.Date, Description: e.Description, Notes: e.Notes,
			Tags: tagRefs(e.Tags), Untagged: e.Untagged, AccountIDs: e.AccountIDs, AccountNames: e.AccountNames,
			Amount: e.Amount, Transfer: e.Transfer,
			InstallmentPlanID: e.InstallmentPlanID, InstallmentNo: e.InstallmentNo, InstallmentCount: e.InstallmentCount,
			ScheduleID: e.ScheduleID, ScheduleName: e.ScheduleName,
		}
		if ae.AccountIDs == nil {
			ae.AccountIDs, ae.AccountNames = []int64{}, []string{}
		}
		if e.PayeeID != 0 {
			ae.Payee = &Payee{ID: e.PayeeID, Name: e.PayeeName}
		}
		if e.Time != nil {
			ae.Time = *e.Time
		}
		out.Entries = append(out.Entries, ae)
	}
	return out, nil
}
