-- Replace the all-or-nothing `family_private` boolean with per-family grants.
--
-- Before: `family_private = false` shared an entity with EVERY family the owner
-- belongs to (harmless when a user had exactly one family, ambiguous since
-- multi-membership landed in 20260709170000_family_multi_membership.sql).
--
-- After: one row per (entity, family_group) grant. No row = not shared with that
-- family. This mirrors the existing per-user share tables (recipe_shares, …),
-- except family grants carry no permission (always edit) and no include_note
-- (the family always sees the owner's note — the pre-existing behaviour, see
-- recipeAccess).
--
-- The backfill preserves today's semantics exactly: every non-private entity is
-- granted to each of its owner's families.

-- +goose Up

-- +goose StatementBegin
CREATE TABLE "recipe_family_shares" (
    "id"              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    "recipe_id"       uuid NOT NULL REFERENCES "recipes" ("id") ON DELETE CASCADE,
    "family_group_id" uuid NOT NULL REFERENCES "family_groups" ("id") ON DELETE CASCADE,
    "created_at"      timestamptz NOT NULL DEFAULT NOW()
);
CREATE UNIQUE INDEX "uq_recipe_family_shares" ON "recipe_family_shares" ("recipe_id", "family_group_id");
CREATE INDEX "idx_recipe_family_shares_group" ON "recipe_family_shares" ("family_group_id");

CREATE TABLE "collection_family_shares" (
    "id"              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    "collection_id"   uuid NOT NULL REFERENCES "recipe_collections" ("id") ON DELETE CASCADE,
    "family_group_id" uuid NOT NULL REFERENCES "family_groups" ("id") ON DELETE CASCADE,
    "created_at"      timestamptz NOT NULL DEFAULT NOW()
);
CREATE UNIQUE INDEX "uq_collection_family_shares" ON "collection_family_shares" ("collection_id", "family_group_id");
CREATE INDEX "idx_collection_family_shares_group" ON "collection_family_shares" ("family_group_id");

CREATE TABLE "meal_plan_family_shares" (
    "id"              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    "meal_plan_id"    uuid NOT NULL REFERENCES "meal_plans" ("id") ON DELETE CASCADE,
    "family_group_id" uuid NOT NULL REFERENCES "family_groups" ("id") ON DELETE CASCADE,
    "created_at"      timestamptz NOT NULL DEFAULT NOW()
);
CREATE UNIQUE INDEX "uq_meal_plan_family_shares" ON "meal_plan_family_shares" ("meal_plan_id", "family_group_id");
CREATE INDEX "idx_meal_plan_family_shares_group" ON "meal_plan_family_shares" ("family_group_id");

CREATE TABLE "shopping_list_family_shares" (
    "id"               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    "shopping_list_id" uuid NOT NULL REFERENCES "shopping_lists" ("id") ON DELETE CASCADE,
    "family_group_id"  uuid NOT NULL REFERENCES "family_groups" ("id") ON DELETE CASCADE,
    "created_at"       timestamptz NOT NULL DEFAULT NOW()
);
CREATE UNIQUE INDEX "uq_shopping_list_family_shares" ON "shopping_list_family_shares" ("shopping_list_id", "family_group_id");
CREATE INDEX "idx_shopping_list_family_shares_group" ON "shopping_list_family_shares" ("family_group_id");

CREATE TABLE "wish_family_shares" (
    "id"              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    "wish_id"         uuid NOT NULL REFERENCES "wishes" ("id") ON DELETE CASCADE,
    "family_group_id" uuid NOT NULL REFERENCES "family_groups" ("id") ON DELETE CASCADE,
    "created_at"      timestamptz NOT NULL DEFAULT NOW()
);
CREATE UNIQUE INDEX "uq_wish_family_shares" ON "wish_family_shares" ("wish_id", "family_group_id");
CREATE INDEX "idx_wish_family_shares_group" ON "wish_family_shares" ("family_group_id");
-- +goose StatementEnd

-- Backfill: a non-private entity was visible to all of its owner's families.
-- +goose StatementBegin
INSERT INTO "recipe_family_shares" ("recipe_id", "family_group_id")
SELECT r."id", fm."family_group_id"
FROM "recipes" r
JOIN "family_members" fm ON fm."user_id" = r."user_id"
WHERE NOT r."family_private"
ON CONFLICT DO NOTHING;

INSERT INTO "collection_family_shares" ("collection_id", "family_group_id")
SELECT c."id", fm."family_group_id"
FROM "recipe_collections" c
JOIN "family_members" fm ON fm."user_id" = c."user_id"
WHERE NOT c."family_private"
ON CONFLICT DO NOTHING;

INSERT INTO "meal_plan_family_shares" ("meal_plan_id", "family_group_id")
SELECT mp."id", fm."family_group_id"
FROM "meal_plans" mp
JOIN "family_members" fm ON fm."user_id" = mp."user_id"
WHERE NOT mp."family_private"
ON CONFLICT DO NOTHING;

INSERT INTO "shopping_list_family_shares" ("shopping_list_id", "family_group_id")
SELECT sl."id", fm."family_group_id"
FROM "shopping_lists" sl
JOIN "family_members" fm ON fm."user_id" = sl."user_id"
WHERE NOT sl."family_private"
ON CONFLICT DO NOTHING;

INSERT INTO "wish_family_shares" ("wish_id", "family_group_id")
SELECT w."id", fm."family_group_id"
FROM "wishes" w
JOIN "family_members" fm ON fm."user_id" = w."user_id"
WHERE NOT w."private"
ON CONFLICT DO NOTHING;
-- +goose StatementEnd

-- +goose StatementBegin
ALTER TABLE "recipes"           DROP COLUMN "family_private";
ALTER TABLE "recipe_collections" DROP COLUMN "family_private";
ALTER TABLE "meal_plans"        DROP COLUMN "family_private";
ALTER TABLE "shopping_lists"    DROP COLUMN "family_private";
ALTER TABLE "wishes"            DROP COLUMN "private";
-- +goose StatementEnd

-- +goose Down

-- +goose StatementBegin
ALTER TABLE "recipes"            ADD COLUMN "family_private" boolean NOT NULL DEFAULT false;
ALTER TABLE "recipe_collections" ADD COLUMN "family_private" boolean NOT NULL DEFAULT false;
ALTER TABLE "meal_plans"         ADD COLUMN "family_private" boolean NOT NULL DEFAULT false;
ALTER TABLE "shopping_lists"     ADD COLUMN "family_private" boolean NOT NULL DEFAULT false;
ALTER TABLE "wishes"             ADD COLUMN "private" boolean NOT NULL DEFAULT false;

-- An entity with no grant was private.
UPDATE "recipes" r SET "family_private" = true
WHERE NOT EXISTS (SELECT 1 FROM "recipe_family_shares" s WHERE s."recipe_id" = r."id");
UPDATE "recipe_collections" c SET "family_private" = true
WHERE NOT EXISTS (SELECT 1 FROM "collection_family_shares" s WHERE s."collection_id" = c."id");
UPDATE "meal_plans" mp SET "family_private" = true
WHERE NOT EXISTS (SELECT 1 FROM "meal_plan_family_shares" s WHERE s."meal_plan_id" = mp."id");
UPDATE "shopping_lists" sl SET "family_private" = true
WHERE NOT EXISTS (SELECT 1 FROM "shopping_list_family_shares" s WHERE s."shopping_list_id" = sl."id");
UPDATE "wishes" w SET "private" = true
WHERE NOT EXISTS (SELECT 1 FROM "wish_family_shares" s WHERE s."wish_id" = w."id");

DROP TABLE "wish_family_shares";
DROP TABLE "shopping_list_family_shares";
DROP TABLE "meal_plan_family_shares";
DROP TABLE "collection_family_shares";
DROP TABLE "recipe_family_shares";
-- +goose StatementEnd
