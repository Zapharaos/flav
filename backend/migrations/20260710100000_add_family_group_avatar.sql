-- +goose Up
ALTER TABLE "family_groups"
    ADD COLUMN "avatar_key"  varchar(512),
    ADD COLUMN "avatar_mime" varchar(120);

-- +goose Down
ALTER TABLE "family_groups"
    DROP COLUMN IF EXISTS "avatar_key",
    DROP COLUMN IF EXISTS "avatar_mime";
