![Test](https://github.com/Zapharaos/flav/actions/workflows/ci.yml/badge.svg)

# Flav

Flav is a self-hosted recipe manager for you and your family. It keeps your recipes, meal plans, shopping lists and meal
wishes in one place, and lets you choose what you share. Your data stays on your server.

![The recipe list, with a photo of each dish](ui/src/assets/landing/recipes-en.webp)

| Plan the week | Shop with one total per ingredient | Cook |
|---|---|---|
| <img src="ui/src/assets/landing/plan-en.webp" alt="A menu for the week, with a recipe on each day" width="520"> | <img src="ui/src/assets/landing/list-phone-en.webp" alt="The shopping list on a phone, grouped by ingredient" width="180"> | <img src="ui/src/assets/landing/cook-phone-en.webp" alt="Cook mode on a phone, with the ingredients and the steps" width="180"> |

<sub>Demo data. See the [image sources](ui/src/assets/landing/CREDITS.md).</sub>

## Features

- **Recipes**: ingredients scaled to the number of servings, steps, photos and videos, nutrition, cook mode, PDF export.
- **Collections and favorites**: folders of recipes, with search and filters by course, diet, cuisine or tag.
- **Meal plans**: plan recipes or free text by date, and tick off what is cooked.
- **Shopping lists**: generated from a recipe or a whole meal plan, with quantities added up per ingredient.
- **Meal wishes**: a pool of ideas for the family, turned into a meal plan entry or a shopping list in one click.
- **Sharing**: everything can be shared with a family group or, for most things, with one person, read-only or editable. A family reads your recipes, and edits menus and shopping lists together.
- **AI agents**: an [MCP server](backend/docs/MCP.md) lets Claude and other clients read and write your recipes, meal plans and shopping lists.
- **Security**: single sign-on (OpenID Connect), sessions, roles and permissions, audit log.
- **Languages**: English and French.

## Quick start (Docker)

Requirements: Docker with Compose v2, and a reverse proxy with HTTPS in front of the app. The images are private: log in
first with a GitHub token that has the `read:packages` scope.

```sh
docker login ghcr.io -u <github-user>
git clone https://github.com/Zapharaos/flav.git
cd flav/deploy
cp .env.example .env && chmod 600 .env   # then fill in the secrets and the public URL
./deploy.sh <version>                    # a release tag, or sha-<commit>
```

The full guide (configuration, backups, upgrades, single sign-on) is in [deploy/README.md](deploy/README.md).

## Repository layout

| Folder | Content |
|---|---|
| [`backend/`](backend/README.md) | HTTP API and MCP server, one Go process, with its PostgreSQL migrations |
| [`ui/`](ui/README.md) | Angular web app, user guide |
| [`deploy/`](deploy/README.md) | Self-hosting with the prebuilt images: Docker Compose, deploy, backup and rollback script |

## Local development

Requires Docker, the Go version in `backend/go.mod`, and Node 24 or later.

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

```bash
cd backend && go vet ./... && go test ./...
cd ui && npm run build
```

Database tests are skipped unless `FLAV_TEST_DB_DSN` is set. Point it at a separate
database, since the tests write to it, and add `-p 1` when that database is empty.

## User guide

[ui/docs/user-guide](ui/docs/user-guide/README.md), also available in the app under **Help**.

## API contract

`backend/docs/swagger.yaml` is generated from the Go handlers, and `ui/src/app/core/api`
is generated from it. See [CLAUDE.md](CLAUDE.md) for the steps.

## License

[MIT](LICENSE)
