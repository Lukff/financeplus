-- +goose Up
-- Scheduled transactions (M4-S6): what repeats (rent, salary, subscriptions, bills). A schedule
-- holds the template of one entry (from -> to, like the entry forms), a recurrence rule and how the
-- date adjusts to business days. Its occurrences are forecast transactions, materialized for a
-- rolling horizon; realizing one turns it into a posted transaction that keeps the link.
CREATE TABLE scheduled_transactions (
    id                INTEGER PRIMARY KEY AUTOINCREMENT,
    name              TEXT NOT NULL CHECK (TRIM(name) <> ''),
    description       TEXT NOT NULL CHECK (TRIM(description) <> ''),
    kind              TEXT NOT NULL CHECK (kind IN ('expense', 'income', 'transfer')),
    from_account_id   INTEGER NOT NULL REFERENCES accounts (id) ON DELETE RESTRICT,
    to_account_id     INTEGER NOT NULL REFERENCES accounts (id) ON DELETE RESTRICT,
    -- fixed: the amount is certain; estimated: a guess (variable bills); unknown: not defined yet.
    amount_state      TEXT NOT NULL CHECK (amount_state IN ('fixed', 'estimated', 'unknown')),
    amount            INTEGER CHECK (amount IS NULL OR amount > 0),
    payee_id          INTEGER REFERENCES payees (id) ON DELETE SET NULL,
    -- schedule.Rule as JSON (day and month parts, start, until, count).
    rule              TEXT NOT NULL CHECK (TRIM(rule) <> ''),
    adjust            TEXT NOT NULL DEFAULT 'none' CHECK (adjust IN ('none', 'previous', 'next')),
    paused            INTEGER NOT NULL DEFAULT 0 CHECK (paused IN (0, 1)),
    -- Occurrences up to this date (inclusive) were already generated; empty before the first run.
    generated_through TEXT NOT NULL DEFAULT '',
    created_at        TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    CHECK ((amount_state = 'unknown') = (amount IS NULL))
);

CREATE TABLE scheduled_transaction_tags (
    schedule_id INTEGER NOT NULL REFERENCES scheduled_transactions (id) ON DELETE CASCADE,
    tag_id      INTEGER NOT NULL REFERENCES tags (id) ON DELETE CASCADE,
    PRIMARY KEY (schedule_id, tag_id)
);

-- Occurrences the user skipped: regeneration never brings them back.
CREATE TABLE scheduled_skips (
    schedule_id INTEGER NOT NULL REFERENCES scheduled_transactions (id) ON DELETE CASCADE,
    nominal     TEXT NOT NULL CHECK (nominal IS date(nominal, '+0 days')),
    PRIMARY KEY (schedule_id, nominal)
);

-- The schedule an occurrence came from and the nominal date the rule gave it (the transaction's own
-- date may be adjusted to a business day or changed by the user). Deleting the schedule leaves the
-- realized transactions, detached.
ALTER TABLE transactions ADD COLUMN schedule_id INTEGER REFERENCES scheduled_transactions (id) ON DELETE SET NULL;
ALTER TABLE transactions ADD COLUMN schedule_nominal TEXT;
CREATE UNIQUE INDEX transactions_schedule_occurrence ON transactions (schedule_id, schedule_nominal)
    WHERE schedule_id IS NOT NULL AND schedule_nominal IS NOT NULL;

-- +goose Down
-- Migrations only go forward: a ledger holds real data and is never downgraded.
SELECT 1;
