-- A synthetic ledger as FinancePlus 0.1.0 (tag v0.1.0) wrote it: its schema and rows, dumped as
-- text because ledger databases never enter the repository. Never edit or regenerate it with a
-- later build: it stands for the ledgers users already have. Load with foreign keys off.

CREATE TABLE goose_db_version (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		version_id INTEGER NOT NULL,
		is_applied INTEGER NOT NULL,
		tstamp TIMESTAMP DEFAULT (datetime('now'))
	);
CREATE TABLE meta (
    key   TEXT PRIMARY KEY CHECK (TRIM(key) <> ''),
    value TEXT NOT NULL
);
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
CREATE TABLE payees (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    name       TEXT NOT NULL CHECK (TRIM(name) <> ''),
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);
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
CREATE TABLE import_account_refs (
    source              TEXT NOT NULL CHECK (TRIM(source) <> ''),
    account_id          INTEGER NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    external_account_id TEXT NOT NULL CHECK (TRIM(external_account_id) <> ''),
    updated_at          TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    PRIMARY KEY (source, account_id)
);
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
CREATE TABLE categorization_rule_tags (
    rule_id INTEGER NOT NULL REFERENCES categorization_rules (id) ON DELETE CASCADE,
    tag_id  INTEGER NOT NULL,
    PRIMARY KEY (rule_id, tag_id)
);
CREATE TABLE import_line_tags (
    line_id INTEGER NOT NULL REFERENCES import_lines (id) ON DELETE CASCADE,
    tag_id  INTEGER NOT NULL REFERENCES tags (id) ON DELETE CASCADE,
    PRIMARY KEY (line_id, tag_id)
);
CREATE TABLE split_tags (
    split_id INTEGER NOT NULL REFERENCES splits (id) ON DELETE CASCADE,
    tag_id   INTEGER NOT NULL REFERENCES tags (id) ON DELETE RESTRICT,
    PRIMARY KEY (split_id, tag_id)
);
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
CREATE TABLE card_statement_payments (
    id             INTEGER PRIMARY KEY AUTOINCREMENT,
    account_id     INTEGER NOT NULL REFERENCES accounts (id) ON DELETE RESTRICT,
    closing_month  TEXT NOT NULL CHECK (closing_month = strftime('%Y-%m', closing_month || '-01')),
    transaction_id INTEGER NOT NULL UNIQUE REFERENCES transactions (id) ON DELETE CASCADE,
    created_at     TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);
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
CREATE TABLE installment_plan_tags (
    plan_id INTEGER NOT NULL REFERENCES installment_plans (id) ON DELETE CASCADE,
    tag_id  INTEGER NOT NULL REFERENCES tags (id) ON DELETE CASCADE,
    PRIMARY KEY (plan_id, tag_id)
);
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
CREATE TABLE scheduled_skips (
    schedule_id INTEGER NOT NULL REFERENCES scheduled_transactions (id) ON DELETE CASCADE,
    nominal     TEXT NOT NULL CHECK (nominal IS date(nominal, '+0 days')),
    PRIMARY KEY (schedule_id, nominal)
);
CREATE TABLE schedule_suggestion_dismissals (
    key        TEXT PRIMARY KEY CHECK (TRIM(key) <> ''),
    label      TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);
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
CREATE TABLE import_created_plans (
    plan_id  INTEGER PRIMARY KEY REFERENCES installment_plans (id) ON DELETE CASCADE,
    batch_id INTEGER NOT NULL REFERENCES import_batches (id) ON DELETE CASCADE
);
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
CREATE TABLE report_filter_set_tags (
    set_id INTEGER NOT NULL REFERENCES report_filter_sets (id) ON DELETE CASCADE,
    tag_id INTEGER NOT NULL REFERENCES tags (id) ON DELETE RESTRICT,
    PRIMARY KEY (set_id, tag_id)
);
CREATE TABLE report_filter_set_accounts (
    set_id     INTEGER NOT NULL REFERENCES report_filter_sets (id) ON DELETE CASCADE,
    account_id INTEGER NOT NULL REFERENCES accounts (id) ON DELETE RESTRICT,
    PRIMARY KEY (set_id, account_id)
);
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
CREATE TABLE budget_accounts (
    budget_id  INTEGER NOT NULL REFERENCES budgets (id) ON DELETE CASCADE,
    account_id INTEGER NOT NULL REFERENCES accounts (id) ON DELETE RESTRICT,
    PRIMARY KEY (budget_id, account_id)
);
CREATE TABLE prices (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    date       TEXT NOT NULL CHECK (date IS date(date, '+0 days')),
    currency   TEXT NOT NULL CHECK (TRIM(currency) <> ''),
    num        INTEGER NOT NULL CHECK (num > 0),
    den        INTEGER NOT NULL CHECK (den > 0),
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);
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
CREATE TABLE import_profiles (
    id              INTEGER PRIMARY KEY,
    name            TEXT NOT NULL CHECK (TRIM(name) <> ''),
    settings        TEXT NOT NULL CHECK (json_valid(settings)),
    layout_key      TEXT NOT NULL,
    last_account_id INTEGER REFERENCES accounts (id) ON DELETE SET NULL,
    created_at      TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    updated_at      TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);

INSERT INTO accounts (id, parent_id, name, type, subtype, placeholder, hidden, closed, closing_day, due_day, created_at, updated_at, currency) VALUES (1, NULL, 'Assets', 'asset', NULL, 1, 0, 0, NULL, NULL, '2026-12-04T21:36:29Z', '2026-12-04T21:36:29Z', 'BRL');
INSERT INTO accounts (id, parent_id, name, type, subtype, placeholder, hidden, closed, closing_day, due_day, created_at, updated_at, currency) VALUES (2, NULL, 'Liabilities', 'liability', NULL, 1, 0, 0, NULL, NULL, '2026-12-04T21:36:29Z', '2026-12-04T21:36:29Z', 'BRL');
INSERT INTO accounts (id, parent_id, name, type, subtype, placeholder, hidden, closed, closing_day, due_day, created_at, updated_at, currency) VALUES (3, NULL, 'Income', 'income', NULL, 0, 0, 0, NULL, NULL, '2026-12-04T21:36:29Z', '2026-12-04T21:36:29Z', 'BRL');
INSERT INTO accounts (id, parent_id, name, type, subtype, placeholder, hidden, closed, closing_day, due_day, created_at, updated_at, currency) VALUES (4, NULL, 'Expenses', 'expense', NULL, 0, 0, 0, NULL, NULL, '2026-12-04T21:36:29Z', '2026-12-04T21:36:29Z', 'BRL');
INSERT INTO accounts (id, parent_id, name, type, subtype, placeholder, hidden, closed, closing_day, due_day, created_at, updated_at, currency) VALUES (5, NULL, 'Equity', 'equity', NULL, 1, 0, 0, NULL, NULL, '2026-12-04T21:36:29Z', '2026-12-04T21:36:29Z', 'BRL');
INSERT INTO accounts (id, parent_id, name, type, subtype, placeholder, hidden, closed, closing_day, due_day, created_at, updated_at, currency) VALUES (6, 1, 'Grupo Conta corrente', 'asset', 'bank', 1, 0, 0, NULL, NULL, '2026-12-04T21:36:29Z', '2026-12-04T21:36:29Z', 'BRL');
INSERT INTO accounts (id, parent_id, name, type, subtype, placeholder, hidden, closed, closing_day, due_day, created_at, updated_at, currency) VALUES (7, 6, 'Conta corrente', 'asset', 'bank', 0, 0, 0, NULL, NULL, '2026-12-04T21:36:29Z', '2026-12-04T21:36:29Z', 'BRL');
INSERT INTO accounts (id, parent_id, name, type, subtype, placeholder, hidden, closed, closing_day, due_day, created_at, updated_at, currency) VALUES (8, 5, 'Saldos iniciais', 'equity', 'opening_balances', 0, 0, 0, NULL, NULL, '2026-12-04T21:36:29Z', '2026-12-04T21:36:29Z', 'BRL');
INSERT INTO accounts (id, parent_id, name, type, subtype, placeholder, hidden, closed, closing_day, due_day, created_at, updated_at, currency) VALUES (9, 1, 'Grupo Carteira em dólar', 'asset', 'cash', 1, 0, 0, NULL, NULL, '2026-12-04T21:36:29Z', '2026-12-04T21:36:29Z', 'BRL');
INSERT INTO accounts (id, parent_id, name, type, subtype, placeholder, hidden, closed, closing_day, due_day, created_at, updated_at, currency) VALUES (10, 9, 'Carteira em dólar', 'asset', 'cash', 0, 0, 0, NULL, NULL, '2026-12-04T21:36:29Z', '2026-12-04T21:36:29Z', 'USD');
INSERT INTO accounts (id, parent_id, name, type, subtype, placeholder, hidden, closed, closing_day, due_day, created_at, updated_at, currency) VALUES (11, 2, 'Grupo Cartão', 'liability', 'credit_card', 1, 0, 0, NULL, NULL, '2026-12-04T21:36:29Z', '2026-12-04T21:36:29Z', 'BRL');
INSERT INTO accounts (id, parent_id, name, type, subtype, placeholder, hidden, closed, closing_day, due_day, created_at, updated_at, currency) VALUES (12, 11, 'Cartão', 'liability', 'credit_card', 0, 0, 0, 3, 10, '2026-12-04T21:36:29Z', '2026-12-04T21:36:29Z', 'BRL');
INSERT INTO budget_accounts (budget_id, account_id) VALUES (1, 7);
INSERT INTO budget_accounts (budget_id, account_id) VALUES (1, 12);
INSERT INTO budget_accounts (budget_id, account_id) VALUES (2, 7);
INSERT INTO budget_accounts (budget_id, account_id) VALUES (2, 12);
INSERT INTO budgets (id, month, tag_id, amount, rollover, created_at, updated_at) VALUES (1, NULL, 1, 200000, 0, '2026-12-04T21:36:29Z', '2026-12-04T21:36:29Z');
INSERT INTO budgets (id, month, tag_id, amount, rollover, created_at, updated_at) VALUES (2, '2026-03', 1, 200000, 0, '2026-12-04T21:36:29Z', '2026-12-04T21:36:29Z');
INSERT INTO card_statement_payments (id, account_id, closing_month, transaction_id, created_at) VALUES (1, 12, '2026-03', 7, '2026-12-04T21:36:29Z');
INSERT INTO card_statements (id, account_id, closing_month, closing_date, due_date, created_at, updated_at) VALUES (1, 12, '2026-04', '2026-04-03', '2026-04-10', '2026-12-04T21:36:30Z', '2026-12-04T21:36:30Z');
INSERT INTO categorization_rule_tags (rule_id, tag_id) VALUES (1, 2);
INSERT INTO categorization_rules (id, name, priority, enabled, continue_matching, description_op, description_value, payee_id, amount_min, amount_max, direction, account_id, set_payee_id, created_at, updated_at, set_counterpart_id) VALUES (1, 'Padaria', 1, 1, 0, 'contains', 'padaria', NULL, NULL, NULL, NULL, NULL, 1, '2026-12-04T21:36:29Z', '2026-12-04T21:36:29Z', NULL);
INSERT INTO goose_db_version (id, version_id, is_applied, tstamp) VALUES (1, 0, 1, '2026-12-04 21:36:29');
INSERT INTO goose_db_version (id, version_id, is_applied, tstamp) VALUES (2, 100, 1, '2026-12-04 21:36:29');
INSERT INTO import_account_refs (source, account_id, external_account_id, updated_at) VALUES ('ofx', 12, '84badee2-2bdd-54ae-ba4f-8d2769976941', '2026-12-04T21:36:30Z');
INSERT INTO import_account_refs (source, account_id, external_account_id, updated_at) VALUES ('ofx', 7, '0000001-1', '2026-12-04T21:36:30Z');
INSERT INTO import_batches (id, source, file_name, file_sha256, account_id, period_start, period_end, created_count, duplicate_count, skipped_count, created_at, undone_at, matched_count, profile_id) VALUES (1, 'ofx', 'nubank-card.ofx', 'e29127660e08ef34bbcf176023004af201e719789f43f7e1ebbf5a6943ad8167', 12, '2026-03-10', '2026-03-29', 43, 0, 0, '2026-12-04T21:36:30Z', NULL, 0, NULL);
INSERT INTO import_batches (id, source, file_name, file_sha256, account_id, period_start, period_end, created_count, duplicate_count, skipped_count, created_at, undone_at, matched_count, profile_id) VALUES (2, 'ofx', 'nubank-account.ofx', 'c77e0c99331322ec041e288b0415d01193010f8b933cc997ae5a97c20a8c1b9c', 7, '2026-03-01', '2026-03-31', 22, 0, 0, '2026-12-04T21:36:30Z', NULL, 0, NULL);
INSERT INTO import_created_plans (plan_id, batch_id) VALUES (2, 1);
INSERT INTO import_line_link_tags (line_id, tag_id) VALUES (59, 1);
INSERT INTO import_line_links (line_id, split_id, previous_account_id, previous_payee_id) VALUES (59, 120, 3, NULL);
INSERT INTO import_line_tags (line_id, tag_id) VALUES (1, 1);
INSERT INTO import_line_tags (line_id, tag_id) VALUES (2, 1);
INSERT INTO import_line_tags (line_id, tag_id) VALUES (3, 1);
INSERT INTO import_line_tags (line_id, tag_id) VALUES (4, 1);
INSERT INTO import_line_tags (line_id, tag_id) VALUES (5, 1);
INSERT INTO import_line_tags (line_id, tag_id) VALUES (6, 1);
INSERT INTO import_line_tags (line_id, tag_id) VALUES (7, 1);
INSERT INTO import_line_tags (line_id, tag_id) VALUES (8, 1);
INSERT INTO import_line_tags (line_id, tag_id) VALUES (9, 1);
INSERT INTO import_line_tags (line_id, tag_id) VALUES (10, 1);
INSERT INTO import_line_tags (line_id, tag_id) VALUES (11, 1);
INSERT INTO import_line_tags (line_id, tag_id) VALUES (12, 1);
INSERT INTO import_line_tags (line_id, tag_id) VALUES (13, 1);
INSERT INTO import_line_tags (line_id, tag_id) VALUES (14, 1);
INSERT INTO import_line_tags (line_id, tag_id) VALUES (15, 1);
INSERT INTO import_line_tags (line_id, tag_id) VALUES (16, 1);
INSERT INTO import_line_tags (line_id, tag_id) VALUES (17, 1);
INSERT INTO import_line_tags (line_id, tag_id) VALUES (18, 1);
INSERT INTO import_line_tags (line_id, tag_id) VALUES (19, 1);
INSERT INTO import_line_tags (line_id, tag_id) VALUES (20, 1);
INSERT INTO import_line_tags (line_id, tag_id) VALUES (21, 1);
INSERT INTO import_line_tags (line_id, tag_id) VALUES (22, 1);
INSERT INTO import_line_tags (line_id, tag_id) VALUES (23, 1);
INSERT INTO import_line_tags (line_id, tag_id) VALUES (24, 1);
INSERT INTO import_line_tags (line_id, tag_id) VALUES (25, 1);
INSERT INTO import_line_tags (line_id, tag_id) VALUES (26, 1);
INSERT INTO import_line_tags (line_id, tag_id) VALUES (27, 1);
INSERT INTO import_line_tags (line_id, tag_id) VALUES (28, 1);
INSERT INTO import_line_tags (line_id, tag_id) VALUES (29, 1);
INSERT INTO import_line_tags (line_id, tag_id) VALUES (30, 1);
INSERT INTO import_line_tags (line_id, tag_id) VALUES (31, 1);
INSERT INTO import_line_tags (line_id, tag_id) VALUES (32, 1);
INSERT INTO import_line_tags (line_id, tag_id) VALUES (33, 1);
INSERT INTO import_line_tags (line_id, tag_id) VALUES (34, 1);
INSERT INTO import_line_tags (line_id, tag_id) VALUES (35, 1);
INSERT INTO import_line_tags (line_id, tag_id) VALUES (36, 1);
INSERT INTO import_line_tags (line_id, tag_id) VALUES (37, 1);
INSERT INTO import_line_tags (line_id, tag_id) VALUES (38, 1);
INSERT INTO import_line_tags (line_id, tag_id) VALUES (39, 1);
INSERT INTO import_line_tags (line_id, tag_id) VALUES (40, 1);
INSERT INTO import_line_tags (line_id, tag_id) VALUES (41, 1);
INSERT INTO import_line_tags (line_id, tag_id) VALUES (42, 1);
INSERT INTO import_line_tags (line_id, tag_id) VALUES (43, 1);
INSERT INTO import_lines (id, batch_id, line_no, date, time, amount, description, external_id, balance, fingerprint, outcome, transaction_id, assigned_payee_id, suggested_tag_id, suggestion_source, suggestion_confidence, assigned_counterpart_account_id) VALUES (1, 1, 1, '2026-03-28', NULL, -3999, 'Telecom Exemplo Flex', '9d17fafd-b4fc-5e9d-a7d3-bb870fd796f0', NULL, '09fe556c3ea2115924ac7cf5b8dd0850519ddea75e3af0ae714ea9800cc80643', 'created', 32, NULL, NULL, NULL, NULL, NULL);
INSERT INTO import_lines (id, batch_id, line_no, date, time, amount, description, external_id, balance, fingerprint, outcome, transaction_id, assigned_payee_id, suggested_tag_id, suggestion_source, suggestion_confidence, assigned_counterpart_account_id) VALUES (2, 1, 2, '2026-03-28', NULL, -15000, 'Maria Exemplo', '562e0801-6a6c-584f-8465-6b2526ff433b', NULL, '108b6cb568909b7a1f758446ff42e9f86dd6402f205a02f010741b1b1bc16570', 'created', 33, NULL, NULL, NULL, NULL, NULL);
INSERT INTO import_lines (id, batch_id, line_no, date, time, amount, description, external_id, balance, fingerprint, outcome, transaction_id, assigned_payee_id, suggested_tag_id, suggestion_source, suggestion_confidence, assigned_counterpart_account_id) VALUES (3, 1, 3, '2026-03-27', NULL, -13400, 'Pagali *Jogosexemplo', 'b08e8413-3015-565d-8d6d-94828728d7c6', NULL, '1ab48aa55087984fc7ffaad36cc30f9280ddab43673c1deee3bb430795f079ad', 'created', 34, NULL, NULL, NULL, NULL, NULL);
INSERT INTO import_lines (id, batch_id, line_no, date, time, amount, description, external_id, balance, fingerprint, outcome, transaction_id, assigned_payee_id, suggested_tag_id, suggestion_source, suggestion_confidence, assigned_counterpart_account_id) VALUES (4, 1, 4, '2026-03-26', NULL, -29999, 'Ingressos*Ingressos', 'dcf9eb22-5913-594b-9820-5770ad17627d', NULL, 'ccbb7565eba5687226ea22045c7a60c8ff00afe61929b1f3f748cab0e4d67759', 'created', 35, NULL, NULL, NULL, NULL, NULL);
INSERT INTO import_lines (id, batch_id, line_no, date, time, amount, description, external_id, balance, fingerprint, outcome, transaction_id, assigned_payee_id, suggested_tag_id, suggestion_source, suggestion_confidence, assigned_counterpart_account_id) VALUES (5, 1, 5, '2026-03-26', NULL, -2790, 'Amazonmktplc*Lojaexemplo', '25162dc5-819c-5d12-8616-9e41e0feafeb', NULL, '7520447e115dde600ac470e4d12afb90640ccc7ea3c6ca4a64f55b2b6f99e2a4', 'created', 36, NULL, NULL, NULL, NULL, NULL);
INSERT INTO import_lines (id, batch_id, line_no, date, time, amount, description, external_id, balance, fingerprint, outcome, transaction_id, assigned_payee_id, suggested_tag_id, suggestion_source, suggestion_confidence, assigned_counterpart_account_id) VALUES (6, 1, 6, '2026-03-26', NULL, -3580, 'Padaria da Praca', '821750a2-e41c-5874-a8fd-88df176d2203', NULL, '8731b62c8e2f33d176eebe0f5a119bb97c8943d26e6eac8600a30ed0b761adea', 'created', 37, NULL, 2, 'rule', 'high', NULL);
INSERT INTO import_lines (id, batch_id, line_no, date, time, amount, description, external_id, balance, fingerprint, outcome, transaction_id, assigned_payee_id, suggested_tag_id, suggestion_source, suggestion_confidence, assigned_counterpart_account_id) VALUES (7, 1, 7, '2026-03-25', NULL, -11600, 'Operadora*21900000000', '8541b64a-a77c-5cc8-9453-a614a9066deb', NULL, '169608d6993ef108c7df6c4c2e69f76f584844aa8358248ea31c6fd11d3087c7', 'created', 38, NULL, NULL, NULL, NULL, NULL);
INSERT INTO import_lines (id, batch_id, line_no, date, time, amount, description, external_id, balance, fingerprint, outcome, transaction_id, assigned_payee_id, suggested_tag_id, suggestion_source, suggestion_confidence, assigned_counterpart_account_id) VALUES (8, 1, 8, '2026-03-24', NULL, -1059, 'Drogarias Exemplo', 'de6b9ff4-6e14-54f7-932f-d6f98a74b7fa', NULL, '5c8dde51e62aeab6c94751568fa8c9d212c2877fea6da269856f5a0e6d32623e', 'created', 39, NULL, NULL, NULL, NULL, NULL);
INSERT INTO import_lines (id, batch_id, line_no, date, time, amount, description, external_id, balance, fingerprint, outcome, transaction_id, assigned_payee_id, suggested_tag_id, suggestion_source, suggestion_confidence, assigned_counterpart_account_id) VALUES (9, 1, 9, '2026-03-23', NULL, -6544, 'Amazon', '6cfb424e-695e-503d-a8d7-a66fffdee33d', NULL, '82d56ba6b4a82f4fb444f014ed628f0f50dfe05e4ab648c71dccf9188b555cec', 'created', 40, NULL, NULL, NULL, NULL, NULL);
INSERT INTO import_lines (id, batch_id, line_no, date, time, amount, description, external_id, balance, fingerprint, outcome, transaction_id, assigned_payee_id, suggested_tag_id, suggestion_source, suggestion_confidence, assigned_counterpart_account_id) VALUES (10, 1, 10, '2026-03-22', NULL, -8481, 'Outlet de Passagens', '6e7f16f0-0352-5a2d-b7c8-df96e803ca41', NULL, '717b9f9213487c5d14d1321154a49034738f36f9d1e99a04b2d93874af1a0722', 'created', 41, NULL, NULL, NULL, NULL, NULL);
INSERT INTO import_lines (id, batch_id, line_no, date, time, amount, description, external_id, balance, fingerprint, outcome, transaction_id, assigned_payee_id, suggested_tag_id, suggestion_source, suggestion_confidence, assigned_counterpart_account_id) VALUES (11, 1, 11, '2026-03-21', NULL, -1990, 'Cafe Exemplo', 'c79bb8fb-7dac-58f2-8178-77bdd75aa1c9', NULL, 'a1f1fb716da47b29c82bde4a23c8b30e2b554647105572d6cff76bbdd12d54ba', 'created', 42, NULL, NULL, NULL, NULL, NULL);
INSERT INTO import_lines (id, batch_id, line_no, date, time, amount, description, external_id, balance, fingerprint, outcome, transaction_id, assigned_payee_id, suggested_tag_id, suggestion_source, suggestion_confidence, assigned_counterpart_account_id) VALUES (12, 1, 12, '2026-03-21', NULL, -2476, 'Drogarias Exemplo Fl19', '9c72e006-7d49-5436-8e34-f5d6d408658b', NULL, '732f2fdd9110b2be4f05a945da4726f0e33a8b4d86ace2cd2cae05b9e0cd0469', 'created', 43, NULL, NULL, NULL, NULL, NULL);
INSERT INTO import_lines (id, batch_id, line_no, date, time, amount, description, external_id, balance, fingerprint, outcome, transaction_id, assigned_payee_id, suggested_tag_id, suggestion_source, suggestion_confidence, assigned_counterpart_account_id) VALUES (13, 1, 13, '2026-03-21', NULL, -4000, 'Cdc Exemplo Rj', 'be228c53-d95c-5876-91ec-ee473da9fc4d', NULL, '5a23d79431114fcc8c7d6c11b1284c7a00ebf6d0e6d4f78d3f2cff044fe46e41', 'created', 44, NULL, NULL, NULL, NULL, NULL);
INSERT INTO import_lines (id, batch_id, line_no, date, time, amount, description, external_id, balance, fingerprint, outcome, transaction_id, assigned_payee_id, suggested_tag_id, suggestion_source, suggestion_confidence, assigned_counterpart_account_id) VALUES (14, 1, 14, '2026-03-21', NULL, 8748, 'Estorno de "Amazon Marketplace" (Amazon)', '3b420918-f3f3-557c-94cc-4f1acf177e8f', NULL, 'ddfcd582d7fe934efc1bb78ebbae05dbc44cd51a77853bb7fa8d593044d2f9aa', 'created', 45, NULL, NULL, NULL, NULL, NULL);
INSERT INTO import_lines (id, batch_id, line_no, date, time, amount, description, external_id, balance, fingerprint, outcome, transaction_id, assigned_payee_id, suggested_tag_id, suggestion_source, suggestion_confidence, assigned_counterpart_account_id) VALUES (15, 1, 15, '2026-03-19', NULL, -5552, 'Servico Exemplo', 'f1c717e1-b316-5cd5-8aa4-85ba1bfd8746', NULL, '6da815187fd4bf36de4f92c1866d6837c2fe05788d0e0846af7c8fb7f9c40e68', 'created', 46, NULL, NULL, NULL, NULL, NULL);
INSERT INTO import_lines (id, batch_id, line_no, date, time, amount, description, external_id, balance, fingerprint, outcome, transaction_id, assigned_payee_id, suggested_tag_id, suggestion_source, suggestion_confidence, assigned_counterpart_account_id) VALUES (16, 1, 16, '2026-03-19', NULL, -194, 'IOF de "Servico Exemplo"', 'f1c717e1-b316-5cd5-8aa4-85ba1bfd8746', NULL, 'e303d1ffdb53de7e11278c0da35bbbbac17c24ade7441f521c5d1e70fb12c697', 'created', 47, NULL, NULL, NULL, NULL, NULL);
INSERT INTO import_lines (id, batch_id, line_no, date, time, amount, description, external_id, balance, fingerprint, outcome, transaction_id, assigned_payee_id, suggested_tag_id, suggestion_source, suggestion_confidence, assigned_counterpart_account_id) VALUES (17, 1, 17, '2026-03-19', NULL, 194, 'IOF de volta de Servico Exemplo', '17df7ba4-d099-58fe-a4a3-1d260ca415b3', NULL, '9a1ee95ce0140d0589962756f885a9d5ce7972c197e814a0dd9214209672b1c7', 'created', 48, NULL, NULL, NULL, NULL, NULL);
INSERT INTO import_lines (id, batch_id, line_no, date, time, amount, description, external_id, balance, fingerprint, outcome, transaction_id, assigned_payee_id, suggested_tag_id, suggestion_source, suggestion_confidence, assigned_counterpart_account_id) VALUES (18, 1, 18, '2026-03-19', NULL, -16940, 'Fulano Exemplo F', 'ee89de47-3a70-5241-b50c-d47445a5dc3a', NULL, 'e047e3ccc250a2e64229cc3ed9e24cc600af4ccab04cb68b18b4a85a25cb3eaf', 'created', 49, NULL, NULL, NULL, NULL, NULL);
INSERT INTO import_lines (id, batch_id, line_no, date, time, amount, description, external_id, balance, fingerprint, outcome, transaction_id, assigned_payee_id, suggested_tag_id, suggestion_source, suggestion_confidence, assigned_counterpart_account_id) VALUES (19, 1, 19, '2026-03-19', NULL, -699, 'Streaming Exemplo', 'bd32211e-8d70-5630-b7e0-10e3edcc7c12', NULL, '04d8a69400451f057a158dd05d0ad7613c1059e4f079f7d6362db848a5d707cb', 'created', 50, NULL, NULL, NULL, NULL, NULL);
INSERT INTO import_lines (id, batch_id, line_no, date, time, amount, description, external_id, balance, fingerprint, outcome, transaction_id, assigned_payee_id, suggested_tag_id, suggestion_source, suggestion_confidence, assigned_counterpart_account_id) VALUES (20, 1, 20, '2026-03-18', NULL, -12147, 'Ferramenta Exemplo.Io', '8edab49c-9816-58de-b6db-91e4007e13b7', NULL, 'ba72b97efb7e8a2a0e1a28f6fb1af04f897e81ef5ea4965d7c432410392e8df3', 'created', 51, NULL, NULL, NULL, NULL, NULL);
INSERT INTO import_lines (id, batch_id, line_no, date, time, amount, description, external_id, balance, fingerprint, outcome, transaction_id, assigned_payee_id, suggested_tag_id, suggestion_source, suggestion_confidence, assigned_counterpart_account_id) VALUES (21, 1, 21, '2026-03-18', NULL, -425, 'IOF de "Ferramenta Exemplo.Io"', '8edab49c-9816-58de-b6db-91e4007e13b7', NULL, '97b5469889c1fba9916bd9cca435628397f95d95876649d8b9193a389601c506', 'created', 52, NULL, NULL, NULL, NULL, NULL);
INSERT INTO import_lines (id, batch_id, line_no, date, time, amount, description, external_id, balance, fingerprint, outcome, transaction_id, assigned_payee_id, suggested_tag_id, suggestion_source, suggestion_confidence, assigned_counterpart_account_id) VALUES (22, 1, 22, '2026-03-18', NULL, 425, 'IOF de volta de Ferramenta Exemplo.Io', 'f2fdb558-e9ed-5895-ad72-77c5111d972a', NULL, '141583f1f16f99c5c16ad75af3b1ef0e0315ada1408f7545f0541650022a955e', 'created', 53, NULL, NULL, NULL, NULL, NULL);
INSERT INTO import_lines (id, batch_id, line_no, date, time, amount, description, external_id, balance, fingerprint, outcome, transaction_id, assigned_payee_id, suggested_tag_id, suggestion_source, suggestion_confidence, assigned_counterpart_account_id) VALUES (23, 1, 23, '2026-03-18', NULL, -3072, 'Amazon - Parcela 1/5', '9a5a01ad-91f7-5ecb-8a74-3a763fdd9c0e', NULL, 'f68ad016327fbb63eef85f67ba401bade9085cc988d4f941731795d2a3d00272', 'created', 54, NULL, NULL, NULL, NULL, NULL);
INSERT INTO import_lines (id, batch_id, line_no, date, time, amount, description, external_id, balance, fingerprint, outcome, transaction_id, assigned_payee_id, suggested_tag_id, suggestion_source, suggestion_confidence, assigned_counterpart_account_id) VALUES (24, 1, 24, '2026-03-18', NULL, -299, 'Streaming Exemplo Member', '148080c7-6403-517e-93da-347a26a51c54', NULL, '469354a9a1f020407d085ab2c3e55037bde130c79b25aa73aa11a289944e9a12', 'created', 59, NULL, NULL, NULL, NULL, NULL);
INSERT INTO import_lines (id, batch_id, line_no, date, time, amount, description, external_id, balance, fingerprint, outcome, transaction_id, assigned_payee_id, suggested_tag_id, suggestion_source, suggestion_confidence, assigned_counterpart_account_id) VALUES (25, 1, 25, '2026-03-17', NULL, 74230, 'Pagamento recebido', '147a4b66-8611-5a6b-a94f-8720d305efbd', NULL, '3af155c77f00f2493b54427e311385f397913986cc95c0caa323c4e9d04de555', 'created', 60, NULL, NULL, NULL, NULL, NULL);
INSERT INTO import_lines (id, batch_id, line_no, date, time, amount, description, external_id, balance, fingerprint, outcome, transaction_id, assigned_payee_id, suggested_tag_id, suggestion_source, suggestion_confidence, assigned_counterpart_account_id) VALUES (26, 1, 26, '2026-03-16', NULL, -24990, 'Pg *Financiamento Exemplo', '6bc1d59b-a044-5c72-9cc2-06c2ae2be4d9', NULL, '2612dedcd293a36cefcf6dbbc47444d5846264b754fba1410443e91b352cbfc7', 'created', 61, NULL, NULL, NULL, NULL, NULL);
INSERT INTO import_lines (id, batch_id, line_no, date, time, amount, description, external_id, balance, fingerprint, outcome, transaction_id, assigned_payee_id, suggested_tag_id, suggestion_source, suggestion_confidence, assigned_counterpart_account_id) VALUES (27, 1, 27, '2026-03-16', NULL, -1230, 'Nu Seguro Celular', '0f0e0466-481f-5583-84ce-7b98cf09f5f3', NULL, 'c582f082da213773a7b61634845fd28124e264013f11056fd401e058580efbb4', 'created', 62, NULL, NULL, NULL, NULL, NULL);
INSERT INTO import_lines (id, batch_id, line_no, date, time, amount, description, external_id, balance, fingerprint, outcome, transaction_id, assigned_payee_id, suggested_tag_id, suggestion_source, suggestion_confidence, assigned_counterpart_account_id) VALUES (28, 1, 28, '2026-03-15', NULL, -800, 'Padaria da Praca', '723b3a74-cc37-5086-a354-a225075d4cd8', NULL, '0c15a1dd4a8224f84a14ba86d5a27416335e0d22cd069f4e4d0d1bf74ee5cbcd', 'created', 63, NULL, 2, 'rule', 'high', NULL);
INSERT INTO import_lines (id, batch_id, line_no, date, time, amount, description, external_id, balance, fingerprint, outcome, transaction_id, assigned_payee_id, suggested_tag_id, suggestion_source, suggestion_confidence, assigned_counterpart_account_id) VALUES (29, 1, 29, '2026-03-14', NULL, -11367, 'Assinatura Exemplo* Sub', '518c09ac-1928-5a4a-8963-1fcd1039ea9e', NULL, 'c49dbadeb8bd90ae3f443c5ac050f0553baba052b5927018add8ccf6418c3d3c', 'created', 64, NULL, NULL, NULL, NULL, NULL);
INSERT INTO import_lines (id, batch_id, line_no, date, time, amount, description, external_id, balance, fingerprint, outcome, transaction_id, assigned_payee_id, suggested_tag_id, suggestion_source, suggestion_confidence, assigned_counterpart_account_id) VALUES (30, 1, 30, '2026-03-14', NULL, -397, 'IOF de "Assinatura Exemplo* Sub"', '518c09ac-1928-5a4a-8963-1fcd1039ea9e', NULL, 'adcb6b58de55b431e0f59db5ccde46ddfa9c0ca9e498d8db61474883d97de469', 'created', 65, NULL, NULL, NULL, NULL, NULL);
INSERT INTO import_lines (id, batch_id, line_no, date, time, amount, description, external_id, balance, fingerprint, outcome, transaction_id, assigned_payee_id, suggested_tag_id, suggestion_source, suggestion_confidence, assigned_counterpart_account_id) VALUES (31, 1, 31, '2026-03-14', NULL, 397, 'IOF de volta de Assinatura Exemplo* Sub', '9cd87bc5-4f73-53bf-ada2-637e9933d79e', NULL, '6112c0eccb2bd00b033928c2645461e8d705e71f4fa08283ae73da0b7c4bbb02', 'created', 66, NULL, NULL, NULL, NULL, NULL);
INSERT INTO import_lines (id, batch_id, line_no, date, time, amount, description, external_id, balance, fingerprint, outcome, transaction_id, assigned_payee_id, suggested_tag_id, suggestion_source, suggestion_confidence, assigned_counterpart_account_id) VALUES (32, 1, 32, '2026-03-12', NULL, -3050, 'Amazon Marketplace - Parcela 1/5', '1d0f93d0-2d85-5682-945e-acb972ba2e8f', NULL, '684cbbb5b91fd78e7e67d68378b7544242f06554ff68a3fe341b0306cee6fd90', 'created', 67, NULL, NULL, NULL, NULL, NULL);
INSERT INTO import_lines (id, batch_id, line_no, date, time, amount, description, external_id, balance, fingerprint, outcome, transaction_id, assigned_payee_id, suggested_tag_id, suggestion_source, suggestion_confidence, assigned_counterpart_account_id) VALUES (33, 1, 33, '2026-03-10', NULL, -13941, 'Escola Exemplo - Parcela 11/12', 'a7e0bd07-0206-57e4-aae6-0d483f5180b0', NULL, 'f630874bbe2b28c32eb688ca1402e41b5196dbfe1beaaa145ca629e73e5b3638', 'created', 68, NULL, NULL, NULL, NULL, NULL);
INSERT INTO import_lines (id, batch_id, line_no, date, time, amount, description, external_id, balance, fingerprint, outcome, transaction_id, assigned_payee_id, suggested_tag_id, suggestion_source, suggestion_confidence, assigned_counterpart_account_id) VALUES (34, 1, 34, '2026-03-10', NULL, -7799, 'Loja Exemplo*Outlet - Parcela 2/3', '6ee23f4c-d4f2-5858-b17b-37fba1645cb8', NULL, 'dd8004c21da5e81398ce7807cbf3e24c3e6f9640dc37dc57f57762d043bc69ab', 'created', 69, NULL, NULL, NULL, NULL, NULL);
INSERT INTO import_lines (id, batch_id, line_no, date, time, amount, description, external_id, balance, fingerprint, outcome, transaction_id, assigned_payee_id, suggested_tag_id, suggestion_source, suggestion_confidence, assigned_counterpart_account_id) VALUES (35, 1, 35, '2026-03-10', NULL, -3566, 'Farmacia Exemplo Filial - Parcela 2/3', 'baad3d43-c649-54e2-b107-699aa0234120', NULL, '6c6e5bc16912f0866dea340f3f7e5b2da9969f10316b658c5e0bebefae0a23d0', 'created', 70, NULL, NULL, NULL, NULL, NULL);
INSERT INTO import_lines (id, batch_id, line_no, date, time, amount, description, external_id, balance, fingerprint, outcome, transaction_id, assigned_payee_id, suggested_tag_id, suggestion_source, suggestion_confidence, assigned_counterpart_account_id) VALUES (36, 1, 36, '2026-03-10', NULL, -4372, 'Amazon Marketplace - Parcela 2/6', '3b420918-f3f3-557c-94cc-4f1acf177e8f', NULL, '0d21b79fab55232cfd51dbd32c7e12db737eec74225cf24c3f1cc7221b590320', 'created', 71, NULL, NULL, NULL, NULL, NULL);
INSERT INTO import_lines (id, batch_id, line_no, date, time, amount, description, external_id, balance, fingerprint, outcome, transaction_id, assigned_payee_id, suggested_tag_id, suggestion_source, suggestion_confidence, assigned_counterpart_account_id) VALUES (37, 1, 37, '2026-03-10', NULL, -2058, 'Paypal *Animeexemplo', 'ef281d56-db43-5475-af3a-e40fe4901211', NULL, '4fbb347a5be17d70f78d2cfd859794304fa630e08e38a986b2aa659530b30d68', 'created', 72, NULL, NULL, NULL, NULL, NULL);
INSERT INTO import_lines (id, batch_id, line_no, date, time, amount, description, external_id, balance, fingerprint, outcome, transaction_id, assigned_payee_id, suggested_tag_id, suggestion_source, suggestion_confidence, assigned_counterpart_account_id) VALUES (38, 1, 38, '2026-03-10', NULL, -72, 'IOF de "Paypal *Animeexemplo"', 'ef281d56-db43-5475-af3a-e40fe4901211', NULL, '7a1eaea63f6541ce94dddd93ea0c7872705f2b4407a0ff729b480884b62ef2cc', 'created', 73, NULL, NULL, NULL, NULL, NULL);
INSERT INTO import_lines (id, batch_id, line_no, date, time, amount, description, external_id, balance, fingerprint, outcome, transaction_id, assigned_payee_id, suggested_tag_id, suggestion_source, suggestion_confidence, assigned_counterpart_account_id) VALUES (39, 1, 39, '2026-03-10', NULL, 72, 'IOF de volta de Paypal *Animeexemplo', '8bf68da7-18b8-5e92-9bda-b6036e5f559c', NULL, '030596a529d56182a6245059b14e928c5d11d5ed3812ed047e309489938d1ed1', 'created', 74, NULL, NULL, NULL, NULL, NULL);
INSERT INTO import_lines (id, batch_id, line_no, date, time, amount, description, external_id, balance, fingerprint, outcome, transaction_id, assigned_payee_id, suggested_tag_id, suggestion_source, suggestion_confidence, assigned_counterpart_account_id) VALUES (40, 1, 40, '2026-03-10', NULL, -3609, 'Amazon BR VI - NuPay - Parcela 2/6', '252644b5-300f-517b-acde-d7f540735eb0', NULL, '2145753a891c675053adafe261400ca13b2522e05fb1676652896db7a9ead9f3', 'created', 75, NULL, NULL, NULL, NULL, NULL);
INSERT INTO import_lines (id, batch_id, line_no, date, time, amount, description, external_id, balance, fingerprint, outcome, transaction_id, assigned_payee_id, suggested_tag_id, suggestion_source, suggestion_confidence, assigned_counterpart_account_id) VALUES (41, 1, 41, '2026-03-10', NULL, -3255, 'Amazon Marketplace - Parcela 2/5', 'e15ec21e-4e7e-5dc6-8c4f-9ba6036db0d8', NULL, '0dce78f14d0d453444a19c8d3c84c6cb83113e4a95d06f43c67407cd809c4b0e', 'created', 76, NULL, NULL, NULL, NULL, NULL);
INSERT INTO import_lines (id, batch_id, line_no, date, time, amount, description, external_id, balance, fingerprint, outcome, transaction_id, assigned_payee_id, suggested_tag_id, suggestion_source, suggestion_confidence, assigned_counterpart_account_id) VALUES (42, 1, 42, '2026-03-10', NULL, -3469, 'Amazon Marketplace - Parcela 2/5', 'dc17bc1a-15d5-5ec8-b5ff-9f6b5c2353ae', NULL, 'a7b8aafa88f9f4a5a1e1cd47e54dc6fcd6c2bd4e471fe93456d6f781bbd29397', 'created', 77, NULL, NULL, NULL, NULL, NULL);
INSERT INTO import_lines (id, batch_id, line_no, date, time, amount, description, external_id, balance, fingerprint, outcome, transaction_id, assigned_payee_id, suggested_tag_id, suggestion_source, suggestion_confidence, assigned_counterpart_account_id) VALUES (43, 1, 43, '2026-03-10', NULL, -4235, 'Amazon Marketplace - Parcela 2/6', '0e3e2a68-c855-5d54-bfe3-7f4d46c3d31f', NULL, '2a7a58416c8282a2e06dacc6cd20235cf03e625476d15ac798452196256afc0f', 'created', 78, NULL, NULL, NULL, NULL, NULL);
INSERT INTO import_lines (id, batch_id, line_no, date, time, amount, description, external_id, balance, fingerprint, outcome, transaction_id, assigned_payee_id, suggested_tag_id, suggestion_source, suggestion_confidence, assigned_counterpart_account_id) VALUES (44, 2, 1, '2026-03-02', NULL, 321, 'Crédito em conta', '89ef0da3-9570-5c21-a77d-bef134e4446f', NULL, 'b069b0a84be2c49bc737a24621ecd5d503d2783b88bdf77db3d48289c83511f8', 'created', 79, NULL, NULL, NULL, NULL, NULL);
INSERT INTO import_lines (id, batch_id, line_no, date, time, amount, description, external_id, balance, fingerprint, outcome, transaction_id, assigned_payee_id, suggested_tag_id, suggestion_source, suggestion_confidence, assigned_counterpart_account_id) VALUES (45, 2, 2, '2026-03-04', NULL, 500000, 'Resgate RDB', 'a50027e1-5a1b-5297-959b-2758ae905799', NULL, '4c309948cb853b9500f1dacb3d8b46e2accc369adc6cb3dcaea33a04ec0eea56', 'created', 80, NULL, NULL, NULL, NULL, NULL);
INSERT INTO import_lines (id, batch_id, line_no, date, time, amount, description, external_id, balance, fingerprint, outcome, transaction_id, assigned_payee_id, suggested_tag_id, suggestion_source, suggestion_confidence, assigned_counterpart_account_id) VALUES (46, 2, 3, '2026-03-04', NULL, -485000, 'Transferência enviada pelo Pix - COMERCIAL EXEMPLO DE ELETRONICOS LTDA - 11.111.111/0001-11 - BANCO EXEMPLO S.A. (0999) Agência: 1 Conta: 1234567-8', 'edd0ae27-6142-56d3-9d8e-bce52f2fab79', NULL, '0f2968c676f352c2e48d9d7434e9b051f9686fa56296782312175eda5e6f8190', 'created', 8, NULL, NULL, NULL, NULL, NULL);
INSERT INTO import_lines (id, batch_id, line_no, date, time, amount, description, external_id, balance, fingerprint, outcome, transaction_id, assigned_payee_id, suggested_tag_id, suggestion_source, suggestion_confidence, assigned_counterpart_account_id) VALUES (47, 2, 4, '2026-03-04', NULL, 320000, 'Transferência recebida pelo Pix - MARIA TESTE DA SILVA - •••.111.111-•• - BANCO EXEMPLO S.A. (0999) Agência: 10 Conta: 12345-6', 'f43b6294-776e-5c1c-8f84-615046ac3214', NULL, '4972512aad15f30955562df30390138bd2a1bb69fbc7cb44da63c3cb06a806a6', 'created', 81, NULL, NULL, NULL, NULL, NULL);
INSERT INTO import_lines (id, batch_id, line_no, date, time, amount, description, external_id, balance, fingerprint, outcome, transaction_id, assigned_payee_id, suggested_tag_id, suggestion_source, suggestion_confidence, assigned_counterpart_account_id) VALUES (48, 2, 5, '2026-03-04', NULL, -90000, 'Pagamento de fatura', 'fafd8396-7d57-5257-a354-9a6dd0f67f49', NULL, '8a50f619187fd1417127c7f2576190a67dc9c5f91774045c76920b289004b39e', 'created', 82, NULL, NULL, NULL, NULL, NULL);
INSERT INTO import_lines (id, batch_id, line_no, date, time, amount, description, external_id, balance, fingerprint, outcome, transaction_id, assigned_payee_id, suggested_tag_id, suggestion_source, suggestion_confidence, assigned_counterpart_account_id) VALUES (49, 2, 6, '2026-03-04', NULL, -100000, 'Aplicação RDB', '5df77cf2-117d-5cbb-8ed2-c5e533de4463', NULL, '2afc2845676abb9441b89f95d3aac1c49543ce5303e58ddd0a81574cd2f513fa', 'created', 83, NULL, NULL, NULL, NULL, NULL);
INSERT INTO import_lines (id, batch_id, line_no, date, time, amount, description, external_id, balance, fingerprint, outcome, transaction_id, assigned_payee_id, suggested_tag_id, suggestion_source, suggestion_confidence, assigned_counterpart_account_id) VALUES (50, 2, 7, '2026-03-05', NULL, -540, 'Compra no débito - EXEMPLO PEDAGIO S.A*ATM TMOB', '1f8d44ca-a95a-583f-a9e3-40adaded05da', NULL, 'd52f2ba3762626dcad20d85d36287dd72c9383bf5225e83bb8d3ddb976e24979', 'created', 84, NULL, NULL, NULL, NULL, NULL);
INSERT INTO import_lines (id, batch_id, line_no, date, time, amount, description, external_id, balance, fingerprint, outcome, transaction_id, assigned_payee_id, suggested_tag_id, suggestion_source, suggestion_confidence, assigned_counterpart_account_id) VALUES (51, 2, 8, '2026-03-05', NULL, -50000, 'Aplicação RDB', '87243ed4-8987-58e1-9d95-82ea58eb5e4a', NULL, '1807c3575b04e2e90caafe5995c10c480f3fcb2d67947b9743fe88bf76d647b3', 'created', 85, NULL, NULL, NULL, NULL, NULL);
INSERT INTO import_lines (id, batch_id, line_no, date, time, amount, description, external_id, balance, fingerprint, outcome, transaction_id, assigned_payee_id, suggested_tag_id, suggestion_source, suggestion_confidence, assigned_counterpart_account_id) VALUES (52, 2, 9, '2026-03-07', NULL, -540, 'Compra no débito - EXEMPLO PEDAGIO S.A*ATM TMOB', 'ade95557-713c-5815-b867-9c46c68ec7df', NULL, 'ec89c8478f5eb9b8525aba5928e2f0198bd72956795fedfa806718689600e3b1', 'created', 86, NULL, NULL, NULL, NULL, NULL);
INSERT INTO import_lines (id, batch_id, line_no, date, time, amount, description, external_id, balance, fingerprint, outcome, transaction_id, assigned_payee_id, suggested_tag_id, suggestion_source, suggestion_confidence, assigned_counterpart_account_id) VALUES (53, 2, 10, '2026-03-07', NULL, -540, 'Compra no débito - EXEMPLO PEDAGIO S.A*ATM TMOB', '382e8808-efd4-507b-81cc-1115c7ada820', NULL, '06e525145fa6bf2384670226d8c4dadac396bb69142264aea103d10841182d5c', 'created', 87, NULL, NULL, NULL, NULL, NULL);
INSERT INTO import_lines (id, batch_id, line_no, date, time, amount, description, external_id, balance, fingerprint, outcome, transaction_id, assigned_payee_id, suggested_tag_id, suggestion_source, suggestion_confidence, assigned_counterpart_account_id) VALUES (54, 2, 11, '2026-03-10', NULL, -45000, 'Pagamento de boleto efetuado - ASSOCIACAO EXEMPLO DE ENSINO', 'a27a7005-20e7-59d9-83c0-c5e5b7d65d71', NULL, 'af7301d362d4244c41153e72049ac48cc7e1917f7068b31d5dc6a667287c547b', 'created', 88, NULL, NULL, NULL, NULL, NULL);
INSERT INTO import_lines (id, batch_id, line_no, date, time, amount, description, external_id, balance, fingerprint, outcome, transaction_id, assigned_payee_id, suggested_tag_id, suggestion_source, suggestion_confidence, assigned_counterpart_account_id) VALUES (55, 2, 12, '2026-03-10', NULL, 45000, 'Resgate RDB', '644aba82-6762-50b2-a740-494952d0f3d0', NULL, '56cd051b480a1938d184eb1ab36111378f9bb0d0a7a2998a0c6948dccc2e539e', 'created', 89, NULL, NULL, NULL, NULL, NULL);
INSERT INTO import_lines (id, batch_id, line_no, date, time, amount, description, external_id, balance, fingerprint, outcome, transaction_id, assigned_payee_id, suggested_tag_id, suggestion_source, suggestion_confidence, assigned_counterpart_account_id) VALUES (56, 2, 13, '2026-03-11', NULL, -12000, 'Transferência enviada pelo Pix - JOAO EXEMPLO PEREIRA - •••.222.222-•• - NU PAGAMENTOS - IP (0260) Agência: 1 Conta: 1111111-1', 'bc15b6f0-3e35-5de3-be67-79463f9f00a8', NULL, 'e56815ed059f8cdf2bf51f0d30c425a00ed0f794a126bcb6ac9dae89ae491cab', 'created', 90, NULL, NULL, NULL, NULL, NULL);
INSERT INTO import_lines (id, batch_id, line_no, date, time, amount, description, external_id, balance, fingerprint, outcome, transaction_id, assigned_payee_id, suggested_tag_id, suggestion_source, suggestion_confidence, assigned_counterpart_account_id) VALUES (57, 2, 14, '2026-03-14', NULL, -5000, 'Transferência enviada pelo Pix - JOAO EXEMPLO PEREIRA - •••.222.222-•• - NU PAGAMENTOS - IP (0260) Agência: 1 Conta: 1111111-1', '9f9986b9-ef2c-5253-9d01-4a14bcc0f210', NULL, '1bf36de00909d1cc652296688c39d7c85f8f98588732ff7d1e003e51efba7b3c', 'created', 91, NULL, NULL, NULL, NULL, NULL);
INSERT INTO import_lines (id, batch_id, line_no, date, time, amount, description, external_id, balance, fingerprint, outcome, transaction_id, assigned_payee_id, suggested_tag_id, suggestion_source, suggestion_confidence, assigned_counterpart_account_id) VALUES (58, 2, 15, '2026-03-16', NULL, -98015, 'Pagamento de boleto efetuado - INSTITUICAO DE PAGAMENTO EXEMPLO LTDA', '1e617441-e858-5ec8-ad45-9e39dc78332e', NULL, '2bce55f06e0e4b8e72a3449e25025ae9506d3f1fc5d6effad054b859e608212b', 'created', 92, NULL, NULL, NULL, NULL, NULL);
INSERT INTO import_lines (id, batch_id, line_no, date, time, amount, description, external_id, balance, fingerprint, outcome, transaction_id, assigned_payee_id, suggested_tag_id, suggestion_source, suggestion_confidence, assigned_counterpart_account_id) VALUES (59, 2, 16, '2026-03-17', NULL, -74230, 'Pagamento de fatura', '147a4b66-8611-5a6b-a94f-8720d305efbd', NULL, '11aeda19bcc0fab4879c445e79219213ecad05754f922ea8baf068e38f10a17f', 'created', 60, NULL, NULL, NULL, NULL, NULL);
INSERT INTO import_lines (id, batch_id, line_no, date, time, amount, description, external_id, balance, fingerprint, outcome, transaction_id, assigned_payee_id, suggested_tag_id, suggestion_source, suggestion_confidence, assigned_counterpart_account_id) VALUES (60, 2, 17, '2026-03-19', NULL, 210000, 'Transferência recebida pelo Pix - MARIA TESTE DA SILVA - •••.111.111-•• - BANCO EXEMPLO S.A. (0999) Agência: 10 Conta: 12345-6', '6244e6c7-cc74-5b9a-bf08-9f06a01a47df', NULL, '80cd0eaf43f1bb728550b5e2fb91cec9f44db004637f7d38a6ed1503f501b232', 'created', 93, NULL, NULL, NULL, NULL, NULL);
INSERT INTO import_lines (id, batch_id, line_no, date, time, amount, description, external_id, balance, fingerprint, outcome, transaction_id, assigned_payee_id, suggested_tag_id, suggestion_source, suggestion_confidence, assigned_counterpart_account_id) VALUES (61, 2, 18, '2026-03-21', NULL, 2284, 'Crédito em conta', '562b91e9-50ca-5f18-800d-07fb1aafea7f', NULL, 'b4d168982c19b8210925534d503a2afd7bb7a2ebd65d492c85b49bda2f7ce3fd', 'created', 94, NULL, NULL, NULL, NULL, NULL);
INSERT INTO import_lines (id, batch_id, line_no, date, time, amount, description, external_id, balance, fingerprint, outcome, transaction_id, assigned_payee_id, suggested_tag_id, suggestion_source, suggestion_confidence, assigned_counterpart_account_id) VALUES (62, 2, 19, '2026-03-21', NULL, -20000, 'Transferência enviada pelo Pix - ANA EXEMPLO COSTA - •••.333.333-•• - NU PAGAMENTOS - IP (0260) Agência: 1 Conta: 2222222-2', '402fe197-7ab4-5976-865e-76fdfb9d0135', NULL, '8b16736367aaa8d040548d992258016fdc1fb0dea3d66550dc049dc8e57bee8f', 'created', 95, NULL, NULL, NULL, NULL, NULL);
INSERT INTO import_lines (id, batch_id, line_no, date, time, amount, description, external_id, balance, fingerprint, outcome, transaction_id, assigned_payee_id, suggested_tag_id, suggestion_source, suggestion_confidence, assigned_counterpart_account_id) VALUES (63, 2, 20, '2026-03-21', NULL, -20000, 'Transferência enviada pelo Pix - JOAO EXEMPLO PEREIRA - •••.222.222-•• - NU PAGAMENTOS - IP (0260) Agência: 1 Conta: 1111111-1', '5af89fe1-f586-5752-988c-ca1a8dc9d513', NULL, 'd7efd4f786ca21b991e5693f1e3ec7aae45d9053727d8e16a32b4398b47fbdea', 'created', 96, NULL, NULL, NULL, NULL, NULL);
INSERT INTO import_lines (id, batch_id, line_no, date, time, amount, description, external_id, balance, fingerprint, outcome, transaction_id, assigned_payee_id, suggested_tag_id, suggestion_source, suggestion_confidence, assigned_counterpart_account_id) VALUES (64, 2, 21, '2026-03-23', NULL, 300000, 'Resgate RDB', '07b1c324-7fce-5ec2-a95e-96291a9e43f7', NULL, 'a365daf3c0ea8fc33d75ebbbc7d23232d3030dc3939c7e555d00e96035685b57', 'created', 97, NULL, NULL, NULL, NULL, NULL);
INSERT INTO import_lines (id, batch_id, line_no, date, time, amount, description, external_id, balance, fingerprint, outcome, transaction_id, assigned_payee_id, suggested_tag_id, suggestion_source, suggestion_confidence, assigned_counterpart_account_id) VALUES (65, 2, 22, '2026-03-23', NULL, -312000, 'Transferência enviada pelo Pix - LOJA EXEMPLO DE RELOGIOS LTDA                       - 22.222.222/0001-22 - BANCO EXEMPLO S.A. (0999) Agência: 184 Conta: 10397-6', 'bf892c2c-e434-508a-bd5e-95324f9e0670', NULL, '3ab2c356f8078048914c7754e89ef5c7d93270b21b8bb39cd75e5294362c9859', 'created', 98, NULL, NULL, NULL, NULL, NULL);
INSERT INTO import_profiles (id, name, settings, layout_key, last_account_id, created_at, updated_at) VALUES (1, 'Planilha', '{}', 'data;valor', 7, '2026-12-04T21:36:30Z', '2026-12-04T21:36:30Z');
INSERT INTO import_promotions (transaction_id, batch_id, original_date, original_time, original_description, original_payee_id, split_a_id, split_a_amount, split_a_estimated, split_b_id, split_b_amount, split_b_estimated, tagged_split_id, original_tags) VALUES (8, 2, '2026-03-04', NULL, 'Internet', 3, 15, 485000, 0, 16, -485000, 0, 15, '1');
INSERT INTO installment_plan_tags (plan_id, tag_id) VALUES (1, 1);
INSERT INTO installment_plan_tags (plan_id, tag_id) VALUES (2, 1);
INSERT INTO installment_plans (id, account_id, purchase_date, count, total, description, payee_id, ended, created_at) VALUES (1, 12, '2026-02-05', 3, 30000, 'Geladeira', 2, 0, '2026-12-04T21:36:29Z');
INSERT INTO installment_plans (id, account_id, purchase_date, count, total, description, payee_id, ended, created_at) VALUES (2, 12, '2026-03-18', 5, 15360, 'Amazon', NULL, 0, '2026-12-04T21:36:30Z');
INSERT INTO meta (key, value) VALUES ('change_counter', '25');
INSERT INTO meta (key, value) VALUES ('currency', 'BRL');
INSERT INTO meta (key, value) VALUES ('ledger_id', '00000000-0000-4000-8000-000000000010');
INSERT INTO meta (key, value) VALUES ('display_name', 'Livro da 0.1.0');
INSERT INTO payee_aliases (id, pattern, match_type, payee_id, created_from_batch_id, created_at) VALUES (1, 'padaria', 'contains', 1, NULL, '2026-12-04T21:36:29Z');
INSERT INTO payees (id, name, created_at) VALUES (1, 'Padaria Exemplo', '2026-12-04T21:36:29Z');
INSERT INTO payees (id, name, created_at) VALUES (2, 'Loja Exemplo', '2026-12-04T21:36:29Z');
INSERT INTO payees (id, name, created_at) VALUES (3, 'Internet', '2026-12-04T21:36:29Z');
INSERT INTO payees (id, name, created_at) VALUES (4, 'Aluguel', '2026-12-04T21:36:29Z');
INSERT INTO prices (id, date, currency, num, den, created_at) VALUES (1, '2026-02-09', 'USD', 21, 4, '2026-12-04T21:36:29Z');
INSERT INTO report_filter_set_accounts (set_id, account_id) VALUES (1, 7);
INSERT INTO report_filter_set_tags (set_id, tag_id) VALUES (1, 1);
INSERT INTO report_filter_sets (id, tab, name, period, is_default, created_at, updated_at) VALUES (1, 'gastos', 'Casa', 'este-mes', 1, '2026-12-04T21:36:29Z', '2026-12-04T21:36:29Z');
INSERT INTO schedule_suggestion_dismissals (key, label, created_at) VALUES ('padaria', 'Padaria Exemplo', '2026-12-04T21:36:29Z');
INSERT INTO scheduled_skips (schedule_id, nominal) VALUES (2, '2026-03-20');
INSERT INTO scheduled_transaction_tags (schedule_id, tag_id) VALUES (1, 1);
INSERT INTO scheduled_transaction_tags (schedule_id, tag_id) VALUES (2, 1);
INSERT INTO scheduled_transactions (id, name, description, kind, from_account_id, to_account_id, amount_state, amount, payee_id, rule, adjust, paused, generated_through, created_at) VALUES (1, 'Internet', 'Internet', 'expense', 7, 4, 'fixed', 485000, 3, '{"day":{"kind":"list","days":[4]},"month":{"kind":"all"},"start":"2026-03-01"}', 'none', 0, '2027-03-01', '2026-12-04T21:36:29Z');
INSERT INTO scheduled_transactions (id, name, description, kind, from_account_id, to_account_id, amount_state, amount, payee_id, rule, adjust, paused, generated_through, created_at) VALUES (2, 'Aluguel', 'Aluguel', 'expense', 7, 4, 'fixed', 150000, 4, '{"day":{"kind":"list","days":[20]},"month":{"kind":"all"},"start":"2026-03-01"}', 'none', 0, '2027-03-01', '2026-12-04T21:36:29Z');
INSERT INTO split_tags (split_id, tag_id) VALUES (4, 2);
INSERT INTO split_tags (split_id, tag_id) VALUES (4, 3);
INSERT INTO split_tags (split_id, tag_id) VALUES (7, 1);
INSERT INTO split_tags (split_id, tag_id) VALUES (9, 1);
INSERT INTO split_tags (split_id, tag_id) VALUES (11, 1);
INSERT INTO split_tags (split_id, tag_id) VALUES (15, 1);
INSERT INTO split_tags (split_id, tag_id) VALUES (17, 1);
INSERT INTO split_tags (split_id, tag_id) VALUES (19, 1);
INSERT INTO split_tags (split_id, tag_id) VALUES (21, 1);
INSERT INTO split_tags (split_id, tag_id) VALUES (23, 1);
INSERT INTO split_tags (split_id, tag_id) VALUES (25, 1);
INSERT INTO split_tags (split_id, tag_id) VALUES (27, 1);
INSERT INTO split_tags (split_id, tag_id) VALUES (29, 1);
INSERT INTO split_tags (split_id, tag_id) VALUES (31, 1);
INSERT INTO split_tags (split_id, tag_id) VALUES (33, 1);
INSERT INTO split_tags (split_id, tag_id) VALUES (35, 1);
INSERT INTO split_tags (split_id, tag_id) VALUES (37, 1);
INSERT INTO split_tags (split_id, tag_id) VALUES (41, 1);
INSERT INTO split_tags (split_id, tag_id) VALUES (43, 1);
INSERT INTO split_tags (split_id, tag_id) VALUES (45, 1);
INSERT INTO split_tags (split_id, tag_id) VALUES (47, 1);
INSERT INTO split_tags (split_id, tag_id) VALUES (49, 1);
INSERT INTO split_tags (split_id, tag_id) VALUES (51, 1);
INSERT INTO split_tags (split_id, tag_id) VALUES (53, 1);
INSERT INTO split_tags (split_id, tag_id) VALUES (55, 1);
INSERT INTO split_tags (split_id, tag_id) VALUES (57, 1);
INSERT INTO split_tags (split_id, tag_id) VALUES (59, 1);
INSERT INTO split_tags (split_id, tag_id) VALUES (61, 1);
INSERT INTO split_tags (split_id, tag_id) VALUES (64, 1);
INSERT INTO split_tags (split_id, tag_id) VALUES (66, 1);
INSERT INTO split_tags (split_id, tag_id) VALUES (68, 1);
INSERT INTO split_tags (split_id, tag_id) VALUES (70, 1);
INSERT INTO split_tags (split_id, tag_id) VALUES (72, 1);
INSERT INTO split_tags (split_id, tag_id) VALUES (74, 1);
INSERT INTO split_tags (split_id, tag_id) VALUES (76, 1);
INSERT INTO split_tags (split_id, tag_id) VALUES (78, 1);
INSERT INTO split_tags (split_id, tag_id) VALUES (80, 1);
INSERT INTO split_tags (split_id, tag_id) VALUES (82, 1);
INSERT INTO split_tags (split_id, tag_id) VALUES (84, 1);
INSERT INTO split_tags (split_id, tag_id) VALUES (86, 1);
INSERT INTO split_tags (split_id, tag_id) VALUES (88, 1);
INSERT INTO split_tags (split_id, tag_id) VALUES (90, 1);
INSERT INTO split_tags (split_id, tag_id) VALUES (92, 1);
INSERT INTO split_tags (split_id, tag_id) VALUES (94, 1);
INSERT INTO split_tags (split_id, tag_id) VALUES (96, 1);
INSERT INTO split_tags (split_id, tag_id) VALUES (98, 1);
INSERT INTO split_tags (split_id, tag_id) VALUES (100, 1);
INSERT INTO split_tags (split_id, tag_id) VALUES (102, 1);
INSERT INTO split_tags (split_id, tag_id) VALUES (104, 1);
INSERT INTO split_tags (split_id, tag_id) VALUES (106, 1);
INSERT INTO split_tags (split_id, tag_id) VALUES (108, 1);
INSERT INTO split_tags (split_id, tag_id) VALUES (109, 1);
INSERT INTO split_tags (split_id, tag_id) VALUES (111, 1);
INSERT INTO split_tags (split_id, tag_id) VALUES (113, 1);
INSERT INTO split_tags (split_id, tag_id) VALUES (115, 1);
INSERT INTO split_tags (split_id, tag_id) VALUES (118, 1);
INSERT INTO split_tags (split_id, tag_id) VALUES (122, 1);
INSERT INTO split_tags (split_id, tag_id) VALUES (124, 1);
INSERT INTO split_tags (split_id, tag_id) VALUES (126, 1);
INSERT INTO split_tags (split_id, tag_id) VALUES (128, 1);
INSERT INTO split_tags (split_id, tag_id) VALUES (130, 1);
INSERT INTO split_tags (split_id, tag_id) VALUES (132, 1);
INSERT INTO split_tags (split_id, tag_id) VALUES (134, 1);
INSERT INTO split_tags (split_id, tag_id) VALUES (136, 1);
INSERT INTO split_tags (split_id, tag_id) VALUES (138, 1);
INSERT INTO split_tags (split_id, tag_id) VALUES (140, 1);
INSERT INTO split_tags (split_id, tag_id) VALUES (142, 1);
INSERT INTO split_tags (split_id, tag_id) VALUES (144, 1);
INSERT INTO split_tags (split_id, tag_id) VALUES (146, 1);
INSERT INTO split_tags (split_id, tag_id) VALUES (148, 1);
INSERT INTO split_tags (split_id, tag_id) VALUES (150, 1);
INSERT INTO split_tags (split_id, tag_id) VALUES (152, 1);
INSERT INTO split_tags (split_id, tag_id) VALUES (154, 1);
INSERT INTO split_tags (split_id, tag_id) VALUES (156, 1);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (1, 1, 7, 100000, 0, '', 'none', NULL, 100000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (2, 1, 8, -100000, 0, '', 'none', NULL, -100000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (3, 2, 7, -1500, 0, '', 'none', NULL, -1500);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (4, 2, 4, 1500, 0, '', 'none', NULL, 1500);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (5, 3, 7, -5000, 0, '', 'none', NULL, -5000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (6, 3, 10, 5000, 0, '', 'none', NULL, 1000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (7, 4, 4, 10000, 0, '', 'none', NULL, 10000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (8, 4, 12, -10000, 0, '', 'none', NULL, -10000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (9, 5, 4, 10000, 0, '', 'none', NULL, 10000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (10, 5, 12, -10000, 0, '', 'none', NULL, -10000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (11, 6, 4, 10000, 0, '', 'none', NULL, 10000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (12, 6, 12, -10000, 0, '', 'none', NULL, -10000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (13, 7, 12, 10000, 0, '', 'none', NULL, 10000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (14, 7, 7, -10000, 0, '', 'none', NULL, -10000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (15, 8, 4, 485000, 0, '', 'none', NULL, 485000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (16, 8, 7, -485000, 0, '', 'none', NULL, -485000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (17, 9, 4, 485000, 0, '', 'none', NULL, 485000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (18, 9, 7, -485000, 0, '', 'none', NULL, -485000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (19, 10, 4, 485000, 0, '', 'none', NULL, 485000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (20, 10, 7, -485000, 0, '', 'none', NULL, -485000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (21, 11, 4, 485000, 0, '', 'none', NULL, 485000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (22, 11, 7, -485000, 0, '', 'none', NULL, -485000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (23, 12, 4, 485000, 0, '', 'none', NULL, 485000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (24, 12, 7, -485000, 0, '', 'none', NULL, -485000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (25, 13, 4, 485000, 0, '', 'none', NULL, 485000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (26, 13, 7, -485000, 0, '', 'none', NULL, -485000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (27, 14, 4, 485000, 0, '', 'none', NULL, 485000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (28, 14, 7, -485000, 0, '', 'none', NULL, -485000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (29, 15, 4, 485000, 0, '', 'none', NULL, 485000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (30, 15, 7, -485000, 0, '', 'none', NULL, -485000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (31, 16, 4, 485000, 0, '', 'none', NULL, 485000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (32, 16, 7, -485000, 0, '', 'none', NULL, -485000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (33, 17, 4, 485000, 0, '', 'none', NULL, 485000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (34, 17, 7, -485000, 0, '', 'none', NULL, -485000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (35, 18, 4, 485000, 0, '', 'none', NULL, 485000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (36, 18, 7, -485000, 0, '', 'none', NULL, -485000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (37, 19, 4, 485000, 0, '', 'none', NULL, 485000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (38, 19, 7, -485000, 0, '', 'none', NULL, -485000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (41, 21, 4, 150000, 0, '', 'none', NULL, 150000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (42, 21, 7, -150000, 0, '', 'none', NULL, -150000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (43, 22, 4, 150000, 0, '', 'none', NULL, 150000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (44, 22, 7, -150000, 0, '', 'none', NULL, -150000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (45, 23, 4, 150000, 0, '', 'none', NULL, 150000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (46, 23, 7, -150000, 0, '', 'none', NULL, -150000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (47, 24, 4, 150000, 0, '', 'none', NULL, 150000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (48, 24, 7, -150000, 0, '', 'none', NULL, -150000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (49, 25, 4, 150000, 0, '', 'none', NULL, 150000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (50, 25, 7, -150000, 0, '', 'none', NULL, -150000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (51, 26, 4, 150000, 0, '', 'none', NULL, 150000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (52, 26, 7, -150000, 0, '', 'none', NULL, -150000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (53, 27, 4, 150000, 0, '', 'none', NULL, 150000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (54, 27, 7, -150000, 0, '', 'none', NULL, -150000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (55, 28, 4, 150000, 0, '', 'none', NULL, 150000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (56, 28, 7, -150000, 0, '', 'none', NULL, -150000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (57, 29, 4, 150000, 0, '', 'none', NULL, 150000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (58, 29, 7, -150000, 0, '', 'none', NULL, -150000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (59, 30, 4, 150000, 0, '', 'none', NULL, 150000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (60, 30, 7, -150000, 0, '', 'none', NULL, -150000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (61, 31, 4, 150000, 0, '', 'none', NULL, 150000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (62, 31, 7, -150000, 0, '', 'none', NULL, -150000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (63, 32, 12, -3999, 0, '', 'none', NULL, -3999);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (64, 32, 4, 3999, 0, '', 'none', NULL, 3999);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (65, 33, 12, -15000, 0, '', 'none', NULL, -15000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (66, 33, 4, 15000, 0, '', 'none', NULL, 15000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (67, 34, 12, -13400, 0, '', 'none', NULL, -13400);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (68, 34, 4, 13400, 0, '', 'none', NULL, 13400);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (69, 35, 12, -29999, 0, '', 'none', NULL, -29999);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (70, 35, 4, 29999, 0, '', 'none', NULL, 29999);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (71, 36, 12, -2790, 0, '', 'none', NULL, -2790);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (72, 36, 4, 2790, 0, '', 'none', NULL, 2790);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (73, 37, 12, -3580, 0, '', 'none', NULL, -3580);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (74, 37, 4, 3580, 0, '', 'none', NULL, 3580);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (75, 38, 12, -11600, 0, '', 'none', NULL, -11600);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (76, 38, 4, 11600, 0, '', 'none', NULL, 11600);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (77, 39, 12, -1059, 0, '', 'none', NULL, -1059);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (78, 39, 4, 1059, 0, '', 'none', NULL, 1059);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (79, 40, 12, -6544, 0, '', 'none', NULL, -6544);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (80, 40, 4, 6544, 0, '', 'none', NULL, 6544);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (81, 41, 12, -8481, 0, '', 'none', NULL, -8481);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (82, 41, 4, 8481, 0, '', 'none', NULL, 8481);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (83, 42, 12, -1990, 0, '', 'none', NULL, -1990);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (84, 42, 4, 1990, 0, '', 'none', NULL, 1990);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (85, 43, 12, -2476, 0, '', 'none', NULL, -2476);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (86, 43, 4, 2476, 0, '', 'none', NULL, 2476);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (87, 44, 12, -4000, 0, '', 'none', NULL, -4000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (88, 44, 4, 4000, 0, '', 'none', NULL, 4000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (89, 45, 12, 8748, 0, '', 'none', NULL, 8748);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (90, 45, 3, -8748, 0, '', 'none', NULL, -8748);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (91, 46, 12, -5552, 0, '', 'none', NULL, -5552);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (92, 46, 4, 5552, 0, '', 'none', NULL, 5552);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (93, 47, 12, -194, 0, '', 'none', NULL, -194);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (94, 47, 4, 194, 0, '', 'none', NULL, 194);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (95, 48, 12, 194, 0, '', 'none', NULL, 194);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (96, 48, 3, -194, 0, '', 'none', NULL, -194);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (97, 49, 12, -16940, 0, '', 'none', NULL, -16940);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (98, 49, 4, 16940, 0, '', 'none', NULL, 16940);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (99, 50, 12, -699, 0, '', 'none', NULL, -699);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (100, 50, 4, 699, 0, '', 'none', NULL, 699);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (101, 51, 12, -12147, 0, '', 'none', NULL, -12147);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (102, 51, 4, 12147, 0, '', 'none', NULL, 12147);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (103, 52, 12, -425, 0, '', 'none', NULL, -425);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (104, 52, 4, 425, 0, '', 'none', NULL, 425);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (105, 53, 12, 425, 0, '', 'none', NULL, 425);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (106, 53, 3, -425, 0, '', 'none', NULL, -425);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (107, 54, 12, -3072, 0, '', 'none', NULL, -3072);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (108, 54, 4, 3072, 0, '', 'none', NULL, 3072);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (109, 55, 4, 3072, 0, '', 'none', NULL, 3072);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (110, 55, 12, -3072, 0, '', 'none', NULL, -3072);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (111, 56, 4, 3072, 0, '', 'none', NULL, 3072);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (112, 56, 12, -3072, 0, '', 'none', NULL, -3072);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (113, 57, 4, 3072, 0, '', 'none', NULL, 3072);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (114, 57, 12, -3072, 0, '', 'none', NULL, -3072);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (115, 58, 4, 3072, 0, '', 'none', NULL, 3072);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (116, 58, 12, -3072, 0, '', 'none', NULL, -3072);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (117, 59, 12, -299, 0, '', 'none', NULL, -299);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (118, 59, 4, 299, 0, '', 'none', NULL, 299);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (119, 60, 12, 74230, 0, '', 'none', NULL, 74230);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (120, 60, 7, -74230, 0, '', 'none', NULL, -74230);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (121, 61, 12, -24990, 0, '', 'none', NULL, -24990);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (122, 61, 4, 24990, 0, '', 'none', NULL, 24990);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (123, 62, 12, -1230, 0, '', 'none', NULL, -1230);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (124, 62, 4, 1230, 0, '', 'none', NULL, 1230);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (125, 63, 12, -800, 0, '', 'none', NULL, -800);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (126, 63, 4, 800, 0, '', 'none', NULL, 800);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (127, 64, 12, -11367, 0, '', 'none', NULL, -11367);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (128, 64, 4, 11367, 0, '', 'none', NULL, 11367);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (129, 65, 12, -397, 0, '', 'none', NULL, -397);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (130, 65, 4, 397, 0, '', 'none', NULL, 397);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (131, 66, 12, 397, 0, '', 'none', NULL, 397);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (132, 66, 3, -397, 0, '', 'none', NULL, -397);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (133, 67, 12, -3050, 0, '', 'none', NULL, -3050);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (134, 67, 4, 3050, 0, '', 'none', NULL, 3050);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (135, 68, 12, -13941, 0, '', 'none', NULL, -13941);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (136, 68, 4, 13941, 0, '', 'none', NULL, 13941);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (137, 69, 12, -7799, 0, '', 'none', NULL, -7799);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (138, 69, 4, 7799, 0, '', 'none', NULL, 7799);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (139, 70, 12, -3566, 0, '', 'none', NULL, -3566);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (140, 70, 4, 3566, 0, '', 'none', NULL, 3566);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (141, 71, 12, -4372, 0, '', 'none', NULL, -4372);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (142, 71, 4, 4372, 0, '', 'none', NULL, 4372);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (143, 72, 12, -2058, 0, '', 'none', NULL, -2058);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (144, 72, 4, 2058, 0, '', 'none', NULL, 2058);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (145, 73, 12, -72, 0, '', 'none', NULL, -72);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (146, 73, 4, 72, 0, '', 'none', NULL, 72);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (147, 74, 12, 72, 0, '', 'none', NULL, 72);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (148, 74, 3, -72, 0, '', 'none', NULL, -72);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (149, 75, 12, -3609, 0, '', 'none', NULL, -3609);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (150, 75, 4, 3609, 0, '', 'none', NULL, 3609);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (151, 76, 12, -3255, 0, '', 'none', NULL, -3255);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (152, 76, 4, 3255, 0, '', 'none', NULL, 3255);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (153, 77, 12, -3469, 0, '', 'none', NULL, -3469);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (154, 77, 4, 3469, 0, '', 'none', NULL, 3469);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (155, 78, 12, -4235, 0, '', 'none', NULL, -4235);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (156, 78, 4, 4235, 0, '', 'none', NULL, 4235);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (157, 79, 7, 321, 0, '', 'none', NULL, 321);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (158, 79, 3, -321, 0, '', 'none', NULL, -321);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (159, 80, 7, 500000, 0, '', 'none', NULL, 500000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (160, 80, 3, -500000, 0, '', 'none', NULL, -500000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (161, 81, 7, 320000, 0, '', 'none', NULL, 320000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (162, 81, 3, -320000, 0, '', 'none', NULL, -320000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (163, 82, 7, -90000, 0, '', 'none', NULL, -90000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (164, 82, 4, 90000, 0, '', 'none', NULL, 90000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (165, 83, 7, -100000, 0, '', 'none', NULL, -100000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (166, 83, 4, 100000, 0, '', 'none', NULL, 100000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (167, 84, 7, -540, 0, '', 'none', NULL, -540);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (168, 84, 4, 540, 0, '', 'none', NULL, 540);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (169, 85, 7, -50000, 0, '', 'none', NULL, -50000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (170, 85, 4, 50000, 0, '', 'none', NULL, 50000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (171, 86, 7, -540, 0, '', 'none', NULL, -540);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (172, 86, 4, 540, 0, '', 'none', NULL, 540);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (173, 87, 7, -540, 0, '', 'none', NULL, -540);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (174, 87, 4, 540, 0, '', 'none', NULL, 540);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (175, 88, 7, -45000, 0, '', 'none', NULL, -45000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (176, 88, 4, 45000, 0, '', 'none', NULL, 45000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (177, 89, 7, 45000, 0, '', 'none', NULL, 45000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (178, 89, 3, -45000, 0, '', 'none', NULL, -45000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (179, 90, 7, -12000, 0, '', 'none', NULL, -12000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (180, 90, 4, 12000, 0, '', 'none', NULL, 12000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (181, 91, 7, -5000, 0, '', 'none', NULL, -5000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (182, 91, 4, 5000, 0, '', 'none', NULL, 5000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (183, 92, 7, -98015, 0, '', 'none', NULL, -98015);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (184, 92, 4, 98015, 0, '', 'none', NULL, 98015);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (185, 93, 7, 210000, 0, '', 'none', NULL, 210000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (186, 93, 3, -210000, 0, '', 'none', NULL, -210000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (187, 94, 7, 2284, 0, '', 'none', NULL, 2284);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (188, 94, 3, -2284, 0, '', 'none', NULL, -2284);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (189, 95, 7, -20000, 0, '', 'none', NULL, -20000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (190, 95, 4, 20000, 0, '', 'none', NULL, 20000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (191, 96, 7, -20000, 0, '', 'none', NULL, -20000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (192, 96, 4, 20000, 0, '', 'none', NULL, 20000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (193, 97, 7, 300000, 0, '', 'none', NULL, 300000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (194, 97, 3, -300000, 0, '', 'none', NULL, -300000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (195, 98, 7, -312000, 0, '', 'none', NULL, -312000);
INSERT INTO splits (id, transaction_id, account_id, amount, amount_estimated, memo, reconcile_state, reconcile_date, quantity) VALUES (196, 98, 4, 312000, 0, '', 'none', NULL, 312000);
INSERT INTO tags (id, parent_id, name, color_slot, icon, hidden) VALUES (1, NULL, 'Casa', 1, NULL, 0);
INSERT INTO tags (id, parent_id, name, color_slot, icon, hidden) VALUES (2, 1, 'Mercado', NULL, NULL, 0);
INSERT INTO tags (id, parent_id, name, color_slot, icon, hidden) VALUES (3, NULL, 'Viagem', 2, NULL, 0);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (1, '2026-02-01', NULL, 'Saldo inicial', NULL, '', 'posted', '2026-12-04T21:36:29Z', '2026-12-04T21:36:29Z', NULL, NULL, NULL, NULL, NULL);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (2, '2026-02-02', '08:30', 'Café da manhã', 1, 'Duas
linhas, com ''aspas''', 'posted', '2026-12-04T21:36:29Z', '2026-12-04T21:36:29Z', NULL, NULL, NULL, NULL, NULL);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (3, '2026-02-08', NULL, 'Compra de dólar', NULL, '', 'posted', '2026-12-04T21:36:29Z', '2026-12-04T21:36:29Z', NULL, NULL, NULL, NULL, NULL);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (4, '2026-02-05', NULL, 'Geladeira - Parcela 1/3', 2, '', 'posted', '2026-12-04T21:36:29Z', '2026-12-04T21:36:29Z', NULL, 1, 1, NULL, NULL);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (5, '2026-03-05', NULL, 'Geladeira - Parcela 2/3', 2, '', 'posted', '2026-12-04T21:36:29Z', '2026-12-04T21:36:29Z', NULL, 1, 2, NULL, NULL);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (6, '2026-04-05', NULL, 'Geladeira - Parcela 3/3', 2, '', 'posted', '2026-12-04T21:36:29Z', '2026-12-04T21:36:29Z', NULL, 1, 3, NULL, NULL);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (7, '2026-03-10', NULL, 'Fatura', NULL, '', 'posted', '2026-12-04T21:36:29Z', '2026-12-04T21:36:29Z', NULL, NULL, NULL, NULL, NULL);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (8, '2026-03-04', NULL, 'Transferência enviada pelo Pix - COMERCIAL EXEMPLO DE ELETRONICOS LTDA - 11.111.111/0001-11 - BANCO EXEMPLO S.A. (0999) Agência: 1 Conta: 1234567-8', 3, '', 'posted', '2026-12-04T21:36:29Z', '2026-12-04T21:36:30Z', 2, NULL, NULL, 1, '2026-03-04');
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (9, '2026-04-04', NULL, 'Internet', 3, '', 'forecast', '2026-12-04T21:36:29Z', '2026-12-04T21:36:29Z', NULL, NULL, NULL, 1, '2026-04-04');
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (10, '2026-05-04', NULL, 'Internet', 3, '', 'forecast', '2026-12-04T21:36:29Z', '2026-12-04T21:36:29Z', NULL, NULL, NULL, 1, '2026-05-04');
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (11, '2026-06-04', NULL, 'Internet', 3, '', 'forecast', '2026-12-04T21:36:29Z', '2026-12-04T21:36:29Z', NULL, NULL, NULL, 1, '2026-06-04');
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (12, '2026-07-04', NULL, 'Internet', 3, '', 'forecast', '2026-12-04T21:36:29Z', '2026-12-04T21:36:29Z', NULL, NULL, NULL, 1, '2026-07-04');
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (13, '2026-08-04', NULL, 'Internet', 3, '', 'forecast', '2026-12-04T21:36:29Z', '2026-12-04T21:36:29Z', NULL, NULL, NULL, 1, '2026-08-04');
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (14, '2026-09-04', NULL, 'Internet', 3, '', 'forecast', '2026-12-04T21:36:29Z', '2026-12-04T21:36:29Z', NULL, NULL, NULL, 1, '2026-09-04');
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (15, '2026-10-04', NULL, 'Internet', 3, '', 'forecast', '2026-12-04T21:36:29Z', '2026-12-04T21:36:29Z', NULL, NULL, NULL, 1, '2026-10-04');
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (16, '2026-11-04', NULL, 'Internet', 3, '', 'forecast', '2026-12-04T21:36:29Z', '2026-12-04T21:36:29Z', NULL, NULL, NULL, 1, '2026-11-04');
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (17, '2026-12-04', NULL, 'Internet', 3, '', 'forecast', '2026-12-04T21:36:29Z', '2026-12-04T21:36:29Z', NULL, NULL, NULL, 1, '2026-12-04');
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (18, '2027-01-04', NULL, 'Internet', 3, '', 'forecast', '2026-12-04T21:36:29Z', '2026-12-04T21:36:29Z', NULL, NULL, NULL, 1, '2027-01-04');
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (19, '2027-02-04', NULL, 'Internet', 3, '', 'forecast', '2026-12-04T21:36:29Z', '2026-12-04T21:36:29Z', NULL, NULL, NULL, 1, '2027-02-04');
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (21, '2026-04-20', NULL, 'Aluguel', 4, '', 'forecast', '2026-12-04T21:36:29Z', '2026-12-04T21:36:29Z', NULL, NULL, NULL, 2, '2026-04-20');
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (22, '2026-05-20', NULL, 'Aluguel', 4, '', 'forecast', '2026-12-04T21:36:29Z', '2026-12-04T21:36:29Z', NULL, NULL, NULL, 2, '2026-05-20');
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (23, '2026-06-20', NULL, 'Aluguel', 4, '', 'forecast', '2026-12-04T21:36:29Z', '2026-12-04T21:36:29Z', NULL, NULL, NULL, 2, '2026-06-20');
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (24, '2026-07-20', NULL, 'Aluguel', 4, '', 'forecast', '2026-12-04T21:36:29Z', '2026-12-04T21:36:29Z', NULL, NULL, NULL, 2, '2026-07-20');
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (25, '2026-08-20', NULL, 'Aluguel', 4, '', 'forecast', '2026-12-04T21:36:29Z', '2026-12-04T21:36:29Z', NULL, NULL, NULL, 2, '2026-08-20');
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (26, '2026-09-20', NULL, 'Aluguel', 4, '', 'forecast', '2026-12-04T21:36:29Z', '2026-12-04T21:36:29Z', NULL, NULL, NULL, 2, '2026-09-20');
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (27, '2026-10-20', NULL, 'Aluguel', 4, '', 'forecast', '2026-12-04T21:36:29Z', '2026-12-04T21:36:29Z', NULL, NULL, NULL, 2, '2026-10-20');
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (28, '2026-11-20', NULL, 'Aluguel', 4, '', 'forecast', '2026-12-04T21:36:29Z', '2026-12-04T21:36:29Z', NULL, NULL, NULL, 2, '2026-11-20');
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (29, '2026-12-20', NULL, 'Aluguel', 4, '', 'forecast', '2026-12-04T21:36:29Z', '2026-12-04T21:36:29Z', NULL, NULL, NULL, 2, '2026-12-20');
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (30, '2027-01-20', NULL, 'Aluguel', 4, '', 'forecast', '2026-12-04T21:36:29Z', '2026-12-04T21:36:29Z', NULL, NULL, NULL, 2, '2027-01-20');
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (31, '2027-02-20', NULL, 'Aluguel', 4, '', 'forecast', '2026-12-04T21:36:29Z', '2026-12-04T21:36:29Z', NULL, NULL, NULL, 2, '2027-02-20');
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (32, '2026-03-28', NULL, 'Telecom Exemplo Flex', NULL, '', 'posted', '2026-12-04T21:36:30Z', '2026-12-04T21:36:30Z', 1, NULL, NULL, NULL, NULL);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (33, '2026-03-28', NULL, 'Maria Exemplo', NULL, '', 'posted', '2026-12-04T21:36:30Z', '2026-12-04T21:36:30Z', 1, NULL, NULL, NULL, NULL);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (34, '2026-03-27', NULL, 'Pagali *Jogosexemplo', NULL, '', 'posted', '2026-12-04T21:36:30Z', '2026-12-04T21:36:30Z', 1, NULL, NULL, NULL, NULL);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (35, '2026-03-26', NULL, 'Ingressos*Ingressos', NULL, '', 'posted', '2026-12-04T21:36:30Z', '2026-12-04T21:36:30Z', 1, NULL, NULL, NULL, NULL);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (36, '2026-03-26', NULL, 'Amazonmktplc*Lojaexemplo', NULL, '', 'posted', '2026-12-04T21:36:30Z', '2026-12-04T21:36:30Z', 1, NULL, NULL, NULL, NULL);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (37, '2026-03-26', NULL, 'Padaria da Praca', NULL, '', 'posted', '2026-12-04T21:36:30Z', '2026-12-04T21:36:30Z', 1, NULL, NULL, NULL, NULL);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (38, '2026-03-25', NULL, 'Operadora*21900000000', NULL, '', 'posted', '2026-12-04T21:36:30Z', '2026-12-04T21:36:30Z', 1, NULL, NULL, NULL, NULL);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (39, '2026-03-24', NULL, 'Drogarias Exemplo', NULL, '', 'posted', '2026-12-04T21:36:30Z', '2026-12-04T21:36:30Z', 1, NULL, NULL, NULL, NULL);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (40, '2026-03-23', NULL, 'Amazon', NULL, '', 'posted', '2026-12-04T21:36:30Z', '2026-12-04T21:36:30Z', 1, NULL, NULL, NULL, NULL);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (41, '2026-03-22', NULL, 'Outlet de Passagens', NULL, '', 'posted', '2026-12-04T21:36:30Z', '2026-12-04T21:36:30Z', 1, NULL, NULL, NULL, NULL);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (42, '2026-03-21', NULL, 'Cafe Exemplo', NULL, '', 'posted', '2026-12-04T21:36:30Z', '2026-12-04T21:36:30Z', 1, NULL, NULL, NULL, NULL);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (43, '2026-03-21', NULL, 'Drogarias Exemplo Fl19', NULL, '', 'posted', '2026-12-04T21:36:30Z', '2026-12-04T21:36:30Z', 1, NULL, NULL, NULL, NULL);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (44, '2026-03-21', NULL, 'Cdc Exemplo Rj', NULL, '', 'posted', '2026-12-04T21:36:30Z', '2026-12-04T21:36:30Z', 1, NULL, NULL, NULL, NULL);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (45, '2026-03-21', NULL, 'Estorno de "Amazon Marketplace" (Amazon)', NULL, '', 'posted', '2026-12-04T21:36:30Z', '2026-12-04T21:36:30Z', 1, NULL, NULL, NULL, NULL);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (46, '2026-03-19', NULL, 'Servico Exemplo', NULL, '', 'posted', '2026-12-04T21:36:30Z', '2026-12-04T21:36:30Z', 1, NULL, NULL, NULL, NULL);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (47, '2026-03-19', NULL, 'IOF de "Servico Exemplo"', NULL, '', 'posted', '2026-12-04T21:36:30Z', '2026-12-04T21:36:30Z', 1, NULL, NULL, NULL, NULL);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (48, '2026-03-19', NULL, 'IOF de volta de Servico Exemplo', NULL, '', 'posted', '2026-12-04T21:36:30Z', '2026-12-04T21:36:30Z', 1, NULL, NULL, NULL, NULL);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (49, '2026-03-19', NULL, 'Fulano Exemplo F', NULL, '', 'posted', '2026-12-04T21:36:30Z', '2026-12-04T21:36:30Z', 1, NULL, NULL, NULL, NULL);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (50, '2026-03-19', NULL, 'Streaming Exemplo', NULL, '', 'posted', '2026-12-04T21:36:30Z', '2026-12-04T21:36:30Z', 1, NULL, NULL, NULL, NULL);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (51, '2026-03-18', NULL, 'Ferramenta Exemplo.Io', NULL, '', 'posted', '2026-12-04T21:36:30Z', '2026-12-04T21:36:30Z', 1, NULL, NULL, NULL, NULL);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (52, '2026-03-18', NULL, 'IOF de "Ferramenta Exemplo.Io"', NULL, '', 'posted', '2026-12-04T21:36:30Z', '2026-12-04T21:36:30Z', 1, NULL, NULL, NULL, NULL);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (53, '2026-03-18', NULL, 'IOF de volta de Ferramenta Exemplo.Io', NULL, '', 'posted', '2026-12-04T21:36:30Z', '2026-12-04T21:36:30Z', 1, NULL, NULL, NULL, NULL);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (54, '2026-03-18', NULL, 'Amazon - Parcela 1/5', NULL, '', 'posted', '2026-12-04T21:36:30Z', '2026-12-04T21:36:30Z', 1, 2, 1, NULL, NULL);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (55, '2026-04-18', NULL, 'Amazon - Parcela 2/5', NULL, '', 'forecast', '2026-12-04T21:36:30Z', '2026-12-04T21:36:30Z', NULL, 2, 2, NULL, NULL);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (56, '2026-05-18', NULL, 'Amazon - Parcela 3/5', NULL, '', 'forecast', '2026-12-04T21:36:30Z', '2026-12-04T21:36:30Z', NULL, 2, 3, NULL, NULL);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (57, '2026-06-18', NULL, 'Amazon - Parcela 4/5', NULL, '', 'forecast', '2026-12-04T21:36:30Z', '2026-12-04T21:36:30Z', NULL, 2, 4, NULL, NULL);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (58, '2026-07-18', NULL, 'Amazon - Parcela 5/5', NULL, '', 'forecast', '2026-12-04T21:36:30Z', '2026-12-04T21:36:30Z', NULL, 2, 5, NULL, NULL);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (59, '2026-03-18', NULL, 'Streaming Exemplo Member', NULL, '', 'posted', '2026-12-04T21:36:30Z', '2026-12-04T21:36:30Z', 1, NULL, NULL, NULL, NULL);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (60, '2026-03-17', NULL, 'Pagamento recebido', NULL, '', 'posted', '2026-12-04T21:36:30Z', '2026-12-04T21:36:30Z', 1, NULL, NULL, NULL, NULL);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (61, '2026-03-16', NULL, 'Pg *Financiamento Exemplo', NULL, '', 'posted', '2026-12-04T21:36:30Z', '2026-12-04T21:36:30Z', 1, NULL, NULL, NULL, NULL);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (62, '2026-03-16', NULL, 'Nu Seguro Celular', NULL, '', 'posted', '2026-12-04T21:36:30Z', '2026-12-04T21:36:30Z', 1, NULL, NULL, NULL, NULL);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (63, '2026-03-15', NULL, 'Padaria da Praca', NULL, '', 'posted', '2026-12-04T21:36:30Z', '2026-12-04T21:36:30Z', 1, NULL, NULL, NULL, NULL);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (64, '2026-03-14', NULL, 'Assinatura Exemplo* Sub', NULL, '', 'posted', '2026-12-04T21:36:30Z', '2026-12-04T21:36:30Z', 1, NULL, NULL, NULL, NULL);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (65, '2026-03-14', NULL, 'IOF de "Assinatura Exemplo* Sub"', NULL, '', 'posted', '2026-12-04T21:36:30Z', '2026-12-04T21:36:30Z', 1, NULL, NULL, NULL, NULL);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (66, '2026-03-14', NULL, 'IOF de volta de Assinatura Exemplo* Sub', NULL, '', 'posted', '2026-12-04T21:36:30Z', '2026-12-04T21:36:30Z', 1, NULL, NULL, NULL, NULL);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (67, '2026-03-12', NULL, 'Amazon Marketplace - Parcela 1/5', NULL, '', 'posted', '2026-12-04T21:36:30Z', '2026-12-04T21:36:30Z', 1, NULL, NULL, NULL, NULL);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (68, '2026-03-10', NULL, 'Escola Exemplo - Parcela 11/12', NULL, '', 'posted', '2026-12-04T21:36:30Z', '2026-12-04T21:36:30Z', 1, NULL, NULL, NULL, NULL);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (69, '2026-03-10', NULL, 'Loja Exemplo*Outlet - Parcela 2/3', NULL, '', 'posted', '2026-12-04T21:36:30Z', '2026-12-04T21:36:30Z', 1, NULL, NULL, NULL, NULL);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (70, '2026-03-10', NULL, 'Farmacia Exemplo Filial - Parcela 2/3', NULL, '', 'posted', '2026-12-04T21:36:30Z', '2026-12-04T21:36:30Z', 1, NULL, NULL, NULL, NULL);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (71, '2026-03-10', NULL, 'Amazon Marketplace - Parcela 2/6', NULL, '', 'posted', '2026-12-04T21:36:30Z', '2026-12-04T21:36:30Z', 1, NULL, NULL, NULL, NULL);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (72, '2026-03-10', NULL, 'Paypal *Animeexemplo', NULL, '', 'posted', '2026-12-04T21:36:30Z', '2026-12-04T21:36:30Z', 1, NULL, NULL, NULL, NULL);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (73, '2026-03-10', NULL, 'IOF de "Paypal *Animeexemplo"', NULL, '', 'posted', '2026-12-04T21:36:30Z', '2026-12-04T21:36:30Z', 1, NULL, NULL, NULL, NULL);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (74, '2026-03-10', NULL, 'IOF de volta de Paypal *Animeexemplo', NULL, '', 'posted', '2026-12-04T21:36:30Z', '2026-12-04T21:36:30Z', 1, NULL, NULL, NULL, NULL);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (75, '2026-03-10', NULL, 'Amazon BR VI - NuPay - Parcela 2/6', NULL, '', 'posted', '2026-12-04T21:36:30Z', '2026-12-04T21:36:30Z', 1, NULL, NULL, NULL, NULL);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (76, '2026-03-10', NULL, 'Amazon Marketplace - Parcela 2/5', NULL, '', 'posted', '2026-12-04T21:36:30Z', '2026-12-04T21:36:30Z', 1, NULL, NULL, NULL, NULL);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (77, '2026-03-10', NULL, 'Amazon Marketplace - Parcela 2/5', NULL, '', 'posted', '2026-12-04T21:36:30Z', '2026-12-04T21:36:30Z', 1, NULL, NULL, NULL, NULL);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (78, '2026-03-10', NULL, 'Amazon Marketplace - Parcela 2/6', NULL, '', 'posted', '2026-12-04T21:36:30Z', '2026-12-04T21:36:30Z', 1, NULL, NULL, NULL, NULL);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (79, '2026-03-02', NULL, 'Crédito em conta', NULL, '', 'posted', '2026-12-04T21:36:30Z', '2026-12-04T21:36:30Z', 2, NULL, NULL, NULL, NULL);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (80, '2026-03-04', NULL, 'Resgate RDB', NULL, '', 'posted', '2026-12-04T21:36:30Z', '2026-12-04T21:36:30Z', 2, NULL, NULL, NULL, NULL);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (81, '2026-03-04', NULL, 'Transferência recebida pelo Pix - MARIA TESTE DA SILVA - •••.111.111-•• - BANCO EXEMPLO S.A. (0999) Agência: 10 Conta: 12345-6', NULL, '', 'posted', '2026-12-04T21:36:30Z', '2026-12-04T21:36:30Z', 2, NULL, NULL, NULL, NULL);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (82, '2026-03-04', NULL, 'Pagamento de fatura', NULL, '', 'posted', '2026-12-04T21:36:30Z', '2026-12-04T21:36:30Z', 2, NULL, NULL, NULL, NULL);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (83, '2026-03-04', NULL, 'Aplicação RDB', NULL, '', 'posted', '2026-12-04T21:36:30Z', '2026-12-04T21:36:30Z', 2, NULL, NULL, NULL, NULL);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (84, '2026-03-05', NULL, 'Compra no débito - EXEMPLO PEDAGIO S.A*ATM TMOB', NULL, '', 'posted', '2026-12-04T21:36:30Z', '2026-12-04T21:36:30Z', 2, NULL, NULL, NULL, NULL);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (85, '2026-03-05', NULL, 'Aplicação RDB', NULL, '', 'posted', '2026-12-04T21:36:30Z', '2026-12-04T21:36:30Z', 2, NULL, NULL, NULL, NULL);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (86, '2026-03-07', NULL, 'Compra no débito - EXEMPLO PEDAGIO S.A*ATM TMOB', NULL, '', 'posted', '2026-12-04T21:36:30Z', '2026-12-04T21:36:30Z', 2, NULL, NULL, NULL, NULL);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (87, '2026-03-07', NULL, 'Compra no débito - EXEMPLO PEDAGIO S.A*ATM TMOB', NULL, '', 'posted', '2026-12-04T21:36:30Z', '2026-12-04T21:36:30Z', 2, NULL, NULL, NULL, NULL);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (88, '2026-03-10', NULL, 'Pagamento de boleto efetuado - ASSOCIACAO EXEMPLO DE ENSINO', NULL, '', 'posted', '2026-12-04T21:36:30Z', '2026-12-04T21:36:30Z', 2, NULL, NULL, NULL, NULL);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (89, '2026-03-10', NULL, 'Resgate RDB', NULL, '', 'posted', '2026-12-04T21:36:30Z', '2026-12-04T21:36:30Z', 2, NULL, NULL, NULL, NULL);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (90, '2026-03-11', NULL, 'Transferência enviada pelo Pix - JOAO EXEMPLO PEREIRA - •••.222.222-•• - NU PAGAMENTOS - IP (0260) Agência: 1 Conta: 1111111-1', NULL, '', 'posted', '2026-12-04T21:36:30Z', '2026-12-04T21:36:30Z', 2, NULL, NULL, NULL, NULL);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (91, '2026-03-14', NULL, 'Transferência enviada pelo Pix - JOAO EXEMPLO PEREIRA - •••.222.222-•• - NU PAGAMENTOS - IP (0260) Agência: 1 Conta: 1111111-1', NULL, '', 'posted', '2026-12-04T21:36:30Z', '2026-12-04T21:36:30Z', 2, NULL, NULL, NULL, NULL);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (92, '2026-03-16', NULL, 'Pagamento de boleto efetuado - INSTITUICAO DE PAGAMENTO EXEMPLO LTDA', NULL, '', 'posted', '2026-12-04T21:36:30Z', '2026-12-04T21:36:30Z', 2, NULL, NULL, NULL, NULL);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (93, '2026-03-19', NULL, 'Transferência recebida pelo Pix - MARIA TESTE DA SILVA - •••.111.111-•• - BANCO EXEMPLO S.A. (0999) Agência: 10 Conta: 12345-6', NULL, '', 'posted', '2026-12-04T21:36:30Z', '2026-12-04T21:36:30Z', 2, NULL, NULL, NULL, NULL);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (94, '2026-03-21', NULL, 'Crédito em conta', NULL, '', 'posted', '2026-12-04T21:36:30Z', '2026-12-04T21:36:30Z', 2, NULL, NULL, NULL, NULL);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (95, '2026-03-21', NULL, 'Transferência enviada pelo Pix - ANA EXEMPLO COSTA - •••.333.333-•• - NU PAGAMENTOS - IP (0260) Agência: 1 Conta: 2222222-2', NULL, '', 'posted', '2026-12-04T21:36:30Z', '2026-12-04T21:36:30Z', 2, NULL, NULL, NULL, NULL);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (96, '2026-03-21', NULL, 'Transferência enviada pelo Pix - JOAO EXEMPLO PEREIRA - •••.222.222-•• - NU PAGAMENTOS - IP (0260) Agência: 1 Conta: 1111111-1', NULL, '', 'posted', '2026-12-04T21:36:30Z', '2026-12-04T21:36:30Z', 2, NULL, NULL, NULL, NULL);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (97, '2026-03-23', NULL, 'Resgate RDB', NULL, '', 'posted', '2026-12-04T21:36:30Z', '2026-12-04T21:36:30Z', 2, NULL, NULL, NULL, NULL);
INSERT INTO transactions (id, date, time, description, payee_id, notes, status, created_at, updated_at, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES (98, '2026-03-23', NULL, 'Transferência enviada pelo Pix - LOJA EXEMPLO DE RELOGIOS LTDA                       - 22.222.222/0001-22 - BANCO EXEMPLO S.A. (0999) Agência: 184 Conta: 10397-6', NULL, '', 'posted', '2026-12-04T21:36:30Z', '2026-12-04T21:36:30Z', 2, NULL, NULL, NULL, NULL);
DELETE FROM sqlite_sequence;
INSERT INTO sqlite_sequence (name, seq) VALUES ('goose_db_version', 2);
INSERT INTO sqlite_sequence (name, seq) VALUES ('accounts', 12);
INSERT INTO sqlite_sequence (name, seq) VALUES ('transactions', 98);
INSERT INTO sqlite_sequence (name, seq) VALUES ('splits', 196);
INSERT INTO sqlite_sequence (name, seq) VALUES ('tags', 3);
INSERT INTO sqlite_sequence (name, seq) VALUES ('payees', 4);
INSERT INTO sqlite_sequence (name, seq) VALUES ('payee_aliases', 1);
INSERT INTO sqlite_sequence (name, seq) VALUES ('categorization_rules', 1);
INSERT INTO sqlite_sequence (name, seq) VALUES ('prices', 1);
INSERT INTO sqlite_sequence (name, seq) VALUES ('installment_plans', 2);
INSERT INTO sqlite_sequence (name, seq) VALUES ('card_statement_payments', 1);
INSERT INTO sqlite_sequence (name, seq) VALUES ('scheduled_transactions', 2);
INSERT INTO sqlite_sequence (name, seq) VALUES ('card_statements', 1);
INSERT INTO sqlite_sequence (name, seq) VALUES ('import_batches', 2);
INSERT INTO sqlite_sequence (name, seq) VALUES ('import_lines', 65);

CREATE UNIQUE INDEX accounts_sibling_name ON accounts (COALESCE(parent_id, 0), name COLLATE NOCASE);
CREATE INDEX accounts_parent ON accounts (parent_id);
CREATE UNIQUE INDEX payees_name ON payees (name COLLATE NOCASE);
CREATE INDEX transactions_order ON transactions (date, time, id);
CREATE INDEX transactions_payee ON transactions (payee_id);
CREATE INDEX splits_transaction ON splits (transaction_id);
CREATE INDEX splits_account ON splits (account_id);
CREATE INDEX splits_account_register ON splits (account_id, transaction_id, amount);
CREATE INDEX import_batches_account ON import_batches (account_id);
CREATE INDEX import_batches_file ON import_batches (account_id, file_sha256);
CREATE INDEX transactions_import_batch ON transactions (import_batch_id);
CREATE INDEX import_account_refs_external ON import_account_refs (source, external_account_id);
CREATE INDEX payee_aliases_payee ON payee_aliases (payee_id);
CREATE INDEX categorization_rules_order ON categorization_rules (priority, id);
CREATE INDEX split_tags_tag ON split_tags (tag_id);
CREATE UNIQUE INDEX tags_sibling_name ON tags (COALESCE(parent_id, 0), name COLLATE NOCASE);
CREATE INDEX tags_parent ON tags (parent_id);
CREATE INDEX card_statement_payments_statement ON card_statement_payments (account_id, closing_month);
CREATE INDEX installment_plans_account ON installment_plans (account_id);
CREATE INDEX transactions_installment_plan ON transactions (installment_plan_id);
CREATE UNIQUE INDEX transactions_schedule_occurrence ON transactions (schedule_id, schedule_nominal)
    WHERE schedule_id IS NOT NULL AND schedule_nominal IS NOT NULL;
CREATE INDEX import_promotions_batch ON import_promotions (batch_id);
CREATE INDEX import_created_plans_batch ON import_created_plans (batch_id);
CREATE UNIQUE INDEX report_filter_sets_one_default ON report_filter_sets (tab) WHERE is_default = 1;
CREATE INDEX report_filter_set_tags_tag ON report_filter_set_tags (tag_id);
CREATE INDEX report_filter_set_accounts_account ON report_filter_set_accounts (account_id);
CREATE INDEX budgets_tag ON budgets (tag_id);
CREATE INDEX budgets_month ON budgets (month);
CREATE INDEX budget_accounts_account ON budget_accounts (account_id);
CREATE INDEX prices_currency_date ON prices (currency, date DESC, id DESC);
CREATE INDEX import_lines_fingerprint ON import_lines (fingerprint);
CREATE INDEX import_lines_transaction ON import_lines (transaction_id);
CREATE INDEX import_lines_external_id ON import_lines (external_id);
CREATE UNIQUE INDEX import_profiles_name ON import_profiles (LOWER(name));
CREATE INDEX import_profiles_layout ON import_profiles (layout_key);
CREATE TRIGGER splits_posted_amount_insert BEFORE INSERT ON splits
WHEN NEW.amount IS NULL AND (SELECT status FROM transactions WHERE id = NEW.transaction_id) = 'posted'
BEGIN
    SELECT RAISE(ABORT, 'posted split without amount');
END;
CREATE TRIGGER splits_posted_amount_update BEFORE UPDATE OF amount ON splits
WHEN NEW.amount IS NULL AND (SELECT status FROM transactions WHERE id = NEW.transaction_id) = 'posted'
BEGIN
    SELECT RAISE(ABORT, 'posted split without amount');
END;
CREATE TRIGGER transactions_posted_amount BEFORE UPDATE OF status ON transactions
WHEN NEW.status = 'posted'
    AND EXISTS (SELECT 1 FROM splits WHERE transaction_id = NEW.id AND amount IS NULL)
BEGIN
    SELECT RAISE(ABORT, 'posted split without amount');
END;
CREATE TRIGGER splits_posted_quantity_insert BEFORE INSERT ON splits
WHEN NEW.quantity IS NULL AND (SELECT status FROM transactions WHERE id = NEW.transaction_id) = 'posted'
BEGIN
    SELECT RAISE(ABORT, 'posted split without quantity');
END;
CREATE TRIGGER splits_posted_quantity_update BEFORE UPDATE OF quantity ON splits
WHEN NEW.quantity IS NULL AND (SELECT status FROM transactions WHERE id = NEW.transaction_id) = 'posted'
BEGIN
    SELECT RAISE(ABORT, 'posted split without quantity');
END;
CREATE TRIGGER transactions_posted_quantity BEFORE UPDATE OF status ON transactions
WHEN NEW.status = 'posted'
    AND EXISTS (SELECT 1 FROM splits WHERE transaction_id = NEW.id AND quantity IS NULL)
BEGIN
    SELECT RAISE(ABORT, 'posted split without quantity');
END;
