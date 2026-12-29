-- +goose Up
-- Halloween lies within the autumn and goes before it.
ALTER TABLE season DROP CONSTRAINT season_name_check;
ALTER TABLE season ADD CHECK (name IN ('none','snow','lunar','spring','summer','autumn','halloween'));
ALTER TABLE season ALTER COLUMN periods SET DEFAULT '[
    {"season": "snow", "starts": "12-01", "ends": "02-29"},
    {"season": "lunar", "starts": "02-06", "ends": "02-20"},
    {"season": "spring", "starts": "03-01", "ends": "05-31"},
    {"season": "summer", "starts": "06-01", "ends": "08-31"},
    {"season": "autumn", "starts": "09-01", "ends": "11-30"},
    {"season": "halloween", "starts": "10-18", "ends": "10-31"}
  ]';
UPDATE season SET periods = periods || '[{"season": "halloween", "starts": "10-18", "ends": "10-31"}]';
