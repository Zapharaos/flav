-- +goose Up
-- +goose StatementBegin

-- ─────────────────────────────────────────────────────────────────────────────
-- Wish completion.
--
-- A wish can be marked "fulfilled" (made / no longer wanted) by anyone with edit
-- access — i.e. any family co-member, mirroring shopping_list_items.checked and
-- meal_plan_entries.cooked (the shared "tick it off" pattern). This prevents a wish
-- from lingering forever when the person who cooks it is not the one who added it.
--
--   fulfilled_at (nullable): NULL = active (still wished), non-NULL = done (and when).
--   Fulfilled wishes are hidden from the default item view and surfaced via a filter.
-- ─────────────────────────────────────────────────────────────────────────────

ALTER TABLE "wish_list_items" ADD COLUMN "fulfilled_at" timestamptz;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE "wish_list_items" DROP COLUMN IF EXISTS "fulfilled_at";
-- +goose StatementEnd
