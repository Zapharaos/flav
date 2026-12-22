-- +goose Up
-- +goose StatementBegin

-- ─────────────────────────────────────────────────────────────────────────────
-- Remove the `category` reference kind. Categories were structurally identical to
-- tags (a per-user, many-to-many free-form label) and made redundant by the
-- controlled `course` ("type de plat") axis, so they are collapsed away: the
-- `recipe_category_links` join table is dropped, existing category references are
-- deleted, and the `recipe_references` kind CHECK is narrowed to ('cuisine', 'tag').
-- ─────────────────────────────────────────────────────────────────────────────

DROP TABLE IF EXISTS "recipe_category_links";

DELETE FROM "recipe_references" WHERE "kind" = 'category';

ALTER TABLE "recipe_references"
    DROP CONSTRAINT IF EXISTS "recipe_references_kind_check";
ALTER TABLE "recipe_references"
    ADD CONSTRAINT "recipe_references_kind_check"
        CHECK ("kind" IN ('cuisine', 'tag'));

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

ALTER TABLE "recipe_references"
    DROP CONSTRAINT IF EXISTS "recipe_references_kind_check";
ALTER TABLE "recipe_references"
    ADD CONSTRAINT "recipe_references_kind_check"
        CHECK ("kind" IN ('cuisine', 'category', 'tag'));

CREATE TABLE "recipe_category_links"
(
    "recipe_id"    uuid NOT NULL,
    "reference_id" uuid NOT NULL,
    PRIMARY KEY ("recipe_id", "reference_id")
);

ALTER TABLE "recipe_category_links"
    ADD FOREIGN KEY ("recipe_id") REFERENCES "recipes" ("id") ON DELETE CASCADE;
ALTER TABLE "recipe_category_links"
    ADD FOREIGN KEY ("reference_id") REFERENCES "recipe_references" ("id") ON DELETE CASCADE;

CREATE INDEX "idx_recipe_category_links_reference" ON "recipe_category_links" ("reference_id");

-- +goose StatementEnd
