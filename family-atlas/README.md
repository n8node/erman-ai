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

For staging/production, create `family-atlas/.env` from `.env.example` and set
a unique random database password. Never put the real `.env` in Git. The
Compose fallback password exists only to make an isolated local demo easy and
must not be used on a server.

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