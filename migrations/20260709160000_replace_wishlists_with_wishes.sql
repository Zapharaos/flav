-- +goose Up
-- +goose StatementBegin

-- ─────────────────────────────────────────────────────────────────────────────
-- Wishes (family-shared pool of meal wishes).
--
-- Replaces the earlier named "wish lists" container model with a single flat pool:
-- there is no list entity, just individual wishes owned by their author. The unified
-- read (ListWishes) mixes the viewer's own wishes with their family's (non-private),
-- filterable by source and completion.
--
-- Each wish is EITHER a recipe accessible to its author (recipe_id) OR free text
-- (label), with an optional note. It is family-visible by default; the author can mark
-- it `private` (visible to them only), mirroring recipes.family_private but per-wish.
-- Anyone who can SEE a wish can mutate it (mark fulfilled / delete) — the shared
-- "tick it off" pattern so an idea does not linger when the cook is not the author.
--   fulfilled_at (nullable): NULL = active, non-NULL = done (and when).
--   fulfilled_by_id: who ticked it off (for a "cooked by X" hint), nullable.
-- ─────────────────────────────────────────────────────────────────────────────

-- Drop the previous (unshipped) container model if present.
DROP TABLE IF EXISTS "wish_list_items";
DROP TABLE IF EXISTS "wish_lists";

CREATE TABLE "wishes"
(
    "id"              uuid PRIMARY KEY NOT NULL DEFAULT (gen_random_uuid()),
    "user_id"         uuid             NOT NULL,
    "recipe_id"       uuid,
    "label"           text             NOT NULL DEFAULT '',
    "note"            text             NOT NULL DEFAULT '',
    "private"         boolean          NOT NULL DEFAULT false,
    "fulfilled_at"    timestamptz,
    "fulfilled_by_id" uuid,
    "updated_at"      timestamptz      NOT NULL,
    "created_at"      timestamptz      NOT NULL DEFAULT (NOW())
);

ALTER TABLE "wishes"
    ADD FOREIGN KEY ("user_id") REFERENCES "users" ("id") ON DELETE CASCADE;
ALTER TABLE "wishes"
    ADD FOREIGN KEY ("recipe_id") REFERENCES "recipes" ("id") ON DELETE SET NULL;
ALTER TABLE "wishes"
    ADD FOREIGN KEY ("fulfilled_by_id") REFERENCES "users" ("id") ON DELETE SET NULL;

CREATE INDEX "idx_wishes_user_created" ON "wishes" ("user_id", "created_at");

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS "wishes";
-- +goose StatementEnd
