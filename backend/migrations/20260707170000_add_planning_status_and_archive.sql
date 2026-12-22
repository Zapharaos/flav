-- +goose Up
-- +goose StatementBegin

-- ─────────────────────────────────────────────────────────────────────────────
-- Meal-plan / shopping-list archiving + per-entry status.
--
--   * archived_at (nullable) on meal_plans and shopping_lists: NULL = active,
--     non-NULL = archived (and records when). Archiving is owner-only; owner
--     listings and shared listings surface active entries by default. The unique
--     per-user name indexes become PARTIAL (WHERE archived_at IS NULL) so an
--     archived entry frees its name for a fresh one.
--   * meal_plan_entries gain a status: `cooked` (a shared checkbox, toggled like
--     shopping_list_items.checked) and `scheduled_at` (when the entry is planned).
-- ─────────────────────────────────────────────────────────────────────────────

ALTER TABLE "meal_plans"    ADD COLUMN "archived_at" timestamptz;
ALTER TABLE "shopping_lists" ADD COLUMN "archived_at" timestamptz;

ALTER TABLE "meal_plan_entries"
    ADD COLUMN "cooked"       boolean     NOT NULL DEFAULT false,
    ADD COLUMN "scheduled_at" timestamptz;

-- Re-scope the unique name indexes to active rows only.
DROP INDEX "idx_meal_plans_user_name";
CREATE UNIQUE INDEX "idx_meal_plans_user_name"
    ON "meal_plans" ("user_id", lower("name"))
    WHERE "archived_at" IS NULL;

DROP INDEX "idx_shopping_lists_user_name";
CREATE UNIQUE INDEX "idx_shopping_lists_user_name"
    ON "shopping_lists" ("user_id", lower("name"))
    WHERE "archived_at" IS NULL;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

DROP INDEX "idx_shopping_lists_user_name";
CREATE UNIQUE INDEX "idx_shopping_lists_user_name"
    ON "shopping_lists" ("user_id", lower("name"));

DROP INDEX "idx_meal_plans_user_name";
CREATE UNIQUE INDEX "idx_meal_plans_user_name"
    ON "meal_plans" ("user_id", lower("name"));

ALTER TABLE "meal_plan_entries" DROP COLUMN "scheduled_at";
ALTER TABLE "meal_plan_entries" DROP COLUMN "cooked";
ALTER TABLE "shopping_lists"    DROP COLUMN "archived_at";
ALTER TABLE "meal_plans"        DROP COLUMN "archived_at";

-- +goose StatementEnd
