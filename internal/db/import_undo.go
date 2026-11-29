package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// ImportLineLink holds what a transfer-linked import line changed on the earlier transaction: the
// split's account and tags, and the payee.
type ImportLineLink struct {
	LineID            int64
	SplitID           int64 // 0 when the split no longer exists
	PreviousAccountID int64 // 0 when unknown or the account no longer exists
	PreviousTagIDs    []int64
	PreviousPayeeID   int64 // 0 when none, deleted since, or not recorded
}

func InsertImportLineLink(ctx context.Context, tx Tx, l ImportLineLink) error {
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO import_line_links (line_id, split_id, previous_account_id, previous_payee_id)
		 VALUES (?, ?, ?, ?)`,
		l.LineID, l.SplitID, nullID(l.PreviousAccountID), nullID(l.PreviousPayeeID)); err != nil {
		return fmt.Errorf("insert import line link: %w", err)
	}
	for _, id := range l.PreviousTagIDs {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO import_line_link_tags (line_id, tag_id) VALUES (?, ?)`, l.LineID, id); err != nil {
			return fmt.Errorf("insert import line link tag: %w", err)
		}
	}
	return nil
}

// GetImportLineLink returns ok == false when no pre-link state was recorded for lineID.
func GetImportLineLink(ctx context.Context, q Querier, lineID int64) (l ImportLineLink, ok bool, err error) {
	var split, prev, payee sql.NullInt64
	err = q.QueryRowContext(ctx,
		`SELECT line_id, split_id, previous_account_id, previous_payee_id FROM import_line_links
		 WHERE line_id = ?`, lineID).
		Scan(&l.LineID, &split, &prev, &payee)
	if errors.Is(err, sql.ErrNoRows) {
		return ImportLineLink{}, false, nil
	}
	if err != nil {
		return ImportLineLink{}, false, fmt.Errorf("get import line link: %w", err)
	}
	l.SplitID, l.PreviousAccountID, l.PreviousPayeeID = split.Int64, prev.Int64, payee.Int64
	rows, err := q.QueryContext(ctx,
		`SELECT tag_id FROM import_line_link_tags WHERE line_id = ? ORDER BY tag_id`, lineID)
	if err != nil {
		return ImportLineLink{}, false, fmt.Errorf("get import line link tags: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return ImportLineLink{}, false, err
		}
		l.PreviousTagIDs = append(l.PreviousTagIDs, id)
	}
	return l, true, rows.Err()
}

// CountImportLineLinks counts the lines of a batch that were linked as a transfer. The records
// stay after an undo; links older than the records are not counted.
func CountImportLineLinks(ctx context.Context, q Querier, batchID int64) (int, error) {
	var n int
	err := q.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM import_line_links k JOIN import_lines l ON l.id = k.line_id
		 WHERE l.batch_id = ?`, batchID).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("count links of import batch %d: %w", batchID, err)
	}
	return n, nil
}

// ExistingTagIDs returns the given tags that still exist, in the order given.
func ExistingTagIDs(ctx context.Context, q Querier, tagIDs []int64) ([]int64, error) {
	var out []int64
	for _, id := range tagIDs {
		var r int64
		err := q.QueryRowContext(ctx, `SELECT id FROM tags WHERE id = ?`, id).Scan(&r)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("existing tags: %w", err)
		}
		out = append(out, r)
	}
	return out, nil
}

// MarkImportBatchUndone sets the batch's undone_at to now. It fails with an error wrapping
// sql.ErrNoRows when the batch is missing or already undone.
func MarkImportBatchUndone(ctx context.Context, tx Tx, id int64) error {
	res, err := tx.ExecContext(ctx,
		`UPDATE import_batches SET undone_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
		 WHERE id = ? AND undone_at IS NULL`, id)
	if err != nil {
		return fmt.Errorf("mark import batch %d undone: %w", id, err)
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return fmt.Errorf("mark import batch %d undone: %w", id, sql.ErrNoRows)
	}
	return nil
}

// ClearImportLineTransaction drops a line's link to its transaction (the line stays as record).
func ClearImportLineTransaction(ctx context.Context, tx Tx, lineID int64) error {
	if _, err := tx.ExecContext(ctx, `UPDATE import_lines SET transaction_id = NULL WHERE id = ?`, lineID); err != nil {
		return fmt.Errorf("clear import line %d transaction: %w", lineID, err)
	}
	return nil
}

// ListBatchTransactionIDs returns transactions created by batchID, ordered by id.
func ListBatchTransactionIDs(ctx context.Context, q Querier, batchID int64) ([]int64, error) {
	rows, err := q.QueryContext(ctx, `SELECT id FROM transactions WHERE import_batch_id = ? ORDER BY id`, batchID)
	if err != nil {
		return nil, fmt.Errorf("list batch transactions: %w", err)
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// ListLaterLinkBatches returns the active batches, other than batchID, that linked one of the
// transactions created by batchID as a transfer (their 'created' lines point to it), by id.
func ListLaterLinkBatches(ctx context.Context, q Querier, batchID int64) ([]int64, error) {
	rows, err := q.QueryContext(ctx,
		`SELECT DISTINCT l.batch_id FROM import_lines l
		 JOIN import_batches b ON b.id = l.batch_id
		 JOIN transactions t ON t.id = l.transaction_id
		 WHERE t.import_batch_id = ? AND l.batch_id <> ? AND l.outcome = 'created'
		   AND b.undone_at IS NULL
		 ORDER BY l.batch_id`, batchID, batchID)
	if err != nil {
		return nil, fmt.Errorf("list later link batches: %w", err)
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// TransactionImportBatch returns the import batch that created a transaction, or 0 (none, or the
// transaction is missing).
func TransactionImportBatch(ctx context.Context, q Querier, transactionID int64) (int64, error) {
	var id sql.NullInt64
	err := q.QueryRowContext(ctx, `SELECT import_batch_id FROM transactions WHERE id = ?`, transactionID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("transaction import batch: %w", err)
	}
	return id.Int64, nil
}
