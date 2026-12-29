-- +goose Up
-- Earth Day, the birthday of Minecraft (17 May) and that of ModKitsu (25 December).
ALTER TABLE season DROP CONSTRAINT season_name_check;
ALTER TABLE season ADD CHECK (name IN ('none','snow','lunar','spring','summer','autumn','halloween','newyear','ramadan','earth','minecraft','anniversary'));
ALTER TABLE season ALTER COLUMN periods SET DEFAULT '[
    {"season": "snow", "starts": "12-01", "ends": "02-29"},
    {"season": "lunar", "starts": "02-06", "ends": "02-20"},
    {"season": "spring", "starts": "03-01", "ends": "05-31"},
    {"season": "summer", "starts": "06-01", "ends": "08-31"},
    {"season": "autumn", "starts": "09-01", "ends": "11-30"},
    {"season": "halloween", "starts": "10-18", "ends": "10-31"},
    {"season": "newyear", "starts": "12-27", "ends": "01-02"},
    {"season": "ramadan", "starts": "02-08", "ends": "03-12"},
    {"season": "earth", "starts": "04-20", "ends": "04-22"},
    {"season": "minecraft", "starts": "05-15", "ends": "05-19"},
    {"season": "anniversary", "starts": "12-25", "ends": "12-26"}
  ]';
UPDATE season SET periods = periods || '[{"season": "earth", "starts": "04-20", "ends": "04-22"}, {"season": "minecraft", "starts": "05-15", "ends": "05-19"}, {"season": "anniversary", "starts": "12-25", "ends": "12-26"}]';
