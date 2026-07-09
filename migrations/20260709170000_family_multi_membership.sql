-- +goose Up
-- +goose StatementBegin

-- Allow a user to belong to several family groups. The previous 1:1 constraint
-- (uq_family_members_user) is replaced by a per-group uniqueness, so a user may
-- join many groups but never appear twice in the same group.
DROP INDEX IF EXISTS "uq_family_members_user";
CREATE UNIQUE INDEX "uq_family_members_group_user"
    ON "family_members" ("family_group_id", "user_id");

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

DROP INDEX IF EXISTS "uq_family_members_group_user";
CREATE UNIQUE INDEX "uq_family_members_user" ON "family_members" ("user_id");

-- +goose StatementEnd
