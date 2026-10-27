-- +goose Up
-- Suggestions of recurring charges the user turned down (M4-S8): detection never offers them again,
-- until the user brings them back. The key identifies the series (payee or description, kind and
-- interval); the label is what the suggestion was called, for the list of dismissed ones.
CREATE TABLE schedule_suggestion_dismissals (
    key        TEXT PRIMARY KEY CHECK (TRIM(key) <> ''),
    label      TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);

-- +goose Down
-- Migrations only go forward: a ledger holds real data and is never downgraded.
SELECT 1;
