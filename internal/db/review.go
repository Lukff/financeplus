package db

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// ReviewFilter narrows the to-review list (M2-S9). Nil fields do not filter.
type ReviewFilter struct {
	// AccountID keeps transactions that touch this (real) account.
	AccountID *int64
	// ImportBatchID keeps transactions created by this import batch.
	ImportBatchID *int64
	// DateFrom and DateTo are YYYY-MM-DD, inclusive.
	DateFrom, DateTo *string
}

// ReviewRow is a posted transaction with an Income/Expenses split that has no tags, with what
// the import recorded about the tag suggested for it.
type ReviewRow struct {
	TransactionID int64
	Date          string
	Time          *string
	Description   string
	Notes         string
	// PayeeID is 0 and PayeeName empty when the transaction has no payee.
	PayeeID   int64
	PayeeName string
	// ImportBatchID is 0 when the transaction was not created by an import.
	ImportBatchID int64
	// Amount is the sum of the untagged Income/Expenses splits seen from the real account:
	// negative for money out, positive for money in.
	Amount int64
	// AccountID is the real account when the transaction touches exactly one, else 0.
	AccountID int64
	// SuggestedTagID, SuggestionSource and SuggestionConfidence are what the import line that
	// created the transaction recorded (import_lines); zero values when there is none.
	SuggestedTagID       int64
	SuggestionSource     string
	SuggestionConfidence string
}

const realAccountOf = `
	FROM splits y JOIN accounts ya ON ya.id = y.account_id
	WHERE y.transaction_id = t.id AND ya.type IN ('asset', 'liability')`

func reviewWhere(f ReviewFilter) (string, []any) {
	conds := []string{
		"t.status = 'posted'",
		"EXISTS (SELECT 1 FROM splits x WHERE x.transaction_id = t.id AND " + untaggedSplit + ")",
	}
	var args []any
	if f.AccountID != nil {
		conds = append(conds, "EXISTS (SELECT 1 FROM splits y WHERE y.transaction_id = t.id AND y.account_id = ?)")
		args = append(args, *f.AccountID)
	}
	if f.ImportBatchID != nil {
		conds = append(conds, "t.import_batch_id = ?")
		args = append(args, *f.ImportBatchID)
	}
	if f.DateFrom != nil {
		conds = append(conds, "t.date >= ?")
		args = append(args, *f.DateFrom)
	}
	if f.DateTo != nil {
		conds = append(conds, "t.date <= ?")
		args = append(args, *f.DateTo)
	}
	return "WHERE " + strings.Join(conds, " AND "), args
}

// ListToReview returns one page of the to-review list, newest first (date, time with NULLs last,
// id), and the total number of transactions matching the filter. Forecast entries never appear.
func ListToReview(ctx context.Context, q Querier, f ReviewFilter, limit, offset int) ([]ReviewRow, int, error) {
	where, args := reviewWhere(f)
	var total int
	if err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM transactions t `+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count to review: %w", err)
	}
	rows, err := q.QueryContext(ctx, `
		SELECT t.id, t.date, t.time, t.description, t.notes, COALESCE(t.payee_id, 0), COALESCE(p.name, ''),
		       COALESCE(t.import_batch_id, 0),
		       COALESCE((SELECT -SUM(x.amount) FROM splits x WHERE x.transaction_id = t.id AND `+untaggedSplit+`), 0),
		       (SELECT CASE WHEN COUNT(DISTINCT y.account_id) = 1 THEN MIN(y.account_id) ELSE 0 END `+realAccountOf+`),
		       COALESCE(il.suggested_tag_id, 0), COALESCE(il.suggestion_source, ''), COALESCE(il.suggestion_confidence, '')
		FROM transactions t
		LEFT JOIN payees p ON p.id = t.payee_id
		LEFT JOIN import_lines il ON il.id = (
			SELECT MIN(i2.id) FROM import_lines i2
			WHERE i2.transaction_id = t.id AND i2.outcome = 'created' AND i2.suggested_tag_id IS NOT NULL)
		`+where+`
		ORDER BY t.date DESC, t.time DESC, t.id DESC
		LIMIT ? OFFSET ?`, append(append([]any{}, args...), limit, offset)...)
	if err != nil {
		return nil, 0, fmt.Errorf("list to review: %w", err)
	}
	defer rows.Close()
	var out []ReviewRow
	for rows.Next() {
		var (
			r ReviewRow
			t sql.NullString
		)
		if err := rows.Scan(&r.TransactionID, &r.Date, &t, &r.Description, &r.Notes, &r.PayeeID, &r.PayeeName,
			&r.ImportBatchID, &r.Amount, &r.AccountID, &r.SuggestedTagID, &r.SuggestionSource,
			&r.SuggestionConfidence); err != nil {
			return nil, 0, fmt.Errorf("scan to review: %w", err)
		}
		if t.Valid {
			s := t.String
			r.Time = &s
		}
		out = append(out, r)
	}
	return out, total, rows.Err()
}

// ListToReviewIDs returns the ids of every transaction matching the filter, newest first.
func ListToReviewIDs(ctx context.Context, q Querier, f ReviewFilter) ([]int64, error) {
	where, args := reviewWhere(f)
	rows, err := q.QueryContext(ctx, `SELECT t.id FROM transactions t `+where+`
		ORDER BY t.date DESC, t.time DESC, t.id DESC`, args...)
	if err != nil {
		return nil, fmt.Errorf("list to review ids: %w", err)
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
