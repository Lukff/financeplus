-- +goose Up
-- Holidays the user adds (local, state or company ones; M4-S5). The national ones are computed in Go
-- and never stored. A yearly holiday repeats on its month and day every year; a one-off holds only
-- on its date. The carnival setting lives in meta ('carnival_holidays').
CREATE TABLE holidays (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    date       TEXT NOT NULL CHECK (date IS date(date, '+0 days')),
    name       TEXT NOT NULL CHECK (TRIM(name) <> ''),
    yearly     INTEGER NOT NULL DEFAULT 0 CHECK (yearly IN (0, 1)),
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);

-- Second line of defense: the domain layer refuses a duplicate first.
CREATE UNIQUE INDEX holidays_once ON holidays (date) WHERE yearly = 0;
CREATE UNIQUE INDEX holidays_yearly ON holidays (substr(date, 6)) WHERE yearly = 1;

-- +goose Down
-- Migrations only go forward: a ledger holds real data and is never downgraded.
SELECT 1;
