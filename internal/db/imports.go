package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// Tx is a database transaction. Import writes require one (a *sql.DB does not satisfy it), so
// a batch and its lines are never half written.
type Tx interface {
	DBTX
	Commit() error
	Rollback() error
}

const (
	ImportCreated   = "created"
	ImportDuplicate = "duplicate"
	ImportSkipped   = "skipped"
	// ImportMatched records a possible duplicate the user matched to the entry it repeats; the
	// entry is untouched.
	ImportMatched = "matched"
)

type ImportBatch struct {
	ID             int64
	Source         string
	FileName       string
	FileSHA256     string
	AccountID      int64
	PeriodStart    string // YYYY-MM-DD, empty when unknown
	PeriodEnd      string
	CreatedCount   int
	DuplicateCount int
	SkippedCount   int
	MatchedCount   int
	// ProfileID is the CSV mapping profile the batch was read with, 0 for none.
	ProfileID int64
	CreatedAt string
	UndoneAt  string // empty while the batch is active
}

type ImportLine struct {
	ID            int64
	BatchID       int64
	LineNo        int // position in the file, from 1
	Date          string
	Time          string // HH:MM, empty when none
	Amount        int64
	Description   string
	ExternalID    string // empty when none
	Balance       *int64
	Fingerprint   string
	Outcome       string
	TransactionID int64 // 0 when none
	// AssignedPayeeID is the payee the import gave the transaction it created; 0 when none.
	AssignedPayeeID int64
	// SuggestedTagID is the tag suggested for the line when it was imported (0 when none or
	// when the tag was deleted since), with its source (rule, payee, history) and confidence (high,
	// low).
	SuggestedTagID       int64
	SuggestionSource     string
	SuggestionConfidence string
	// AssignedCounterpartAccountID is the other real account the review chose for the line, which
	// made the transaction a transfer between the target account and it; 0 when none.
	AssignedCounterpartAccountID int64
}

const batchColumns = `id, source, file_name, file_sha256, account_id, period_start, period_end,
	created_count, duplicate_count, skipped_count, matched_count, created_at, undone_at, profile_id`

const lineColumns = `l.id, l.batch_id, l.line_no, l.date, l.time, l.amount, l.description,
	l.external_id, l.balance, l.fingerprint, l.outcome, l.transaction_id, l.assigned_payee_id,
	l.suggested_tag_id, l.suggestion_source, l.suggestion_confidence, l.assigned_counterpart_account_id`

func nullIfZero(id int64) any {
	if id == 0 {
		return nil
	}
	return id
}

// SourceKey identifies where a batch came from: the source, and for a generic CSV its profile. A
// line looks like an earlier one "from another source" when their keys differ.
func SourceKey(source string, profileID int64) string {
	return fmt.Sprintf("%s:%d", source, profileID)
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

type scanner interface{ Scan(dest ...any) error }

// lineAndAccount scans the line columns followed by one more column (the batch's account).
type lineAndAccount struct {
	s       scanner
	account *int64
}

func (x lineAndAccount) Scan(dest ...any) error { return x.s.Scan(append(dest, x.account)...) }

func scanBatch(s scanner) (ImportBatch, error) {
	var b ImportBatch
	var ps, pe, undone sql.NullString
	var profile sql.NullInt64
	err := s.Scan(&b.ID, &b.Source, &b.FileName, &b.FileSHA256, &b.AccountID, &ps, &pe,
		&b.CreatedCount, &b.DuplicateCount, &b.SkippedCount, &b.MatchedCount, &b.CreatedAt, &undone, &profile)
	b.PeriodStart, b.PeriodEnd, b.UndoneAt, b.ProfileID = ps.String, pe.String, undone.String, profile.Int64
	return b, err
}

func scanLine(s scanner) (ImportLine, error) {
	var l ImportLine
	var tm, ext, src, conf sql.NullString
	var bal, txID, payeeID, sugg, counterpart sql.NullInt64
	err := s.Scan(&l.ID, &l.BatchID, &l.LineNo, &l.Date, &tm, &l.Amount, &l.Description,
		&ext, &bal, &l.Fingerprint, &l.Outcome, &txID, &payeeID, &sugg, &src, &conf, &counterpart)
	l.Time, l.ExternalID, l.TransactionID = tm.String, ext.String, txID.Int64
	l.AssignedPayeeID, l.AssignedCounterpartAccountID = payeeID.Int64, counterpart.Int64
	l.SuggestedTagID, l.SuggestionSource, l.SuggestionConfidence = sugg.Int64, src.String, conf.String
	if bal.Valid {
		v := bal.Int64
		l.Balance = &v
	}
	return l, err
}

// InsertImportBatch inserts a batch and returns its id. ID and CreatedAt are ignored.
func InsertImportBatch(ctx context.Context, tx Tx, b ImportBatch) (int64, error) {
	res, err := tx.ExecContext(ctx, `
		INSERT INTO import_batches
			(source, file_name, file_sha256, account_id, period_start, period_end,
			 created_count, duplicate_count, skipped_count, matched_count, profile_id)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		b.Source, b.FileName, b.FileSHA256, b.AccountID, nullIfEmpty(b.PeriodStart), nullIfEmpty(b.PeriodEnd),
		b.CreatedCount, b.DuplicateCount, b.SkippedCount, b.MatchedCount, nullIfZero(b.ProfileID))
	if err != nil {
		return 0, fmt.Errorf("insert import batch: %w", err)
	}
	return res.LastInsertId()
}

func SetImportBatchCounts(ctx context.Context, tx Tx, id int64, created, duplicate, skipped int) error {
	res, err := tx.ExecContext(ctx,
		`UPDATE import_batches SET created_count = ?, duplicate_count = ?, skipped_count = ? WHERE id = ?`,
		created, duplicate, skipped, id)
	if err != nil {
		return fmt.Errorf("set import batch %d counts: %w", id, err)
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return fmt.Errorf("set import batch %d counts: %w", id, sql.ErrNoRows)
	}
	return nil
}

// InsertImportLine inserts a line of a batch and returns its id. A zero TransactionID stores no
// link.
func InsertImportLine(ctx context.Context, tx Tx, l ImportLine) (int64, error) {
	var txID any
	if l.TransactionID != 0 {
		txID = l.TransactionID
	}
	var payeeID any
	if l.AssignedPayeeID != 0 {
		payeeID = l.AssignedPayeeID
	}
	var suggested any
	if l.SuggestedTagID != 0 {
		suggested = l.SuggestedTagID
	}
	var counterpart any
	if l.AssignedCounterpartAccountID != 0 {
		counterpart = l.AssignedCounterpartAccountID
	}
	res, err := tx.ExecContext(ctx, `
		INSERT INTO import_lines
			(batch_id, line_no, date, time, amount, description, external_id, balance,
			 fingerprint, outcome, transaction_id, assigned_payee_id,
			 suggested_tag_id, suggestion_source, suggestion_confidence, assigned_counterpart_account_id)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		l.BatchID, l.LineNo, l.Date, nullIfEmpty(l.Time), l.Amount, l.Description,
		nullIfEmpty(l.ExternalID), l.Balance, l.Fingerprint, l.Outcome, txID, payeeID,
		suggested, nullIfEmpty(l.SuggestionSource), nullIfEmpty(l.SuggestionConfidence), counterpart)
	if err != nil {
		return 0, fmt.Errorf("insert import line: %w", err)
	}
	return res.LastInsertId()
}

func AddImportLines(ctx context.Context, tx Tx, lines []ImportLine) error {
	for _, l := range lines {
		if _, err := InsertImportLine(ctx, tx, l); err != nil {
			return err
		}
	}
	return nil
}

// GetImportBatch wraps sql.ErrNoRows when missing.
func GetImportBatch(ctx context.Context, q Querier, id int64) (ImportBatch, error) {
	b, err := scanBatch(q.QueryRowContext(ctx, `SELECT `+batchColumns+` FROM import_batches WHERE id = ?`, id))
	if err != nil {
		return ImportBatch{}, fmt.Errorf("get import batch %d: %w", id, err)
	}
	return b, nil
}

// ListImportBatches returns every batch, newest first.
func ListImportBatches(ctx context.Context, q Querier) ([]ImportBatch, error) {
	rows, err := q.QueryContext(ctx, `SELECT `+batchColumns+` FROM import_batches ORDER BY id DESC`)
	if err != nil {
		return nil, fmt.Errorf("list import batches: %w", err)
	}
	defer rows.Close()
	var out []ImportBatch
	for rows.Next() {
		b, err := scanBatch(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func queryLines(ctx context.Context, q Querier, what, query string, args ...any) ([]ImportLine, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", what, err)
	}
	defer rows.Close()
	var out []ImportLine
	for rows.Next() {
		l, err := scanLine(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// ListImportLines returns the lines of a batch in file order.
func ListImportLines(ctx context.Context, q Querier, batchID int64) ([]ImportLine, error) {
	return queryLines(ctx, q, "list import lines",
		`SELECT `+lineColumns+` FROM import_lines l WHERE l.batch_id = ? ORDER BY l.line_no`, batchID)
}

// FindImportLinesByFingerprint returns the lines of any batch of the account with the given
// fingerprint, oldest first.
func FindImportLinesByFingerprint(ctx context.Context, q Querier, accountID int64, fingerprint string) ([]ImportLine, error) {
	return queryLines(ctx, q, "find import lines",
		`SELECT `+lineColumns+` FROM import_lines l JOIN import_batches b ON b.id = l.batch_id
		 WHERE b.account_id = ? AND l.fingerprint = ? ORDER BY l.id`, accountID, fingerprint)
}

// ListCreatedImportLines returns the lines imported into the account with outcome 'created', or
// 'matched' while their transaction exists, and a date in [from, to] by batches that were not
// undone, oldest first (by line id). Exact deduplication compares against them.
func ListCreatedImportLines(ctx context.Context, q Querier, accountID int64, from, to string) ([]ImportLine, error) {
	return queryLines(ctx, q, "list created import lines",
		`SELECT `+lineColumns+` FROM import_lines l JOIN import_batches b ON b.id = l.batch_id
		 WHERE b.account_id = ? AND l.date BETWEEN ? AND ? AND b.undone_at IS NULL
		   AND (l.outcome = 'created' OR (l.outcome = 'matched' AND l.transaction_id IS NOT NULL))
		 ORDER BY l.id`, accountID, from, to)
}

// ImportedElsewhere is a line imported (outcome 'created') into another account, with that account.
type ImportedElsewhere struct {
	Line      ImportLine
	AccountID int64
}

// FindCreatedImportLinesElsewhere returns the lines with the given external ID and amount that
// were imported into an account other than accountID by a batch that was not undone and still
// point to a transaction, oldest first. Transfer pairs (the card payment in both the account and the card file) are found with it.
func FindCreatedImportLinesElsewhere(ctx context.Context, q Querier, accountID int64, externalID string, amount int64) ([]ImportedElsewhere, error) {
	rows, err := q.QueryContext(ctx,
		`SELECT `+lineColumns+`, b.account_id FROM import_lines l JOIN import_batches b ON b.id = l.batch_id
		 WHERE l.external_id = ? AND l.amount = ? AND b.account_id <> ?
		   AND l.outcome = 'created' AND l.transaction_id IS NOT NULL AND b.undone_at IS NULL
		 ORDER BY l.id`, externalID, amount, accountID)
	if err != nil {
		return nil, fmt.Errorf("find import lines elsewhere: %w", err)
	}
	return scanElsewhere(rows)
}

// ListCreatedImportLinesElsewhere returns the lines dated in [from, to] that were imported into an
// account other than accountID by a batch that was not undone and still point to a transaction,
// oldest first. Transfer pairs whose files carry no common external ID are found among them.
func ListCreatedImportLinesElsewhere(ctx context.Context, q Querier, accountID int64, from, to string) ([]ImportedElsewhere, error) {
	rows, err := q.QueryContext(ctx,
		`SELECT `+lineColumns+`, b.account_id FROM import_lines l JOIN import_batches b ON b.id = l.batch_id
		 WHERE l.date BETWEEN ? AND ? AND b.account_id <> ?
		   AND l.outcome = 'created' AND l.transaction_id IS NOT NULL AND b.undone_at IS NULL
		 ORDER BY l.id`, from, to, accountID)
	if err != nil {
		return nil, fmt.Errorf("list import lines elsewhere: %w", err)
	}
	return scanElsewhere(rows)
}

func scanElsewhere(rows *sql.Rows) ([]ImportedElsewhere, error) {
	defer rows.Close()
	var err error
	var out []ImportedElsewhere
	for rows.Next() {
		var e ImportedElsewhere
		if e.Line, err = scanLine(lineAndAccount{rows, &e.AccountID}); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// ManualCandidate is a posted transaction touching an account that did not come from an import
// into that account: what a statement line may duplicate.
type ManualCandidate struct {
	TransactionID int64
	Date          string
	Amount        int64 // net of the transaction's splits on the account
	Description   string
}

// ListManualCandidates returns the posted transactions with a split on the account, dated in
// [from, to], that no 'created' or 'matched' line of an import into that account from the source
// with the given SourceKey points to, with their net amount on the account, ordered by date and
// id. An entry another source or another CSV profile imported is a candidate: the same period in
// two formats must not count twice. Forecast entries are left out, and so are opening balances
// (transactions touching the opening balances account): no statement line is one.
func ListManualCandidates(ctx context.Context, q Querier, accountID int64, from, to, sourceKey string) ([]ManualCandidate, error) {
	rows, err := q.QueryContext(ctx,
		`SELECT t.id, t.date, SUM(s.quantity), t.description
		 FROM transactions t JOIN splits s ON s.transaction_id = t.id
		 WHERE s.account_id = ? AND t.status = 'posted' AND t.date BETWEEN ? AND ?
		   AND NOT EXISTS (
		       SELECT 1 FROM import_lines l JOIN import_batches b ON b.id = l.batch_id
		       WHERE l.transaction_id = t.id AND l.outcome IN ('created', 'matched') AND b.account_id = ?
		         AND b.undone_at IS NULL AND b.source || ':' || COALESCE(b.profile_id, 0) = ?)
		   AND NOT EXISTS (
		       SELECT 1 FROM splits o JOIN accounts oa ON oa.id = o.account_id
		       WHERE o.transaction_id = t.id AND oa.type = 'equity' AND oa.subtype = '`+OpeningBalancesSubtype+`')
		 GROUP BY t.id
		 ORDER BY t.date, t.id`, accountID, from, to, accountID, sourceKey)
	if err != nil {
		return nil, fmt.Errorf("list manual candidates: %w", err)
	}
	defer rows.Close()
	var out []ManualCandidate
	for rows.Next() {
		var c ManualCandidate
		if err := rows.Scan(&c.TransactionID, &c.Date, &c.Amount, &c.Description); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// ImportedDescription is a line imported into an account and how its transaction stands now.
type ImportedDescription struct {
	Description string
	Amount      int64
	// OtherAccountID is the other real account when the transaction is a two-split transfer between
	// the account and it, else 0.
	OtherAccountID int64
}

// ListImportedDescriptions returns the lines imported into the account (outcome 'created', batches
// not undone) whose posted transaction still exists, in import order: the last one of a description
// says how it was last recorded.
func ListImportedDescriptions(ctx context.Context, q Querier, accountID int64) ([]ImportedDescription, error) {
	rows, err := q.QueryContext(ctx,
		`SELECT l.description, l.amount, COALESCE((
		     SELECT o.account_id FROM splits mine
		       JOIN splits o ON o.transaction_id = mine.transaction_id AND o.account_id <> mine.account_id
		       JOIN accounts oa ON oa.id = o.account_id
		      WHERE mine.transaction_id = l.transaction_id AND mine.account_id = b.account_id
		        AND oa.type IN ('asset', 'liability')
		        AND (SELECT COUNT(*) FROM splits n WHERE n.transaction_id = l.transaction_id) = 2
		      LIMIT 1), 0)
		 FROM import_lines l
		 JOIN import_batches b ON b.id = l.batch_id
		 JOIN transactions t ON t.id = l.transaction_id
		 WHERE b.account_id = ? AND b.undone_at IS NULL AND l.outcome = 'created' AND t.status = 'posted'
		 ORDER BY b.id, l.date, l.id`, accountID)
	if err != nil {
		return nil, fmt.Errorf("list imported descriptions: %w", err)
	}
	defer rows.Close()
	var out []ImportedDescription
	for rows.Next() {
		var d ImportedDescription
		if err := rows.Scan(&d.Description, &d.Amount, &d.OtherAccountID); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// AccountBalanceOn returns the raw balance (sum of split amounts, debits positive) of one account
// over its posted transactions dated on or before date. Forecast entries never count.
func AccountBalanceOn(ctx context.Context, q Querier, accountID int64, date string) (int64, error) {
	var bal int64
	err := q.QueryRowContext(ctx,
		`SELECT COALESCE(SUM(s.quantity), 0) FROM splits s JOIN transactions t ON t.id = s.transaction_id
		 WHERE s.account_id = ? AND t.status = 'posted' AND t.date <= ?`, accountID, date).Scan(&bal)
	if err != nil {
		return 0, fmt.Errorf("account %d balance on %s: %w", accountID, date, err)
	}
	return bal, nil
}

// FindImportBatchByFile returns the id of the newest batch, not undone, that imported a file with
// the given SHA-256 into the account, or 0.
func FindImportBatchByFile(ctx context.Context, q Querier, accountID int64, fileSHA256 string) (int64, error) {
	var id sql.NullInt64
	err := q.QueryRowContext(ctx,
		`SELECT MAX(id) FROM import_batches WHERE account_id = ? AND file_sha256 = ? AND undone_at IS NULL`, accountID, fileSHA256).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("find import batch by file: %w", err)
	}
	return id.Int64, nil
}

func SetTransactionImportBatch(ctx context.Context, tx Tx, transactionID, batchID int64) error {
	res, err := tx.ExecContext(ctx, `UPDATE transactions SET import_batch_id = ? WHERE id = ?`, batchID, transactionID)
	if err != nil {
		return fmt.Errorf("set transaction %d import batch: %w", transactionID, err)
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return fmt.Errorf("set transaction %d import batch: %w", transactionID, sql.ErrNoRows)
	}
	return nil
}

// RememberImportAccount stores the external account identifier of a source's file for the target
// account, replacing the previous one.
func RememberImportAccount(ctx context.Context, tx Tx, source string, accountID int64, externalAccountID string) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO import_account_refs (source, account_id, external_account_id) VALUES (?, ?, ?)
		ON CONFLICT (source, account_id) DO UPDATE SET
			external_account_id = excluded.external_account_id,
			updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')`,
		source, accountID, externalAccountID)
	if err != nil {
		return fmt.Errorf("remember import account: %w", err)
	}
	return nil
}

// FindImportAccount returns the account most recently remembered for the source's external
// account identifier, or 0 when there is none.
func FindImportAccount(ctx context.Context, q Querier, source, externalAccountID string) (int64, error) {
	var id int64
	err := q.QueryRowContext(ctx,
		`SELECT account_id FROM import_account_refs WHERE source = ? AND external_account_id = ?
		 ORDER BY updated_at DESC, rowid DESC LIMIT 1`, source, externalAccountID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("find import account: %w", err)
	}
	return id, nil
}

// ImportAccountRef returns the external account identifier remembered for the source and
// account, or "" when there is none.
func ImportAccountRef(ctx context.Context, q Querier, source string, accountID int64) (string, error) {
	var ext string
	err := q.QueryRowContext(ctx,
		`SELECT external_account_id FROM import_account_refs WHERE source = ? AND account_id = ?`,
		source, accountID).Scan(&ext)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("import account ref: %w", err)
	}
	return ext, nil
}
