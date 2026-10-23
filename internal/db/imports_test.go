package db

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

var (
	sha  = strings.Repeat("a", 64)
	fpr1 = strings.Repeat("1", 64)
	fpr2 = strings.Repeat("2", 64)
)

func bankAccount(t *testing.T, c *sql.DB) int64 {
	t.Helper()
	assets, err := RootAccountID(context.Background(), c, "asset")
	if err != nil {
		t.Fatal(err)
	}
	res, err := c.Exec(`INSERT INTO accounts (parent_id, name, type) VALUES (?, 'Bank', 'asset')`, assets)
	if err != nil {
		t.Fatal(err)
	}
	id, _ := res.LastInsertId()
	return id
}

func TestImportBatchAndLinesRoundTrip(t *testing.T) {
	ctx := context.Background()
	c, _ := newLedger(t)
	acc := bankAccount(t, c)

	tx, err := c.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	batchID, err := InsertImportBatch(ctx, tx, ImportBatch{
		Source: "ofx", FileName: "nubank.ofx", FileSHA256: sha, AccountID: acc,
		PeriodStart: "2026-09-01", PeriodEnd: "2026-09-30",
	})
	if err != nil {
		t.Fatal(err)
	}
	res, err := tx.Exec(`INSERT INTO transactions (date, import_batch_id) VALUES ('2026-09-05', ?)`, batchID)
	if err != nil {
		t.Fatal(err)
	}
	txID, _ := res.LastInsertId()
	bal := int64(12345)
	lines := []ImportLine{
		{BatchID: batchID, LineNo: 1, Date: "2026-09-05", Time: "13:45", Amount: -1500, Description: "  Padaria  ",
			ExternalID: "abc", Balance: &bal, Fingerprint: fpr1, Outcome: ImportCreated, TransactionID: txID},
		{BatchID: batchID, LineNo: 2, Date: "2026-09-06", Amount: 2000, Description: "Pix",
			Fingerprint: fpr2, Outcome: ImportDuplicate},
	}
	if err := AddImportLines(ctx, tx, lines); err != nil {
		t.Fatal(err)
	}
	if err := SetImportBatchCounts(ctx, tx, batchID, 1, 1, 0); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	b, err := GetImportBatch(ctx, c, batchID)
	if err != nil {
		t.Fatal(err)
	}
	if b.Source != "ofx" || b.FileName != "nubank.ofx" || b.FileSHA256 != sha || b.AccountID != acc ||
		b.PeriodStart != "2026-09-01" || b.PeriodEnd != "2026-09-30" ||
		b.CreatedCount != 1 || b.DuplicateCount != 1 || b.SkippedCount != 0 || b.CreatedAt == "" {
		t.Errorf("batch = %+v", b)
	}
	got, err := ListImportLines(ctx, c, batchID)
	if err != nil || len(got) != 2 {
		t.Fatalf("lines = %v, %v", got, err)
	}
	l := got[0]
	if l.Description != "  Padaria  " || l.Time != "13:45" || l.ExternalID != "abc" || l.Balance == nil ||
		*l.Balance != bal || l.TransactionID != txID || l.Outcome != ImportCreated || l.Amount != -1500 {
		t.Errorf("line 1 = %+v", l)
	}
	if l := got[1]; l.Time != "" || l.ExternalID != "" || l.Balance != nil || l.TransactionID != 0 {
		t.Errorf("line 2 optional fields = %+v", l)
	}
	if list, err := ListImportBatches(ctx, c); err != nil || len(list) != 1 {
		t.Errorf("list batches = %v, %v", list, err)
	}
	found, err := FindImportLinesByFingerprint(ctx, c, acc, fpr2)
	if err != nil || len(found) != 1 || found[0].LineNo != 2 {
		t.Errorf("find by fingerprint = %v, %v", found, err)
	}
	if found, _ := FindImportLinesByFingerprint(ctx, c, acc+1, fpr2); len(found) != 0 {
		t.Errorf("fingerprint matched in another account: %v", found)
	}
	if _, err := GetImportBatch(ctx, c, 999); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("missing batch: err = %v", err)
	}
}

func TestImportWriteRollsBackWithTransaction(t *testing.T) {
	ctx := context.Background()
	c, _ := newLedger(t)
	acc := bankAccount(t, c)
	tx, _ := c.BeginTx(ctx, nil)
	if _, err := InsertImportBatch(ctx, tx, ImportBatch{Source: "ofx", FileSHA256: sha, AccountID: acc}); err != nil {
		t.Fatal(err)
	}
	tx.Rollback()
	if list, _ := ListImportBatches(ctx, c); len(list) != 0 {
		t.Errorf("rolled back batch persisted: %v", list)
	}
}

func TestImportConstraints(t *testing.T) {
	ctx := context.Background()
	c, _ := newLedger(t)
	acc := bankAccount(t, c)
	if _, err := c.Exec(`INSERT INTO import_batches (source, file_sha256, account_id) VALUES ('ofx', ?, ?)`, sha, acc); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Exec(`INSERT INTO import_lines (batch_id, line_no, date, amount, fingerprint, outcome)
		VALUES (1, 1, '2026-09-05', 100, ?, 'created')`, fpr1); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Exec(`INSERT INTO transactions (date, import_batch_id) VALUES ('2026-09-05', 1)`); err != nil {
		t.Fatal(err)
	}
	const line = `INSERT INTO import_lines (batch_id, line_no, date, amount, fingerprint, outcome`
	rejected := []struct{ name, sql string }{
		{"blank source", `INSERT INTO import_batches (source, file_sha256, account_id) VALUES ('  ', '` + sha + `', 1)`},
		{"short sha", `INSERT INTO import_batches (source, file_sha256, account_id) VALUES ('ofx', 'abc', 1)`},
		{"missing account", `INSERT INTO import_batches (source, file_sha256, account_id) VALUES ('ofx', '` + sha + `', 999)`},
		{"invalid period", `INSERT INTO import_batches (source, file_sha256, account_id, period_start) VALUES ('ofx', '` + sha + `', 1, '2026-02-30')`},
		{"negative count", `INSERT INTO import_batches (source, file_sha256, account_id, created_count) VALUES ('ofx', '` + sha + `', 1, -1)`},
		{"line in missing batch", line + `) VALUES (9, 1, '2026-09-05', 1, '` + fpr1 + `', 'created')`},
		{"bad outcome", line + `) VALUES (1, 2, '2026-09-05', 1, '` + fpr1 + `', 'matched')`},
		{"duplicate line number", line + `) VALUES (1, 1, '2026-09-05', 1, '` + fpr1 + `', 'created')`},
		{"line number zero", line + `) VALUES (1, 0, '2026-09-05', 1, '` + fpr1 + `', 'created')`},
		{"invalid line date", line + `) VALUES (1, 3, 'x', 1, '` + fpr1 + `', 'created')`},
		{"short fingerprint", line + `) VALUES (1, 3, '2026-09-05', 1, 'f', 'created')`},
		{"line to missing transaction", line + `, transaction_id) VALUES (1, 3, '2026-09-05', 1, '` + fpr1 + `', 'created', 77)`},
		{"transaction to missing batch", `INSERT INTO transactions (date, import_batch_id) VALUES ('2026-09-05', 55)`},
		{"delete batch with lines", `DELETE FROM import_batches WHERE id = 1`},
	}
	for _, tt := range rejected {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := c.ExecContext(ctx, tt.sql); err == nil {
				t.Error("statement was accepted")
			}
		})
	}
	// Deleting the transaction keeps the line, without the link.
	c.Exec(`UPDATE import_lines SET transaction_id = 1 WHERE id = 1`)
	c.Exec(`UPDATE transactions SET import_batch_id = NULL WHERE id = 1`)
	if _, err := c.Exec(`DELETE FROM transactions WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	var link sql.NullInt64
	if err := c.QueryRow(`SELECT transaction_id FROM import_lines WHERE id = 1`).Scan(&link); err != nil || link.Valid {
		t.Errorf("link after deleting the transaction = %v, %v", link, err)
	}
}

// An M1 ledger (schema version 2) with data upgrades to the import schema without losing it.
func TestMigrationUpOnExistingM1Ledger(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "m1.db")
	conn, err := sql.Open("sqlite", dsn(path))
	if err != nil {
		t.Fatal(err)
	}
	provider, err := newProvider(conn)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.UpTo(ctx, 2); err != nil {
		t.Fatal(err)
	}
	assets, _ := RootAccountID(ctx, conn, "asset")
	expenses, _ := RootAccountID(ctx, conn, "expense")
	conn.Exec(`INSERT INTO transactions (date, description) VALUES ('2026-09-05', 'Padaria')`)
	conn.Exec(`INSERT INTO splits (transaction_id, account_id, amount) VALUES (1, ?, -1500), (1, ?, 1500)`, assets, expenses)
	conn.Close()

	conn, err = Open(ctx, path)
	if err != nil {
		t.Fatalf("Open on M1 ledger: %v", err)
	}
	defer conn.Close()
	if v, err := schemaVersion(ctx, conn); err != nil || v < 3 {
		t.Fatalf("schema version = %d, %v", v, err)
	}
	var desc string
	var batch sql.NullInt64
	if err := conn.QueryRow(`SELECT description, import_batch_id FROM transactions WHERE id = 1`).Scan(&desc, &batch); err != nil {
		t.Fatal(err)
	}
	if desc != "Padaria" || batch.Valid {
		t.Errorf("transaction after migration = %q, %v", desc, batch)
	}
	var n int
	conn.QueryRow(`SELECT COUNT(*) FROM splits`).Scan(&n)
	if n != 2 {
		t.Errorf("splits after migration = %d, want 2", n)
	}
	if _, err := GetImportBatch(ctx, conn, 1); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("import tables not usable: %v", err)
	}
}

func TestRememberImportAccount(t *testing.T) {
	ctx := context.Background()
	c, _ := newLedger(t)
	a := bankAccount(t, c)
	res, err := c.Exec(`INSERT INTO accounts (parent_id, name, type) SELECT parent_id, 'Bank 2', 'asset' FROM accounts WHERE id = ?`, a)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := res.LastInsertId()
	write := func(f func(tx *sql.Tx) error) {
		t.Helper()
		tx, err := c.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		if err := f(tx); err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
	}
	if id, err := FindImportAccount(ctx, c, "ofx", "ACC-1"); err != nil || id != 0 {
		t.Fatalf("empty: %d %v", id, err)
	}
	write(func(tx *sql.Tx) error { return RememberImportAccount(ctx, tx, "ofx", a, "ACC-1") })
	if id, _ := FindImportAccount(ctx, c, "ofx", "ACC-1"); id != a {
		t.Errorf("found %d, want %d", id, a)
	}
	if id, _ := FindImportAccount(ctx, c, "other", "ACC-1"); id != 0 {
		t.Errorf("other source found %d", id)
	}
	// Same account, new identifier: replaced, not added.
	write(func(tx *sql.Tx) error { return RememberImportAccount(ctx, tx, "ofx", a, "ACC-2") })
	if ext, _ := ImportAccountRef(ctx, c, "ofx", a); ext != "ACC-2" {
		t.Errorf("ref = %q", ext)
	}
	if id, _ := FindImportAccount(ctx, c, "ofx", "ACC-1"); id != 0 {
		t.Errorf("old identifier still found %d", id)
	}
	// The same identifier remembered for a second account: the newest wins.
	write(func(tx *sql.Tx) error { return RememberImportAccount(ctx, tx, "ofx", b, "ACC-2") })
	if id, _ := FindImportAccount(ctx, c, "ofx", "ACC-2"); id != b {
		t.Errorf("found %d, want the newest %d", id, b)
	}
	// A remembered identifier is a hint: deleting the account drops it.
	if _, err := c.Exec(`DELETE FROM accounts WHERE id = ?`, b); err != nil {
		t.Fatal(err)
	}
	if id, _ := FindImportAccount(ctx, c, "ofx", "ACC-2"); id != a {
		t.Errorf("after delete found %d, want %d", id, a)
	}
}
