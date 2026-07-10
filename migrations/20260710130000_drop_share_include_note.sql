-- Drop the per-grant `include_note` opt-in.
--
-- Rationale: the recipe note was private by default and each user-to-user grant carried
-- an `include_note` flag to expose it. Family grants never had the flag — they always
-- expose the owner's note. That asymmetry was the whole complexity: three columns, a
-- `noteVisible` value threaded through recipeAccess / collectionAccess / GetSharedRecipe /
-- GetSharedCollection / ListSharedWithMe / CopyRecipe, and an extra boolean on every share
-- endpoint, all to gate one string field.
--
-- New rule, uniform: **whoever can read the recipe reads its note.** Access is the only
-- gate. A note you do not want shared belongs in a recipe you do not share.
--
-- Consequence: grants created with include_note = false (the default) now expose the note
-- to their recipient. This is a deliberate, one-way widening of visibility — the Down
-- migration restores the columns but cannot restore who had opted in, so it defaults
-- everyone back to false (the old default).

-- +goose Up
ALTER TABLE "recipe_shares" DROP COLUMN "include_note";
ALTER TABLE "recipe_notebook_shares" DROP COLUMN "include_note";
ALTER TABLE "recipe_collection_shares" DROP COLUMN "include_note";

-- +goose Down
ALTER TABLE "recipe_shares" ADD COLUMN "include_note" boolean NOT NULL DEFAULT false;
ALTER TABLE "recipe_notebook_shares" ADD COLUMN "include_note" boolean NOT NULL DEFAULT false;
ALTER TABLE "recipe_collection_shares" ADD COLUMN "include_note" boolean NOT NULL DEFAULT false;
