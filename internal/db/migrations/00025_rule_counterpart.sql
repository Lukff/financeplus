-- +goose Up
-- A rule can set the other account instead of tags and a payee: the line becomes a transfer
-- between the imported account and that one. No foreign key, like the other rule references: a
-- deleted account leaves the rule broken. Tags live in another table, so only the domain layer
-- refuses them together with the account.
ALTER TABLE categorization_rules ADD COLUMN set_counterpart_id INTEGER
    CHECK (set_counterpart_id IS NULL OR (set_payee_id IS NULL AND continue_matching = 0));

-- +goose Down
-- Migrations only go forward: a ledger holds real data and is never downgraded.
SELECT 1;
