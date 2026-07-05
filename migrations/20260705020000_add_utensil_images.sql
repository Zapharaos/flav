-- +goose Up
-- +goose StatementBegin
-- Images attached to a shared utensil (mirror of ingredient_images). Managed by
-- admins and readable by all; a null user_id marks a server-fetched image.
CREATE TABLE "utensil_images"
(
    "id"          uuid PRIMARY KEY NOT NULL DEFAULT (gen_random_uuid()),
    "utensil_id"  uuid             NOT NULL,
    "user_id"     uuid,
    "position"    integer          NOT NULL DEFAULT 0,
    "file_name"   varchar(255)     NOT NULL,
    "storage_key" varchar(255)     NOT NULL,
    "mime_type"   varchar(120)     NOT NULL DEFAULT '',
    "size_bytes"  bigint           NOT NULL DEFAULT 0,
    "created_at"  timestamptz      NOT NULL DEFAULT (NOW())
);

ALTER TABLE "utensil_images"
    ADD FOREIGN KEY ("utensil_id") REFERENCES "utensils" ("id") ON DELETE CASCADE;
ALTER TABLE "utensil_images"
    ADD FOREIGN KEY ("user_id") REFERENCES "users" ("id") ON DELETE SET NULL;

CREATE INDEX "idx_utensil_images_utensil" ON "utensil_images" ("utensil_id");
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS "utensil_images";
-- +goose StatementEnd
