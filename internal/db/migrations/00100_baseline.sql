-- +goose Up

-- Baseline of the ledger schema. Money is INTEGER centavos; business dates are TEXT YYYY-MM-DD;
-- times are TEXT HH:MM; audit timestamps are UTC RFC 3339 text. Constraints here are the second
-- line of defense: the domain layer (internal/bookkeeping) validates first.
--
-- Numbered above every pre-release migration, so a ledger left by a development build is told
-- apart and refused instead of being taken for a current one.

CREATE TABLE meta (
    key   TEXT PRIMARY KEY CHECK (TRIM(key) <> ''),
    value TEXT NOT NULL
);

-- ledger_id and display_name are written when the ledger is created (db.Create).
INSERT INTO meta (key, value) VALUES ('change_counter', '0'), ('currency', 'BRL');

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
    updated_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    currency    TEXT NOT NULL DEFAULT 'BRL' CHECK (TRIM(currency) <> '')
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
    updated_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    import_batch_id     INTEGER REFERENCES import_batches (id) ON DELETE RESTRICT,
    -- NULL for a transaction that is not part of a plan; the discount of a plan has no number.
    installment_plan_id INTEGER REFERENCES installment_plans (id) ON DELETE SET NULL,
    installment_no      INTEGER CHECK (installment_no IS NULL OR installment_no BETWEEN 1 AND 48),
    -- The schedule an occurrence came from and the date its rule gave it (the transaction's own date
    -- may be adjusted or changed). Deleting the schedule leaves the realized transactions, detached.
    schedule_id         INTEGER REFERENCES scheduled_transactions (id) ON DELETE SET NULL,
    schedule_nominal    TEXT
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
    memo             TEXT NOT NULL DEFAULT '',
    reconcile_state  TEXT NOT NULL DEFAULT 'none' CHECK (reconcile_state IN ('none', 'cleared', 'reconciled')),
    reconcile_date   TEXT CHECK (reconcile_date IS NULL OR reconcile_date IS date(reconcile_date, '+0 days')),
    -- The amount in the account's own currency; NULL only on forecast entries.
    quantity         INTEGER,
    CHECK (amount_estimated = 0 OR amount IS NOT NULL),
    CHECK (reconcile_state <> 'reconciled' OR reconcile_date IS NOT NULL)
);

CREATE INDEX splits_transaction ON splits (transaction_id);

CREATE INDEX splits_account ON splits (account_id);

-- A posted split must have an amount and a quantity. SQLite CHECKs cannot look at another table,
-- so the transaction status is checked by triggers (standard SQLite, nothing driver-specific).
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

-- The account register scans one account's splits in transaction order; this covering index lets
-- it read id and amount without touching the table.
CREATE INDEX splits_account_register ON splits (account_id, transaction_id, amount);

-- Statement imports: each import is a batch (what file, which account, what came out of it) and
-- keeps its normalized lines with the fingerprint and outcome, so it is traceable and can be
-- undone as a unit.
CREATE TABLE import_batches (
    id              INTEGER PRIMARY KEY AUTOINCREMENT,
    source          TEXT NOT NULL CHECK (TRIM(source) <> ''),
    file_name       TEXT NOT NULL DEFAULT '',
    file_sha256     TEXT NOT NULL CHECK (LENGTH(file_sha256) = 64),
    account_id      INTEGER NOT NULL REFERENCES accounts (id) ON DELETE RESTRICT,
    period_start    TEXT CHECK (period_start IS NULL OR period_start IS date(period_start, '+0 days')),
    period_end      TEXT CHECK (period_end IS NULL OR period_end IS date(period_end, '+0 days')),
    created_count   INTEGER NOT NULL DEFAULT 0 CHECK (created_count >= 0),
    duplicate_count INTEGER NOT NULL DEFAULT 0 CHECK (duplicate_count >= 0),
    skipped_count   INTEGER NOT NULL DEFAULT 0 CHECK (skipped_count >= 0),
    created_at      TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    -- Marks the batch as undone (once only); deduplication ignores the lines of undone batches.
    undone_at       TEXT CHECK (undone_at IS NULL OR undone_at IS strftime('%Y-%m-%dT%H:%M:%SZ', undone_at)),
    -- Lines matched to an entry, counted apart from the created ones.
    matched_count   INTEGER NOT NULL DEFAULT 0 CHECK (matched_count >= 0),
    -- The profile a batch was read with; two profiles of the CSV source count as two sources.
    profile_id      INTEGER REFERENCES import_profiles (id) ON DELETE SET NULL
);

CREATE INDEX import_batches_account ON import_batches (account_id);

-- Spots the same file imported twice into the same account.
CREATE INDEX import_batches_file ON import_batches (account_id, file_sha256);

CREATE INDEX transactions_import_batch ON transactions (import_batch_id);

-- The external account identifier a statement file carries (OFX ACCTID), remembered per source and
-- account to suggest the account of the next file. A hint, not history.
CREATE TABLE import_account_refs (
    source              TEXT NOT NULL CHECK (TRIM(source) <> ''),
    account_id          INTEGER NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    external_account_id TEXT NOT NULL CHECK (TRIM(external_account_id) <> ''),
    updated_at          TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    PRIMARY KEY (source, account_id)
);

CREATE INDEX import_account_refs_external ON import_account_refs (source, external_account_id);

-- A line linked as a transfer changed an earlier transaction instead of creating one: the split
-- that moved to the batch's account, and where it was before, so the undo can put it back.
CREATE TABLE import_line_links (
    line_id             INTEGER PRIMARY KEY REFERENCES import_lines (id) ON DELETE CASCADE,
    split_id            INTEGER REFERENCES splits (id) ON DELETE SET NULL,
    previous_account_id INTEGER REFERENCES accounts (id) ON DELETE SET NULL,
    -- A transfer has no payee; the undo restores the earlier one from here.
    previous_payee_id   INTEGER REFERENCES payees (id) ON DELETE SET NULL
);

CREATE TABLE import_line_link_tags (
    line_id INTEGER NOT NULL REFERENCES import_line_links (line_id) ON DELETE CASCADE,
    tag_id  INTEGER NOT NULL REFERENCES tags (id) ON DELETE CASCADE,
    PRIMARY KEY (line_id, tag_id)
);

-- Text patterns that point an imported line at a payee, stored normalized
-- (bookkeeping.MatchKey). Deleting an alias never touches transactions that carry the payee.
CREATE TABLE payee_aliases (
    id                    INTEGER PRIMARY KEY AUTOINCREMENT,
    pattern               TEXT NOT NULL CHECK (TRIM(pattern) <> ''),
    match_type            TEXT NOT NULL CHECK (match_type IN ('equals', 'starts_with', 'contains')),
    payee_id              INTEGER NOT NULL REFERENCES payees (id) ON DELETE RESTRICT,
    -- The import that created the alias, when it came from one. Batches are never deleted (an undo
    -- keeps them as history); SET NULL is only a safety net.
    created_from_batch_id INTEGER REFERENCES import_batches (id) ON DELETE SET NULL,
    created_at            TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    UNIQUE (pattern, match_type)
);

CREATE INDEX payee_aliases_payee ON payee_aliases (payee_id);

-- Rules run in priority order (1 first, ties by id): the first match wins unless it is a "continue"
-- rule. The tag, payee and account references carry no foreign key on purpose: deleting one must
-- neither be blocked by a rule nor silently drop it; a rule whose reference is gone is shown as
-- broken and skipped. Ids are AUTOINCREMENT, so a broken rule can never point at another row.
CREATE TABLE categorization_rules (
    id                INTEGER PRIMARY KEY AUTOINCREMENT,
    name              TEXT NOT NULL CHECK (TRIM(name) <> ''),
    priority          INTEGER NOT NULL CHECK (priority >= 1),
    enabled           INTEGER NOT NULL DEFAULT 1 CHECK (enabled IN (0, 1)),
    continue_matching INTEGER NOT NULL DEFAULT 0 CHECK (continue_matching IN (0, 1)),
    -- Conditions.
    description_op    TEXT CHECK (description_op IS NULL OR description_op IN ('contains', 'starts_with', 'equals')),
    description_value TEXT,
    payee_id          INTEGER,
    -- Absolute amount range in centavos, inclusive; either end may be open.
    amount_min        INTEGER CHECK (amount_min IS NULL OR amount_min >= 0),
    amount_max        INTEGER CHECK (amount_max IS NULL OR amount_max >= 0),
    -- in: money coming into the account (positive line); out: leaving it.
    direction         TEXT CHECK (direction IS NULL OR direction IN ('in', 'out')),
    -- The real account the line belongs to (the import's target account).
    account_id        INTEGER,
    -- Actions.
    set_payee_id      INTEGER,
    created_at        TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    updated_at        TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    -- The other account: the line becomes a transfer, so no payee and no "continue". No foreign
    -- key, like the other references.
    set_counterpart_id INTEGER
    CHECK (set_counterpart_id IS NULL OR (set_payee_id IS NULL AND continue_matching = 0)),
    CHECK ((description_op IS NULL) = (description_value IS NULL)),
    CHECK (description_value IS NULL OR TRIM(description_value) <> ''),
    CHECK (amount_min IS NULL OR amount_max IS NULL OR amount_min <= amount_max)
);

CREATE INDEX categorization_rules_order ON categorization_rules (priority, id);

CREATE TABLE categorization_rule_tags (
    rule_id INTEGER NOT NULL REFERENCES categorization_rules (id) ON DELETE CASCADE,
    tag_id  INTEGER NOT NULL,
    PRIMARY KEY (rule_id, tag_id)
);

-- The tags an import gave the transaction it created: the undo compares them, so they do not count
-- as a categorization made afterwards.
CREATE TABLE import_line_tags (
    line_id INTEGER NOT NULL REFERENCES import_lines (id) ON DELETE CASCADE,
    tag_id  INTEGER NOT NULL REFERENCES tags (id) ON DELETE CASCADE,
    PRIMARY KEY (line_id, tag_id)
);

-- A split takes at most one tag per tree. The schema cannot see a tag's root, so the rule lives in
-- internal/bookkeeping and the integrity check.
CREATE TABLE split_tags (
    split_id INTEGER NOT NULL REFERENCES splits (id) ON DELETE CASCADE,
    tag_id   INTEGER NOT NULL REFERENCES tags (id) ON DELETE RESTRICT,
    PRIMARY KEY (split_id, tag_id)
);

CREATE INDEX split_tags_tag ON split_tags (tag_id);

CREATE TABLE tags (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    parent_id  INTEGER REFERENCES tags (id) ON DELETE RESTRICT,
    name       TEXT NOT NULL CHECK (TRIM(name) <> ''),
    -- Top-level tags only; children inherit the color of their root tag.
    color_slot INTEGER CHECK (color_slot IS NULL OR color_slot BETWEEN 1 AND 8),
    icon       TEXT,
    hidden     INTEGER NOT NULL DEFAULT 0 CHECK (hidden IN (0, 1)),
    CHECK (parent_id IS NULL OR color_slot IS NULL)
);

CREATE UNIQUE INDEX tags_sibling_name ON tags (COALESCE(parent_id, 0), name COLLATE NOCASE);

CREATE INDEX tags_parent ON tags (parent_id);

-- A statement is derived from the card's days and the transaction dates, so a row exists only for
-- what cannot be derived: the dates an imported invoice stated, which win over the computed ones.
CREATE TABLE card_statements (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    account_id    INTEGER NOT NULL REFERENCES accounts (id) ON DELETE RESTRICT,
    closing_month TEXT NOT NULL CHECK (closing_month = strftime('%Y-%m', closing_month || '-01')),
    closing_date  TEXT NOT NULL CHECK (closing_date IS date(closing_date, '+0 days')),
    due_date      TEXT CHECK (due_date IS NULL OR due_date IS date(due_date, '+0 days')),
    created_at    TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    updated_at    TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    UNIQUE (account_id, closing_month)
);

-- A payment is an ordinary transfer into the card; this only links it to the statement it pays.
-- Deleting the transfer clears the link, deleting the link never touches the transfer.
CREATE TABLE card_statement_payments (
    id             INTEGER PRIMARY KEY AUTOINCREMENT,
    account_id     INTEGER NOT NULL REFERENCES accounts (id) ON DELETE RESTRICT,
    closing_month  TEXT NOT NULL CHECK (closing_month = strftime('%Y-%m', closing_month || '-01')),
    transaction_id INTEGER NOT NULL UNIQUE REFERENCES transactions (id) ON DELETE CASCADE,
    created_at     TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);

CREATE INDEX card_statement_payments_statement ON card_statement_payments (account_id, closing_month);

-- Installment purchases: each installment is its own transaction in the statement that bills it, and
-- the plan ties them together; the ones whose date has not come are forecast entries.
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

CREATE TABLE installment_plan_tags (
    plan_id INTEGER NOT NULL REFERENCES installment_plans (id) ON DELETE CASCADE,
    tag_id  INTEGER NOT NULL REFERENCES tags (id) ON DELETE CASCADE,
    PRIMARY KEY (plan_id, tag_id)
);

CREATE INDEX transactions_installment_plan ON transactions (installment_plan_id);

-- What repeats. A schedule holds the template of one entry and a recurrence rule; its occurrences
-- are forecast transactions, materialized for a rolling horizon.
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

CREATE UNIQUE INDEX transactions_schedule_occurrence ON transactions (schedule_id, schedule_nominal)
    WHERE schedule_id IS NOT NULL AND schedule_nominal IS NOT NULL;

-- Recurring charges the user turned down: detection does not offer them again until brought back.
CREATE TABLE schedule_suggestion_dismissals (
    key        TEXT PRIMARY KEY CHECK (TRIM(key) <> ''),
    label      TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);

-- A forecast an import line turned into the real transaction: what it was, so undoing the import
-- can restore it.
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

-- A plan an import created from a line's marker: undoing the batch removes it again when nothing
-- but its forecasts is left.
CREATE TABLE import_created_plans (
    plan_id  INTEGER PRIMARY KEY REFERENCES installment_plans (id) ON DELETE CASCADE,
    batch_id INTEGER NOT NULL REFERENCES import_batches (id) ON DELETE CASCADE
);

CREATE INDEX import_created_plans_batch ON import_created_plans (batch_id);

-- Saved filters of one report tab, with a relative period (never custom dates). The name is unique
-- per tab ignoring case and accents, which only Go can check.
CREATE TABLE report_filter_sets (
    id         INTEGER PRIMARY KEY,
    tab        TEXT NOT NULL CHECK (tab IN ('gastos', 'comparar', 'patrimonio', 'caixa')),
    name       TEXT NOT NULL CHECK (length(trim(name)) > 0),
    period     TEXT CHECK (period IS NULL
                           OR period IN ('este-mes', 'mes-passado', '3-meses', '6-meses', '12-meses', 'este-ano')),
    is_default INTEGER NOT NULL DEFAULT 0 CHECK (is_default IN (0, 1)),
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);

CREATE UNIQUE INDEX report_filter_sets_one_default ON report_filter_sets (tab) WHERE is_default = 1;

CREATE TABLE report_filter_set_tags (
    set_id INTEGER NOT NULL REFERENCES report_filter_sets (id) ON DELETE CASCADE,
    tag_id INTEGER NOT NULL REFERENCES tags (id) ON DELETE RESTRICT,
    PRIMARY KEY (set_id, tag_id)
);

CREATE INDEX report_filter_set_tags_tag ON report_filter_set_tags (tag_id);

CREATE TABLE report_filter_set_accounts (
    set_id     INTEGER NOT NULL REFERENCES report_filter_sets (id) ON DELETE CASCADE,
    account_id INTEGER NOT NULL REFERENCES accounts (id) ON DELETE RESTRICT,
    PRIMARY KEY (set_id, account_id)
);

CREATE INDEX report_filter_set_accounts_account ON report_filter_set_accounts (account_id);

-- Monthly budgets by tag. A row without a month is the default; a row with a month replaces the
-- default rows of that tag for it. budget_accounts narrows a budget (no rows: every account). The
-- overlap rule between account sets cannot be a key, so the domain checks it. rollover is unused.
CREATE TABLE budgets (
    id         INTEGER PRIMARY KEY,
    month      TEXT CHECK (month IS NULL
                           OR (length(month) = 7 AND substr(month, 5, 1) = '-'
                               AND CAST(substr(month, 1, 4) AS INTEGER) BETWEEN 1900 AND 9999
                               AND CAST(substr(month, 6, 2) AS INTEGER) BETWEEN 1 AND 12)),
    tag_id     INTEGER NOT NULL REFERENCES tags (id) ON DELETE RESTRICT,
    amount     INTEGER NOT NULL CHECK (amount > 0),
    rollover   INTEGER NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);

CREATE INDEX budgets_tag ON budgets (tag_id);

CREATE INDEX budgets_month ON budgets (month);

CREATE TABLE budget_accounts (
    budget_id  INTEGER NOT NULL REFERENCES budgets (id) ON DELETE CASCADE,
    account_id INTEGER NOT NULL REFERENCES accounts (id) ON DELETE RESTRICT,
    PRIMARY KEY (budget_id, account_id)
);

CREATE INDEX budget_accounts_account ON budget_accounts (account_id);

-- +goose StatementBegin
CREATE TRIGGER splits_posted_quantity_insert BEFORE INSERT ON splits
WHEN NEW.quantity IS NULL AND (SELECT status FROM transactions WHERE id = NEW.transaction_id) = 'posted'
BEGIN
    SELECT RAISE(ABORT, 'posted split without quantity');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER splits_posted_quantity_update BEFORE UPDATE OF quantity ON splits
WHEN NEW.quantity IS NULL AND (SELECT status FROM transactions WHERE id = NEW.transaction_id) = 'posted'
BEGIN
    SELECT RAISE(ABORT, 'posted split without quantity');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER transactions_posted_quantity BEFORE UPDATE OF status ON transactions
WHEN NEW.status = 'posted'
    AND EXISTS (SELECT 1 FROM splits WHERE transaction_id = NEW.id AND quantity IS NULL)
BEGIN
    SELECT RAISE(ABORT, 'posted split without quantity');
END;
-- +goose StatementEnd

-- Manual exchange rates only; the rates implied by entries are read from the posted splits.
CREATE TABLE prices (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    date       TEXT NOT NULL CHECK (date IS date(date, '+0 days')),
    currency   TEXT NOT NULL CHECK (TRIM(currency) <> ''),
    num        INTEGER NOT NULL CHECK (num > 0),
    den        INTEGER NOT NULL CHECK (den > 0),
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);

CREATE INDEX prices_currency_date ON prices (currency, date DESC, id DESC);

-- The normalized lines of a batch. A "matched" line repeats an existing entry, which it points to
-- without changing it.
CREATE TABLE import_lines (
    id             INTEGER PRIMARY KEY AUTOINCREMENT,
    batch_id       INTEGER NOT NULL REFERENCES import_batches (id) ON DELETE RESTRICT,
    line_no        INTEGER NOT NULL CHECK (line_no >= 1),
    date           TEXT NOT NULL CHECK (date IS date(date, '+0 days')),
    time           TEXT CHECK (time IS NULL OR time IS strftime('%H:%M', time)),
    amount         INTEGER NOT NULL,
    description    TEXT NOT NULL DEFAULT '',
    external_id    TEXT CHECK (external_id IS NULL OR TRIM(external_id) <> ''),
    balance        INTEGER,
    fingerprint    TEXT NOT NULL CHECK (LENGTH(fingerprint) = 64),
    outcome        TEXT NOT NULL CHECK (outcome IN ('created', 'duplicate', 'skipped', 'matched')),
    -- Deleting the transaction (by the user or by an undo) keeps the line as the import record.
    transaction_id INTEGER REFERENCES transactions (id) ON DELETE SET NULL,
    -- What the import itself chose, so the undo does not count it as a later edit.
    assigned_payee_id INTEGER REFERENCES payees (id) ON DELETE SET NULL,
    -- The tag suggested at import time, where it came from and how sure it was.
    suggested_tag_id INTEGER REFERENCES tags (id) ON DELETE SET NULL,
    suggestion_source TEXT CHECK (suggestion_source IS NULL OR suggestion_source IN ('rule', 'payee', 'history')),
    suggestion_confidence TEXT CHECK (suggestion_confidence IS NULL OR suggestion_confidence IN ('high', 'low')),
    assigned_counterpart_account_id INTEGER REFERENCES accounts (id) ON DELETE SET NULL,
    UNIQUE (batch_id, line_no)
);

CREATE INDEX import_lines_fingerprint ON import_lines (fingerprint);

CREATE INDEX import_lines_transaction ON import_lines (transaction_id);

CREATE INDEX import_lines_external_id ON import_lines (external_id);

-- A saved column mapping of the generic CSV importer, suggested for a file with the same header
-- (layout_key). The last account it imported into is a hint.
CREATE TABLE import_profiles (
    id              INTEGER PRIMARY KEY,
    name            TEXT NOT NULL CHECK (TRIM(name) <> ''),
    settings        TEXT NOT NULL CHECK (json_valid(settings)),
    layout_key      TEXT NOT NULL,
    last_account_id INTEGER REFERENCES accounts (id) ON DELETE SET NULL,
    created_at      TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    updated_at      TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);

CREATE UNIQUE INDEX import_profiles_name ON import_profiles (LOWER(name));

CREATE INDEX import_profiles_layout ON import_profiles (layout_key);

-- The five root accounts. Income and Expenses receive splits directly; the others are containers
-- (Equity gets its Opening Balances subaccount when the first account is created).
INSERT INTO accounts (name, type, placeholder) VALUES
    ('Assets', 'asset', 1),
    ('Liabilities', 'liability', 1),
    ('Income', 'income', 0),
    ('Expenses', 'expense', 0),
    ('Equity', 'equity', 1);

-- +goose Down
-- Migrations only go forward: a ledger holds real data and is never downgraded.
SELECT 1;
