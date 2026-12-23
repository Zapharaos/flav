# CLAUDE.md

Flav is a self-hosted recipe manager. It is a monolith: one backend process, no microservices.

| Folder | Content | Run commands from |
|---|---|---|
| `backend/` | Go API + MCP server, PostgreSQL migrations | `backend/` (`go ...`, `make ...`) |
| `ui/` | Angular 21 app, user guide in `ui/docs/user-guide` | `ui/` (`npm ...`) |
| `deploy/` | Self-hosting with the prebuilt GHCR images (`compose.yml`, `deploy.sh`) | `deploy/` |
| `.github/` | `ci.yml` (tests), `build.yml` (image builds of the PRs), `release.yml` (published images), Dependabot | n/a |

Read `backend/CLAUDE.md` before changing the backend; it holds the domain rules.

## Rules

- **English only** in code, comments, commit messages and docs. French exists only as a translation.
- **UI strings in English and French:** every one goes in both `ui/src/assets/i18n/en.json` and `fr.json`.
- **User guide:** English in `ui/docs/user-guide`, French in `ui/docs/user-guide/fr`, same file names. Update both
  when a feature changes.
- **Self-hosting changes** (new required secret, env var or service) also update `deploy/compose.yml`,
  `deploy/.env.example` and `deploy/README.md`.

## Commands

```bash
# backend/
docker compose -f docker-compose.dev.yml up -d postgres   # host port 5434
go run .                                                  # :3000
go build ./... && go vet ./... && gofmt -l . && go test ./...

# ui/
npm start         # :4200, proxies /api to :3000
npm run build     # the UI check
npm test          # server.mjs (production server: /api proxy, headers), after a build
npm run e2e       # Playwright (e2e/): main flows on the real backend, after a build
```

`npm run e2e` starts the backend and the built UI itself, on ports 3100 and 4100. Once, before the first run:
`npx playwright install chromium` in `ui/`, and
`docker compose -f docker-compose.dev.yml exec postgres createdb -U postgres flav_e2e` in `backend/`.

DB integration tests need `FLAV_TEST_DB_DSN`. Use a separate database, not `flav`,
and `-p 1` if it is empty (packages race to migrate it).

## Changing the API

Change both sides together:

1. Edit the handler/DTO, then run `swag init -ot yaml` in `backend/`.
2. Regenerate `ui/src/app/core/api` from `backend/docs/swagger.yaml` with
   openapi-generator (`make swagger-gen` in `backend/`, needs Docker). Never hand-edit that folder.
3. Run `npm run build`: a regen can rename methods used by
   `ui/src/app/core/auth/auth.service.ts`.

## UI conventions

- Standalone, zoneless, `OnPush` components with signals. Import through the
  `@core`, `@shared`, `@pages` and `@environments` aliases.
- Pages use facade services (e.g. `RecipeFacade`) over the generated client.
- Backend error codes map to the translation keys `errors.<code>`.
- New PrimeNG overlay control: read the "RECURRING GOTCHA" comment in
  `src/styles.scss` (panel sizing and translations).
- Fields the backend resolves by name (cuisine, tags, utensils, ingredients) use the
  shared `ComboboxComponent`, not a PrimeNG select.
