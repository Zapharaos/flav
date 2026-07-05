-- +goose Up
-- +goose StatementBegin

-- ─────────────────────────────────────────────────────────────────────────────
-- Recipe sharing (user → user)
--
-- Two independent grant mechanisms, both targeting a specific registered user and
-- carrying a permission level:
--   * recipe_shares            — a single recipe shared with a user.
--   * recipe_collection_shares — the owner's whole collection shared with a user
--                                (grants access to every current AND future recipe
--                                 of that owner).
--
-- permission is 'read' (view + copy into own collection) or 'edit' (collaborative
-- edit of the original). The effective permission on a recipe is the strongest of
-- any matching recipe-level and collection-level grant. Recipes always remain owned
-- by their author; sharing never transfers ownership.
-- ─────────────────────────────────────────────────────────────────────────────

CREATE TABLE "recipe_shares"
(
    "id"             uuid PRIMARY KEY NOT NULL DEFAULT (gen_random_uuid()),
    "recipe_id"      uuid             NOT NULL,
    "owner_id"       uuid             NOT NULL,
    "shared_with_id" uuid             NOT NULL,
    "permission"     varchar(16)      NOT NULL DEFAULT 'read',
    "updated_at"     timestamptz      NOT NULL,
    "created_at"     timestamptz      NOT NULL DEFAULT (NOW()),
    CONSTRAINT "recipe_shares_permission_check"
        CHECK ("permission" IN ('read', 'edit')),
    CONSTRAINT "recipe_shares_not_self"
        CHECK ("owner_id" <> "shared_with_id")
);

ALTER TABLE "recipe_shares"
    ADD FOREIGN KEY ("recipe_id") REFERENCES "recipes" ("id") ON DELETE CASCADE;
ALTER TABLE "recipe_shares"
    ADD FOREIGN KEY ("owner_id") REFERENCES "users" ("id") ON DELETE CASCADE;
ALTER TABLE "recipe_shares"
    ADD FOREIGN KEY ("shared_with_id") REFERENCES "users" ("id") ON DELETE CASCADE;

CREATE UNIQUE INDEX "idx_recipe_shares_unique"
    ON "recipe_shares" ("recipe_id", "shared_with_id");
CREATE INDEX "idx_recipe_shares_shared_with" ON "recipe_shares" ("shared_with_id");
CREATE INDEX "idx_recipe_shares_owner" ON "recipe_shares" ("owner_id");

CREATE TABLE "recipe_collection_shares"
(
    "id"             uuid PRIMARY KEY NOT NULL DEFAULT (gen_random_uuid()),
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
    ADD FOREIGN KEY ("owner_id") REFERENCES "users" ("id") ON DELETE CASCADE;
ALTER TABLE "recipe_collection_shares"
    ADD FOREIGN KEY ("shared_with_id") REFERENCES "users" ("id") ON DELETE CASCADE;

CREATE UNIQUE INDEX "idx_recipe_collection_shares_unique"
    ON "recipe_collection_shares" ("owner_id", "shared_with_id");
CREATE INDEX "idx_recipe_collection_shares_shared_with"
    ON "recipe_collection_shares" ("shared_with_id");

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS "recipe_collection_shares";
DROP TABLE IF EXISTS "recipe_shares";
-- +goose StatementEnd
