# Flav

A recipe manager for you and your family: recipes, collections, meal plans,
shopping lists and meal wishes, with opt-in sharing and an MCP server for LLM agents.

| Folder | What | Stack |
|---|---|---|
| [`backend/`](backend/README.md) | HTTP API and MCP server | Go, chi, Postgres |
| [`ui/`](ui/README.md) | Web app | Angular 21, PrimeNG, Tailwind |

## Run locally

Requires Docker, the Go version in `backend/go.mod`, and Node 24 (what CI uses).

```bash
# 1. Database
cd backend
cp .env.example .env
docker compose -f docker-compose.dev.yml up -d postgres

# 2. API on http://localhost:3000 (runs migrations and seeds on startup)
go run .

# 3. Web app on http://localhost:4200, in another terminal
cd ui
npm ci
npm start
```

The UI dev server proxies `/api` to port 3000. The development login is set under
`auth.superuser` in `backend/config/config.yaml`.

## Test

```bash
cd backend && go vet ./... && go test ./...
cd ui && npm run build
```

Database tests are skipped unless `FLAV_TEST_DB_DSN` is set. Point it at a separate
database, since the tests write to it, and add `-p 1` when that database is empty.

## API contract

`backend/docs/swagger.yaml` is generated from the Go handlers, and `ui/src/app/core/api`
is generated from it. See [CLAUDE.md](CLAUDE.md) for the steps.

## License

[MIT](LICENSE)
