-- +goose Up
-- +goose StatementBegin

-- ─────────────────────────────────────────────────────────────────────────────
-- Meal-plan entries: drop the manual `position` column.
--
-- Ordering is now derived from `scheduled_at` (dated entries first, chronologically;
-- undated entries last, by created_at) instead of a caller-supplied position. The
-- ordering index moves from (meal_plan_id, position) to (meal_plan_id, scheduled_at).
-- ─────────────────────────────────────────────────────────────────────────────

DROP INDEX "idx_meal_plan_entries_plan_position";

ALTER TABLE "meal_plan_entries" DROP COLUMN "position";

CREATE INDEX "idx_meal_plan_entries_plan_scheduled"
    ON "meal_plan_entries" ("meal_plan_id", "scheduled_at");

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

DROP INDEX "idx_meal_plan_entries_plan_scheduled";

ALTER TABLE "meal_plan_entries"
    ADD COLUMN "position" integer NOT NULL DEFAULT 0;

CREATE INDEX "idx_meal_plan_entries_plan_position"
    ON "meal_plan_entries" ("meal_plan_id", "position");

-- +goose StatementEnd
