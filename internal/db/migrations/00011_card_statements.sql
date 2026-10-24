-- +goose Up
-- Card statements (faturas). A statement is derived from the card's closing and due days and the
-- transaction dates, so a row exists only for what cannot be derived: the closing and due dates
-- an imported invoice stated (they win over the computed ones). One row per card and closing
-- month ("YYYY-MM"). Payment links come with M4-S2.
CREATE TABLE card_statements (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    account_id    INTEGER NOT NULL REFERENCES accounts (id) ON DELETE RESTRICT,
    closing_month TEXT NOT NULL CHECK (closing_month = strftime('%Y-%m', closing_month || '-01')),
    closing_date  TEXT NOT NULL CHECK (closing_date IS date(closing_date, '+0 days')),
    due_date      TEXT CHECK (due_date IS NULL OR due_date IS date(due_date, '+0 days')),
    created_at    TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    updated_at    TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    UNIQUE (account_id, closing_month)
);

-- +goose Down
-- Migrations only go forward: a ledger holds real data and is never downgraded.
SELECT 1;
