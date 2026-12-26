-- +goose Up
-- With `scheduled` the date decides (UTC), otherwise `name` does. Days are MM-DD, both included; a period
-- may pass the end of the year. The service checks them.
ALTER TABLE season
  ADD COLUMN scheduled boolean NOT NULL DEFAULT false,
  ADD COLUMN periods jsonb NOT NULL DEFAULT '[
    {"season": "snow", "starts": "12-01", "ends": "02-29"},
    {"season": "spring", "starts": "03-01", "ends": "05-31"},
    {"season": "summer", "starts": "06-01", "ends": "08-31"},
    {"season": "autumn", "starts": "09-01", "ends": "11-30"}
  ]';
