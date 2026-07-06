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
- **Sharing** — recipes are private by default; sharing is **opt-in** and comes in
  three granularities, resolved as the strongest matching grant (read/edit): a
  single recipe, the owner's whole **notebook**, or a named **collection**. A
  recipe's `note` stays private unless a grant sets `includeNote`.
- **Collections** — user-owned named folders grouping a subset of recipes
  (many-to-many); CRUD, membership management, and collection-level sharing.
- **Meal plans & shopping lists** (`planning`) — a **meal plan** is a named, ordered
  list of recipe/free-text entries; a **shopping list** is a list of free-form items
  (name/quantity/unit/checked) that can also be generated from a recipe or a whole
  meal plan. Both are user-owned and shareable read/edit, so a recipient (e.g. a
  spouse) can tick items off.
- **Notifications** — in-app only (deliberately no email/SMTP): sharing a recipe,
  notebook, collection, meal plan or shopping list emits a best-effort notification
  to the recipient. List / unread-count / mark-read / delete.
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
  recipes/              # recipe domain (recipes, references, libraries, sharing, collections)
  planning/             # meal plans & shopping lists (+ sharing)
  notifications/        # in-app notifications
  imagesvc/             # recipe/ingredient/utensil image orchestration + web autofetch
  imagesearch/          # web image lookup providers (Wikimedia) for library autofetch
  storage/              # blob/file storage abstraction (local disk)
  handlers/             # http handlers (auth, users, recipes, sharing, collections, planning, notifications, images)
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

# sharing (Bearer) — opt-in, read/edit; strongest matching grant wins
GET    /api/v1/user/recipes/{id}/shares        # per-recipe grants
POST   /api/v1/user/recipes/{id}/shares        # {email, permission, includeNote?}
DELETE /api/v1/user/recipes/{id}/shares/{userId}
GET    /api/v1/user/notebook/shares            # whole-notebook grants
POST   /api/v1/user/notebook/shares
DELETE /api/v1/user/notebook/shares/{userId}
GET    /api/v1/user/shared/recipes             # recipes shared with me
GET    /api/v1/user/shared/recipes/{id}
PATCH  /api/v1/user/shared/recipes/{id}        # if granted edit
POST   /api/v1/user/shared/recipes/{id}/copy   # copy into my notebook

# collections (Bearer) — named folders of recipes, shareable
GET    /api/v1/user/collections
POST   /api/v1/user/collections
GET    /api/v1/user/collections/{id}
PUT    /api/v1/user/collections/{id}
DELETE /api/v1/user/collections/{id}
GET    /api/v1/user/collections/{id}/recipes
PUT    /api/v1/user/collections/{id}/recipes/{recipeId}
DELETE /api/v1/user/collections/{id}/recipes/{recipeId}
GET    /api/v1/user/collections/{id}/shares
POST   /api/v1/user/collections/{id}/shares
DELETE /api/v1/user/collections/{id}/shares/{userId}
GET    /api/v1/user/shared/collections         # collections shared with me
GET    /api/v1/user/shared/collections/{id}

# meal plans (Bearer) — owner or edit-recipient
GET    /api/v1/user/meal-plans
POST   /api/v1/user/meal-plans
GET    /api/v1/user/meal-plans/{id}
PUT    /api/v1/user/meal-plans/{id}
DELETE /api/v1/user/meal-plans/{id}
POST   /api/v1/user/meal-plans/{id}/entries
PUT    /api/v1/user/meal-plans/{id}/entries/{entryId}
DELETE /api/v1/user/meal-plans/{id}/entries/{entryId}
GET    /api/v1/user/meal-plans/{id}/shares
POST   /api/v1/user/meal-plans/{id}/shares
DELETE /api/v1/user/meal-plans/{id}/shares/{userId}
GET    /api/v1/user/shared/meal-plans          # meal plans shared with me

# shopping lists (Bearer) — owner or edit-recipient
GET    /api/v1/user/shopping-lists
POST   /api/v1/user/shopping-lists
GET    /api/v1/user/shopping-lists/{id}
PUT    /api/v1/user/shopping-lists/{id}
DELETE /api/v1/user/shopping-lists/{id}
POST   /api/v1/user/shopping-lists/{id}/items
POST   /api/v1/user/shopping-lists/{id}/items/from-recipe/{recipeId}
POST   /api/v1/user/shopping-lists/{id}/items/from-meal-plan/{mealPlanId}
PUT    /api/v1/user/shopping-lists/{id}/items/{itemId}
DELETE /api/v1/user/shopping-lists/{id}/items/{itemId}
GET    /api/v1/user/shopping-lists/{id}/shares
POST   /api/v1/user/shopping-lists/{id}/shares
DELETE /api/v1/user/shopping-lists/{id}/shares/{userId}
GET    /api/v1/user/shared/shopping-lists      # lists shared with me

# in-app notifications (Bearer)
GET    /api/v1/user/notifications
GET    /api/v1/user/notifications/unread-count
POST   /api/v1/user/notifications/read-all
POST   /api/v1/user/notifications/{id}/read
DELETE /api/v1/user/notifications/{id}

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
