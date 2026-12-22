-- +goose Up
-- +goose StatementBegin

-- ─────────────────────────────────────────────────────────────────────────────
-- Per-share privacy for the recipe `note` field ("notes perso").
--
-- `note` is the only sensitive field of a recipe. It is now PRIVATE by default:
-- a share never exposes it unless the owner explicitly opts in per grant via
-- include_note. This applies to all three grant kinds (recipe / notebook / named
-- collection). When a recipe is copied by a recipient, the note is carried over only
-- if it was visible to them.
-- ─────────────────────────────────────────────────────────────────────────────

ALTER TABLE "recipe_shares"
    ADD COLUMN "include_note" boolean NOT NULL DEFAULT false;
ALTER TABLE "recipe_notebook_shares"
    ADD COLUMN "include_note" boolean NOT NULL DEFAULT false;
ALTER TABLE "recipe_collection_shares"
    ADD COLUMN "include_note" boolean NOT NULL DEFAULT false;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE "recipe_collection_shares" DROP COLUMN "include_note";
ALTER TABLE "recipe_notebook_shares" DROP COLUMN "include_note";
ALTER TABLE "recipe_shares" DROP COLUMN "include_note";
-- +goose StatementEnd
