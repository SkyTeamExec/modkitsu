-- +goose Up
-- The last decision about each version, so that late events lose.
CREATE TABLE version_state (
  version_id  uuid PRIMARY KEY,
  withdrawn   boolean NOT NULL,
  changed_at  timestamptz NOT NULL
);
-- Published before this table existed, at a time nobody recorded.
INSERT INTO version_state SELECT DISTINCT version_id, false, '-infinity'::timestamptz FROM public_refs;
ALTER TABLE blobs
  ADD COLUMN malicious_at timestamptz NOT NULL DEFAULT '-infinity',
  ADD COLUMN unblocked_at timestamptz NOT NULL DEFAULT '-infinity';
UPDATE blobs SET malicious_at = now() WHERE blocked;
ALTER TABLE blobs DROP COLUMN blocked;
ALTER TABLE blobs ADD COLUMN blocked boolean GENERATED ALWAYS AS (malicious_at > unblocked_at) STORED;
-- public_refs now says what should be public; the object is left out while its
-- hash is blocked, and put back under this name when the block is lifted.
ALTER TABLE public_refs ADD COLUMN filename text NOT NULL DEFAULT 'download';
