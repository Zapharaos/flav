-- +goose Up
-- +goose StatementBegin

-- Course: the meal role of a recipe (starter/main/dessert/…). A single, closed,
-- app-level classification (like difficulty/status), empty when unset. Kept as a
-- controlled enum rather than a free-form category so it can be grouped/filtered
-- consistently across users.
--
-- NOTE: the value list below mirrors recipes.Courses (internal/recipes/recipe.go),
-- the single source of truth. Keep both in sync when adding a value —
-- TestCourseDietVocabularyMatchesDB verifies they match against this live schema.
ALTER TABLE "recipes"
    ADD COLUMN "course" varchar(16) NOT NULL DEFAULT '';

ALTER TABLE "recipes"
    ADD CONSTRAINT "recipes_course_check" CHECK ("course" IN (
        '', 'aperitif', 'starter', 'main', 'dessert', 'side', 'drink', 'breakfast', 'snack'
    ));

-- Diet: a controlled, multi-valued dietary classification (vegan, vegetarian,
-- contains meat/fish, …). Kept as a fixed vocabulary (not free tags) so dietary
-- filtering is reliable. One row per (recipe, diet).
--
-- NOTE: the value list below mirrors recipes.Diets (internal/recipes/recipe.go).
-- Keep both in sync — see the note on the course CHECK above.
CREATE TABLE "recipe_diet_links"
(
    "recipe_id" uuid        NOT NULL,
    "diet"      varchar(24) NOT NULL,
    PRIMARY KEY ("recipe_id", "diet"),
    CONSTRAINT "recipe_diet_links_diet_check" CHECK ("diet" IN (
        'vegan', 'vegetarian', 'pescatarian', 'meat', 'fish', 'seafood',
        'gluten_free', 'dairy_free'
    ))
);

ALTER TABLE "recipe_diet_links"
    ADD FOREIGN KEY ("recipe_id") REFERENCES "recipes" ("id") ON DELETE CASCADE;

CREATE INDEX "idx_recipe_diet_links_diet" ON "recipe_diet_links" ("diet");

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS "recipe_diet_links";
ALTER TABLE "recipes" DROP CONSTRAINT IF EXISTS "recipes_course_check";
ALTER TABLE "recipes" DROP COLUMN IF EXISTS "course";
-- +goose StatementEnd
