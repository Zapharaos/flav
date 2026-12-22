-- Make the (family_group_id, invited_user_id) invitation uniqueness PARTIAL.
--
-- The original constraint was total, so a single historical row — accepted, declined,
-- or expired — permanently blocked re-inviting that user to that group. Worse, such a
-- row is filtered out of ListPendingInvitations, so an admin could neither see it nor
-- cancel it (CancelInvitation needs its id): the user became un-invitable forever.
-- Re-inviting someone who accepted and later left the group is a legitimate action.
--
-- The new index only constrains invitations that are still pending (neither accepted
-- nor declined), so ErrInvitationAlreadyPending now means what it says. Expiry cannot
-- live in the predicate (NOW() is not immutable), so CreateInvitation purges expired
-- pending rows before inserting.

-- +goose Up
ALTER TABLE "family_invitations" DROP CONSTRAINT "uq_family_invitations_group_user";

CREATE UNIQUE INDEX "uq_family_invitations_pending"
    ON "family_invitations" ("family_group_id", "invited_user_id")
    WHERE "accepted_at" IS NULL AND "declined_at" IS NULL;

-- +goose Down
DROP INDEX IF EXISTS "uq_family_invitations_pending";

-- Restoring the total constraint requires collapsing any duplicate history first:
-- keep only the most recent invitation per (group, user).
DELETE FROM "family_invitations" a
USING "family_invitations" b
WHERE a."family_group_id" = b."family_group_id"
  AND a."invited_user_id" = b."invited_user_id"
  AND a."created_at" < b."created_at";

ALTER TABLE "family_invitations"
    ADD CONSTRAINT "uq_family_invitations_group_user"
    UNIQUE ("family_group_id", "invited_user_id");
