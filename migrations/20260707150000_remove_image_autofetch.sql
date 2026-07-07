-- +goose Up
-- +goose StatementBegin
-- Remove the Wikimedia image-autofetch feature entirely: the per-entry fetch status
-- summary and the fetch trace log. Library images are now purely manual (uploaded on
-- create or from the detail page); the single-image model (migration 20260707140000)
-- stays.
ALTER TABLE "ingredients" DROP CONSTRAINT IF EXISTS "ingredients_image_fetch_status_check";
ALTER TABLE "ingredients"
    DROP COLUMN IF EXISTS "image_fetch_status",
    DROP COLUMN IF EXISTS "image_fetch_attempted_at";
ALTER TABLE "utensils" DROP CONSTRAINT IF EXISTS "utensils_image_fetch_status_check";
ALTER TABLE "utensils"
    DROP COLUMN IF EXISTS "image_fetch_status",
    DROP COLUMN IF EXISTS "image_fetch_attempted_at";

DROP TABLE IF EXISTS "library_image_fetch_events";

-- The trace-log read permission no longer has an endpoint.
DELETE FROM "permissions" WHERE "value" = 'admin.library.images.read';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE "ingredients"
    ADD COLUMN "image_fetch_status"       varchar(20) NOT NULL DEFAULT 'idle',
    ADD COLUMN "image_fetch_attempted_at" timestamptz;
ALTER TABLE "ingredients"
    ADD CONSTRAINT "ingredients_image_fetch_status_check"
        CHECK ("image_fetch_status" IN
               ('idle', 'pending', 'running', 'succeeded', 'no_match', 'failed', 'unavailable'));
ALTER TABLE "utensils"
    ADD COLUMN "image_fetch_status"       varchar(20) NOT NULL DEFAULT 'idle',
    ADD COLUMN "image_fetch_attempted_at" timestamptz;
ALTER TABLE "utensils"
    ADD CONSTRAINT "utensils_image_fetch_status_check"
        CHECK ("image_fetch_status" IN
               ('idle', 'pending', 'running', 'succeeded', 'no_match', 'failed', 'unavailable'));

CREATE TABLE "library_image_fetch_events"
(
    "id"               uuid PRIMARY KEY NOT NULL DEFAULT (gen_random_uuid()),
    "entry_kind"       varchar(20)      NOT NULL,
    "entry_id"         uuid,
    "entry_name"       varchar(255)     NOT NULL DEFAULT '',
    "status"           varchar(20)      NOT NULL,
    "error"            text             NOT NULL DEFAULT '',
    "source_page_url"  varchar(1024)    NOT NULL DEFAULT '',
    "source_image_url" varchar(1024)    NOT NULL DEFAULT '',
    "image_id"         uuid,
    "duration_ms"      bigint           NOT NULL DEFAULT 0,
    "trigger"          varchar(20)      NOT NULL,
    "triggered_by"     uuid,
    "created_at"       timestamptz      NOT NULL DEFAULT (NOW())
);
ALTER TABLE "library_image_fetch_events"
    ADD FOREIGN KEY ("triggered_by") REFERENCES "users" ("id") ON DELETE SET NULL;
CREATE INDEX "idx_lif_events_created" ON "library_image_fetch_events" ("created_at" DESC);
CREATE INDEX "idx_lif_events_entry"
    ON "library_image_fetch_events" ("entry_kind", "entry_id", "created_at" DESC);
-- +goose StatementEnd
