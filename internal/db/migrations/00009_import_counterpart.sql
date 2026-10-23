-- +goose Up
-- Transfers between the user's own accounts chosen during the import review. An import line the
-- user pointed at another real account (a Pix from one bank to another, say) creates a two-split
-- transfer between the target account and that account instead of an Income/Expenses entry; the
-- line records the account the import itself chose, so the undo does not count it as a later edit
-- (like assigned_payee_id). NULL for every other line.
--
-- Deleting the account (possible only once it has no splits, for example after the undo) clears
-- the record (SET NULL): the line stays as the import record.
ALTER TABLE import_lines ADD COLUMN assigned_counterpart_account_id INTEGER REFERENCES accounts (id) ON DELETE SET NULL;

-- +goose Down
-- Migrations only go forward: a ledger holds real data and is never downgraded.
SELECT 1;
