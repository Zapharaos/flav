-- +goose Up
-- +goose StatementBegin

-- ─────────────────────────────────────────────────────────────────────────────
-- Recipe favorites
--
-- A favorite is a personal, per-user marker on one of that user's own recipes
-- (many-to-many, though each side is a user↔recipe pair). Unlike named collections
-- there is no sharing and no naming: it is just a flat "starred" set the owner uses
-- to surface the recipes they care about. Favoriting is idempotent; removing is a
-- no-op if absent. Both foreign keys cascade, so deleting a user or hard-deleting a
-- recipe removes the favorite rows.
-- ─────────────────────────────────────────────────────────────────────────────

CREATE TABLE "recipe_favorites"
(
    "user_id"    uuid        NOT NULL,
    "recipe_id"  uuid        NOT NULL,
    "created_at" timestamptz NOT NULL DEFAULT (NOW()),
    PRIMARY KEY ("user_id", "recipe_id")
);

ALTER TABLE "recipe_favorites"
    ADD FOREIGN KEY ("user_id") REFERENCES "users" ("id") ON DELETE CASCADE;
ALTER TABLE "recipe_favorites"
    ADD FOREIGN KEY ("recipe_id") REFERENCES "recipes" ("id") ON DELETE CASCADE;

CREATE INDEX "idx_recipe_favorites_recipe" ON "recipe_favorites" ("recipe_id");

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS "recipe_favorites";
-- +goose StatementEnd
