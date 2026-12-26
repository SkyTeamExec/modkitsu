-- +goose Up
-- Where to write to somebody: only what the provider says is confirmed, as of their
-- last sign-in with it. Never used to find an account.
ALTER TABLE oauth_accounts ADD COLUMN email text NOT NULL DEFAULT '';
