#!/usr/bin/env node

/**
 * Read-only analyzer for the exported Perplexity Family Atlas.
 *
 * It intentionally does not connect to PostgreSQL, start Docker, or modify
 * the legacy FAMILY directory. It evaluates only the local data modules in a
 * VM and writes a normalized snapshot plus reconciliation reports.
 */

import crypto from "node:crypto";
import fs from "node:fs/promises";
import path from "node:path";
import vm from "node:vm";
import { fileURLToPath } from "node:url";

const scriptDir = path.dirname(fileURLToPath(import.meta.url));
const repoRoot = path.resolve(scriptDir, "../..");
const legacyRoot = path.join(repoRoot, "FAMILY");
const legacyDataPath = path.join(legacyRoot, "data.js");
const legacyChronoPath = path.join(legacyRoot, "chrono.js");
const outputRoot = path.join(repoRoot, "family-atlas", "import");
const normalizedRoot = path.join(outputRoot, "normalized");
const reportsRoot = path.join(outputRoot, "reports");

const PUBLIC_MEDIA_POLICY = {
  defaultPersonDataVisibility: "public",
  defaultAvatarVisibility: "public",
  ordinaryPhotoVisibility: "public",
  evidenceVisibility: "family",
  evidenceRequiresMembership: true,
  evidenceIncludes: [
    "archival documents",
    "certificates",
    "manifests",
    "wills",
    "passports",
    "grave/document evidence",
    "captions and explanatory text attached to scans",
  ],
};

function classifyScan(scanId, scan) {
  const haystack = `${scanId} ${scan?.file ?? ""} ${scan?.title ?? ""} ${scan?.caption ?? ""}`.toLowerCase();
  const evidencePatterns = [
    /свидетельств/,
    /манифест/,
    /завещан/,
    /паспорт/,
    /деклараци/,
    /аффидевит/,
    /список .*избирател/,
    /перепис/,
    /карточк/,
    /штамп о браке/,
    /авиаконверт/,
    /airmail/,
    /envelope/,
    /почтовый конверт/,
    /marriage record/,
    /death certificate/,
    /birth certificate/,
    /probate/,
    /manifest/,
    /passport/,
    /grave[_ -]|надгроб|захоронен|кладбищ/,
    /death[_ -]/,
    /birth[_ -]/,
    /pennsylvania_1906/,
    /berengaria_1926/,
    /carmania_1906/,
    /caroline_1914/,
    /veendam_1928/,
    /bakhmut_1906/,
    /samuel_nat/,
    /nahum_1905/,
    /alexander_1942/,
    /vostryakovo/,
  ];
  const isEvidenceArtifact = evidencePatterns.some((pattern) => pattern.test(haystack));
  return {
    mediaCategory: isEvidenceArtifact ? "evidence" : "ordinary_photo",
    visibility: isEvidenceArtifact ? "family" : "public",
    requiresMembership: isEvidenceArtifact,
    isEvidenceArtifact,
  };
}

async function readText(filePath) {
  return fs.readFile(filePath, "utf8");
}

function evaluateDataModule(source, filename) {
  const body = source
    .replace(/^\s*export\s+/gm, "")
    .replace(/\bexport\s+default\s+/g, "");

  const wrapped = `(function () {\n${body}\nreturn {\n  BRANCHES, FAMILY_PALETTE, US_BRANCHES, EDGE_TYPES, GENERATIONS, SCANS, NODES, EDGES, LIFE_META\n};\n})()`;
  try {
    return vm.runInNewContext(wrapped, Object.create(null), {
      filename,
      timeout: 5000,
    });
  } catch (error) {
    throw new Error(`Cannot evaluate ${filename}: ${error.message}`);
  }
}

function evaluateChronoModule(source, dataModule, filename) {
  const body = source
    .replace(/^\s*import[^;]+;\s*$/gm, "")
    .replace(/^\s*export\s+/gm, "")
    .replace(/\bexport\s+default\s+/g, "");

  // chrono.js references BRANCHES and NODES, but does not need Three.js for
  // the static CITIES/timeline data that this analyzer extracts.
  const wrapped = `(function () {\nconst BRANCHES = data.BRANCHES;\nconst NODES = data.NODES;\n${body}\nreturn { CITIES, GLOBAL_MILESTONES, CURATED_TIMELINES };\n})()`;
  try {
    return vm.runInNewContext(wrapped, { data: dataModule }, {
      filename,
      timeout: 5000,
    });
  } catch (error) {
    throw new Error(`Cannot evaluate ${filename}: ${error.message}`);
  }
}

function hash(value) {
  return crypto.createHash("sha256").update(value).digest("hex");
}

function clone(value) {
  return JSON.parse(JSON.stringify(value));
}

function addIssue(collection, code, message, details = {}) {
  collection.push({ code, message, ...details });
}

function unique(values) {
  return [...new Set(values)];
}

function normalizeMediaReference(file, sourceKind, visibility) {
  if (!file) return null;
  const sourceFile = String(file);
  const cleanFile = sourceFile.split(/[?#]/, 1)[0];
  return {
    sourceKind,
    file: sourceFile,
    legacyAssetPath: cleanFile.replace(/^assets[\\/]/, ""),
    sourceQuery: sourceFile.slice(cleanFile.length) || null,
    visibility,
    isEvidenceArtifact: visibility !== "public",
  };
}

async function inspectAssets(assetReferences, issues) {
  const assetsRoot = path.join(legacyRoot, "assets");
  const byPath = new Map();
  const allFiles = await fs.readdir(assetsRoot, { recursive: true, withFileTypes: true });

  for (const entry of allFiles) {
    if (!entry.isFile()) continue;
    const relative = path.relative(assetsRoot, path.join(entry.parentPath, entry.name)).replaceAll("\\", "/");
    const absolute = path.join(assetsRoot, relative);
    const content = await fs.readFile(absolute);
    const stat = await fs.stat(absolute);
    byPath.set(relative, {
      path: relative,
      bytes: stat.size,
      sha256: hash(content),
    });
  }

  const referenced = new Map();
  for (const reference of assetReferences) {
    const normalized = reference.legacyAssetPath.replaceAll("\\", "/");
    if (!referenced.has(normalized)) referenced.set(normalized, []);
    referenced.get(normalized).push(reference);
    if (!byPath.has(normalized)) {
      addIssue(issues.errors, "missing_asset", `Referenced asset is missing: ${normalized}`, { reference });
    }
  }

  for (const [assetPath, refs] of referenced) {
    const file = byPath.get(assetPath);
    if (file) file.references = refs;
  }

  const unreferenced = [...byPath.values()]
    .filter((file) => !referenced.has(file.path))
    .map((file) => file.path);

  return {
    totalFiles: byPath.size,
    totalBytes: [...byPath.values()].reduce((sum, file) => sum + file.bytes, 0),
    referencedFiles: [...referenced.keys()].sort(),
    unreferencedFiles: unreferenced.sort(),
    files: [...byPath.values()].sort((a, b) => a.path.localeCompare(b.path)),
  };
}

function analyzeData(data, chrono) {
  const errors = [];
  const warnings = [];
  const nodes = Array.isArray(data.NODES) ? data.NODES : [];
  const edges = Array.isArray(data.EDGES) ? data.EDGES : [];
  const scans = data.SCANS && typeof data.SCANS === "object" ? data.SCANS : {};
  const nodeIds = new Set();
  const scanIds = new Set(Object.keys(scans));

  const normalizedNodes = [];
  const assetReferences = [];
  const duplicateNodeIds = [];

  for (const node of nodes) {
    if (!node || typeof node !== "object") {
      addIssue(errors, "invalid_node", "NODES contains a non-object entry");
      continue;
    }
    const id = typeof node.id === "string" ? node.id : null;
    if (!id) {
      addIssue(errors, "node_without_id", "A node has no string id");
      continue;
    }
    if (nodeIds.has(id)) duplicateNodeIds.push(id);
    nodeIds.add(id);

    const avatar = normalizeMediaReference(node.avatar, "avatar", "public");
    if (avatar) assetReferences.push({ ...avatar, personId: id });

    const nodeScans = Array.isArray(node.scans) ? node.scans : [];
    for (const scanId of nodeScans) {
      if (!scanIds.has(scanId)) {
        addIssue(errors, "missing_scan_reference", `Node ${id} references unknown scan ${scanId}`, {
          personId: id,
          scanId,
        });
        continue;
      }
      const scan = scans[scanId];
      const classification = classifyScan(scanId, scan);
      const media = normalizeMediaReference(scan.file, "scan", classification.visibility);
      if (media) assetReferences.push({ ...media, personId: id, scanId, ...classification });
    }

    normalizedNodes.push({
      legacyId: id,
      name: node.name ?? null,
      shortName: node.shortName ?? null,
      years: node.years ?? null,
      branch: node.branch ?? null,
      usBranch: node.usBranch ?? null,
      generation: node.gen ?? null,
      position: Array.isArray(node.pos) ? node.pos : null,
      size: node.size ?? null,
      place: node.place ?? null,
      proof: node.proof ?? null,
      summary: node.summary ?? null,
      avatar: avatar?.legacyAssetPath ?? null,
      scanIds: nodeScans,
      facts: Array.isArray(node.facts) ? clone(node.facts) : [],
      publicVisibility: "public",
      evidenceMediaVisibility: nodeScans.length > 0 ? "mixed_by_scan" : null,
    });
  }

  if (duplicateNodeIds.length > 0) {
    addIssue(errors, "duplicate_node_ids", "NODES contains duplicate ids", {
      ids: unique(duplicateNodeIds).sort(),
    });
  }

  const edgeKeys = new Map();
  const normalizedEdges = [];
  for (const edge of edges) {
    const source = edge?.source;
    const target = edge?.target;
    if (!source || !target) {
      addIssue(errors, "edge_without_endpoints", "EDGES contains an edge without source/target", { edge });
      continue;
    }
    if (!nodeIds.has(source) || !nodeIds.has(target)) {
      addIssue(errors, "orphan_edge", "EDGES contains a reference to an unknown node", { edge });
    }
    if (source === target) {
      addIssue(errors, "self_edge", "EDGES contains a self-reference", { edge });
    }
    const type = edge.type ?? null;
    const symmetric = type === "spouse" || type === "sibling";
    const pair = symmetric ? [source, target].sort() : [source, target];
    const key = `${pair[0]}|${pair[1]}|${type}`;
    if (edgeKeys.has(key)) {
      addIssue(warnings, "duplicate_edge", "EDGES contains a duplicate logical edge", { edge, firstIndex: edgeKeys.get(key) });
    } else {
      edgeKeys.set(key, normalizedEdges.length);
    }
    normalizedEdges.push({
      source,
      target,
      type,
      proof: edge.proof ?? null,
      note: edge.note ?? null,
      publicVisibility: "public",
      evidenceVisibility: edge.proof === "doc" ? "family" : null,
    });
  }

  const normalizedScans = Object.entries(scans).map(([legacyId, scan]) => {
    const classification = classifyScan(legacyId, scan);
    const media = normalizeMediaReference(scan.file, "scan", classification.visibility);
    if (media) assetReferences.push({ ...media, scanId: legacyId, ...classification });
    return {
      legacyId,
      file: scan.file ?? null,
      title: scan.title ?? null,
      caption: scan.caption ?? null,
      ...classification,
    };
  });

  const timelines = Object.entries(chrono.CURATED_TIMELINES ?? {}).map(([personId, timeline]) => {
    if (!nodeIds.has(personId)) {
      addIssue(warnings, "timeline_without_person", `Timeline has no matching node: ${personId}`, { personId });
    }
    for (const stop of timeline.stops ?? []) {
      if (!chrono.CITIES?.[stop.city]) {
        addIssue(errors, "timeline_unknown_city", `Timeline references unknown city: ${stop.city}`, { personId, stop });
      }
    }
    return { personId, ...clone(timeline), visibility: "public" };
  });

  return {
    nodes: normalizedNodes,
    edges: normalizedEdges,
    scans: normalizedScans,
    branches: clone(data.BRANCHES ?? {}),
    familyPalette: clone(data.FAMILY_PALETTE ?? {}),
    usBranches: clone(data.US_BRANCHES ?? {}),
    edgeTypes: clone(data.EDGE_TYPES ?? {}),
    generations: clone(data.GENERATIONS ?? []),
    lifeMeta: clone(data.LIFE_META ?? {}),
    cities: clone(chrono.CITIES ?? {}),
    milestones: clone(chrono.GLOBAL_MILESTONES ?? []),
    migrations: timelines,
    publicPolicy: PUBLIC_MEDIA_POLICY,
    counts: {
      nodes: normalizedNodes.length,
      uniqueNodeIds: nodeIds.size,
      edges: normalizedEdges.length,
      scans: normalizedScans.length,
      lifeMeta: Object.keys(data.LIFE_META ?? {}).length,
      cities: Object.keys(chrono.CITIES ?? {}).length,
      milestones: (chrono.GLOBAL_MILESTONES ?? []).length,
      migrationTimelines: timelines.length,
      migrationStops: timelines.reduce((sum, item) => sum + (item.stops?.length ?? 0), 0),
      publicScans: normalizedScans.filter((scan) => scan.visibility === "public").length,
      protectedEvidenceScans: normalizedScans.filter((scan) => scan.visibility === "family").length,
    },
    assetReferences,
    errors,
    warnings,
  };
}

function makeMarkdownReport(snapshot, assetReport, sourceHashes) {
  const lines = [
    "# Family Atlas — legacy reconciliation report",
    "",
    `Generated: ${new Date().toISOString()}`,
    "",
    "## Source snapshot",
    "",
    "- Data: `FAMILY/data.js` — SHA-256 `" + sourceHashes.data + "`",
    "- Chronology: `FAMILY/chrono.js` — SHA-256 `" + sourceHashes.chrono + "`",
    "- Analyzer mode: read-only; no database or Docker access",
    "",
    "## Public/private policy",
    "",
    "- People, biographies, relationships, facts, migration routes and timeline are public by default.",
    "- Avatar/portrait media is public by default unless an administrator changes its visibility.",
    "- Ordinary portraits and family photographs are `public` by default.",
    "- Documents and evidence artifacts are `family` visibility by default.",
    "- Scan titles, captions and explanatory text inherit the visibility of the related media.",
    "",
    "## Counts",
    "",
    ...Object.entries(snapshot.counts).map(([key, value]) => `- ${key}: ${value}`),
    `- asset files on disk: ${assetReport.totalFiles}`,
    `- asset bytes on disk: ${assetReport.totalBytes}`,
    `- referenced asset files: ${assetReport.referencedFiles.length}`,
    `- unreferenced asset files: ${assetReport.unreferencedFiles.length}`,
    "",
    "## Errors",
    "",
    ...(snapshot.errors.length === 0 ? ["- None"] : snapshot.errors.map((item) => `- **${item.code}**: ${item.message}`)),
    "",
    "## Warnings",
    "",
    ...(snapshot.warnings.length === 0 ? ["- None"] : snapshot.warnings.map((item) => `- **${item.code}**: ${item.message}`)),
    "",
    "## Next import decisions",
    "",
    "1. Review every error before creating SQL migrations.",
    "2. Review unreferenced assets and decide whether to archive or import them.",
    "3. Confirm public visibility of living-person avatars individually.",
    "4. Keep all scan/evidence originals outside public URLs and serve them through authorization.",
    "5. Use `normalized/legacy-snapshot.json` as an import input only after this report is approved.",
    "",
  ];
  return lines.join("\n");
}

async function main() {
  await fs.mkdir(normalizedRoot, { recursive: true });
  await fs.mkdir(reportsRoot, { recursive: true });

  const [dataSource, chronoSource] = await Promise.all([
    readText(legacyDataPath),
    readText(legacyChronoPath),
  ]);
  const data = evaluateDataModule(dataSource, legacyDataPath);
  const chrono = evaluateChronoModule(chronoSource, data, legacyChronoPath);
  const analysis = analyzeData(data, chrono);
  const assetReport = await inspectAssets(analysis.assetReferences, analysis);
  const sourceHashes = { data: hash(dataSource), chrono: hash(chronoSource) };

  const normalizedSnapshot = {
    schemaVersion: 1,
    generatedAt: new Date().toISOString(),
    source: {
      root: "FAMILY",
      dataFile: "FAMILY/data.js",
      chronoFile: "FAMILY/chrono.js",
      hashes: sourceHashes,
    },
    publicPolicy: PUBLIC_MEDIA_POLICY,
    counts: analysis.counts,
    branches: analysis.branches,
    familyPalette: analysis.familyPalette,
    usBranches: analysis.usBranches,
    edgeTypes: analysis.edgeTypes,
    generations: analysis.generations,
    cities: analysis.cities,
    milestones: analysis.milestones,
    nodes: analysis.nodes,
    edges: analysis.edges,
    scans: analysis.scans,
    lifeMeta: analysis.lifeMeta,
    migrations: analysis.migrations,
    assets: assetReport,
  };

  await Promise.all([
    fs.writeFile(path.join(normalizedRoot, "legacy-snapshot.json"), `${JSON.stringify(normalizedSnapshot, null, 2)}\n`),
    fs.writeFile(path.join(reportsRoot, "legacy-reconciliation.json"), `${JSON.stringify({
      generatedAt: normalizedSnapshot.generatedAt,
      source: normalizedSnapshot.source,
      counts: normalizedSnapshot.counts,
      errors: analysis.errors,
      warnings: analysis.warnings,
      assets: assetReport,
      publicPolicy: PUBLIC_MEDIA_POLICY,
    }, null, 2)}\n`),
    fs.writeFile(path.join(reportsRoot, "legacy-reconciliation.md"), makeMarkdownReport(analysis, assetReport, sourceHashes)),
  ]);

  console.log(JSON.stringify({
    status: analysis.errors.length === 0 ? "ok" : "failed_validation",
    counts: analysis.counts,
    assetFiles: assetReport.totalFiles,
    errors: analysis.errors.length,
    warnings: analysis.warnings.length,
    outputs: [
      path.join(normalizedRoot, "legacy-snapshot.json"),
      path.join(reportsRoot, "legacy-reconciliation.json"),
      path.join(reportsRoot, "legacy-reconciliation.md"),
    ],
  }, null, 2));

  if (analysis.errors.length > 0) process.exitCode = 2;
}

await main();
