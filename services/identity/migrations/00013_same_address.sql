-- +goose Up
-- Whoever signs in with a new provider is asked whether they want the account they have already. The
-- address alone never leads into it.
CREATE INDEX oauth_accounts_email ON oauth_accounts (lower(email)) WHERE email <> '';
