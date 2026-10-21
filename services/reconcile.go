package services

import (
	"context"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/ledgers"
)

// ReconcileService reconciles an account against a statement and toggles the cleared mark of
// register entries. The reconcile session is stateless: Start returns the candidates and the
// client keeps the marked split ids until it calls Finish.
type ReconcileService struct {
	session *ledgers.Session
}

// NewReconcileService returns the service over a session.
func NewReconcileService(session *ledgers.Session) *ReconcileService {
	return &ReconcileService{session: session}
}

// ReconcileCandidate is a split that can be marked. Amount has the sign of the statement balance
// (natural for the account).
type ReconcileCandidate struct {
	SplitID       int64  `json:"splitId"`
	TransactionID int64  `json:"transactionId"`
	Date          string `json:"date"`
	// Time is HH:MM or empty.
	Time        string `json:"time"`
	Description string `json:"description"`
	PayeeName   string `json:"payeeName"`
	Amount      int64  `json:"amount"`
	// Cleared is true when the split was already marked cleared; the client pre-marks those.
	Cleared bool `json:"cleared"`
}

// ReconcileSession is what the reconcile screen shows. Difference counts only the pre-cleared
// candidates as marked; the client recomputes it live as the user marks more.
type ReconcileSession struct {
	AccountID         int64  `json:"accountId"`
	StatementDate     string `json:"statementDate"`
	StatementBalance  int64  `json:"statementBalance"`
	ReconciledBalance int64  `json:"reconciledBalance"`
	// LastReconcileDate is YYYY-MM-DD or empty when the account was never reconciled.
	LastReconcileDate string               `json:"lastReconcileDate"`
	Candidates        []ReconcileCandidate `json:"candidates"`
	ClearedTotal      int64                `json:"clearedTotal"`
	Difference        int64                `json:"difference"`
}

// Start returns the candidates of a reconciliation of the account up to statementDate
// (YYYY-MM-DD) against statementBalance (centavos, natural sign: an asset's money, a card's
// debt owed). Nothing is written.
func (s *ReconcileService) Start(accountID int64, statementDate string, statementBalance int64) (ReconcileSession, error) {
	conn, err := s.session.DB()
	if err != nil {
		return ReconcileSession{}, err
	}
	rs, err := bookkeeping.ReconcileStart(context.Background(), conn, accountID, statementDate, statementBalance)
	if err != nil {
		return ReconcileSession{}, err
	}
	out := ReconcileSession{
		AccountID: rs.AccountID, StatementDate: rs.StatementDate, StatementBalance: rs.StatementBalance,
		ReconciledBalance: rs.ReconciledBalance, ClearedTotal: rs.ClearedTotal, Difference: rs.Difference,
		Candidates: make([]ReconcileCandidate, 0, len(rs.Candidates)),
	}
	if rs.LastReconcileDate != nil {
		out.LastReconcileDate = *rs.LastReconcileDate
	}
	for _, c := range rs.Candidates {
		rc := ReconcileCandidate{SplitID: c.SplitID, TransactionID: c.TransactionID, Date: c.Date,
			Description: c.Description, PayeeName: c.PayeeName, Amount: c.Amount, Cleared: c.Cleared}
		if c.Time != nil {
			rc.Time = *c.Time
		}
		out.Candidates = append(out.Candidates, rc)
	}
	return out, nil
}

// ReconcileResult reports a finished reconciliation.
type ReconcileResult struct {
	Reconciled        int   `json:"reconciled"`
	ReconciledBalance int64 `json:"reconciledBalance"`
}

// Finish reconciles the marked splits (ids from Start's candidates) in one step. It fails with
// "reconcile_difference" (params difference, statement_balance, reconciled_balance,
// marked_total) unless the marked splits bring the books exactly to the statement balance, and
// with "reconcile_invalid_split" (param split_id) for a split that is not a candidate.
func (s *ReconcileService) Finish(accountID int64, statementDate string, statementBalance int64, markedSplitIDs []int64) (ReconcileResult, error) {
	conn, err := s.session.DB()
	if err != nil {
		return ReconcileResult{}, err
	}
	r, err := bookkeeping.ReconcileFinish(context.Background(), conn, accountID, statementDate, statementBalance, markedSplitIDs)
	if err != nil {
		return ReconcileResult{}, err
	}
	return ReconcileResult{Reconciled: r.Reconciled, ReconciledBalance: r.ReconciledBalance}, nil
}

// SetCleared marks (cleared true) or unmarks the account's splits in the given transactions as
// cleared ("Compensado") and returns how many changed. Reconciled splits are refused with
// "reconciled_split" unless confirmReconciled, which un-reconciles them.
func (s *ReconcileService) SetCleared(accountID int64, transactionIDs []int64, cleared bool, confirmReconciled bool) (int, error) {
	conn, err := s.session.DB()
	if err != nil {
		return 0, err
	}
	state := bookkeeping.ReconcileNone
	if cleared {
		state = bookkeeping.ReconcileCleared
	}
	return bookkeeping.SetCleared(context.Background(), conn, accountID, transactionIDs, state, confirmReconciled)
}
