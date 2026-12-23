-- +goose Up
-- Lets the searches ignore accents: "crepe" finds "Crêpes".
CREATE EXTENSION IF NOT EXISTS unaccent;

-- +goose Down
DROP EXTENSION IF EXISTS unaccent;
