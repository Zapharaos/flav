-- +goose Up
-- Tells what the user did in the app from what an AI assistant did for them, and with which token.
ALTER TABLE "auth_events"
    ADD COLUMN "source"       varchar(10) NOT NULL DEFAULT 'app' CHECK ("source" IN ('app', 'mcp')),
    ADD COLUMN "mcp_token_id" uuid REFERENCES "mcp_tokens" ("id") ON DELETE SET NULL;

CREATE INDEX "idx_auth_events_mcp_token" ON "auth_events" ("mcp_token_id", "occurred_at");

-- The only events assistants left so far. Their token was not recorded.
UPDATE "auth_events" SET "source" = 'mcp' WHERE "metadata" ->> 'mcpTool' IS NOT NULL;

-- +goose Down
DROP INDEX "idx_auth_events_mcp_token";
ALTER TABLE "auth_events"
    DROP COLUMN "source",
    DROP COLUMN "mcp_token_id";
