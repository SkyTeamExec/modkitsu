-- +goose Up
-- Which game a skin is meant for. A cape is always of Java Edition.
ALTER TABLE user_skins ADD COLUMN edition text NOT NULL DEFAULT 'java' CHECK (edition IN ('java', 'bedrock'));

-- +goose Down
ALTER TABLE user_skins DROP COLUMN edition;
