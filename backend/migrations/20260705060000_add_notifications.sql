-- +goose Up
-- +goose StatementBegin

-- ─────────────────────────────────────────────────────────────────────────────
-- In-app notifications (user-facing).
--
-- Deliberately separate from auth_events (which is a security/audit log): these are
-- user-facing, per-recipient, mark-as-read items. No emails are ever sent — delivery
-- is in-app only.
--
-- A notification targets a recipient (user_id), has a type and an optional actor (who
-- triggered it) and optional resource references (recipe / collection). Sharing emits
-- one; the model is generic so future events (copy, comment…) can reuse it. Resource
-- FKs cascade so a notification never dangles past its recipe/collection; the actor FK
-- is SET NULL so a deleted actor doesn't erase the recipient's history.
-- ─────────────────────────────────────────────────────────────────────────────

CREATE TABLE "notifications"
(
    "id"            uuid PRIMARY KEY NOT NULL DEFAULT (gen_random_uuid()),
    "user_id"       uuid             NOT NULL,
    "type"          varchar(32)      NOT NULL,
    "actor_id"      uuid,
    "recipe_id"     uuid,
    "collection_id" uuid,
    "permission"    varchar(16)      NOT NULL DEFAULT '',
    "read_at"       timestamptz,
    "created_at"    timestamptz      NOT NULL DEFAULT (NOW())
);

ALTER TABLE "notifications"
    ADD FOREIGN KEY ("user_id") REFERENCES "users" ("id") ON DELETE CASCADE;
ALTER TABLE "notifications"
    ADD FOREIGN KEY ("actor_id") REFERENCES "users" ("id") ON DELETE SET NULL;
ALTER TABLE "notifications"
    ADD FOREIGN KEY ("recipe_id") REFERENCES "recipes" ("id") ON DELETE CASCADE;
ALTER TABLE "notifications"
    ADD FOREIGN KEY ("collection_id") REFERENCES "recipe_collections" ("id") ON DELETE CASCADE;

-- Recipient inbox, newest first.
CREATE INDEX "idx_notifications_user_created"
    ON "notifications" ("user_id", "created_at" DESC);
-- Fast unread badge count.
CREATE INDEX "idx_notifications_unread"
    ON "notifications" ("user_id") WHERE "read_at" IS NULL;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS "notifications";
-- +goose StatementEnd
