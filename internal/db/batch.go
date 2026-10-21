package db

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"financeplus/internal/textfold"
)

// batchChunk bounds the ids in one IN (...) list, well under SQLite's variable limit.
const batchChunk = 500

// forChunks calls fn with consecutive slices of ids, each with its "?,?,?" placeholder list.
func forChunks(ids []int64, fn func(marks string, args []any) error) error {
	for start := 0; start < len(ids); start += batchChunk {
		part := ids[start:min(start+batchChunk, len(ids))]
		args := make([]any, len(part))
		for i, id := range part {
			args[i] = id
		}
		marks := strings.TrimSuffix(strings.Repeat("?,", len(part)), ",")
		if err := fn(marks, args); err != nil {
			return err
		}
	}
	return nil
}

// ListTransactionHeaders returns the headers of the given transactions by id; ids that do not
// exist are absent from the map.
func ListTransactionHeaders(ctx context.Context, q Querier, ids []int64) (map[int64]TransactionRow, error) {
	out := make(map[int64]TransactionRow, len(ids))
	err := forChunks(ids, func(marks string, args []any) error {
		rows, err := q.QueryContext(ctx,
			`SELECT id, date, time, description, payee_id, notes, status FROM transactions WHERE id IN (`+marks+`)`, args...)
		if err != nil {
			return fmt.Errorf("list transaction headers: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var (
				id      int64
				t       TransactionRow
				tm      sql.NullString
				payeeID sql.NullInt64
			)
			if err := rows.Scan(&id, &t.Date, &tm, &t.Description, &payeeID, &t.Notes, &t.Status); err != nil {
				return err
			}
			if tm.Valid {
				t.Time = &tm.String
			}
			if payeeID.Valid {
				t.PayeeID = &payeeID.Int64
			}
			out[id] = t
		}
		return rows.Err()
	})
	return out, err
}

// BatchSplit is a stored split with its account type and reconcile state, for batch edits.
type BatchSplit struct {
	ID             int64
	TransactionID  int64
	AccountID      int64
	AccountType    string
	Amount         *int64
	ReconcileState string
}

// ListBatchSplits returns the splits of the given transactions ordered by transaction and id.
func ListBatchSplits(ctx context.Context, q Querier, txIDs []int64) ([]BatchSplit, error) {
	var out []BatchSplit
	err := forChunks(txIDs, func(marks string, args []any) error {
		rows, err := q.QueryContext(ctx,
			`SELECT s.id, s.transaction_id, s.account_id, a.type, s.amount, s.reconcile_state
			 FROM splits s JOIN accounts a ON a.id = s.account_id
			 WHERE s.transaction_id IN (`+marks+`) ORDER BY s.transaction_id, s.id`, args...)
		if err != nil {
			return fmt.Errorf("list batch splits: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var (
				s   BatchSplit
				amt sql.NullInt64
			)
			if err := rows.Scan(&s.ID, &s.TransactionID, &s.AccountID, &s.AccountType, &amt, &s.ReconcileState); err != nil {
				return err
			}
			if amt.Valid {
				s.Amount = &amt.Int64
			}
			out = append(out, s)
		}
		return rows.Err()
	})
	return out, err
}

// BatchSplitTag is a tag on a split (GroupID copied from the tag).
type BatchSplitTag struct {
	SplitID int64
	TagID   int64
	GroupID int64
}

// ListBatchSplitTags returns the tags of every split of the given transactions.
func ListBatchSplitTags(ctx context.Context, q Querier, txIDs []int64) ([]BatchSplitTag, error) {
	var out []BatchSplitTag
	err := forChunks(txIDs, func(marks string, args []any) error {
		rows, err := q.QueryContext(ctx,
			`SELECT st.split_id, st.tag_id, st.group_id
			 FROM split_tags st JOIN splits s ON s.id = st.split_id
			 WHERE s.transaction_id IN (`+marks+`) ORDER BY st.split_id, st.tag_id`, args...)
		if err != nil {
			return fmt.Errorf("list batch split tags: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var t BatchSplitTag
			if err := rows.Scan(&t.SplitID, &t.TagID, &t.GroupID); err != nil {
				return err
			}
			out = append(out, t)
		}
		return rows.Err()
	})
	return out, err
}

// SetSplitAccount moves a split to another account, keeping amount, memo and tags. With
// resetReconcile the reconcile state goes back to 'none'.
func SetSplitAccount(ctx context.Context, e Execer, splitID, accountID int64, resetReconcile bool) error {
	q := `UPDATE splits SET account_id = ? WHERE id = ?`
	if resetReconcile {
		q = `UPDATE splits SET account_id = ?, reconcile_state = 'none', reconcile_date = NULL WHERE id = ?`
	}
	if _, err := e.ExecContext(ctx, q, accountID, splitID); err != nil {
		return fmt.Errorf("set split account: %w", err)
	}
	return nil
}

// UnbalancedAmong returns those of the given transactions whose splits do not sum to zero.
func UnbalancedAmong(ctx context.Context, q Querier, txIDs []int64) ([]int64, error) {
	var out []int64
	err := forChunks(txIDs, func(marks string, args []any) error {
		rows, err := q.QueryContext(ctx,
			`SELECT transaction_id FROM splits WHERE transaction_id IN (`+marks+`)
			 GROUP BY transaction_id
			 HAVING COUNT(amount) = COUNT(*) AND SUM(amount) <> 0`, args...)
		if err != nil {
			return fmt.Errorf("unbalanced among: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				return err
			}
			out = append(out, id)
		}
		return rows.Err()
	})
	return out, err
}

// NetAmounts returns, for each of the given posted transactions touching the account, the net of
// its splits on that account (raw: debits positive). Others are absent from the map.
func NetAmounts(ctx context.Context, q Querier, accountID int64, txIDs []int64) (map[int64]int64, error) {
	out := make(map[int64]int64, len(txIDs))
	err := forChunks(txIDs, func(marks string, args []any) error {
		rows, err := q.QueryContext(ctx,
			`SELECT s.transaction_id, SUM(s.amount)
			 FROM splits s JOIN transactions t ON t.id = s.transaction_id
			 WHERE s.account_id = ? AND t.status = 'posted' AND s.amount IS NOT NULL
			   AND s.transaction_id IN (`+marks+`)
			 GROUP BY s.transaction_id`, append([]any{accountID}, args...)...)
		if err != nil {
			return fmt.Errorf("net amounts: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var id, amt int64
			if err := rows.Scan(&id, &amt); err != nil {
				return err
			}
			out[id] = amt
		}
		return rows.Err()
	})
	return out, err
}

// RegisterAmount is the id and net raw amount of one register row.
type RegisterAmount struct {
	TransactionID int64
	Amount        int64
}

// ListRegisterAmounts returns every row of the account's register matching the filter (not just
// a page), newest first, with only the id and the net raw amount. It backs "select all filtered".
func ListRegisterAmounts(ctx context.Context, q Querier, accountID int64, f RegisterFilter) ([]RegisterAmount, error) {
	where, args := registerWhere(f)
	text := textfold.Fold(f.Text)
	rows, err := q.QueryContext(ctx, registerCTE+`
		SELECT r.id, r.amt, r.description, r.notes FROM run r `+where+`
		ORDER BY r.date DESC, r.time DESC, r.id DESC`, append([]any{accountID}, args...)...)
	if err != nil {
		return nil, fmt.Errorf("list register amounts: %w", err)
	}
	defer rows.Close()
	var out []RegisterAmount
	for rows.Next() {
		var (
			a           RegisterAmount
			desc, notes string
		)
		if err := rows.Scan(&a.TransactionID, &a.Amount, &desc, &notes); err != nil {
			return nil, err
		}
		if text != "" && !strings.Contains(textfold.Fold(desc), text) && !strings.Contains(textfold.Fold(notes), text) {
			continue
		}
		out = append(out, a)
	}
	return out, rows.Err()
}
