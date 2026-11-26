-- +goose Up
-- A ledger password now lives only in each machine's OS keyring; the registry records that a ledger
-- has one. The Argon2id hash in meta is no longer read, so it goes (no real ledger used it yet).
DELETE FROM meta WHERE key = 'open_password_hash';

-- +goose Down
-- Migrations only go forward: a ledger holds real data and is never downgraded.
SELECT 1;
