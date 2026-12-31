-- +goose Up
-- Players are people: a minute now keeps how many were there at once, not a sum to take the average of.
UPDATE relay_samples SET players = ceil(players::numeric / beats) WHERE beats > 0;
COMMENT ON COLUMN relay_samples.players IS 'the most at once';
