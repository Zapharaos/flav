-- +goose Up
-- +goose StatementBegin

-- ─────────────────────────────────────────────────────────────────────────────
-- Extend notifications with meal-plan / shopping-list resource references, so that
-- sharing a meal plan or a shopping list can emit an in-app notification the same
-- way sharing a recipe or a collection does. Resource FKs cascade so a notification
-- never dangles past its meal plan / shopping list.
-- ─────────────────────────────────────────────────────────────────────────────

ALTER TABLE "notifications"
    ADD COLUMN "meal_plan_id"     uuid,
    ADD COLUMN "shopping_list_id" uuid;

ALTER TABLE "notifications"
    ADD FOREIGN KEY ("meal_plan_id") REFERENCES "meal_plans" ("id") ON DELETE CASCADE;
ALTER TABLE "notifications"
    ADD FOREIGN KEY ("shopping_list_id") REFERENCES "shopping_lists" ("id") ON DELETE CASCADE;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE "notifications"
    DROP COLUMN IF EXISTS "shopping_list_id",
    DROP COLUMN IF EXISTS "meal_plan_id";
-- +goose StatementEnd
