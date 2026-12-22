-- +goose Up
-- +goose StatementBegin

-- ─────────────────────────────────────────────────────────────────────────────
-- Meal plans & shopping lists (user-owned, shareable).
--
-- Two new user-owned entities, each shareable with another user (read/edit), built
-- on the same sharing pattern as recipes/collections. Sharing never transfers
-- ownership; the effective permission is the single matching grant (there is one
-- share table per entity, so no multi-grant resolution is needed).
--
--   * A meal_plan is a named, ordered list of entries. Each entry references one of
--     the user's recipes OR is free text (label). No dates/slots — deliberately a
--     simple ordered list.
--   * A shopping_list is a named list of free-form items (name, quantity, unit,
--     checked). Items can also be generated from a recipe or a whole meal plan
--     (done in the handler layer, not the schema).
-- ─────────────────────────────────────────────────────────────────────────────

-- 1. Meal plans -----------------------------------------------------------------

CREATE TABLE "meal_plans"
(
    "id"          uuid PRIMARY KEY NOT NULL DEFAULT (gen_random_uuid()),
    "user_id"     uuid             NOT NULL,
    "name"        varchar(255)     NOT NULL,
    "description" text             NOT NULL DEFAULT '',
    "updated_at"  timestamptz      NOT NULL,
    "created_at"  timestamptz      NOT NULL DEFAULT (NOW())
);

ALTER TABLE "meal_plans"
    ADD FOREIGN KEY ("user_id") REFERENCES "users" ("id") ON DELETE CASCADE;

-- One meal-plan name per user (case-insensitive).
CREATE UNIQUE INDEX "idx_meal_plans_user_name"
    ON "meal_plans" ("user_id", lower("name"));

-- Ordered entries. recipe_id NULL => free-text entry (label). SET NULL on recipe
-- delete keeps the entry (its label still describes it).
CREATE TABLE "meal_plan_entries"
(
    "id"           uuid PRIMARY KEY NOT NULL DEFAULT (gen_random_uuid()),
    "meal_plan_id" uuid             NOT NULL,
    "recipe_id"    uuid,
    "position"     integer          NOT NULL DEFAULT 0,
    "label"        text             NOT NULL DEFAULT '',
    "updated_at"   timestamptz      NOT NULL,
    "created_at"   timestamptz      NOT NULL DEFAULT (NOW())
);

ALTER TABLE "meal_plan_entries"
    ADD FOREIGN KEY ("meal_plan_id") REFERENCES "meal_plans" ("id") ON DELETE CASCADE;
ALTER TABLE "meal_plan_entries"
    ADD FOREIGN KEY ("recipe_id") REFERENCES "recipes" ("id") ON DELETE SET NULL;

CREATE INDEX "idx_meal_plan_entries_plan_position"
    ON "meal_plan_entries" ("meal_plan_id", "position");

CREATE TABLE "meal_plan_shares"
(
    "id"             uuid PRIMARY KEY NOT NULL DEFAULT (gen_random_uuid()),
    "meal_plan_id"   uuid             NOT NULL,
    "owner_id"       uuid             NOT NULL,
    "shared_with_id" uuid             NOT NULL,
    "permission"     varchar(16)      NOT NULL DEFAULT 'read',
    "updated_at"     timestamptz      NOT NULL,
    "created_at"     timestamptz      NOT NULL DEFAULT (NOW()),
    CONSTRAINT "meal_plan_shares_permission_check"
        CHECK ("permission" IN ('read', 'edit')),
    CONSTRAINT "meal_plan_shares_not_self"
        CHECK ("owner_id" <> "shared_with_id")
);

ALTER TABLE "meal_plan_shares"
    ADD FOREIGN KEY ("meal_plan_id") REFERENCES "meal_plans" ("id") ON DELETE CASCADE;
ALTER TABLE "meal_plan_shares"
    ADD FOREIGN KEY ("owner_id") REFERENCES "users" ("id") ON DELETE CASCADE;
ALTER TABLE "meal_plan_shares"
    ADD FOREIGN KEY ("shared_with_id") REFERENCES "users" ("id") ON DELETE CASCADE;

CREATE UNIQUE INDEX "idx_meal_plan_shares_unique"
    ON "meal_plan_shares" ("meal_plan_id", "shared_with_id");
CREATE INDEX "idx_meal_plan_shares_shared_with"
    ON "meal_plan_shares" ("shared_with_id");

-- 2. Shopping lists -------------------------------------------------------------

CREATE TABLE "shopping_lists"
(
    "id"          uuid PRIMARY KEY NOT NULL DEFAULT (gen_random_uuid()),
    "user_id"     uuid             NOT NULL,
    "name"        varchar(255)     NOT NULL,
    "description" text             NOT NULL DEFAULT '',
    "updated_at"  timestamptz      NOT NULL,
    "created_at"  timestamptz      NOT NULL DEFAULT (NOW())
);

ALTER TABLE "shopping_lists"
    ADD FOREIGN KEY ("user_id") REFERENCES "users" ("id") ON DELETE CASCADE;

CREATE UNIQUE INDEX "idx_shopping_lists_user_name"
    ON "shopping_lists" ("user_id", lower("name"));

CREATE TABLE "shopping_list_items"
(
    "id"               uuid PRIMARY KEY NOT NULL DEFAULT (gen_random_uuid()),
    "shopping_list_id" uuid             NOT NULL,
    "position"         integer          NOT NULL DEFAULT 0,
    "name"             varchar(255)     NOT NULL,
    "quantity"         double precision,
    "unit"             varchar(64)      NOT NULL DEFAULT '',
    "checked"          boolean          NOT NULL DEFAULT false,
    "updated_at"       timestamptz      NOT NULL,
    "created_at"       timestamptz      NOT NULL DEFAULT (NOW())
);

ALTER TABLE "shopping_list_items"
    ADD FOREIGN KEY ("shopping_list_id") REFERENCES "shopping_lists" ("id") ON DELETE CASCADE;

CREATE INDEX "idx_shopping_list_items_list_position"
    ON "shopping_list_items" ("shopping_list_id", "position");

CREATE TABLE "shopping_list_shares"
(
    "id"               uuid PRIMARY KEY NOT NULL DEFAULT (gen_random_uuid()),
    "shopping_list_id" uuid             NOT NULL,
    "owner_id"         uuid             NOT NULL,
    "shared_with_id"   uuid             NOT NULL,
    "permission"       varchar(16)      NOT NULL DEFAULT 'read',
    "updated_at"       timestamptz      NOT NULL,
    "created_at"       timestamptz      NOT NULL DEFAULT (NOW()),
    CONSTRAINT "shopping_list_shares_permission_check"
        CHECK ("permission" IN ('read', 'edit')),
    CONSTRAINT "shopping_list_shares_not_self"
        CHECK ("owner_id" <> "shared_with_id")
);

ALTER TABLE "shopping_list_shares"
    ADD FOREIGN KEY ("shopping_list_id") REFERENCES "shopping_lists" ("id") ON DELETE CASCADE;
ALTER TABLE "shopping_list_shares"
    ADD FOREIGN KEY ("owner_id") REFERENCES "users" ("id") ON DELETE CASCADE;
ALTER TABLE "shopping_list_shares"
    ADD FOREIGN KEY ("shared_with_id") REFERENCES "users" ("id") ON DELETE CASCADE;

CREATE UNIQUE INDEX "idx_shopping_list_shares_unique"
    ON "shopping_list_shares" ("shopping_list_id", "shared_with_id");
CREATE INDEX "idx_shopping_list_shares_shared_with"
    ON "shopping_list_shares" ("shared_with_id");

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS "shopping_list_shares";
DROP TABLE IF EXISTS "shopping_list_items";
DROP TABLE IF EXISTS "shopping_lists";
DROP TABLE IF EXISTS "meal_plan_shares";
DROP TABLE IF EXISTS "meal_plan_entries";
DROP TABLE IF EXISTS "meal_plans";
-- +goose StatementEnd
