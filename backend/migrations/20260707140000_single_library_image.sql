-- +goose Up
-- +goose StatementBegin
-- Single-image model for shared library entries: an ingredient/utensil now carries
-- AT MOST ONE image. Collapse any pre-existing duplicates (keep the most recent),
-- drop the now-meaningless position column, and enforce uniqueness at the DB level.
-- (Storage blobs left behind by removed duplicate rows are harmless orphans.)
DELETE FROM "ingredient_images" a USING "ingredient_images" b
 WHERE a.ingredient_id = b.ingredient_id
   AND (a.created_at < b.created_at OR (a.created_at = b.created_at AND a.id < b.id));
ALTER TABLE "ingredient_images" DROP COLUMN IF EXISTS "position";
ALTER TABLE "ingredient_images"
    ADD CONSTRAINT "ingredient_images_ingredient_unique" UNIQUE ("ingredient_id");

DELETE FROM "utensil_images" a USING "utensil_images" b
 WHERE a.utensil_id = b.utensil_id
   AND (a.created_at < b.created_at OR (a.created_at = b.created_at AND a.id < b.id));
ALTER TABLE "utensil_images" DROP COLUMN IF EXISTS "position";
ALTER TABLE "utensil_images"
    ADD CONSTRAINT "utensil_images_utensil_unique" UNIQUE ("utensil_id");
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE "ingredient_images" DROP CONSTRAINT IF EXISTS "ingredient_images_ingredient_unique";
ALTER TABLE "ingredient_images" ADD COLUMN IF NOT EXISTS "position" integer NOT NULL DEFAULT 0;
ALTER TABLE "utensil_images" DROP CONSTRAINT IF EXISTS "utensil_images_utensil_unique";
ALTER TABLE "utensil_images" ADD COLUMN IF NOT EXISTS "position" integer NOT NULL DEFAULT 0;
-- +goose StatementEnd
