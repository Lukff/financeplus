-- +goose Up
-- Categorization rules (M2-S7). Conditions are optional and combined with AND (the domain layer
-- requires at least one); actions set the category tag, other tags and the payee (at least one).
-- Rules are evaluated in priority order (1 first, ties by id): the first matching rule wins unless
-- it is a "continue" rule (only non-exclusive tags), which lets later rules add more.
--
-- The tag, payee and account references carry no foreign key on purpose: deleting a tag, payee or
-- account must not be blocked by a rule nor silently drop it. A rule whose reference is gone is
-- shown as broken and skipped (internal/categorize). Ids are AUTOINCREMENT, so a deleted id is
-- never reused and a broken rule can never point at a different row by accident.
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
    category_tag_id   INTEGER,
    set_payee_id      INTEGER,
    created_at        TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    updated_at        TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    CHECK ((description_op IS NULL) = (description_value IS NULL)),
    CHECK (description_value IS NULL OR TRIM(description_value) <> ''),
    CHECK (amount_min IS NULL OR amount_max IS NULL OR amount_min <= amount_max)
);

CREATE INDEX categorization_rules_order ON categorization_rules (priority, id);

-- The other tags a rule adds (tags of groups other than Category). No foreign key on tag_id, for
-- the same reason as above.
CREATE TABLE categorization_rule_tags (
    rule_id INTEGER NOT NULL REFERENCES categorization_rules (id) ON DELETE CASCADE,
    tag_id  INTEGER NOT NULL,
    PRIMARY KEY (rule_id, tag_id)
);

-- The tags an import gave the counterpart split of the transaction it created (proposed by the
-- rules or chosen in the review). The undo compares them with the transaction's tags, so tags set
-- during the import do not count as a categorization made afterwards. A deleted tag is also gone
-- from the split, so it is dropped here as well.
CREATE TABLE import_line_tags (
    line_id INTEGER NOT NULL REFERENCES import_lines (id) ON DELETE CASCADE,
    tag_id  INTEGER NOT NULL REFERENCES tags (id) ON DELETE CASCADE,
    PRIMARY KEY (line_id, tag_id)
);

-- +goose Down
-- Migrations only go forward: a ledger holds real data and is never downgraded.
SELECT 1;
