# Flav UI

The Flav web app: Angular 21 (standalone, zoneless, signals), PrimeNG (Aura preset, amber theme), Tailwind CSS and
`@ngx-translate`.

## Run

Requires Node 24 or later, and the [backend](../backend/README.md) on `http://localhost:3000`.

```bash
npm ci
npm start       # http://localhost:4200, proxies /api to the backend (proxy.conf.json)
npm run build   # production build in dist/; there are no UI tests
```

`apiUrl` in `src/environments` is empty in development and in production: the app calls `/api` on its own origin.

## Layout

| Folder | Content |
|---|---|
| `src/app/core/api` | Client generated from `backend/docs/swagger.yaml`, never edited by hand (steps in [CLAUDE.md](../CLAUDE.md)) |
| `src/app/core` | Authentication, language, theme, command palette, and the facade services pages use over the client |
| `src/app/shared` | Components and helpers used by several pages |
| `src/app/pages` | One folder per screen: dashboard, recipes, collections, meal plans, shopping lists, wishes, family, profile, admin... |
| `src/assets/i18n` | Translations, English and French, including every backend error code |

## Authentication

The backend issues a 12-hour JWT, without refresh token. `TokenStorage` keeps it in `localStorage`, and the interceptor
in `src/app/core/auth` adds it to API requests. A 401 logs the user out and returns to `/login`.

## In production

The [`Dockerfile`](../Dockerfile) at the root puts the build in the backend image, and the backend serves it.
[`webapp.go`](../backend/internal/router/webapp.go) holds the app route fallback, the cache rules and the security headers.
A new external script, font or API needs a change to its Content-Security-Policy.
See [deploy/README.md](../deploy/README.md) to run it.
