-- +goose Up
-- Undo of an import batch. The batch stays in the history with its lines and outcomes; undone_at
-- marks it as undone (once only), and deduplication ignores the lines of undone batches.
ALTER TABLE import_batches ADD COLUMN undone_at TEXT
    CHECK (undone_at IS NULL OR undone_at IS strftime('%Y-%m-%dT%H:%M:%SZ', undone_at));

-- A line linked as a transfer (M2-S3) changed an earlier transaction instead of creating one: the
-- split that moved to the batch's account, and where it was before (account and tags), so the
-- undo can put it back. Old links without a row fall back to the Income/Expenses root.
CREATE TABLE import_line_links (
    line_id             INTEGER PRIMARY KEY REFERENCES import_lines (id) ON DELETE CASCADE,
    split_id            INTEGER REFERENCES splits (id) ON DELETE SET NULL,
    previous_account_id INTEGER REFERENCES accounts (id) ON DELETE SET NULL
);

CREATE TABLE import_line_link_tags (
    line_id INTEGER NOT NULL REFERENCES import_line_links (line_id) ON DELETE CASCADE,
    tag_id  INTEGER NOT NULL REFERENCES tags (id) ON DELETE CASCADE,
    PRIMARY KEY (line_id, tag_id)
);

-- +goose Down
-- Migrations only go forward: a ledger holds real data and is never downgraded.
SELECT 1;
