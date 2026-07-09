-- +goose Up
-- +goose StatementBegin

-- ─────────────────────────────────────────────────────────────────────────────
-- Wish lists (user-owned, family-shared).
--
-- A wish list is a lightweight, unplanned space to jot down meal wishes ("we
-- should make this curry again", "craving sushi"). Each item is EITHER a recipe
-- accessible to the owner (recipe_id, owned or shared) OR free text (label).
--
-- Unlike meal plans / shopping lists, wish lists are NOT shared with individuals:
-- sharing is family-only via the implicit family scope (family_private = opt-out),
-- mirroring recipes/meal_plans/shopping_lists. There is therefore no per-list share
-- table and no explicit share action (hence no notification).
--
--   * family_private (opt-out): when true, the list is hidden from the owner's
--     family group. Default false = visible to co-members with edit access.
--   * archived_at (nullable): NULL = active, non-NULL = archived (owner-only,
--     idempotent). The unique per-user name index is PARTIAL (WHERE archived_at
--     IS NULL) so an archived list frees its name.
--   * No manual position: items are ordered by created_at (like meal_plan_entries,
--     which dropped position).
-- ─────────────────────────────────────────────────────────────────────────────

CREATE TABLE "wish_lists"
(
    "id"             uuid PRIMARY KEY NOT NULL DEFAULT (gen_random_uuid()),
    "user_id"        uuid             NOT NULL,
    "name"           varchar(255)     NOT NULL,
    "description"    text             NOT NULL DEFAULT '',
    "family_private" boolean          NOT NULL DEFAULT false,
    "archived_at"    timestamptz,
    "updated_at"     timestamptz      NOT NULL,
    "created_at"     timestamptz      NOT NULL DEFAULT (NOW())
);

ALTER TABLE "wish_lists"
    ADD FOREIGN KEY ("user_id") REFERENCES "users" ("id") ON DELETE CASCADE;

-- One active wish-list name per user (case-insensitive); archiving frees the name.
CREATE UNIQUE INDEX "idx_wish_lists_user_name"
    ON "wish_lists" ("user_id", lower("name"))
    WHERE "archived_at" IS NULL;

-- Items. recipe_id NULL => free-text wish (label). SET NULL on recipe delete keeps
-- the wish (its label still describes it). No position column: ordered by created_at.
CREATE TABLE "wish_list_items"
(
    "id"           uuid PRIMARY KEY NOT NULL DEFAULT (gen_random_uuid()),
    "wish_list_id" uuid             NOT NULL,
    "recipe_id"    uuid,
    "label"        text             NOT NULL DEFAULT '',
    "note"         text             NOT NULL DEFAULT '',
    "updated_at"   timestamptz      NOT NULL,
    "created_at"   timestamptz      NOT NULL DEFAULT (NOW())
);

ALTER TABLE "wish_list_items"
    ADD FOREIGN KEY ("wish_list_id") REFERENCES "wish_lists" ("id") ON DELETE CASCADE;
ALTER TABLE "wish_list_items"
    ADD FOREIGN KEY ("recipe_id") REFERENCES "recipes" ("id") ON DELETE SET NULL;

CREATE INDEX "idx_wish_list_items_list_created"
    ON "wish_list_items" ("wish_list_id", "created_at");

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS "wish_list_items";
DROP TABLE IF EXISTS "wish_lists";
-- +goose StatementEnd
