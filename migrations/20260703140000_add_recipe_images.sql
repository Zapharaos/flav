-- +goose Up
-- +goose StatementBegin

-- ─────────────────────────────────────────────────────────────────────────────
-- Recipe images
--
-- File bytes live in the configured object/disk storage under `storage_key`; only
-- metadata is kept here. An image is either a recipe-level image (cover / gallery,
-- step_id NULL) or attached to a specific step (role = 'step', step_id set).
-- user_id is denormalized from the parent recipe so ownership checks and the
-- storage path can be derived without a join.
-- ─────────────────────────────────────────────────────────────────────────────

CREATE TABLE "recipe_images"
(
    "id"          uuid PRIMARY KEY NOT NULL DEFAULT (gen_random_uuid()),
    "recipe_id"   uuid             NOT NULL,
    "step_id"     uuid,
    "user_id"     uuid             NOT NULL,
    "role"        varchar(16)      NOT NULL DEFAULT 'gallery',
    "position"    integer          NOT NULL DEFAULT 0,
    "file_name"   varchar(255)     NOT NULL,
    "storage_key" varchar(255)     NOT NULL,
    "mime_type"   varchar(120)     NOT NULL DEFAULT '',
    "size_bytes"  bigint           NOT NULL DEFAULT 0,
    "created_at"  timestamptz      NOT NULL DEFAULT (NOW()),
    CONSTRAINT "recipe_images_role_check"
        CHECK ("role" IN ('cover', 'gallery', 'step'))
);

ALTER TABLE "recipe_images"
    ADD FOREIGN KEY ("recipe_id") REFERENCES "recipes" ("id") ON DELETE CASCADE;
ALTER TABLE "recipe_images"
    ADD FOREIGN KEY ("step_id") REFERENCES "recipe_steps" ("id") ON DELETE CASCADE;
ALTER TABLE "recipe_images"
    ADD FOREIGN KEY ("user_id") REFERENCES "users" ("id") ON DELETE CASCADE;

CREATE INDEX "idx_recipe_images_recipe" ON "recipe_images" ("recipe_id");
CREATE INDEX "idx_recipe_images_step" ON "recipe_images" ("step_id");

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

DROP TABLE IF EXISTS recipe_images;

-- +goose StatementEnd
