package bookkeeping

import (
	"context"
	"database/sql"
	"errors"
	"sort"

	"financeplus/internal/db"
	"financeplus/internal/errs"
)

// Domain errors of reconciliation.
var (
	// ErrReconcileDifference: finishing a reconciliation needs the difference to be zero.
	// Params: difference (statement balance minus reconciled-plus-marked, natural sign),
	// statement_balance, reconciled_balance and marked_total.
	ErrReconcileDifference = errs.New("reconcile_difference")
	// ErrReconcileAccountType: only real accounts (assets and liabilities) are reconciled.
	ErrReconcileAccountType = errs.New("reconcile_account_type")
	// ErrReconcileInvalidSplit: a marked split is not a candidate of the session (wrong account,
	// already reconciled, dated after the statement, forecast, or unknown). Params: split_id.
	ErrReconcileInvalidSplit = errs.New("reconcile_invalid_split")
	// ErrInvalidReconcileState: a cleared toggle was asked for a state other than none/cleared.
	ErrInvalidReconcileState = errs.New("invalid_reconcile_state")
)

// ReconcileCandidate is a split that can be marked in a reconciliation session.
type ReconcileCandidate struct {
	SplitID       int64
	TransactionID int64
	Date          string
	Time          *string
	Description   string
	PayeeName     string
	// Amount is in natural terms for the account (money in positive for an asset, debt owed
	// positive for a liability), the same sign as the statement balance.
	Amount int64
	// Cleared is true when the split was already marked cleared in the register.
	Cleared bool
}

// ReconcileSession is the data a reconciliation screen needs. Sessions are stateless: nothing is
// stored between ReconcileStart and ReconcileFinish; the client keeps the marked split ids and
// sends them back on finish, where everything is revalidated in one database transaction.
type ReconcileSession struct {
	AccountID        int64
	StatementDate    string
	StatementBalance int64
	// ReconciledBalance is the sum of the account's reconciled splits (natural sign).
	ReconciledBalance int64
	// LastReconcileDate is the latest date the account was reconciled up to, nil if never.
	LastReconcileDate *string
	// Candidates are the posted, not reconciled splits dated up to the statement date, oldest
	// first. The cleared ones are pre-marked by the client.
	Candidates []ReconcileCandidate
	// ClearedTotal is the sum of the candidates that are already cleared (natural sign) and
	// Difference what the live difference is with exactly those marked.
	ClearedTotal int64
	Difference   int64
}

// ReconcileDifference is the live difference: the statement balance minus what the books say
// (reconciled balance plus the marked splits). Zero means the marks match the statement.
func ReconcileDifference(statementBalance, reconciledBalance, markedTotal int64) int64 {
	return statementBalance - (reconciledBalance + markedTotal)
}

func checkReconcilable(ctx context.Context, q db.Querier, accountID int64, date string) (db.Account, error) {
	acc, err := db.GetAccount(ctx, q, accountID)
	if errors.Is(err, sql.ErrNoRows) {
		return acc, ErrAccountNotFound.With("account_id", accountID)
	}
	if err != nil {
		return acc, err
	}
	if acc.Type != TypeAsset && acc.Type != TypeLiability {
		return acc, ErrReconcileAccountType.With("account_id", accountID, "type", acc.Type)
	}
	if !validDate(date) {
		return acc, ErrInvalidDate.With("date", date)
	}
	return acc, nil
}

// ReconcileStart opens a reconciliation of the account against a statement (date and ending
// balance in natural terms, centavos) and lists the splits that can be marked.
func ReconcileStart(ctx context.Context, q db.Querier, accountID int64, statementDate string, statementBalance int64) (ReconcileSession, error) {
	if statementBalance > MaxAmount || statementBalance < -MaxAmount {
		return ReconcileSession{}, ErrAmountOutOfRange.With("amount", statementBalance)
	}
	acc, err := checkReconcilable(ctx, q, accountID, statementDate)
	if err != nil {
		return ReconcileSession{}, err
	}
	sum, err := db.SumReconciled(ctx, q, accountID)
	if err != nil {
		return ReconcileSession{}, err
	}
	rows, err := db.ListReconcileCandidates(ctx, q, accountID, statementDate)
	if err != nil {
		return ReconcileSession{}, err
	}
	s := ReconcileSession{
		AccountID: accountID, StatementDate: statementDate, StatementBalance: statementBalance,
		ReconciledBalance: natural(acc.Type, sum.Sum), Candidates: make([]ReconcileCandidate, 0, len(rows)),
	}
	if sum.LastDate != "" {
		d := sum.LastDate
		s.LastReconcileDate = &d
	}
	for _, r := range rows {
		c := ReconcileCandidate{
			SplitID: r.SplitID, TransactionID: r.TransactionID, Date: r.Date, Time: r.Time,
			Description: r.Description, PayeeName: r.PayeeName,
			Amount: natural(acc.Type, r.Amount), Cleared: r.ReconcileState == ReconcileCleared,
		}
		if c.Cleared {
			s.ClearedTotal += c.Amount
		}
		s.Candidates = append(s.Candidates, c)
	}
	s.Difference = ReconcileDifference(statementBalance, s.ReconciledBalance, s.ClearedTotal)
	return s, nil
}

// ReconcileResult reports a finished reconciliation.
type ReconcileResult struct {
	// Reconciled is the number of splits that became reconciled.
	Reconciled int
	// ReconciledBalance is the account's reconciled balance afterwards (natural sign); it equals
	// the statement balance.
	ReconciledBalance int64
}

// ReconcileFinish reconciles the marked splits against the statement. In one database
// transaction it revalidates every marked split (it must be a candidate of the session), checks
// that the difference is zero (ErrReconcileDifference otherwise) and sets the marked splits to
// reconciled with reconcile_date = statementDate. Cleared splits that were not marked stay
// cleared. It bumps meta.change_counter once.
func ReconcileFinish(ctx context.Context, conn TxBeginner, accountID int64, statementDate string, statementBalance int64, markedSplitIDs []int64) (ReconcileResult, error) {
	var res ReconcileResult
	err := inTx(ctx, conn, func(tx *sql.Tx) error {
		acc, err := checkReconcilable(ctx, tx, accountID, statementDate)
		if err != nil {
			return err
		}
		ids := dedupeIDs(markedSplitIDs)
		rows, err := db.ListAccountSplitsByID(ctx, tx, accountID, ids)
		if err != nil {
			return err
		}
		found := make(map[int64]db.AccountSplitRow, len(rows))
		for _, r := range rows {
			found[r.SplitID] = r
		}
		var marked int64
		for _, id := range ids {
			r, ok := found[id]
			if !ok || r.ReconcileState == ReconcileReconciled || r.Date > statementDate {
				return ErrReconcileInvalidSplit.With("split_id", id)
			}
			marked += natural(acc.Type, r.Amount)
		}
		sum, err := db.SumReconciled(ctx, tx, accountID)
		if err != nil {
			return err
		}
		reconciled := natural(acc.Type, sum.Sum)
		if diff := ReconcileDifference(statementBalance, reconciled, marked); diff != 0 {
			return ErrReconcileDifference.With("difference", diff, "statement_balance", statementBalance,
				"reconciled_balance", reconciled, "marked_total", marked)
		}
		if err := db.SetSplitsReconcile(ctx, tx, ids, ReconcileReconciled, &statementDate); err != nil {
			return err
		}
		res = ReconcileResult{Reconciled: len(ids), ReconciledBalance: reconciled + marked}
		return nil
	})
	if err != nil {
		return ReconcileResult{}, err
	}
	return res, nil
}

func dedupeIDs(ids []int64) []int64 {
	seen := make(map[int64]bool, len(ids))
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// SetCleared sets the reconcile state of the account's splits in the given transactions to
// state, "none" or "cleared" (the register's toggle). Splits already in that state are left
// alone. Reconciled splits are never touched without confirmation: they make the call fail with
// ErrReconciledSplit (params split_ids and transaction_ids) unless confirmReconciled is set, in
// which case they go to state too (un-reconciling them). Forecast entries are ignored. It
// returns the number of splits changed and bumps meta.change_counter once.
func SetCleared(ctx context.Context, conn TxBeginner, accountID int64, transactionIDs []int64, state string, confirmReconciled bool) (int, error) {
	if state != ReconcileNone && state != ReconcileCleared {
		return 0, ErrInvalidReconcileState.With("state", state)
	}
	changed := 0
	err := inTx(ctx, conn, func(tx *sql.Tx) error {
		if _, err := db.GetAccount(ctx, tx, accountID); errors.Is(err, sql.ErrNoRows) {
			return ErrAccountNotFound.With("account_id", accountID)
		} else if err != nil {
			return err
		}
		rows, err := db.ListAccountSplitsIn(ctx, tx, accountID, dedupeIDs(transactionIDs))
		if err != nil {
			return err
		}
		var todo, reconciled, reconciledTx []int64
		for _, r := range rows {
			switch {
			case r.ReconcileState == state:
			case r.ReconcileState == ReconcileReconciled:
				reconciled = append(reconciled, r.SplitID)
				reconciledTx = append(reconciledTx, r.TransactionID)
				todo = append(todo, r.SplitID)
			default:
				todo = append(todo, r.SplitID)
			}
		}
		if len(reconciled) > 0 && !confirmReconciled {
			return ErrReconciledSplit.With("split_ids", reconciled, "transaction_ids", dedupeIDs(reconciledTx))
		}
		changed = len(todo)
		return db.SetSplitsReconcile(ctx, tx, todo, state, nil)
	})
	return changed, err
}
