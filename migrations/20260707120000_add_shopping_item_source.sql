-- +goose Up
-- +goose StatementBegin
-- Give shopping-list items a source: which recipe an item came from and which shared
-- library ingredient it is. This lets the read side offer two views over the same list
-- (grouped by recipe, and aggregated by ingredient with per-recipe breakdown).
--   * ingredient_id     : global, case-insensitive aggregation key (NULL for manual items).
--   * source_recipe_id  : originating recipe (NULL for manual items; SET NULL if deleted).
--   * source_recipe_title: snapshot of the recipe title AT GENERATION TIME — unlike
--     meal_plan_entries (which join the title at read), a shopping-list recipient may not
--     have access to the recipe and ON DELETE SET NULL erases the id, so the "by recipe"
--     label must survive on its own.
ALTER TABLE "shopping_list_items"
    ADD COLUMN "ingredient_id"       uuid,
    ADD COLUMN "source_recipe_id"    uuid,
    ADD COLUMN "source_recipe_title" varchar(255) NOT NULL DEFAULT '';

ALTER TABLE "shopping_list_items"
    ADD FOREIGN KEY ("ingredient_id") REFERENCES "ingredients" ("id") ON DELETE SET NULL;
ALTER TABLE "shopping_list_items"
    ADD FOREIGN KEY ("source_recipe_id") REFERENCES "recipes" ("id") ON DELETE SET NULL;

CREATE INDEX "idx_shopping_list_items_ingredient"
    ON "shopping_list_items" ("shopping_list_id", "ingredient_id");
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS "idx_shopping_list_items_ingredient";
ALTER TABLE "shopping_list_items"
    DROP COLUMN IF EXISTS "ingredient_id",
    DROP COLUMN IF EXISTS "source_recipe_id",
    DROP COLUMN IF EXISTS "source_recipe_title";
-- +goose StatementEnd
