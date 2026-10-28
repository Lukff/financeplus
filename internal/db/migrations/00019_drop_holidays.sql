-- +goose Up
-- Scheduled transactions adjust for weekends only (T5): the holidays the user added and the Carnival
-- setting (meta 'carnival_holidays') go. The adjustment each schedule stores (none, previous, next)
-- does not change, so no schedule needs migrating; forecasts keep the dates they already have.
DROP TABLE IF EXISTS holidays;
DELETE FROM meta WHERE key = 'carnival_holidays';

-- +goose Down
-- Migrations only go forward: a ledger holds real data and is never downgraded.
SELECT 1;
