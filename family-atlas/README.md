# Family Atlas

Isolated implementation of `family.erman.ai`. The legacy `FAMILY/` directory is
read-only reference data and is never modified by this project.

## Current status

- normalized legacy snapshot and reconciliation reports are generated under
  `import/`;
- PostgreSQL schema migration is available under `database/migrations/`;
- snapshot validation and importer dry-run are available without a database;
- Family services are deliberately separate from the root Erman AI Compose
  project.
- protected media metadata routes now require a signed Family session token and
  an active `family_memberships` row; private binary storage delivery is still
  pending.

Family SSO runtime configuration must contain the same client credentials as
the Erman AI backend. Keep these values only in the deployment `.env`:

```env
FAMILY_SSO_CLIENT_ID=family-atlas
FAMILY_SSO_CLIENT_SECRET=<same value as Erman AI>
FAMILY_SSO_REDIRECT_URI=https://family.erman.ai/auth/callback
FAMILY_SESSION_SECRET=<same value as Erman FAMILY_SSO_SHARED_SECRET>
FAMILY_PUBLIC_URL=https://family.erman.ai
```

The browser only receives a host-only, HttpOnly `family_session` cookie. The
client secret and shared signing secret are used by server-side routes/backend
only and must never be exposed as `NEXT_PUBLIC_*` variables.

## Family Atlas roadmap status

- [~] SSO handoff through `erman.ai` (issuer, PKCE callback, server-side exchange and host-only cookie are ready; membership provisioning and DB integration tests remain)
- [x] `family_memberships` middleware for protected routes
- [x] Authorized Family media delivery (membership-protected binary endpoint with root and symlink checks)
- [~] Signed URLs/private media storage (private named volume is configured; volume population and signed object URLs remain)
- [~] Migrations/timeline API (read-only public endpoints are available; full API remains)
- [ ] Real Three.js scene from legacy `FAMILY/app.js`
- [ ] Real 2D tree and globe
- [~] Frontend shell connected to people, relationships, facts, migrations and timeline APIs; visual modes remain
- [ ] English/Russian i18n
- [x] Nginx route for `family.erman.ai`
- [ ] Admin/editor interface
- [~] Authorization integration tests (unit token tests added; DB integration tests remain)

## Import workflow

```powershell
node family-atlas/import/validate-snapshot.mjs
node family-atlas/import/import-legacy.mjs --dry-run
```

The importer only accepts the normalized snapshot and preserves every legacy
identifier. It does not read or write the legacy JavaScript modules directly.

## Local database

```powershell
docker compose -p family-atlas -f family-atlas/docker-compose.yml up -d family-postgres
```

The Family database has no published host port by default. Use the migration
one-shot service or an authenticated database network connection from the
Family backend.

Full local bootstrap after Docker Desktop is running:

```powershell
$compose = "D:\Cursor Project\Erman Ai NEW\family-atlas\docker-compose.yml"
docker compose -p family-atlas -f $compose up -d family-postgres
docker compose -p family-atlas -f $compose --profile migration run --rm family-migrations
docker compose -p family-atlas -f $compose --profile migration --profile import run --rm family-importer
docker compose -p family-atlas -f $compose up -d family-backend family-frontend
```

The importer mounts only the approved normalized snapshot read-only. It does
not mount `FAMILY/data.js`, legacy assets, or the root Erman AI database.

Private media files are not committed to Git. The backend mounts the
`family_media_data` volume read-only at `/var/lib/family-media`; files must be
populated separately using the normalized `storage_key` layout, for example
`legacy/hillel_death/hillel_death_1934.jpg`. The public Nginx container must
never mount this volume.

For staging/production, create `family-atlas/.env` from `.env.example` and set
a unique random database password. Never put the real `.env` in Git. The
Compose fallback password exists only to make an isolated local demo easy and
must not be used on a server.

## Production Nginx integration

Production uses the existing Erman AI Nginx as the only public entry point.
The Nginx container must be attached to the external Docker network
`family-atlas-internal` so it can proxy to the private Family frontend.

On the server, keep `/opt/erman-ai/docker-compose.family.yml` with this
override:

```yaml
services:
  nginx:
    networks:
      - default
      - family-atlas-internal

networks:
  family-atlas-internal:
    external: true
    name: family-atlas-internal
```

Every production Compose command that creates or recreates Nginx must include
both Compose files:

```bash
cd /opt/erman-ai
docker compose -f docker-compose.yml -f docker-compose.family.yml up -d --build nginx
docker compose -f docker-compose.yml -f docker-compose.family.yml exec nginx nginx -t
docker compose -f docker-compose.yml -f docker-compose.family.yml exec nginx nginx -s reload
```

Do not run `docker compose up ...` or
`docker compose -f docker-compose.yml ...` alone after Family integration.
Without the override, a recreated Nginx container loses access to
`family-atlas-internal` and `family.erman.ai` stops working. HTTPS for
`family.erman.ai` also requires a certificate whose SAN includes that hostname;
the `erman.ai` certificate must not be reused unless it explicitly includes it.

## Git and deployment boundary

Commit only the Family implementation, its documentation/rules, and the
approved normalized import snapshot. Do not use `git add .` in this monorepo:
the root project contains unrelated work and legacy reference files. The
server deployment must use a separate Compose project name (`family-atlas`)
and must not reuse the root Erman AI PostgreSQL volume or network.

## Design rules

- `proof` and `visibility` are independent;
- ordinary portraits/family photos are public by default;
- evidence documents and their captions are `family` visibility;
- protected originals are never served from a public static directory;
- Family stores `erman_user_id` references, not Erman AI credentials;
- the first release uses a host-only Family session after SSO handoff.