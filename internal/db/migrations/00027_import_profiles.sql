-- +goose Up
-- A saved column mapping of the generic CSV importer, suggested for a file with the same header.
-- settings is the mapping's JSON document; layout_key identifies the header it was made for (the
-- cells trimmed, lower-cased and joined). last_account_id is the account the profile imported into
-- last: a hint, so deleting the account only forgets it.
CREATE TABLE import_profiles (
    id              INTEGER PRIMARY KEY,
    name            TEXT NOT NULL CHECK (TRIM(name) <> ''),
    settings        TEXT NOT NULL CHECK (json_valid(settings)),
    layout_key      TEXT NOT NULL,
    last_account_id INTEGER REFERENCES accounts (id) ON DELETE SET NULL,
    created_at      TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    updated_at      TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);

CREATE UNIQUE INDEX import_profiles_name ON import_profiles (LOWER(name));
CREATE INDEX import_profiles_layout ON import_profiles (layout_key);

-- The profile a batch was read with. Two profiles of the CSV source count as two sources when a
-- line looks like one imported earlier; a deleted profile leaves its batches with none.
ALTER TABLE import_batches ADD COLUMN profile_id INTEGER REFERENCES import_profiles (id) ON DELETE SET NULL;

-- +goose Down
-- Migrations only go forward: a ledger holds real data and is never downgraded.
SELECT 1;
