-- +goose Up
-- +goose StatementBegin

-- ─────────────────────────────────────────────────────────────────────────────
-- Recipe ↔ utensil links gain per-recipe fields, mirroring recipe_ingredients:
-- an ordered list (position) with an optional free-form note (e.g. "grande
-- taille"). Unlike ingredients, utensils carry no quantity/unit. The composite
-- PK (recipe_id, utensil_id) is kept, so a utensil still appears at most once per
-- recipe; the whole set is replaced wholesale on recipe update.
-- ─────────────────────────────────────────────────────────────────────────────

ALTER TABLE "recipe_utensil_links"
    ADD COLUMN "position" integer      NOT NULL DEFAULT 0,
    ADD COLUMN "note"     varchar(200) NOT NULL DEFAULT '';

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

ALTER TABLE "recipe_utensil_links"
    DROP COLUMN "note",
    DROP COLUMN "position";

-- +goose StatementEnd
