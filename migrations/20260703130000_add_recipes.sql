-- +goose Up
-- +goose StatementBegin

-- ─────────────────────────────────────────────────────────────────────────────
-- Shared ingredient library (app-level, NOT user-scoped)
--
-- Ingredients are a global, deduplicated catalogue shared by every user to save
-- space and encourage reuse. Any authenticated user may ADD a new ingredient
-- (created_by records who), but only an admin may rename or delete one. Names are
-- unique case-insensitively.
-- ─────────────────────────────────────────────────────────────────────────────

CREATE TABLE "ingredients"
(
    "id"         uuid PRIMARY KEY NOT NULL DEFAULT (gen_random_uuid()),
    "name"       varchar(160)     NOT NULL,
    "created_by" uuid,
    "updated_at" timestamptz      NOT NULL,
    "created_at" timestamptz      NOT NULL DEFAULT (NOW())
);

ALTER TABLE "ingredients"
    ADD FOREIGN KEY ("created_by") REFERENCES "users" ("id") ON DELETE SET NULL;

CREATE UNIQUE INDEX "idx_ingredients_name" ON "ingredients" (lower("name"));

-- Images attached to a shared ingredient (managed by admins; readable by all).
CREATE TABLE "ingredient_images"
(
    "id"            uuid PRIMARY KEY NOT NULL DEFAULT (gen_random_uuid()),
    "ingredient_id" uuid             NOT NULL,
    "user_id"       uuid,
    "position"      integer          NOT NULL DEFAULT 0,
    "file_name"     varchar(255)     NOT NULL,
    "storage_key"   varchar(255)     NOT NULL,
    "mime_type"     varchar(120)     NOT NULL DEFAULT '',
    "size_bytes"    bigint           NOT NULL DEFAULT 0,
    "created_at"    timestamptz      NOT NULL DEFAULT (NOW())
);

ALTER TABLE "ingredient_images"
    ADD FOREIGN KEY ("ingredient_id") REFERENCES "ingredients" ("id") ON DELETE CASCADE;
ALTER TABLE "ingredient_images"
    ADD FOREIGN KEY ("user_id") REFERENCES "users" ("id") ON DELETE SET NULL;

CREATE INDEX "idx_ingredient_images_ingredient" ON "ingredient_images" ("ingredient_id");

-- ─────────────────────────────────────────────────────────────────────────────
-- Shared utensil library (app-level, same rules as ingredients)
-- ─────────────────────────────────────────────────────────────────────────────

CREATE TABLE "utensils"
(
    "id"         uuid PRIMARY KEY NOT NULL DEFAULT (gen_random_uuid()),
    "name"       varchar(160)     NOT NULL,
    "created_by" uuid,
    "updated_at" timestamptz      NOT NULL,
    "created_at" timestamptz      NOT NULL DEFAULT (NOW())
);

ALTER TABLE "utensils"
    ADD FOREIGN KEY ("created_by") REFERENCES "users" ("id") ON DELETE SET NULL;

CREATE UNIQUE INDEX "idx_utensils_name" ON "utensils" (lower("name"));

-- ─────────────────────────────────────────────────────────────────────────────
-- Recipe references (cuisine, category, tag) — per-user personal taxonomy
--
-- A single user-scoped table backs every kind of reusable reference. `cuisine` is
-- single-valued on a recipe; `category` and `tag` are many-to-many. Categories and
-- tags use `color`; cuisine leaves it empty.
-- ─────────────────────────────────────────────────────────────────────────────

CREATE TABLE "recipe_references"
(
    "id"         uuid PRIMARY KEY NOT NULL DEFAULT (gen_random_uuid()),
    "user_id"    uuid             NOT NULL,
    "kind"       varchar(16)      NOT NULL,
    "name"       varchar(120)     NOT NULL,
    "color"      varchar(9)       NOT NULL DEFAULT '',
    "updated_at" timestamptz      NOT NULL,
    "created_at" timestamptz      NOT NULL DEFAULT (NOW()),
    CONSTRAINT "recipe_references_kind_check"
        CHECK ("kind" IN ('cuisine', 'category', 'tag'))
);

ALTER TABLE "recipe_references"
    ADD FOREIGN KEY ("user_id") REFERENCES "users" ("id") ON DELETE CASCADE;

CREATE UNIQUE INDEX "idx_recipe_references_unique"
    ON "recipe_references" ("user_id", "kind", lower("name"));

CREATE INDEX "idx_recipe_references_user_kind"
    ON "recipe_references" ("user_id", "kind");

-- ─────────────────────────────────────────────────────────────────────────────
-- Recipes
--
-- Nutritional values are per serving and nullable (unknown vs. zero). Scores are a
-- single letter A–E (empty = unset). Total time is derived at read time, never
-- stored.
-- ─────────────────────────────────────────────────────────────────────────────

CREATE TABLE "recipes"
(
    "id"                 uuid PRIMARY KEY NOT NULL DEFAULT (gen_random_uuid()),
    "user_id"            uuid             NOT NULL,
    "title"              varchar(200)     NOT NULL DEFAULT '',
    "description"        text             NOT NULL DEFAULT '',
    "cuisine_id"         uuid,
    "servings"           integer          NOT NULL DEFAULT 0,
    "prep_time_minutes"  integer          NOT NULL DEFAULT 0,
    "cook_time_minutes"  integer          NOT NULL DEFAULT 0,
    "rest_time_minutes"  integer          NOT NULL DEFAULT 0,
    "difficulty"         varchar(16)      NOT NULL DEFAULT 'easy',
    "price_level"        varchar(16)      NOT NULL DEFAULT 'low',
    "nutri_score"        varchar(1)       NOT NULL DEFAULT '',
    "green_score"        varchar(1)       NOT NULL DEFAULT '',
    "calories_kcal"      numeric,
    "protein_g"          numeric,
    "carbs_g"            numeric,
    "fat_g"              numeric,
    "saturated_fat_g"    numeric,
    "sugar_g"            numeric,
    "fiber_g"            numeric,
    "salt_g"             numeric,
    "status"             varchar(16)      NOT NULL DEFAULT 'draft',
    "source_link"        text             NOT NULL DEFAULT '',
    "note"               text             NOT NULL DEFAULT '',
    "updated_at"         timestamptz      NOT NULL,
    "created_at"         timestamptz      NOT NULL DEFAULT (NOW()),
    "deleted_at"         timestamptz,
    CONSTRAINT "recipes_difficulty_check"
        CHECK ("difficulty" IN ('easy', 'medium', 'hard')),
    CONSTRAINT "recipes_price_level_check"
        CHECK ("price_level" IN ('low', 'medium', 'high')),
    CONSTRAINT "recipes_status_check"
        CHECK ("status" IN ('draft', 'published', 'archived')),
    CONSTRAINT "recipes_nutri_score_check"
        CHECK ("nutri_score" IN ('', 'A', 'B', 'C', 'D', 'E')),
    CONSTRAINT "recipes_green_score_check"
        CHECK ("green_score" IN ('', 'A', 'B', 'C', 'D', 'E'))
);

ALTER TABLE "recipes"
    ADD FOREIGN KEY ("user_id") REFERENCES "users" ("id") ON DELETE CASCADE;
ALTER TABLE "recipes"
    ADD FOREIGN KEY ("cuisine_id") REFERENCES "recipe_references" ("id") ON DELETE SET NULL;

CREATE INDEX "idx_recipes_user_id" ON "recipes" ("user_id");
CREATE INDEX "idx_recipes_user_status" ON "recipes" ("user_id", "status");
CREATE INDEX "idx_recipes_user_difficulty" ON "recipes" ("user_id", "difficulty");

-- ─────────────────────────────────────────────────────────────────────────────
-- Recipe ingredients — an ordered list of (shared ingredient + quantity/unit)
-- lines owned by a recipe. Replaced wholesale when the recipe is updated.
-- ─────────────────────────────────────────────────────────────────────────────

CREATE TABLE "recipe_ingredients"
(
    "id"            uuid PRIMARY KEY NOT NULL DEFAULT (gen_random_uuid()),
    "recipe_id"     uuid             NOT NULL,
    "ingredient_id" uuid             NOT NULL,
    "position"      integer          NOT NULL DEFAULT 0,
    "quantity"      numeric,
    "unit"          varchar(40)      NOT NULL DEFAULT '',
    "note"          varchar(200)     NOT NULL DEFAULT ''
);

ALTER TABLE "recipe_ingredients"
    ADD FOREIGN KEY ("recipe_id") REFERENCES "recipes" ("id") ON DELETE CASCADE;
ALTER TABLE "recipe_ingredients"
    ADD FOREIGN KEY ("ingredient_id") REFERENCES "ingredients" ("id") ON DELETE RESTRICT;

CREATE INDEX "idx_recipe_ingredients_recipe" ON "recipe_ingredients" ("recipe_id");
CREATE INDEX "idx_recipe_ingredients_ingredient" ON "recipe_ingredients" ("ingredient_id");

-- ─────────────────────────────────────────────────────────────────────────────
-- Recipe ↔ utensil links (many-to-many onto the shared utensil library)
-- ─────────────────────────────────────────────────────────────────────────────

CREATE TABLE "recipe_utensil_links"
(
    "recipe_id"  uuid NOT NULL,
    "utensil_id" uuid NOT NULL,
    PRIMARY KEY ("recipe_id", "utensil_id")
);

ALTER TABLE "recipe_utensil_links"
    ADD FOREIGN KEY ("recipe_id") REFERENCES "recipes" ("id") ON DELETE CASCADE;
ALTER TABLE "recipe_utensil_links"
    ADD FOREIGN KEY ("utensil_id") REFERENCES "utensils" ("id") ON DELETE CASCADE;

CREATE INDEX "idx_recipe_utensil_links_utensil" ON "recipe_utensil_links" ("utensil_id");

-- ─────────────────────────────────────────────────────────────────────────────
-- Recipe ↔ category / tag links (many-to-many onto per-user references)
-- ─────────────────────────────────────────────────────────────────────────────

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

CREATE TABLE "recipe_tag_links"
(
    "recipe_id"    uuid NOT NULL,
    "reference_id" uuid NOT NULL,
    PRIMARY KEY ("recipe_id", "reference_id")
);

ALTER TABLE "recipe_tag_links"
    ADD FOREIGN KEY ("recipe_id") REFERENCES "recipes" ("id") ON DELETE CASCADE;
ALTER TABLE "recipe_tag_links"
    ADD FOREIGN KEY ("reference_id") REFERENCES "recipe_references" ("id") ON DELETE CASCADE;

CREATE INDEX "idx_recipe_tag_links_reference" ON "recipe_tag_links" ("reference_id");

-- ─────────────────────────────────────────────────────────────────────────────
-- Recipe steps — ordered instructions with stable ids (so step images survive
-- edits). Managed together with the recipe: on update, provided steps carrying an
-- existing id are updated, new ones inserted, and omitted ones deleted.
-- ─────────────────────────────────────────────────────────────────────────────

CREATE TABLE "recipe_steps"
(
    "id"               uuid PRIMARY KEY NOT NULL DEFAULT (gen_random_uuid()),
    "recipe_id"        uuid             NOT NULL,
    "position"         integer          NOT NULL DEFAULT 0,
    "title"            varchar(200)     NOT NULL DEFAULT '',
    "instruction"      text             NOT NULL DEFAULT '',
    "duration_minutes" integer          NOT NULL DEFAULT 0
);

ALTER TABLE "recipe_steps"
    ADD FOREIGN KEY ("recipe_id") REFERENCES "recipes" ("id") ON DELETE CASCADE;

CREATE INDEX "idx_recipe_steps_recipe" ON "recipe_steps" ("recipe_id");

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

DROP TABLE IF EXISTS recipe_steps;
DROP TABLE IF EXISTS recipe_tag_links;
DROP TABLE IF EXISTS recipe_category_links;
DROP TABLE IF EXISTS recipe_utensil_links;
DROP TABLE IF EXISTS recipe_ingredients;
DROP TABLE IF EXISTS recipes;
DROP TABLE IF EXISTS recipe_references;
DROP TABLE IF EXISTS utensils;
DROP TABLE IF EXISTS ingredient_images;
DROP TABLE IF EXISTS ingredients;

-- +goose StatementEnd
