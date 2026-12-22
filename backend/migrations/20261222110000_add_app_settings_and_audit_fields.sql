-- +goose Up
-- +goose StatementBegin

-- Settings changed by the administrators at runtime (secrets inside a value are encrypted).
CREATE TABLE "app_settings"
(
    "key"        varchar(64) PRIMARY KEY NOT NULL,
    "value"      jsonb                   NOT NULL,
    "updated_at" timestamptz             NOT NULL DEFAULT (NOW())
);

-- auth_events becomes the whole audit trail: logins, account changes, administration.
ALTER TABLE "auth_events"
    ADD COLUMN "status"        varchar(10) NOT NULL DEFAULT 'success' CHECK ("status" IN ('success', 'failure')),
    ADD COLUMN "resource_type" varchar(40),
    ADD COLUMN "resource_id"   varchar(64),
    ADD COLUMN "metadata"      jsonb;

UPDATE "auth_events" SET "status" = 'failure' WHERE "event_type" = 'login_failure';

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE "auth_events"
    DROP COLUMN "status",
    DROP COLUMN "resource_type",
    DROP COLUMN "resource_id",
    DROP COLUMN "metadata";
DROP TABLE IF EXISTS app_settings;
-- +goose StatementEnd
