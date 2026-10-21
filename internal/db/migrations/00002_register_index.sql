-- +goose Up
-- The account register scans one account's splits in transaction order; this covering index
-- lets it read id and amount without touching the table.
CREATE INDEX splits_account_register ON splits (account_id, transaction_id, amount);

-- +goose Down
-- Migrations only go forward: a ledger holds real data and is never downgraded.
SELECT 1;
