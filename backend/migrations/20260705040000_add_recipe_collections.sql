-- +goose Up
-- +goose StatementBegin

-- ─────────────────────────────────────────────────────────────────────────────
-- Named collections (folders) + collection sharing
--
-- Terminology cleanup: what used to be called a "collection share" actually grants
-- access to the owner's WHOLE recipe book, so it is renamed to a "notebook share".
-- The name "collection" is freed up for the new, narrower concept below.
--
-- A recipe_collection is a user-owned, named folder ("Desserts", "Weeknight") that
-- groups a SUBSET of that user's recipes (many-to-many via recipe_collection_items).
-- A collection can be shared with another user (recipe_collection_shares), granting
-- read/edit access to every recipe currently in it. The effective permission on a
-- recipe is still the strongest of any matching recipe-, collection- or notebook-
-- level grant. Sharing never transfers ownership.
-- ─────────────────────────────────────────────────────────────────────────────

-- 1. Rename the whole-book share table (formerly "recipe_collection_shares").
ALTER TABLE "recipe_collection_shares" RENAME TO "recipe_notebook_shares";
ALTER TABLE "recipe_notebook_shares"
    RENAME CONSTRAINT "recipe_collection_shares_permission_check"
    TO "recipe_notebook_shares_permission_check";
ALTER TABLE "recipe_notebook_shares"
    RENAME CONSTRAINT "recipe_collection_shares_not_self"
    TO "recipe_notebook_shares_not_self";
ALTER INDEX "idx_recipe_collection_shares_unique"
    RENAME TO "idx_recipe_notebook_shares_unique";
ALTER INDEX "idx_recipe_collection_shares_shared_with"
    RENAME TO "idx_recipe_notebook_shares_shared_with";

-- 2. Named collections.
CREATE TABLE "recipe_collections"
(
    "id"          uuid PRIMARY KEY NOT NULL DEFAULT (gen_random_uuid()),
    "user_id"     uuid             NOT NULL,
    "name"        varchar(255)     NOT NULL,
    "description" text             NOT NULL DEFAULT '',
    "updated_at"  timestamptz      NOT NULL,
    "created_at"  timestamptz      NOT NULL DEFAULT (NOW())
);

ALTER TABLE "recipe_collections"
    ADD FOREIGN KEY ("user_id") REFERENCES "users" ("id") ON DELETE CASCADE;

-- One collection name per user (case-insensitive).
CREATE UNIQUE INDEX "idx_recipe_collections_user_name"
    ON "recipe_collections" ("user_id", lower("name"));

-- 3. Recipe ↔ collection membership (many-to-many).
CREATE TABLE "recipe_collection_items"
(
    "collection_id" uuid        NOT NULL,
    "recipe_id"     uuid        NOT NULL,
    "created_at"    timestamptz NOT NULL DEFAULT (NOW()),
    PRIMARY KEY ("collection_id", "recipe_id")
);

ALTER TABLE "recipe_collection_items"
    ADD FOREIGN KEY ("collection_id") REFERENCES "recipe_collections" ("id") ON DELETE CASCADE;
ALTER TABLE "recipe_collection_items"
    ADD FOREIGN KEY ("recipe_id") REFERENCES "recipes" ("id") ON DELETE CASCADE;

CREATE INDEX "idx_recipe_collection_items_recipe" ON "recipe_collection_items" ("recipe_id");

-- 4. Collection sharing (user → user), reusing the freed name.
CREATE TABLE "recipe_collection_shares"
(
    "id"             uuid PRIMARY KEY NOT NULL DEFAULT (gen_random_uuid()),
    "collection_id"  uuid             NOT NULL,
    "owner_id"       uuid             NOT NULL,
    "shared_with_id" uuid             NOT NULL,
    "permission"     varchar(16)      NOT NULL DEFAULT 'read',
    "updated_at"     timestamptz      NOT NULL,
    "created_at"     timestamptz      NOT NULL DEFAULT (NOW()),
    CONSTRAINT "recipe_collection_shares_permission_check"
        CHECK ("permission" IN ('read', 'edit')),
    CONSTRAINT "recipe_collection_shares_not_self"
        CHECK ("owner_id" <> "shared_with_id")
);

ALTER TABLE "recipe_collection_shares"
    ADD FOREIGN KEY ("collection_id") REFERENCES "recipe_collections" ("id") ON DELETE CASCADE;
ALTER TABLE "recipe_collection_shares"
    ADD FOREIGN KEY ("owner_id") REFERENCES "users" ("id") ON DELETE CASCADE;
ALTER TABLE "recipe_collection_shares"
    ADD FOREIGN KEY ("shared_with_id") REFERENCES "users" ("id") ON DELETE CASCADE;

CREATE UNIQUE INDEX "idx_recipe_collection_shares_unique"
    ON "recipe_collection_shares" ("collection_id", "shared_with_id");
CREATE INDEX "idx_recipe_collection_shares_shared_with"
    ON "recipe_collection_shares" ("shared_with_id");

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS "recipe_collection_shares";
DROP TABLE IF EXISTS "recipe_collection_items";
DROP TABLE IF EXISTS "recipe_collections";

ALTER INDEX "idx_recipe_notebook_shares_shared_with"
    RENAME TO "idx_recipe_collection_shares_shared_with";
ALTER INDEX "idx_recipe_notebook_shares_unique"
    RENAME TO "idx_recipe_collection_shares_unique";
ALTER TABLE "recipe_notebook_shares"
    RENAME CONSTRAINT "recipe_notebook_shares_not_self"
    TO "recipe_collection_shares_not_self";
ALTER TABLE "recipe_notebook_shares"
    RENAME CONSTRAINT "recipe_notebook_shares_permission_check"
    TO "recipe_collection_shares_permission_check";
ALTER TABLE "recipe_notebook_shares" RENAME TO "recipe_collection_shares";
-- +goose StatementEnd
