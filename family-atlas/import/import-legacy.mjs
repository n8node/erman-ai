#!/usr/bin/env node

/**
 * Idempotent import planner. It intentionally emits a deterministic summary
 * instead of connecting to PostgreSQL until the Family API/database adapter is
 * introduced. This makes review possible without touching any database.
 */
import fs from "node:fs/promises";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { spawn } from "node:child_process";

const scriptDir = path.dirname(fileURLToPath(import.meta.url));
const snapshotPath = path.join(scriptDir, "normalized", "legacy-snapshot.json");
const dryRun = process.argv.includes("--dry-run") || !process.argv.includes("--upsert");
const snapshot = JSON.parse(await fs.readFile(snapshotPath, "utf8"));

function runValidator() {
  return new Promise((resolve, reject) => {
    const child = spawn(process.execPath, [path.join(scriptDir, "validate-snapshot.mjs")], { stdio: "inherit" });
    child.on("error", reject);
    child.on("exit", (code) => code === 0 ? resolve() : reject(new Error(`snapshot validation failed with code ${code}`)));
  });
}

await runValidator();
const counts = {
  people: snapshot.nodes.length,
  relationships: snapshot.edges.length,
  facts: snapshot.nodes.reduce((sum, node) => sum + (node.facts?.length ?? 0), 0),
  media: snapshot.scans.length,
  cities: Object.keys(snapshot.cities).length,
  migrationTimelines: snapshot.migrations.length,
  migrationStops: snapshot.migrations.reduce((sum, item) => sum + (item.stops?.length ?? 0), 0),
};

console.log(JSON.stringify({
  status: "planned",
  mode: dryRun ? "dry-run" : "upsert-not-connected",
  source: snapshotPath,
  idempotency: "legacy_id-backed upsert contract",
  counts,
  visibility: {
    publicScans: snapshot.counts.publicScans,
    protectedEvidenceScans: snapshot.counts.protectedEvidenceScans,
  },
  next: "Connect this plan to the isolated Family backend repository only after API authorization tests exist.",
}, null, 2));