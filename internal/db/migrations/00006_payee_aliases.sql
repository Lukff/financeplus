-- +goose Up
-- Payee aliases: text patterns that point an imported line at a payee. The pattern is stored
-- normalized (see bookkeeping.MatchKey: trimmed, whitespace collapsed, lowercase, installment
-- suffix removed); the transactions themselves keep their raw description. Deleting an alias never
-- touches transactions that already carry the payee.
CREATE TABLE payee_aliases (
    id                    INTEGER PRIMARY KEY AUTOINCREMENT,
    pattern               TEXT NOT NULL CHECK (TRIM(pattern) <> ''),
    match_type            TEXT NOT NULL CHECK (match_type IN ('equals', 'starts_with', 'contains')),
    payee_id              INTEGER NOT NULL REFERENCES payees (id) ON DELETE RESTRICT,
    -- The import that created the alias, when it came from one. Batches are never deleted (an undo
    -- keeps them as history); SET NULL is only a safety net.
    created_from_batch_id INTEGER REFERENCES import_batches (id) ON DELETE SET NULL,
    created_at            TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    UNIQUE (pattern, match_type)
);

CREATE INDEX payee_aliases_payee ON payee_aliases (payee_id);

-- The payee an import gave the transaction of a line. The undo compares it with the transaction's
-- current payee, so a payee assigned during the import does not count as an edit made afterwards.
ALTER TABLE import_lines ADD COLUMN assigned_payee_id INTEGER REFERENCES payees (id) ON DELETE SET NULL;

-- +goose Down
-- Migrations only go forward: a ledger holds real data and is never downgraded.
SELECT 1;
