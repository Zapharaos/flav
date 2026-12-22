-- +goose Up
-- The last time a user cooked a recipe outside a meal plan ("I cooked it" in cooking mode).
-- Meal plan entries keep their own "cooked" flag; both feed the suggestions.
CREATE TABLE "recipe_last_cooked"
(
    "user_id"   uuid        NOT NULL REFERENCES "users" ("id") ON DELETE CASCADE,
    "recipe_id" uuid        NOT NULL REFERENCES "recipes" ("id") ON DELETE CASCADE,
    "cooked_at" timestamptz NOT NULL,
    PRIMARY KEY ("user_id", "recipe_id")
);

-- +goose Down
DROP TABLE "recipe_last_cooked";
