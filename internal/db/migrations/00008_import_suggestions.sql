-- +goose Up
-- History suggestions (M2-S8). Each import line that created a transaction records the category
-- suggested for it when it was imported: the tag, where it came from (a rule, the payee's history
-- or the description's history) and how confident it was. The to-review list (M2-S9) uses them to
-- offer the suggestion again for the transactions that are still uncategorized.
--
-- Deleting the suggested tag clears the suggestion (SET NULL); the source and confidence then say
-- nothing and are ignored. Whether the suggestion was accepted is not stored: the transaction's own
-- tags say it.
ALTER TABLE import_lines ADD COLUMN suggested_tag_id INTEGER REFERENCES tags (id) ON DELETE SET NULL;
ALTER TABLE import_lines ADD COLUMN suggestion_source TEXT
    CHECK (suggestion_source IS NULL OR suggestion_source IN ('rule', 'payee', 'history'));
ALTER TABLE import_lines ADD COLUMN suggestion_confidence TEXT
    CHECK (suggestion_confidence IS NULL OR suggestion_confidence IN ('high', 'low'));

-- +goose Down
-- Migrations only go forward: a ledger holds real data and is never downgraded.
SELECT 1;
