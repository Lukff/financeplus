-- +goose NO TRANSACTION
-- +goose Up
-- Tags only (M2-S11). Categories and tag groups are gone: everything is a tag, tags form trees
-- (parent_id), and a split carries any number of tags but at most one per tree (one per root
-- ancestor). The rule lives in internal/bookkeeping and the integrity check; the schema cannot see
-- a tag's root, so it is not a constraint here.
--
-- No real ledger used groups yet, so this is the minimum, not a conversion:
--   * top-level tag names become unique across the whole ledger: a later duplicate (same name
--     ignoring case, in another group) gets " (<group name>)" appended;
--   * a split (and an import line record, an import link record or a rule) that had two tags of one
--     tree keeps one: the deepest (most specific), then the lowest id;
--   * a rule's category action becomes one of its tags;
--   * tag_groups, tags.group_id, split_tags.group_id/exclusive_group and
--     categorization_rules.category_tag_id are dropped.
--
-- tags and split_tags are rebuilt (SQLite cannot drop a column that is part of a foreign key), so
-- foreign keys are turned off around an explicit transaction, as the SQLite documentation asks for
-- table rebuilds (hence NO TRANSACTION). goose runs every statement on one connection.
PRAGMA foreign_keys = OFF;

BEGIN;

UPDATE tags SET name = name || ' (' || (SELECT g.name FROM tag_groups g WHERE g.id = tags.group_id) || ')'
WHERE parent_id IS NULL
  AND EXISTS (SELECT 1 FROM tags o
              WHERE o.parent_id IS NULL AND o.id < tags.id AND o.name = tags.name COLLATE NOCASE);

-- Root and depth of every tag, for the one-per-tree clean-up below.
CREATE TABLE migration_tag_tree (
    tag_id  INTEGER PRIMARY KEY,
    root_id INTEGER NOT NULL,
    depth   INTEGER NOT NULL
);

INSERT INTO migration_tag_tree (tag_id, root_id, depth)
WITH RECURSIVE tree (tag_id, root_id, depth) AS (
    SELECT id, id, 0 FROM tags WHERE parent_id IS NULL
    UNION ALL
    SELECT t.id, tree.root_id, tree.depth + 1 FROM tags t JOIN tree ON t.parent_id = tree.tag_id
)
SELECT tag_id, root_id, depth FROM tree;

-- A row goes when the same owner has a better tag of the same tree (deeper, or as deep with a
-- lower id). The best one of each tree never has a better one, so exactly one stays.
DELETE FROM split_tags WHERE EXISTS (
    SELECT 1 FROM migration_tag_tree me, split_tags o, migration_tag_tree ot
    WHERE me.tag_id = split_tags.tag_id AND o.split_id = split_tags.split_id AND ot.tag_id = o.tag_id
      AND ot.root_id = me.root_id
      AND (ot.depth > me.depth OR (ot.depth = me.depth AND o.tag_id < split_tags.tag_id)));

DELETE FROM import_line_tags WHERE EXISTS (
    SELECT 1 FROM migration_tag_tree me, import_line_tags o, migration_tag_tree ot
    WHERE me.tag_id = import_line_tags.tag_id AND o.line_id = import_line_tags.line_id AND ot.tag_id = o.tag_id
      AND ot.root_id = me.root_id
      AND (ot.depth > me.depth OR (ot.depth = me.depth AND o.tag_id < import_line_tags.tag_id)));

DELETE FROM import_line_link_tags WHERE EXISTS (
    SELECT 1 FROM migration_tag_tree me, import_line_link_tags o, migration_tag_tree ot
    WHERE me.tag_id = import_line_link_tags.tag_id AND o.line_id = import_line_link_tags.line_id
      AND ot.tag_id = o.tag_id AND ot.root_id = me.root_id
      AND (ot.depth > me.depth OR (ot.depth = me.depth AND o.tag_id < import_line_link_tags.tag_id)));

-- Rules: the category action joins the other tags (a deleted one stays, so the rule stays broken).
INSERT OR IGNORE INTO categorization_rule_tags (rule_id, tag_id)
SELECT id, category_tag_id FROM categorization_rules WHERE category_tag_id IS NOT NULL;

DELETE FROM categorization_rule_tags WHERE EXISTS (
    SELECT 1 FROM migration_tag_tree me, categorization_rule_tags o, migration_tag_tree ot
    WHERE me.tag_id = categorization_rule_tags.tag_id AND o.rule_id = categorization_rule_tags.rule_id
      AND ot.tag_id = o.tag_id AND ot.root_id = me.root_id
      AND (ot.depth > me.depth OR (ot.depth = me.depth AND o.tag_id < categorization_rule_tags.tag_id)));

ALTER TABLE categorization_rules DROP COLUMN category_tag_id;

DROP TABLE migration_tag_tree;

-- split_tags without the group columns and the exclusivity index.
CREATE TABLE split_tags_new (
    split_id INTEGER NOT NULL REFERENCES splits (id) ON DELETE CASCADE,
    tag_id   INTEGER NOT NULL REFERENCES tags (id) ON DELETE RESTRICT,
    PRIMARY KEY (split_id, tag_id)
);

INSERT INTO split_tags_new (split_id, tag_id) SELECT split_id, tag_id FROM split_tags;
DROP TABLE split_tags;
ALTER TABLE split_tags_new RENAME TO split_tags;
CREATE INDEX split_tags_tag ON split_tags (tag_id);

-- tags without group_id. Ids are kept, and so is the AUTOINCREMENT high-water mark: rules and
-- import records point at tag ids without foreign keys and rely on ids never being reused.
CREATE TABLE tags_new (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    parent_id  INTEGER REFERENCES tags (id) ON DELETE RESTRICT,
    name       TEXT NOT NULL CHECK (TRIM(name) <> ''),
    -- Top-level tags only; children inherit the color of their root tag.
    color_slot INTEGER CHECK (color_slot IS NULL OR color_slot BETWEEN 1 AND 8),
    icon       TEXT,
    hidden     INTEGER NOT NULL DEFAULT 0 CHECK (hidden IN (0, 1)),
    CHECK (parent_id IS NULL OR color_slot IS NULL)
);

INSERT INTO tags_new (id, parent_id, name, color_slot, icon, hidden)
SELECT id, parent_id, name, color_slot, icon, hidden FROM tags;

INSERT INTO sqlite_sequence (name, seq)
SELECT 'tags_new', 0 WHERE NOT EXISTS (SELECT 1 FROM sqlite_sequence WHERE name = 'tags_new');

UPDATE sqlite_sequence
SET seq = MAX(seq, COALESCE((SELECT s.seq FROM sqlite_sequence s WHERE s.name = 'tags'), 0))
WHERE name = 'tags_new';

DROP TABLE tags;
ALTER TABLE tags_new RENAME TO tags;
CREATE UNIQUE INDEX tags_sibling_name ON tags (COALESCE(parent_id, 0), name COLLATE NOCASE);
CREATE INDEX tags_parent ON tags (parent_id);

DROP TABLE tag_groups;

COMMIT;

PRAGMA foreign_keys = ON;

-- +goose Down
-- Migrations only go forward: a ledger holds real data and is never downgraded.
SELECT 1;
