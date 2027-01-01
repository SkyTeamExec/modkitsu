-- +goose Up
CREATE TABLE blocks (
    user_id    uuid NOT NULL,
    blocked_id uuid NOT NULL,
    PRIMARY KEY (user_id, blocked_id),
    CHECK (user_id <> blocked_id)
);
CREATE INDEX blocks_blocked ON blocks (blocked_id);

-- Only who changed it has a row; everybody may ask the others.
CREATE TABLE friend_settings (
    user_id  uuid PRIMARY KEY,
    requests text NOT NULL CHECK (requests IN ('everyone','friends_of_friends','nobody'))
);

-- One link for each person who wants one.
CREATE TABLE friend_invites (
    code    text PRIMARY KEY,
    user_id uuid NOT NULL UNIQUE
);

-- What one calls a friend, for oneself.
CREATE TABLE friend_notes (
    user_id   uuid NOT NULL,
    friend_id uuid NOT NULL,
    nickname  text NOT NULL,
    PRIMARY KEY (user_id, friend_id)
);

-- A row stays after somebody left, to say when they were last there.
ALTER TABLE presence ADD COLUMN gone boolean NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE presence DROP COLUMN gone;
DROP TABLE friend_notes;
DROP TABLE friend_invites;
DROP TABLE friend_settings;
DROP TABLE blocks;
