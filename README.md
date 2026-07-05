# Flav Backend

Go backend for **Flav**, a recipe manager. It reuses a common **auth + config**
skeleton and adds a full recipe domain on top.

## What's included

- **Config** — Viper-based config (`config/config.yaml`, `config.prod.yml`) with
  `FLAV_`-prefixed env overrides.
- **App bootstrap** — logger, Postgres init and health monitoring, an in-process
  (or optional Redis-backed) key-value store, GeoIP.
- **Auth** — email/password login issuing a JWT, per-session tracking &
  revocation, bulk token invalidation, per-IP rate limiting, soft-lock on
  repeated failures, and a login audit trail (`auth/events`).
- **SSO (OIDC)** — backend-driven Authorization Code + PKCE login against any
  OpenID Connect issuer (Authelia, Authentik, Keycloak…), with account linking
  by email and JIT provisioning. See `auth/sso` and `auth.sso` in config.
- **RBAC** — users, roles and permissions with an admin management API.
- **User account** — self profile read/update/delete, password change,
  session listing/revocation, direct registration.
- **Recipes** — per-user recipes with description, servings, prep/cook/rest times
  (+ derived total), difficulty & price-level indicators, nutri-score, green-score,
  per-serving nutritional values, an ordered ingredient list, ordered steps,
  utensils, per-user cuisine/category/tag references, and images (cover / gallery /
  per-step). Full CRUD, PATCH, filtered/paginated listing and aggregate stats.
- **Shared libraries** — **ingredients** and **utensils** live in app-level shared
  catalogues: any user may add entries (deduplicated by name), only admins may
  rename or delete them. Ingredients can carry images.
- **MCP** — a Model Context Protocol server exposing the recipes domain to LLM
  agents, authenticated with dedicated MCP tokens. See [docs/MCP.md](docs/MCP.md).

## Layout

```
main.go                 # entrypoint
config/                 # yaml config
migrations/             # base schema + recipes schema + seeds
internal/
  app/                  # bootstrap, config, db wiring
  auth/                 # auth, users, roles, permissions, events
  database/             # postgres, redis, geoip
  kvstore/              # ephemeral key-value store (in-memory or redis)
  recipes/              # recipe domain + postgres repository
  imagesvc/             # recipe/ingredient/utensil image orchestration + web autofetch
  imagesearch/          # web image lookup providers (Wikimedia) for library autofetch
  storage/              # blob/file storage abstraction (local disk)
  handlers/             # http handlers (auth, users, recipes, references, libraries, images)
  mcp/                  # Model Context Protocol server
  router/               # chi routing (public / admin / user)
  ctxkeys/ utils/       # shared helpers
```

## Conventions

**Recipe vocabularies (course & diet) have a single source of truth.** The ordered
Go slices `recipes.Courses` and `recipes.Diets` (in `internal/recipes/recipe.go`)
drive validation, the MCP `recipe_vocabulary` tool, and the Swagger `enums`. The
database `CHECK` constraints (`recipes_course_check`, `recipe_diet_links_diet_check`)
are the one place kept in sync **manually** — an integration test
(`TestCourseDietVocabularyMatchesDB`) fails if they drift.

To add a course or diet value: add the constant + slice entry in `recipe.go`, then a
migration that recreates the `CHECK` with the new value. Everything else (MCP,
Swagger, filters) follows automatically. See `CLAUDE.md` for the checklist.

## Run

```bash
go build ./...
make run        # or: go run .
```

Requires Postgres (see `docker-compose.dev.yml`). Migrations and seeds run on
startup when enabled in config.

**Redis is optional.** The ephemeral key-value store (JWT revocation, SSO login
flow state, failed-login throttle) uses an in-process backend by default — no Redis
needed, lighter to run on a small host. Set `redis.enabled: true` to use Redis
instead; that's only required when running multiple backend instances behind a load
balancer (the in-process store isn't shared across replicas and is lost on restart).

## HTTP surface

```
GET    /api/v1/health
POST   /api/v1/auth/token                    # login → JWT
POST   /api/v1/auth/register                 # if auth.registration.enabled

# SSO / OIDC (if auth.sso.enabled)
GET    /api/v1/auth/sso/{provider}/login     # → redirect to the IdP
GET    /api/v1/auth/sso/{provider}/callback  # IdP redirect → front (?code=ticket)
POST   /api/v1/auth/sso/exchange             # {code} → {token}

# authenticated (Bearer)
GET    /api/v1/user/me
PUT    /api/v1/user/me
DELETE /api/v1/user/me
POST   /api/v1/user/me/logout
PUT    /api/v1/user/me/password
GET    /api/v1/user/me/sessions
DELETE /api/v1/user/me/sessions/{jti}

# recipes (Bearer, scoped to the current user)
GET    /api/v1/user/recipes                   # filtered / paginated list
POST   /api/v1/user/recipes
GET    /api/v1/user/recipes/stats
GET    /api/v1/user/recipes/{id}
PATCH  /api/v1/user/recipes/{id}
DELETE /api/v1/user/recipes/{id}
GET    /api/v1/user/recipes/{id}/images
POST   /api/v1/user/recipes/{id}/images        # multipart: file, role, stepId?
GET    /api/v1/user/recipes/{id}/images/{imageId}   # download
DELETE /api/v1/user/recipes/{id}/images/{imageId}
GET    /api/v1/user/references/{kind}         # cuisine|category|tag
POST   /api/v1/user/references/{kind}
PUT    /api/v1/user/references/{kind}/{id}
DELETE /api/v1/user/references/{kind}/{id}

# shared libraries (Bearer) — list & add for everyone
GET    /api/v1/user/ingredients               # search shared library
POST   /api/v1/user/ingredients               # add (deduplicated by name)
GET    /api/v1/user/ingredients/{id}/images
GET    /api/v1/user/ingredients/{id}/images/{imageId}   # download
GET    /api/v1/user/utensils
POST   /api/v1/user/utensils

# MCP tokens (Bearer) + MCP endpoint (MCP token)
GET    /api/v1/user/mcp/tokens
POST   /api/v1/user/mcp/tokens                # returns the plaintext token once
DELETE /api/v1/user/mcp/tokens/{id}
POST   /api/v1/mcp                            # Model Context Protocol — see docs/MCP.md

# admin (Bearer + permissions)
/api/v1/admin/users/...
/api/v1/admin/security/role/...
/api/v1/admin/security/permission/...
PUT    /api/v1/admin/ingredients/{id}                       # admin.ingredients.update
DELETE /api/v1/admin/ingredients/{id}                       # admin.ingredients.delete
POST   /api/v1/admin/ingredients/{id}/images               # admin.ingredients.update
DELETE /api/v1/admin/ingredients/{id}/images/{imageId}     # admin.ingredients.update
PUT    /api/v1/admin/utensils/{id}                          # admin.utensils.update
DELETE /api/v1/admin/utensils/{id}                          # admin.utensils.delete
```
