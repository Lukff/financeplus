-- +goose Up
-- An installment plan an import created from the marker of a line (M4-S7, "Criar parcelamento"): the
-- undo of the batch removes the plan again when nothing but its forecasts is left.
CREATE TABLE import_created_plans (
    plan_id  INTEGER PRIMARY KEY REFERENCES installment_plans (id) ON DELETE CASCADE,
    batch_id INTEGER NOT NULL REFERENCES import_batches (id) ON DELETE CASCADE
);

CREATE INDEX import_created_plans_batch ON import_created_plans (batch_id);

-- +goose Down
-- Migrations only go forward: a ledger holds real data and is never downgraded.
SELECT 1;
