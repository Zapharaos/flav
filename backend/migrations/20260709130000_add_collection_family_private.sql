-- +goose Up
ALTER TABLE "recipe_collections"
    ADD COLUMN "family_private" boolean NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE "recipe_collections"
    DROP COLUMN "family_private";
