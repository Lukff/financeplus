-- +goose NO TRANSACTION
-- +goose Up
-- A possible duplicate can be matched to the entry it repeats: the line is recorded with the new
-- outcome 'matched' and points to that transaction, which nothing changes. import_lines is rebuilt
-- because SQLite cannot alter a CHECK constraint; import_line_tags and import_line_links reference
-- it, so foreign keys are turned off around an explicit transaction, as the SQLite documentation
-- asks for table rebuilds (hence NO TRANSACTION). goose runs every statement on one connection.
PRAGMA foreign_keys = OFF;

BEGIN;

CREATE TABLE import_lines_new (
    id             INTEGER PRIMARY KEY AUTOINCREMENT,
    batch_id       INTEGER NOT NULL REFERENCES import_batches (id) ON DELETE RESTRICT,
    line_no        INTEGER NOT NULL CHECK (line_no >= 1),
    date           TEXT NOT NULL CHECK (date IS date(date, '+0 days')),
    time           TEXT CHECK (time IS NULL OR time IS strftime('%H:%M', time)),
    amount         INTEGER NOT NULL,
    description    TEXT NOT NULL DEFAULT '',
    external_id    TEXT CHECK (external_id IS NULL OR TRIM(external_id) <> ''),
    balance        INTEGER,
    fingerprint    TEXT NOT NULL CHECK (LENGTH(fingerprint) = 64),
    outcome        TEXT NOT NULL CHECK (outcome IN ('created', 'duplicate', 'skipped', 'matched')),
    -- Deleting the transaction (by the user or by an undo) keeps the line as the import record.
    transaction_id INTEGER REFERENCES transactions (id) ON DELETE SET NULL,
    assigned_payee_id INTEGER REFERENCES payees (id) ON DELETE SET NULL,
    suggested_tag_id INTEGER REFERENCES tags (id) ON DELETE SET NULL,
    suggestion_source TEXT CHECK (suggestion_source IS NULL OR suggestion_source IN ('rule', 'payee', 'history')),
    suggestion_confidence TEXT CHECK (suggestion_confidence IS NULL OR suggestion_confidence IN ('high', 'low')),
    assigned_counterpart_account_id INTEGER REFERENCES accounts (id) ON DELETE SET NULL,
    UNIQUE (batch_id, line_no)
);

INSERT INTO import_lines_new (id, batch_id, line_no, date, time, amount, description, external_id, balance,
    fingerprint, outcome, transaction_id, assigned_payee_id, suggested_tag_id, suggestion_source,
    suggestion_confidence, assigned_counterpart_account_id)
SELECT id, batch_id, line_no, date, time, amount, description, external_id, balance,
    fingerprint, outcome, transaction_id, assigned_payee_id, suggested_tag_id, suggestion_source,
    suggestion_confidence, assigned_counterpart_account_id
FROM import_lines;

INSERT INTO sqlite_sequence (name, seq)
SELECT 'import_lines_new', 0 WHERE NOT EXISTS (SELECT 1 FROM sqlite_sequence WHERE name = 'import_lines_new');

UPDATE sqlite_sequence
SET seq = MAX(seq, COALESCE((SELECT s.seq FROM sqlite_sequence s WHERE s.name = 'import_lines'), 0))
WHERE name = 'import_lines_new';

DROP TABLE import_lines;
ALTER TABLE import_lines_new RENAME TO import_lines;
CREATE INDEX import_lines_fingerprint ON import_lines (fingerprint);
CREATE INDEX import_lines_transaction ON import_lines (transaction_id);
CREATE INDEX import_lines_external_id ON import_lines (external_id);

-- Lines matched to an entry, counted apart from the created ones.
ALTER TABLE import_batches ADD COLUMN matched_count INTEGER NOT NULL DEFAULT 0 CHECK (matched_count >= 0);

COMMIT;

PRAGMA foreign_keys = ON;

-- +goose Down
-- Migrations only go forward: a ledger holds real data and is never downgraded.
SELECT 1;
