-- +goose Up
-- People can sign in with several providers, one account of each.
CREATE UNIQUE INDEX oauth_accounts_one_each ON oauth_accounts (user_id, provider);
DROP INDEX oauth_accounts_user_id_idx;
