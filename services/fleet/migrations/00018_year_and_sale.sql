-- +goose Up
-- A price for twelve months (0: not sold by the year), and a discount on both prices until a moment (NULL: until taken off).
ALTER TABLE plans ADD COLUMN year_price_cents int NOT NULL DEFAULT 0 CHECK (year_price_cents >= 0);
ALTER TABLE plans ADD COLUMN discount_percent int NOT NULL DEFAULT 0 CHECK (discount_percent BETWEEN 0 AND 90);
ALTER TABLE plans ADD COLUMN discount_until timestamptz;
