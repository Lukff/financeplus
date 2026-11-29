-- +goose Up
-- A transfer link also removes the earlier transaction's payee (transfers have none); the undo
-- restores it from here. NULL: there was none, or the link predates this column (the payee then
-- stayed on the transaction).
ALTER TABLE import_line_links ADD COLUMN previous_payee_id INTEGER REFERENCES payees (id) ON DELETE SET NULL;

-- +goose Down
-- Migrations only go forward: a ledger holds real data and is never downgraded.
SELECT 1;
