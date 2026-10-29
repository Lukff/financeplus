-- +goose Up
-- Monthly budgets by tag (M5-S3). A row with month NULL is the default for every month; a row with a
-- month ('YYYY-MM') is an exception that replaces the default rows of the same tag for that month as
-- a whole. budget_accounts narrows a budget to some real accounts (no rows = every account). The
-- overlap rule for account sets (same month value, same tag) cannot be a key, so the domain checks
-- it and the integrity check reports a violation. rollover is unused (kept for the envelope idea).
CREATE TABLE budgets (
    id         INTEGER PRIMARY KEY,
    month      TEXT CHECK (month IS NULL
                           OR (length(month) = 7 AND substr(month, 5, 1) = '-'
                               AND CAST(substr(month, 1, 4) AS INTEGER) BETWEEN 1900 AND 9999
                               AND CAST(substr(month, 6, 2) AS INTEGER) BETWEEN 1 AND 12)),
    tag_id     INTEGER NOT NULL REFERENCES tags (id) ON DELETE RESTRICT,
    amount     INTEGER NOT NULL CHECK (amount > 0),
    rollover   INTEGER NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);

CREATE INDEX budgets_tag ON budgets (tag_id);
CREATE INDEX budgets_month ON budgets (month);

CREATE TABLE budget_accounts (
    budget_id  INTEGER NOT NULL REFERENCES budgets (id) ON DELETE CASCADE,
    account_id INTEGER NOT NULL REFERENCES accounts (id) ON DELETE RESTRICT,
    PRIMARY KEY (budget_id, account_id)
);

CREATE INDEX budget_accounts_account ON budget_accounts (account_id);

-- +goose Down
-- Migrations only go forward: a ledger holds real data and is never downgraded.
SELECT 1;
