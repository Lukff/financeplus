-- +goose Up
INSERT OR IGNORE INTO meta (key, value) VALUES ('currency', 'BRL');

ALTER TABLE accounts ADD COLUMN currency TEXT NOT NULL DEFAULT 'BRL' CHECK (TRIM(currency) <> '');

ALTER TABLE splits ADD COLUMN quantity INTEGER;
UPDATE splits SET quantity = amount;

-- Drop splits.currency (replaced by accounts.currency).
ALTER TABLE splits DROP COLUMN currency;

-- Mirror the posted-amount NULL guards for quantity.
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

-- Manual exchange rates only; entry-derived rates are queried from posted cross-currency splits.
CREATE TABLE prices (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    date       TEXT NOT NULL CHECK (date IS date(date, '+0 days')),
    currency   TEXT NOT NULL CHECK (TRIM(currency) <> ''),
    num        INTEGER NOT NULL CHECK (num > 0),
    den        INTEGER NOT NULL CHECK (den > 0),
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);

CREATE INDEX prices_currency_date ON prices (currency, date DESC, id DESC);

-- +goose Down
DROP INDEX IF EXISTS prices_currency_date;
DROP TABLE IF EXISTS prices;

DROP TRIGGER IF EXISTS transactions_posted_quantity;
DROP TRIGGER IF EXISTS splits_posted_quantity_update;
DROP TRIGGER IF EXISTS splits_posted_quantity_insert;

ALTER TABLE splits ADD COLUMN currency TEXT NOT NULL DEFAULT 'BRL' CHECK (TRIM(currency) <> '');
ALTER TABLE splits DROP COLUMN quantity;

ALTER TABLE accounts DROP COLUMN currency;
DELETE FROM meta WHERE key = 'currency';
