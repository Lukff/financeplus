-- +goose Up
-- A forecast occurrence an import line replaced (M4-S7): the import promotes the forecast to the
-- real transaction instead of creating a duplicate. This table keeps what the forecast was (date,
-- description, payee, the amounts and estimated flags of its two splits, the tags of its tagged
-- split) so undoing the import can turn it back into the forecast it was.
CREATE TABLE import_promotions (
    transaction_id       INTEGER PRIMARY KEY REFERENCES transactions (id) ON DELETE CASCADE,
    batch_id             INTEGER NOT NULL REFERENCES import_batches (id) ON DELETE CASCADE,
    original_date        TEXT NOT NULL,
    original_time        TEXT,
    original_description TEXT NOT NULL,
    original_payee_id    INTEGER,
    split_a_id           INTEGER NOT NULL,
    split_a_amount       INTEGER,
    split_a_estimated    INTEGER NOT NULL DEFAULT 0,
    split_b_id           INTEGER NOT NULL,
    split_b_amount       INTEGER,
    split_b_estimated    INTEGER NOT NULL DEFAULT 0,
    -- The split that carries the tags (0 when the transaction has none) and the tags it had, as ids
    -- joined by commas.
    tagged_split_id      INTEGER NOT NULL DEFAULT 0,
    original_tags        TEXT NOT NULL DEFAULT ''
);

CREATE INDEX import_promotions_batch ON import_promotions (batch_id);

-- +goose Down
-- Migrations only go forward: a ledger holds real data and is never downgraded.
SELECT 1;
