# Flav Backend

Go backend for **Flav**, a recipe manager: one process serving the HTTP API and the
MCP server, on top of PostgreSQL.

## What's included

- **Config** — Viper-based config (`config/config.yaml`, plus an optional
  `config.prod.yml` when `APP_ENV=prod`) with `FLAV_`-prefixed env overrides.
- **App bootstrap** — logger, Postgres init and health monitoring, an in-process
  (or optional Redis-backed) key-value store, GeoIP.
- **Auth** — email/password login issuing a JWT (HttpOnly cookie in a browser), per-session tracking &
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
  utensils, per-user cuisine/tag references, and images (cover / gallery /
  per-step). Full CRUD, PATCH, filtered/paginated listing and aggregate stats.
- **Shared libraries** — **ingredients** and **utensils** live in app-level shared
  catalogues: any user may add entries (deduplicated by name), only admins may
  rename or delete them. Ingredients can carry images.
- **Sharing** — recipes are private by default; sharing is **opt-in** and comes in
  three granularities, resolved as the strongest matching grant (read/edit): a
  single recipe, the owner's whole **notebook**, or a named **collection**. Recipes,
  collections, meal plans, shopping lists and wishes can also be granted to **family
  groups**. Whoever can read a recipe reads its `note`.
- **Collections** — user-owned named folders grouping a subset of recipes
  (many-to-many); CRUD, membership management, and collection-level sharing.
- **Meal plans & shopping lists** (`planning`) — a **meal plan** is a named list of
  recipe/free-text entries, ordered by date; a **shopping list** is a list of free-form items
  (name/quantity/unit/checked) that can also be generated from a recipe or a whole
  meal plan. Both are user-owned and shareable read/edit, so a recipient (e.g. a
  spouse) can tick items off.
- **Wishes** — a flat, family-shared pool of meal wishes (a recipe or free text), which
  can be turned into a meal-plan entry or shopping items.
- **PDF export** — recipes rendered by headless Chromium, with labels in English or
  French (`Accept-Language`).
- **Notifications** — in-app only (deliberately no email/SMTP): sharing a recipe,
  notebook, collection, meal plan or shopping list emits a best-effort notification
  to the recipient. List / unread-count / mark-read / delete.
- **MCP** — a Model Context Protocol server exposing recipes, collections, wishes, meal
  plans and shopping lists to LLM agents, authenticated with dedicated MCP tokens. See [docs/MCP.md](docs/MCP.md).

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
  recipes/              # recipe domain (recipes, references, libraries, sharing, collections)
  planning/             # meal plans & shopping lists (+ sharing)
  wishes/               # family-shared meal wishes
  family/               # family groups, members and invitations
  notifications/        # in-app notifications
  shopping/             # shopping-list items from recipes and meal plans
  suggestions/          # what to cook next, from the recipes and the meal plans
  imagesvc/             # recipe/ingredient/utensil image orchestration
  recipeexport/         # recipe to PDF
  storage/              # blob/file storage abstraction (local disk)
  handlers/             # http handlers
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
docker compose -f docker-compose.dev.yml up -d postgres   # host port 5434
go run .                                                  # http://localhost:3000
```

Requires Postgres (see `docker-compose.dev.yml`). Migrations and seeds run on
startup when enabled in config. To run it in production, see
[deploy/README.md](../deploy/README.md).

**Redis is optional.** The ephemeral key-value store (JWT revocation, SSO login
flow state, failed-login throttle) uses an in-process backend by default — no Redis
needed, lighter to run on a small host. Set `redis.enabled: true` to use Redis
instead; that's only required when running multiple backend instances behind a load
balancer (the in-process store isn't shared across replicas and is lost on restart).

## HTTP API

Every endpoint is described in [docs/swagger.yaml](docs/swagger.yaml), generated from the handler annotations
(`make swagger-init`). `make swagger-ui` serves it on http://localhost:80.
