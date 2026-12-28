# Self-hosting Flav

Prebuilt images are published on GHCR (GitHub Container Registry). Nothing is built on your server: it runs fixed tags.

| Image | Content |
|---|---|
| `ghcr.io/zapharaos/flav` | Backend: HTTP API, MCP server and database migrations, one process |
| `ghcr.io/zapharaos/flav-ui` | Web app and its small Node server, which also forwards `/api` to the backend |

Tags: `vX.Y.Z` for releases, `sha-<commit>` for every commit on `main`. There is no `latest`: always pin a version.
Both images carry the same tags. They are built for `linux/amd64`.

## Install

Requirements: Docker with Compose v2.24 or later, bash, and a reverse proxy with HTTPS in front of the app.

**1. Log in to GHCR.** The repository is private, so its images are too. Create a GitHub token (classic) with the
`read:packages` scope only, then:

```sh
docker login ghcr.io -u <github-user>   # the token is the password
```

**2. Get the `deploy` folder and fill in `.env`.**

```sh
git clone https://github.com/Zapharaos/flav.git
cd flav/deploy
cp .env.example .env && chmod 600 .env
openssl rand -hex 32      # for POSTGRES_PASSWORD
openssl rand -base64 48   # for FLAV_AUTH_JWT_SIGNING_KEY and FLAV_MCP_TOKEN_SECRET (one each)
openssl rand -base64 32   # for FLAV_AUTH_ENCRYPTION_KEY
```

Compose refuses to start while a required secret is empty.

**3. Start.**

```sh
./deploy.sh <version>   # a release tag, or sha-<commit>
```

The app listens on `127.0.0.1`, port `FLAV_PORT` (default `8080`): only the server itself can reach it. From your computer,
open a tunnel with `ssh -L 8080:127.0.0.1:8080 <server>`, then go to `http://localhost:8080`. Log in with `admin` / `admin`
and **change that password right away**, before you point your reverse proxy to the app: until then, anyone who can reach it
is an administrator.

**Back up `FLAV_AUTH_ENCRYPTION_KEY` outside the server.** It encrypts two-factor secrets and the SSO client secret:
without it, users with two-factor can only log in with a recovery code, or once an administrator turns it off for them.

Check: `curl https://flav.example.com/api/v1/health` answers 200 (503 when the database does not answer).

## How it starts

1. `postgres` starts and becomes healthy.
2. `flav` applies the migrations of its own version, then starts.
3. `flav-ui` starts once `flav` is healthy, and serves the whole app (`/api` included) on one port.

Only `flav-ui` publishes a port. The database sits on an internal network that only `flav` can reach.

The `flav` container starts as root for a moment, to give the `attachments` and `logs` volumes to an unprivileged user, also
named `flav` (uid 1000), then runs the app as that user. An install made with an older image, which ran as root, needs no
manual step: the first start changes the owner of the existing photos, and rolling back still works.

- `docker compose exec flav ...` still opens a root shell; add `-u flav` to act as the app. `docker compose top flav` shows
  the user of the app.
- A file you mount yourself (`config.prod.yml`, the GeoLite2 database) must be readable by uid 1000: `chmod 644` it.
  Otherwise the app starts without it, and only the logs say so.
- Do not set `user:` or drop the capabilities of `flav` in `compose.override.yml` before that first start: the owner could
  not be changed, and new photos would be refused.

## Update

```sh
./deploy.sh v0.4.2
```

Each run pulls the images, dumps the database to `backups/` (the last 20 are kept), records the current tag, then restarts.

## Roll back

```sh
./deploy.sh rollback                                  # previous tag
./deploy.sh restore backups/flav-...-v0.4.1.sql.gz    # then this, if the bad version migrated the database
```

Migrations are not reverted automatically: restore the dump taken right before the bad deployment, after the rollback.
A restore loads the dump next to the live database, dumps the live one, then swaps them. Anything written since the dump
is gone from the app, but stays in that last dump.

## Backups

`deploy.sh` only dumps the **database**, and to the same disk. Schedule your own copy of these four things to another machine:

- `backups/`: run a deployment of the current tag, or dump at any time. If this command fails, it does not touch `flav.sql.gz`:

  ```sh
  (umask 077; docker compose exec -T postgres sh -c 'pg_dump -U "$POSTGRES_USER" -d "$POSTGRES_DB" --no-owner --compress=gzip' > flav.sql.gz.tmp) \
    && mv flav.sql.gz.tmp flav.sql.gz
  ```

- **Uploaded photos and videos**, in the `flav-prod_attachments` volume. No dump contains them:

  ```sh
  docker compose exec -T flav tar -cz -C /root/data attachments > attachments.tar.gz    # back up
  docker compose exec -T -u flav flav tar -xz -C /root/data < attachments.tar.gz        # restore
  ```

  Without `-u flav`, the restored files can belong to root and new photos are refused until `docker compose restart flav`.

  Copy them at the same time as the database: the database only stores their names.
- `.env`
- `compose.override.yml` and `config.prod.yml`, if you created them

`docker compose down -v` deletes the volumes, so the database and the photos.

## Configuration

- Everything in [`backend/config/config.yaml`](../backend/config/config.yaml) can be overridden from `.env` with the
  `FLAV_` prefix: `logger.level` becomes `FLAV_LOGGER_LEVEL`. Lists are separated by spaces.
- Open the app at `FLAV_PUBLIC_URL` only. When it is `https`, signing in through a plain `http` address does not work: the
  browser does not keep the session.
- Sign-up is closed in `.env.example` (`FLAV_AUTH_REGISTRATION_ENABLED=false`), which also locks the **Signups** switch of the
  administration. Set it to `true` to open sign-up, then close and reopen it with that switch. Single sign-on creates accounts
  at the first login either way, unless the switch is off.
- The `admin` account is only created when the database has no user. Renaming or deleting it later does not bring it back.
- Uploads: videos can reach 200 MB (`storage.max_video_upload_mb`). Your reverse proxy must accept slightly larger bodies.
- Session locations need a GeoLite2 country database: mount it on `flav` as `/root/data/geoip/ip-to-country.mmdb`.
- Postgres is pinned to a major version. A new major needs a dump and a restore. If you run an image auto-updater, exclude
  this stack: the tag in `.env` is the source of truth.
- Redis is not needed: a single backend keeps its short-lived state in memory.

## Client IP

The login rate limit, the session list and the audit log need the real client IP, which your proxies pass in
`X-Forwarded-For`. `FLAV_TRUSTED_PROXIES` is the number of proxies in front of the API, the UI included. With one reverse
proxy it is `2`. Add 1 per extra proxy (tunnel, CDN).

Too low, all users share a proxy's IP: ten logins per minute for everyone together, and the same address on every session.
Too high, a client can forge its IP. So can anyone who reaches the app without going through your reverse proxy: this is why
its port is only open to the server itself. If your reverse proxy runs in a container, use its network (see
[Host-specific settings](#host-specific-settings)). If it runs on another machine, open the port in `compose.override.yml`,
and let only that machine reach it with your firewall (Docker bypasses `ufw` rules):

```yaml
services:
  flav-ui:
    ports: !override
      - "192.168.1.10:8080:4000"   # the address of this server on your private network
```

## Single sign-on

Any OpenID Connect provider works (Authelia, Authentik, Keycloak...). An account is linked by its email, which the
provider must report as verified. An LDAP directory such as LLDAP is not one: put a
provider in front of it.

In the provider, declare a confidential client with the authorization code flow, the scopes `openid profile email` and
this redirect URI, where `authelia` is the key you choose below:

```
https://flav.example.com/api/v1/auth/sso/authelia/callback
```

Then either fill in **Administration > Single sign-on** in the app (its redirect URI ends with `/sso/panel/callback`), or keep
the settings on the server: create `config.prod.yml` next to `compose.yml`:

```yaml
auth:
  sso:
    enabled: true
    providers:
      authelia:
        issuer: "https://auth.example.com"
        client_id: "flav"
        redirect_url: "https://flav.example.com/api/v1/auth/sso/authelia/callback"
```

Mount it in `compose.override.yml`:

```yaml
services:
  flav:
    volumes:
      - ./config.prod.yml:/root/config/config.prod.yml:ro
```

Put the client secret in `.env` as `FLAV_AUTH_SSO_PROVIDERS_AUTHELIA_CLIENT_SECRET`, then run `docker compose up -d`.
The backend contacts the provider at startup: if it is down at that moment, restart `flav` once it is back.

Do not put a second login page (forward authentication) in front of Flav: it would block the MCP clients and the callback.

## Host-specific settings

`docker compose` automatically merges a `compose.override.yml` placed next to `compose.yml`. It is ignored by git:
put there what only concerns your server. Example, to reach the app through the network of a reverse proxy only:

```yaml
services:
  flav-ui:
    ports: !reset []
    networks: [proxy]
networks:
  proxy:
    external: true
```
