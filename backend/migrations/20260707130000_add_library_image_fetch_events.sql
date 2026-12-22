-- +goose Up
-- +goose StatementBegin
-- Append-only trace of every Wikimedia image-autofetch attempt for a shared library
-- entry (ingredient/utensil): outcome, error text, matched source, timing and what
-- triggered it. This is the observability log behind the admin screen — it lets you
-- answer "what happened when we fetched this?" (status, error, history). Separate
-- from the entry's current image_fetch_status summary. entry_id is polymorphic
-- (ingredient OR utensil) so it is intentionally NOT a foreign key; entry_name is a
-- snapshot so the log survives renames/deletes.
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

-- triggered_by references the admin who fired a manual refetch (null for the worker).
ALTER TABLE "library_image_fetch_events"
    ADD FOREIGN KEY ("triggered_by") REFERENCES "users" ("id") ON DELETE SET NULL;

CREATE INDEX "idx_lif_events_created" ON "library_image_fetch_events" ("created_at" DESC);
CREATE INDEX "idx_lif_events_entry"
    ON "library_image_fetch_events" ("entry_kind", "entry_id", "created_at" DESC);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS "library_image_fetch_events";
-- +goose StatementEnd
