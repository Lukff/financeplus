-- +goose Up
-- The external account identifier a statement file carries (OFX ACCTID), remembered per source
-- and target account, so the next file with the same identifier suggests the same account.
-- It is a hint, not history: deleting the account drops it.
CREATE TABLE import_account_refs (
    source              TEXT NOT NULL CHECK (TRIM(source) <> ''),
    account_id          INTEGER NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    external_account_id TEXT NOT NULL CHECK (TRIM(external_account_id) <> ''),
    updated_at          TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    PRIMARY KEY (source, account_id)
);

CREATE INDEX import_account_refs_external ON import_account_refs (source, external_account_id);

-- Transfer pairs are found by the external ID of lines imported into other accounts.
CREATE INDEX import_lines_external_id ON import_lines (external_id);

-- +goose Down
-- Migrations only go forward: a ledger holds real data and is never downgraded.
SELECT 1;
