-- +goose Up
-- Whether ModKitsu asks the agent of the node to update itself as soon as there is a newer one.
ALTER TABLE nodes ADD COLUMN agent_auto_update boolean NOT NULL DEFAULT true;

-- +goose Down
ALTER TABLE nodes DROP COLUMN agent_auto_update;
