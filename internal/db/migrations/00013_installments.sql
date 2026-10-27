-- +goose Up
-- Installment purchases on a credit card (M4-S3). Each installment is its own transaction in the
-- statement it is billed in (spending is recognized per installment, as the bank bills); the plan
-- ties them together. The first installments are posted when their date has come, the rest are
-- forecast entries. A discount the bank gives for anticipating installments is its own transaction
-- of the plan, with no installment number.
CREATE TABLE installment_plans (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    account_id    INTEGER NOT NULL REFERENCES accounts (id) ON DELETE RESTRICT,
    purchase_date TEXT NOT NULL CHECK (purchase_date IS date(purchase_date, '+0 days')),
    count         INTEGER NOT NULL CHECK (count BETWEEN 1 AND 48),
    total         INTEGER NOT NULL CHECK (total > 0),
    description   TEXT NOT NULL CHECK (TRIM(description) <> ''),
    payee_id      INTEGER REFERENCES payees (id) ON DELETE SET NULL,
    -- 1 once the remaining installments were cancelled.
    ended         INTEGER NOT NULL DEFAULT 0 CHECK (ended IN (0, 1)),
    created_at    TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);

CREATE INDEX installment_plans_account ON installment_plans (account_id);

-- The tags the plan gives its installments (at most one per tree, enforced by the domain layer);
-- a tag that is deleted leaves the plan.
CREATE TABLE installment_plan_tags (
    plan_id INTEGER NOT NULL REFERENCES installment_plans (id) ON DELETE CASCADE,
    tag_id  INTEGER NOT NULL REFERENCES tags (id) ON DELETE CASCADE,
    PRIMARY KEY (plan_id, tag_id)
);

ALTER TABLE transactions ADD COLUMN installment_plan_id INTEGER REFERENCES installment_plans (id) ON DELETE SET NULL;
-- NULL for a transaction that is not an installment (and for the discount of a plan).
ALTER TABLE transactions ADD COLUMN installment_no INTEGER CHECK (installment_no IS NULL OR installment_no BETWEEN 1 AND 48);
CREATE INDEX transactions_installment_plan ON transactions (installment_plan_id);

-- +goose Down
-- Migrations only go forward: a ledger holds real data and is never downgraded.
SELECT 1;
