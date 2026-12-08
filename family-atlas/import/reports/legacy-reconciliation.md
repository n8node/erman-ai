# Family Atlas — legacy reconciliation report

Generated: 2026-12-06T20:21:41.360Z

## Source snapshot

- Data: `FAMILY/data.js` — SHA-256 `160c75a512f7ff6d97d0b71e123dd453074ce05e835d1a531b7ce6ecc6ade44b`
- Chronology: `FAMILY/chrono.js` — SHA-256 `fc1867199528d2a7cd33aecdf24d82aacbdd2724392188c3d62219528648395e`
- Analyzer mode: read-only; no database or Docker access

## Public/private policy

- People, biographies, relationships, facts, migration routes and timeline are public by default.
- Avatar/portrait media is public by default unless an administrator changes its visibility.
- Ordinary portraits and family photographs are `public` by default.
- Documents and evidence artifacts are `family` visibility by default.
- Scan titles, captions and explanatory text inherit the visibility of the related media.

## Counts

- nodes: 114
- uniqueNodeIds: 114
- edges: 198
- scans: 87
- lifeMeta: 57
- cities: 27
- milestones: 12
- migrationTimelines: 85
- migrationStops: 164
- publicScans: 52
- protectedEvidenceScans: 35
- asset files on disk: 125
- asset bytes on disk: 48938848
- referenced asset files: 121
- unreferenced asset files: 4

## Errors

- None

## Warnings

- None

## Next import decisions

1. Review every error before creating SQL migrations.
2. Review unreferenced assets and decide whether to archive or import them.
3. Confirm public visibility of living-person avatars individually.
4. Keep all scan/evidence originals outside public URLs and serve them through authorization.
5. Use `normalized/legacy-snapshot.json` as an import input only after this report is approved.
