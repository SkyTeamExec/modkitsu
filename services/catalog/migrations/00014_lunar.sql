-- +goose Up
-- The Lunar New Year, on the days it has in 2027 until an administrator sets others: it moves every year.
-- It lies within another season and goes before it.
ALTER TABLE season DROP CONSTRAINT season_name_check;
ALTER TABLE season ADD CHECK (name IN ('none','snow','lunar','spring','summer','autumn'));
ALTER TABLE season ALTER COLUMN periods SET DEFAULT '[
    {"season": "snow", "starts": "12-01", "ends": "02-29"},
    {"season": "lunar", "starts": "02-06", "ends": "02-20"},
    {"season": "spring", "starts": "03-01", "ends": "05-31"},
    {"season": "summer", "starts": "06-01", "ends": "08-31"},
    {"season": "autumn", "starts": "09-01", "ends": "11-30"}
  ]';
UPDATE season SET periods = periods || '[{"season": "lunar", "starts": "02-06", "ends": "02-20"}]';
