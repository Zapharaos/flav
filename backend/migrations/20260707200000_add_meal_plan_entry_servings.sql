-- +goose Up
-- +goose StatementBegin

-- ─────────────────────────────────────────────────────────────────────────────
-- A meal-plan entry gains an optional per-entry "servings" (number of persons),
-- distinct from the referenced recipe's own servings. NULL means "use the recipe's
-- own servings" (scale factor 1). When set, shopping-list generation scales the
-- recipe's ingredient quantities by (servings / recipe.servings).
-- ─────────────────────────────────────────────────────────────────────────────

ALTER TABLE "meal_plan_entries"
    ADD COLUMN "servings" integer;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

ALTER TABLE "meal_plan_entries"
    DROP COLUMN "servings";

-- +goose StatementEnd
