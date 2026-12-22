-- +goose Up
-- Snapshot the cover image and effective servings on shopping list items at generation
-- time, so RecipeGroup can expose them without re-querying the recipe (which the
-- recipient may no longer have access to).
ALTER TABLE shopping_list_items
    ADD COLUMN IF NOT EXISTS source_recipe_image_id uuid REFERENCES recipe_images(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS source_recipe_servings  int  CHECK (source_recipe_servings IS NULL OR source_recipe_servings > 0);

-- +goose Down
ALTER TABLE shopping_list_items
    DROP COLUMN IF EXISTS source_recipe_image_id,
    DROP COLUMN IF EXISTS source_recipe_servings;

