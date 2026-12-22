# Plan : Déploiement Flav sur TrueNAS (Docker + SSO)

## Contexte

Déploiement de Flav (Go backend + Angular 21 frontend) sur un TrueNAS via Docker.
Stack réseau existante : Pangolin (VPS, tunnel WireGuard) + Traefik (VPS) + LLDAP + TinyAuth.

Objectifs :
- Compose prod clean avec Postgres dédié
- nginx sert le frontend ET proxifie `/api` vers le backend (même stratégie que le dev proxy, CORS déjà désactivé en prod)
- SSO via Authelia (OIDC, backed by LLDAP) — même modèle que Jellyfin SSO plugin
- TinyAuth reste pour le forward-auth des autres services Traefik
- Pas de labels Traefik dans le compose Flav : Pangolin gère les routes depuis son dashboard VPS

---

## Architecture cible

```
Internet
  ↓
VPS : Pangolin + Traefik (HTTPS, routing)
  ↓ WireGuard tunnel
NAS (TrueNAS) :
  ├── flav-frontend (nginx:alpine) — port 8080
  │     - sert dist/flav-ui/browser/
  │     - proxy /api → flav-backend:3000
  ├── flav-backend (Go) — port 3000 (interne seulement)
  ├── postgres — port 5432 (interne seulement)
  ├── authelia — port 9091  ← OIDC provider pour backend SSO
  ├── lldap (existant)       ← annuaire LDAP
  └── tinyauth (existant)    ← forward-auth pour autres services
```

Dans Pangolin dashboard : route `flav.domain.com` → NAS:8080

---

## Fichiers à créer / modifier

### 1. `ui/src/environments/environment.ts`
**Modification** — changer `apiUrl` de `'http://localhost:3000'` vers `''` (URLs relatives).
Angular utilisera des chemins `/api/...` ; nginx fait le proxy vers le backend.
C'est identique à la config dev (`environment.development.ts` qui a déjà `apiUrl: ''`).

### 2. `ui/nginx.conf` (nouveau)
```nginx
server {
    listen 80;
    root /usr/share/nginx/html;
    index index.html;

    gzip on;
    gzip_types text/plain text/css application/json application/javascript;

    # Proxy API vers le backend
    location /api/ {
        proxy_pass http://flav-backend:3000;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_read_timeout 300s;
        client_max_body_size 210m;   # > max_video_upload_mb (200)
    }

    # SPA fallback (HTML5 routing Angular)
    location / {
        try_files $uri $uri/ /index.html;
    }

    # Cache agressif pour assets hashés (Angular outputHashing: all)
    location ~* \.(js|css|woff2?|ttf|eot|svg|ico|png|jpg|jpeg)$ {
        expires 1y;
        add_header Cache-Control "public, immutable";
    }
}
```

### 3. `ui/Dockerfile` (nouveau)
```dockerfile
# Stage 1 : build Angular
FROM node:22-alpine AS build
WORKDIR /app
COPY package*.json ./
RUN npm ci --prefer-offline
COPY . .
RUN npm run build

# Stage 2 : nginx
FROM nginx:alpine
COPY --from=build /app/dist/flav-ui/browser /usr/share/nginx/html
COPY nginx.conf /etc/nginx/conf.d/default.conf
EXPOSE 80
```

### 4. `backend/docker-compose.prod.yml` (nouveau)
```yaml
services:
  postgres:
    image: postgres:17-alpine
    environment:
      POSTGRES_DB: flav
      POSTGRES_USER: ${POSTGRES_USER}
      POSTGRES_PASSWORD: ${POSTGRES_PASSWORD}
    volumes:
      - postgres_data:/var/lib/postgresql/data
    networks:
      - flav-internal
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -U ${POSTGRES_USER} -d flav"]
      interval: 10s
      timeout: 5s
      retries: 5
    restart: unless-stopped

  backend:
    image: ghcr.io/zapharaos/flav-backend:latest
    # build: .   # décommenter pour build local
    environment:
      APP_ENV: prod
      FLAV_POSTGRES_HOSTNAME: postgres
      FLAV_POSTGRES_PORT: 5432
      FLAV_POSTGRES_DBNAME: flav
      FLAV_POSTGRES_USERNAME: ${POSTGRES_USER}
      FLAV_POSTGRES_PASSWORD: ${POSTGRES_PASSWORD}
      FLAV_AUTH_JWT_SIGNING_KEY: ${JWT_SIGNING_KEY}
      FLAV_MCP_TOKEN_SECRET: ${MCP_TOKEN_SECRET}
      FLAV_AUTH_SSO_PROVIDERS_AUTHELIA_CLIENT_SECRET: ${SSO_CLIENT_SECRET}
    volumes:
      - attachments:/root/data/attachments
      - logs:/root/logs
      - ./config:/root/config:ro
    networks:
      - flav-internal
    depends_on:
      postgres:
        condition: service_healthy
    restart: unless-stopped

  frontend:
    image: ghcr.io/zapharaos/flav-ui:latest
    # build: ../ui   # décommenter pour build local
    ports:
      - "8080:80"       # Pangolin routera NAS:8080 → flav.domain.com
    networks:
      - flav-internal
    depends_on:
      - backend
    restart: unless-stopped

volumes:
  postgres_data:
  attachments:
  logs:

networks:
  flav-internal:
    driver: bridge
    ipam:
      config:
        # Fixe : doit rester dans server.trusted_proxies (config.yaml), sinon la limite
        # de connexion regroupe tous les clients sous l'IP de nginx.
        - subnet: 172.30.0.0/24
```

### 5. `backend/.env.prod.example` (nouveau)
```env
# Postgres
POSTGRES_USER=flav
POSTGRES_PASSWORD=<generer: openssl rand -base64 32>

# Secrets (min 32 chars chacun)
JWT_SIGNING_KEY=<generer: openssl rand -base64 64>
MCP_TOKEN_SECRET=<generer: openssl rand -base64 64>

# SSO Authelia
SSO_CLIENT_SECRET=<defini dans authelia/clients.yml>
```

### 6. `backend/config/config.prod.yml` — ajout section SSO
Ajouter sous `auth:` :
```yaml
auth:
  sso:
    enabled: true
    post_login_redirect: "https://flav.domain.com/auth/callback"
    providers:
      authelia:
        issuer: "https://auth.domain.com"
        client_id: "flav"
        client_secret: ""   # injecté via FLAV_AUTH_SSO_PROVIDERS_AUTHELIA_CLIENT_SECRET
        redirect_url: "https://flav.domain.com/api/v1/auth/sso/authelia/callback"
        scopes: ["openid", "profile", "email"]
```

---

## Config Authelia (infrastructure NAS, hors compose Flav)

Authelia se branche sur LLDAP et expose un OIDC provider.

**`authelia/configuration.yml` — section LDAP :**
```yaml
authentication_backend:
  ldap:
    address: ldap://lldap:3890
    base_dn: dc=home,dc=arpa        # adapter à ton domaine LLDAP
    user: uid=admin,ou=people,dc=home,dc=arpa
    password: <lldap_admin_password>
    users_filter: (&({username_attribute}={input})(objectClass=person))
    username_attribute: uid
    mail_attribute: mail
```

**`authelia/configuration.yml` — section OIDC client Flav :**
```yaml
identity_providers:
  oidc:
    clients:
      - client_id: flav
        client_secret: "<bcrypt hash du SSO_CLIENT_SECRET>"
        redirect_uris:
          - https://flav.domain.com/api/v1/auth/sso/authelia/callback
        scopes: [openid, profile, email]
        grant_types: [authorization_code]
        response_types: [code]
        userinfo_signed_response_alg: none
```

Authelia est exposé sur `auth.domain.com` via Pangolin (port 9091 → auth.domain.com).

---

## Pangolin — configuration route

Dans le dashboard Pangolin sur le VPS, créer une resource :
- `flav.domain.com` → `<NAS_IP>:8080` (ou via tunnel WireGuard si pas d'IP directe)
- `auth.domain.com` → `<NAS_IP>:9091`
- HTTPS géré par Traefik sur le VPS (Let's Encrypt via Pangolin)

---

## Flux SSO (bouton "Connexion SSO" dans l'app)

1. User clique "Se connecter avec Authelia"
2. Redirect vers `https://auth.domain.com` (Authelia)
3. Authelia authentifie l'user contre LLDAP
4. Redirect vers `https://flav.domain.com/api/v1/auth/sso/authelia/callback`
5. Backend échange le code OIDC, vérifie le JWT
6. JIT provisioning : compte local créé/lié par email
7. Backend retourne un JWT Flav → l'app est connectée

TinyAuth reste le forward-auth pour les autres services Traefik (NAS UI, etc.) — les deux coexistent sans conflit.

---

## Ordre de déploiement

1. **Infra NAS** (une fois, hors scope Flav) :
    - LLDAP déjà en place
    - Authelia : compose séparé, configuré avec LLDAP + client OIDC Flav
    - TinyAuth déjà en place
    - Gerbil (agent Pangolin) sur le NAS

2. **Pangolin VPS** :
    - Créer les routes `flav.domain.com` et `auth.domain.com`

3. **Flav** :
    - Copier `.env.prod.example` → `.env.prod`, remplir les secrets
    - Mettre à jour `config/config.prod.yml` avec les URLs définitives
    - `docker compose -f docker-compose.prod.yml --env-file .env.prod up -d`
    - Migrations s'exécutent automatiquement au démarrage (`migrate_on_startup: true`)

---

## Vérification

```bash
# Health check backend
curl https://flav.domain.com/api/v1/health   # → 200 OK

# Frontend chargé
curl -I https://flav.domain.com              # → 200, Content-Type: text/html

# Logs backend (migrations OK ?)
docker compose -f docker-compose.prod.yml logs backend | grep -E "migrat|error"

# Test SSO : aller sur https://flav.domain.com, cliquer "Connexion SSO"
# → redirect Authelia → login LLDAP → retour app → connecté
```

---

## Notes importantes

- **CORS déjà désactivé** en prod (`config/config.prod.yml` : `cors.enabled: false`). nginx sur le même domaine = même origine. Rien à changer.
- **`app.base_url`** dans `config.prod.yml` est encore `https://flav.freits.fr` — mettre à jour avec ton vrai domaine avant déploiement.
- **Volumes attachments** : penser à inclure `attachments` dans ta stratégie de backup TrueNAS (snapshots ZFS ou rsync).
- **Redis** non requis (instance unique, KV store in-process suffisant).
- **`auth.registration.enabled: false`** déjà en prod — les comptes se créent uniquement via SSO (JIT provisioning) ou le superuser admin.
- **Images CI/CD** : le `image: ghcr.io/zapharaos/...` suppose un registry. Si pas encore de CI, utiliser `build:` dans le compose le temps de mettre ça en place.