-- +goose Up
-- Saved filters of the report tabs (M5-S10). A set belongs to one tab and stores a relative period
-- (never a custom date range, hence nullable), tags and accounts. The name is unique per tab
-- ignoring case and accents (checked in Go with internal/textfold); at most one set per tab is the
-- default, which the partial unique index enforces.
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

-- +goose Down
-- Migrations only go forward: a ledger holds real data and is never downgraded.
SELECT 1;
