-- +goose Up
CREATE TABLE friends (
    from_id  uuid NOT NULL, -- who asked
    to_id    uuid NOT NULL,
    accepted boolean NOT NULL DEFAULT false,
    PRIMARY KEY (from_id, to_id),
    CHECK (from_id <> to_id)
);
CREATE INDEX friends_to ON friends (to_id);

CREATE TABLE presence (
    user_id uuid PRIMARY KEY,
    playing text NOT NULL,
    code    text NOT NULL,
    seen_at timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE presence;
DROP TABLE friends;
