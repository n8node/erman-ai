#!/usr/bin/env node

import fs from "node:fs/promises";
import path from "node:path";
import { fileURLToPath } from "node:url";

const scriptDir = path.dirname(fileURLToPath(import.meta.url));
const snapshotPath = path.join(scriptDir, "normalized", "legacy-snapshot.json");
const errors = [];

function fail(message) { errors.push(message); }
function isObject(value) { return value !== null && typeof value === "object" && !Array.isArray(value); }
function checkEnum(value, allowed, label) { if (value !== null && value !== undefined && !allowed.includes(value)) fail(`${label}: unsupported value ${JSON.stringify(value)}`); }

const snapshot = JSON.parse(await fs.readFile(snapshotPath, "utf8"));
if (snapshot.schemaVersion !== 1) fail(`schemaVersion must be 1, got ${snapshot.schemaVersion}`);
for (const key of ["nodes", "edges", "scans", "cities", "migrations", "counts", "publicPolicy"]) {
  if (!(key in snapshot)) fail(`missing top-level key: ${key}`);
}

const nodeIds = new Set();
for (const node of snapshot.nodes ?? []) {
  if (!isObject(node) || typeof node.legacyId !== "string") { fail("node without legacyId"); continue; }
  if (nodeIds.has(node.legacyId)) fail(`duplicate node legacyId: ${node.legacyId}`);
  nodeIds.add(node.legacyId);
  checkEnum(node.proof, ["doc", "logic", "hypo"], `node ${node.legacyId} proof`);
  for (const fact of node.facts ?? []) {
    if (!isObject(fact) || typeof fact.text !== "string") fail(`invalid fact on node ${node.legacyId}`);
    checkEnum(fact.type, ["doc", "logic", "hypo"], `fact on node ${node.legacyId}`);
  }
}

const scanIds = new Set();
for (const scan of snapshot.scans ?? []) {
  if (!isObject(scan) || typeof scan.legacyId !== "string") { fail("scan without legacyId"); continue; }
  if (scanIds.has(scan.legacyId)) fail(`duplicate scan legacyId: ${scan.legacyId}`);
  scanIds.add(scan.legacyId);
  checkEnum(scan.visibility, ["public", "family", "restricted", "private"], `scan ${scan.legacyId} visibility`);
  checkEnum(scan.mediaCategory, ["ordinary_photo", "evidence", "document", "portrait"], `scan ${scan.legacyId} mediaCategory`);
  if (scan.visibility === "family" && scan.requiresMembership !== true) fail(`protected scan without membership: ${scan.legacyId}`);
}

for (const edge of snapshot.edges ?? []) {
  if (!nodeIds.has(edge.source)) fail(`edge source does not exist: ${edge.source}`);
  if (!nodeIds.has(edge.target)) fail(`edge target does not exist: ${edge.target}`);
  checkEnum(edge.proof, ["doc", "logic", "hypo"], `edge ${edge.source}->${edge.target} proof`);
}

for (const migration of snapshot.migrations ?? []) {
  if (!nodeIds.has(migration.personId)) fail(`migration person does not exist: ${migration.personId}`);
  for (const stop of migration.stops ?? []) {
    if (!snapshot.cities?.[stop.city]) fail(`migration city does not exist: ${stop.city}`);
  }
}

const expected = snapshot.counts ?? {};
const actual = {
  nodes: snapshot.nodes?.length ?? 0,
  edges: snapshot.edges?.length ?? 0,
  scans: snapshot.scans?.length ?? 0,
  cities: Object.keys(snapshot.cities ?? {}).length,
  migrationTimelines: snapshot.migrations?.length ?? 0,
  migrationStops: (snapshot.migrations ?? []).reduce((sum, item) => sum + (item.stops?.length ?? 0), 0),
};
for (const [key, value] of Object.entries(actual)) if (expected[key] !== value) fail(`count mismatch ${key}: expected ${expected[key]}, got ${value}`);
if ((expected.publicScans ?? 0) + (expected.protectedEvidenceScans ?? 0) !== expected.scans) fail("public/protected scan counts do not add up");

if (errors.length) {
  console.error(JSON.stringify({ status: "invalid", errors }, null, 2));
  process.exitCode = 2;
} else {
  console.log(JSON.stringify({ status: "valid", snapshot: snapshotPath, counts: expected }, null, 2));
}