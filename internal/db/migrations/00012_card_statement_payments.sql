-- +goose Up
-- Payments of card statements (M4-S2). A payment is an ordinary transfer into the card; this table
-- only links it to the statement (card and closing month) it pays. One transaction pays one
-- statement; a statement can have several payments (partial payments). Deleting the transfer
-- clears the link (CASCADE), deleting the link never touches the transfer.
CREATE TABLE card_statement_payments (
    id             INTEGER PRIMARY KEY AUTOINCREMENT,
    account_id     INTEGER NOT NULL REFERENCES accounts (id) ON DELETE RESTRICT,
    closing_month  TEXT NOT NULL CHECK (closing_month = strftime('%Y-%m', closing_month || '-01')),
    transaction_id INTEGER NOT NULL UNIQUE REFERENCES transactions (id) ON DELETE CASCADE,
    created_at     TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);

CREATE INDEX card_statement_payments_statement ON card_statement_payments (account_id, closing_month);

-- +goose Down
-- Migrations only go forward: a ledger holds real data and is never downgraded.
SELECT 1;
