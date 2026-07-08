-- +goose Up
-- +goose StatementBegin

CREATE TABLE "family_groups" (
    "id"         uuid        NOT NULL,
    "name"       text        NOT NULL,
    "updated_at" timestamptz NOT NULL,
    "created_at" timestamptz NOT NULL,
    PRIMARY KEY ("id")
);

CREATE TABLE "family_members" (
    "id"               uuid        NOT NULL,
    "family_group_id"  uuid        NOT NULL,
    "user_id"          uuid        NOT NULL,
    "role"             text        NOT NULL DEFAULT 'member',
    "invited_by_id"    uuid,
    "joined_at"        timestamptz NOT NULL DEFAULT (NOW()),
    "created_at"       timestamptz NOT NULL DEFAULT (NOW()),
    PRIMARY KEY ("id"),
    CONSTRAINT "chk_family_members_role" CHECK (role IN ('admin', 'member'))
);

ALTER TABLE "family_members"
    ADD FOREIGN KEY ("family_group_id") REFERENCES "family_groups" ("id") ON DELETE CASCADE;
ALTER TABLE "family_members"
    ADD FOREIGN KEY ("user_id") REFERENCES "users" ("id") ON DELETE CASCADE;
ALTER TABLE "family_members"
    ADD FOREIGN KEY ("invited_by_id") REFERENCES "users" ("id") ON DELETE SET NULL;

CREATE UNIQUE INDEX "uq_family_members_user" ON "family_members" ("user_id");
CREATE INDEX "idx_family_members_group" ON "family_members" ("family_group_id");

CREATE TABLE "family_invitations" (
    "id"               uuid        NOT NULL,
    "family_group_id"  uuid        NOT NULL,
    "invited_by_id"    uuid,
    "invited_user_id"  uuid        NOT NULL,
    "accepted_at"      timestamptz,
    "declined_at"      timestamptz,
    "expires_at"       timestamptz NOT NULL,
    "created_at"       timestamptz NOT NULL DEFAULT (NOW()),
    PRIMARY KEY ("id"),
    CONSTRAINT "uq_family_invitations_group_user" UNIQUE ("family_group_id", "invited_user_id")
);

ALTER TABLE "family_invitations"
    ADD FOREIGN KEY ("family_group_id") REFERENCES "family_groups" ("id") ON DELETE CASCADE;
ALTER TABLE "family_invitations"
    ADD FOREIGN KEY ("invited_by_id") REFERENCES "users" ("id") ON DELETE SET NULL;
ALTER TABLE "family_invitations"
    ADD FOREIGN KEY ("invited_user_id") REFERENCES "users" ("id") ON DELETE CASCADE;

CREATE INDEX "idx_family_invitations_group" ON "family_invitations" ("family_group_id");

ALTER TABLE "recipes"        ADD COLUMN "family_private" boolean NOT NULL DEFAULT false;
ALTER TABLE "meal_plans"     ADD COLUMN "family_private" boolean NOT NULL DEFAULT false;
ALTER TABLE "shopping_lists" ADD COLUMN "family_private" boolean NOT NULL DEFAULT false;

ALTER TABLE "notifications"
    ADD COLUMN "family_group_id"      uuid REFERENCES "family_groups"     ("id") ON DELETE SET NULL;
ALTER TABLE "notifications"
    ADD COLUMN "family_invitation_id" uuid REFERENCES "family_invitations" ("id") ON DELETE SET NULL;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

ALTER TABLE "notifications" DROP COLUMN IF EXISTS "family_invitation_id";
ALTER TABLE "notifications" DROP COLUMN IF EXISTS "family_group_id";
ALTER TABLE "shopping_lists" DROP COLUMN IF EXISTS "family_private";
ALTER TABLE "meal_plans"     DROP COLUMN IF EXISTS "family_private";
ALTER TABLE "recipes"        DROP COLUMN IF EXISTS "family_private";
DROP TABLE IF EXISTS "family_invitations";
DROP TABLE IF EXISTS "family_members";
DROP TABLE IF EXISTS "family_groups";

-- +goose StatementEnd
