-- +goose Up
-- +goose StatementBegin
-- Track the outcome of the best-effort Wikimedia image autofetch for shared library
-- entries (ingredients/utensils) so the frontend can tell "still fetching" apart
-- from a settled "no image found" / error. The Go constants in
-- internal/recipes/image_fetch.go are the single source of truth; this CHECK
-- mirrors them (like the course/diet vocabulary CHECKs).
ALTER TABLE "ingredients"
    ADD COLUMN "image_fetch_status"       varchar(20) NOT NULL DEFAULT 'idle',
    ADD COLUMN "image_fetch_attempted_at" timestamptz;
ALTER TABLE "ingredients"
    ADD CONSTRAINT "ingredients_image_fetch_status_check"
        CHECK ("image_fetch_status" IN
               ('idle', 'pending', 'running', 'succeeded', 'no_match', 'failed', 'unavailable'));

ALTER TABLE "utensils"
    ADD COLUMN "image_fetch_status"       varchar(20) NOT NULL DEFAULT 'idle',
    ADD COLUMN "image_fetch_attempted_at" timestamptz;
ALTER TABLE "utensils"
    ADD CONSTRAINT "utensils_image_fetch_status_check"
        CHECK ("image_fetch_status" IN
               ('idle', 'pending', 'running', 'succeeded', 'no_match', 'failed', 'unavailable'));

-- Backfill: entries that already carry an image are 'succeeded'; the rest stay
-- 'idle' (no autofetch attempt is known — an admin can trigger a manual refetch).
UPDATE "ingredients" e SET "image_fetch_status" = 'succeeded'
    WHERE EXISTS (SELECT 1 FROM "ingredient_images" im WHERE im.ingredient_id = e.id);
UPDATE "utensils" e SET "image_fetch_status" = 'succeeded'
    WHERE EXISTS (SELECT 1 FROM "utensil_images" im WHERE im.utensil_id = e.id);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE "ingredients" DROP CONSTRAINT IF EXISTS "ingredients_image_fetch_status_check";
ALTER TABLE "ingredients"
    DROP COLUMN IF EXISTS "image_fetch_status",
    DROP COLUMN IF EXISTS "image_fetch_attempted_at";
ALTER TABLE "utensils" DROP CONSTRAINT IF EXISTS "utensils_image_fetch_status_check";
ALTER TABLE "utensils"
    DROP COLUMN IF EXISTS "image_fetch_status",
    DROP COLUMN IF EXISTS "image_fetch_attempted_at";
-- +goose StatementEnd
