# CLAUDE.md

Flav monorepo: `backend/` (Go API + MCP server) and `ui/` (Angular 21 app).
There is no root build tool: run commands from the relevant folder.
Read `backend/CLAUDE.md` before changing the backend; it holds the domain rules.

## Commands

```bash
# backend/
docker compose -f docker-compose.dev.yml up -d postgres   # host port 5434
go run .                                                  # :3000
go build ./... && go vet ./... && gofmt -l . && go test ./...

# ui/
npm start         # :4200, proxies /api to :3000
npm run build     # the only UI check; there are no UI tests
```

DB integration tests need `FLAV_TEST_DB_DSN`. Use a separate database, not `flav`,
and `-p 1` if it is empty (packages race to migrate it).

## Changing the API

Change both sides together:

1. Edit the handler/DTO, then run `swag init -ot yaml` in `backend/`.
2. Regenerate `ui/src/app/core/api` from `backend/docs/swagger.yaml` with
   openapi-generator (`typescript-angular`, Java 11+). Never hand-edit that folder.
3. Run `npm run build`: a regen can rename methods used by
   `ui/src/app/core/auth/auth.service.ts`.

## UI conventions

- Standalone, zoneless, `OnPush` components with signals. Import through the
  `@core`, `@shared`, `@pages` and `@environments` aliases.
- Pages use facade services (e.g. `RecipeFacade`) over the generated client.
- Every user-facing string goes in both `src/assets/i18n/en.json` and `fr.json`.
  Backend error codes map to `errors.<code>`.
- New PrimeNG overlay control: read the "RECURRING GOTCHA" comment in
  `src/styles.scss` (panel sizing and translations).
- Fields the backend resolves by name (cuisine, tags, utensils, ingredients) use the
  shared `ComboboxComponent`, not a PrimeNG select.
