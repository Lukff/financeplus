-- +goose Up

-- Schema v1. Money is INTEGER centavos; business dates are TEXT YYYY-MM-DD; times are TEXT HH:MM;
-- audit timestamps are UTC RFC 3339 text. Constraints here are the second line of defense: the
-- domain layer (internal/bookkeeping) validates first.

CREATE TABLE meta (
    key   TEXT PRIMARY KEY CHECK (TRIM(key) <> ''),
    value TEXT NOT NULL
);

-- ledger_id and display_name are written when the ledger is created (db.Create).
INSERT INTO meta (key, value) VALUES ('change_counter', '0');

CREATE TABLE accounts (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    -- NULL only for the five root accounts.
    parent_id   INTEGER REFERENCES accounts (id) ON DELETE RESTRICT,
    name        TEXT NOT NULL CHECK (TRIM(name) <> ''),
    type        TEXT NOT NULL CHECK (type IN ('asset', 'liability', 'income', 'expense', 'equity')),
    subtype     TEXT CHECK (subtype IS NULL OR TRIM(subtype) <> ''),
    placeholder INTEGER NOT NULL DEFAULT 0 CHECK (placeholder IN (0, 1)),
    hidden      INTEGER NOT NULL DEFAULT 0 CHECK (hidden IN (0, 1)),
    closed      INTEGER NOT NULL DEFAULT 0 CHECK (closed IN (0, 1)),
    closing_day INTEGER CHECK (closing_day IS NULL OR closing_day BETWEEN 1 AND 31),
    due_day     INTEGER CHECK (due_day IS NULL OR due_day BETWEEN 1 AND 31),
    created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    updated_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);

-- Sibling names are unique (roots included, hence the COALESCE).
CREATE UNIQUE INDEX accounts_sibling_name ON accounts (COALESCE(parent_id, 0), name COLLATE NOCASE);
CREATE INDEX accounts_parent ON accounts (parent_id);

CREATE TABLE payees (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    name       TEXT NOT NULL CHECK (TRIM(name) <> ''),
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);

CREATE UNIQUE INDEX payees_name ON payees (name COLLATE NOCASE);

CREATE TABLE transactions (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    date        TEXT NOT NULL CHECK (date IS date(date, '+0 days')),
    time        TEXT CHECK (time IS NULL OR time IS strftime('%H:%M', time)),
    description TEXT NOT NULL DEFAULT '',
    payee_id    INTEGER REFERENCES payees (id) ON DELETE RESTRICT,
    notes       TEXT NOT NULL DEFAULT '',
    status      TEXT NOT NULL DEFAULT 'posted' CHECK (status IN ('posted', 'forecast')),
    created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    updated_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);

-- Registers order by date, time (NULLs last), id.
CREATE INDEX transactions_order ON transactions (date, time, id);
CREATE INDEX transactions_payee ON transactions (payee_id);

CREATE TABLE splits (
    id               INTEGER PRIMARY KEY AUTOINCREMENT,
    transaction_id   INTEGER NOT NULL REFERENCES transactions (id) ON DELETE CASCADE,
    -- Deleting an account with history is an explicit domain operation, never a cascade.
    account_id       INTEGER NOT NULL REFERENCES accounts (id) ON DELETE RESTRICT,
    -- Debits positive, credits negative. NULL only on forecast entries (variable bills).
    amount           INTEGER,
    amount_estimated INTEGER NOT NULL DEFAULT 0 CHECK (amount_estimated IN (0, 1)),
    currency         TEXT NOT NULL DEFAULT 'BRL' CHECK (TRIM(currency) <> ''),
    memo             TEXT NOT NULL DEFAULT '',
    reconcile_state  TEXT NOT NULL DEFAULT 'none' CHECK (reconcile_state IN ('none', 'cleared', 'reconciled')),
    reconcile_date   TEXT CHECK (reconcile_date IS NULL OR reconcile_date IS date(reconcile_date, '+0 days')),
    CHECK (amount_estimated = 0 OR amount IS NOT NULL),
    CHECK (reconcile_state <> 'reconciled' OR reconcile_date IS NOT NULL)
);

CREATE INDEX splits_transaction ON splits (transaction_id);
CREATE INDEX splits_account ON splits (account_id);

-- A posted split must have an amount. SQLite CHECKs cannot look at another table, so the
-- transaction status is checked by triggers (standard SQLite, nothing driver-specific).
-- +goose StatementBegin
CREATE TRIGGER splits_posted_amount_insert BEFORE INSERT ON splits
WHEN NEW.amount IS NULL AND (SELECT status FROM transactions WHERE id = NEW.transaction_id) = 'posted'
BEGIN
    SELECT RAISE(ABORT, 'posted split without amount');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER splits_posted_amount_update BEFORE UPDATE OF amount ON splits
WHEN NEW.amount IS NULL AND (SELECT status FROM transactions WHERE id = NEW.transaction_id) = 'posted'
BEGIN
    SELECT RAISE(ABORT, 'posted split without amount');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER transactions_posted_amount BEFORE UPDATE OF status ON transactions
WHEN NEW.status = 'posted'
    AND EXISTS (SELECT 1 FROM splits WHERE transaction_id = NEW.id AND amount IS NULL)
BEGIN
    SELECT RAISE(ABORT, 'posted split without amount');
END;
-- +goose StatementEnd

CREATE TABLE tag_groups (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    name       TEXT NOT NULL CHECK (TRIM(name) <> ''),
    -- The seeded Category group has kind 'category' and is found by it, so renaming is safe.
    kind       TEXT NOT NULL DEFAULT 'custom' CHECK (kind IN ('category', 'custom')),
    exclusive  INTEGER NOT NULL DEFAULT 0 CHECK (exclusive IN (0, 1)),
    sort_order INTEGER NOT NULL DEFAULT 0,
    CHECK (kind <> 'category' OR exclusive = 1)
);

CREATE UNIQUE INDEX tag_groups_name ON tag_groups (name COLLATE NOCASE);
CREATE UNIQUE INDEX tag_groups_category ON tag_groups (kind) WHERE kind = 'category';

CREATE TABLE tags (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    group_id   INTEGER NOT NULL REFERENCES tag_groups (id) ON DELETE RESTRICT,
    parent_id  INTEGER,
    name       TEXT NOT NULL CHECK (TRIM(name) <> ''),
    -- Top-level tags only; children inherit the color of their root tag.
    color_slot INTEGER CHECK (color_slot IS NULL OR color_slot BETWEEN 1 AND 8),
    icon       TEXT,
    hidden     INTEGER NOT NULL DEFAULT 0 CHECK (hidden IN (0, 1)),
    CHECK (parent_id IS NULL OR color_slot IS NULL),
    UNIQUE (id, group_id),
    -- A child lives in its parent's group.
    FOREIGN KEY (parent_id, group_id) REFERENCES tags (id, group_id) ON DELETE RESTRICT
);

CREATE UNIQUE INDEX tags_sibling_name ON tags (group_id, COALESCE(parent_id, 0), name COLLATE NOCASE);

CREATE TABLE split_tags (
    split_id        INTEGER NOT NULL REFERENCES splits (id) ON DELETE CASCADE,
    tag_id          INTEGER NOT NULL,
    -- Copied from the tag and its group so a partial unique index can enforce exclusivity.
    group_id        INTEGER NOT NULL,
    exclusive_group INTEGER NOT NULL CHECK (exclusive_group IN (0, 1)),
    PRIMARY KEY (split_id, tag_id),
    FOREIGN KEY (tag_id, group_id) REFERENCES tags (id, group_id) ON DELETE RESTRICT
);

CREATE UNIQUE INDEX split_tags_exclusive ON split_tags (split_id, group_id) WHERE exclusive_group = 1;
CREATE INDEX split_tags_tag ON split_tags (tag_id);

-- Seed: the five root accounts. Income and Expenses receive splits directly; the others are
-- containers (Equity gets its Opening Balances subaccount when the first account is created).
INSERT INTO accounts (name, type, placeholder) VALUES
    ('Assets', 'asset', 1),
    ('Liabilities', 'liability', 1),
    ('Income', 'income', 0),
    ('Expenses', 'expense', 0),
    ('Equity', 'equity', 1);

-- Seed: the exclusive Category tag group (no tags).
INSERT INTO tag_groups (name, kind, exclusive, sort_order) VALUES ('Category', 'category', 1, 0);

-- +goose Down
-- Migrations only go forward: a ledger holds real data and is never downgraded.
SELECT 1;
