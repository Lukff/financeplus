-- +goose Up
-- Statement imports: each import is a batch (what file, which account, what came out of it) and
-- keeps its normalized lines with the fingerprint and outcome, so an import is traceable and
-- can be undone as a unit.
CREATE TABLE import_batches (
    id              INTEGER PRIMARY KEY AUTOINCREMENT,
    source          TEXT NOT NULL CHECK (TRIM(source) <> ''),
    file_name       TEXT NOT NULL DEFAULT '',
    file_sha256     TEXT NOT NULL CHECK (LENGTH(file_sha256) = 64),
    account_id      INTEGER NOT NULL REFERENCES accounts (id) ON DELETE RESTRICT,
    period_start    TEXT CHECK (period_start IS NULL OR period_start IS date(period_start, '+0 days')),
    period_end      TEXT CHECK (period_end IS NULL OR period_end IS date(period_end, '+0 days')),
    created_count   INTEGER NOT NULL DEFAULT 0 CHECK (created_count >= 0),
    duplicate_count INTEGER NOT NULL DEFAULT 0 CHECK (duplicate_count >= 0),
    skipped_count   INTEGER NOT NULL DEFAULT 0 CHECK (skipped_count >= 0),
    created_at      TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);

CREATE INDEX import_batches_account ON import_batches (account_id);
-- Spots the same file imported twice into the same account.
CREATE INDEX import_batches_file ON import_batches (account_id, file_sha256);

CREATE TABLE import_lines (
    id             INTEGER PRIMARY KEY AUTOINCREMENT,
    batch_id       INTEGER NOT NULL REFERENCES import_batches (id) ON DELETE RESTRICT,
    -- Position in the file, starting at 1.
    line_no        INTEGER NOT NULL CHECK (line_no >= 1),
    date           TEXT NOT NULL CHECK (date IS date(date, '+0 days')),
    time           TEXT CHECK (time IS NULL OR time IS strftime('%H:%M', time)),
    -- Signed centavos from the account's perspective.
    amount         INTEGER NOT NULL,
    -- Exactly as in the file.
    description    TEXT NOT NULL DEFAULT '',
    external_id    TEXT CHECK (external_id IS NULL OR TRIM(external_id) <> ''),
    balance        INTEGER,
    fingerprint    TEXT NOT NULL CHECK (LENGTH(fingerprint) = 64),
    outcome        TEXT NOT NULL CHECK (outcome IN ('created', 'duplicate', 'skipped')),
    -- Deleting the transaction (by the user or by an undo) keeps the line as the import record.
    transaction_id INTEGER REFERENCES transactions (id) ON DELETE SET NULL,
    UNIQUE (batch_id, line_no)
);

CREATE INDEX import_lines_fingerprint ON import_lines (fingerprint);
CREATE INDEX import_lines_transaction ON import_lines (transaction_id);

ALTER TABLE transactions ADD COLUMN import_batch_id INTEGER REFERENCES import_batches (id) ON DELETE RESTRICT;
CREATE INDEX transactions_import_batch ON transactions (import_batch_id);

-- +goose Down
-- Migrations only go forward: a ledger holds real data and is never downgraded.
SELECT 1;
