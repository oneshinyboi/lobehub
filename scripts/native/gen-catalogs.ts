#!/usr/bin/env bun
/**
 * Generates the embedded catalogs for the native desktop app:
 *
 *   apps/desktop-mygo/internal/catalogs/model_catalog.gen.json
 *   apps/desktop-mygo/internal/catalogs/tool_catalog.gen.json
 *   apps/desktop-mygo/internal/catalogs/catalogs.gen.go
 *   apps/desktop-mygo/internal/catalogs/catalog_sources.sha256
 *
 * Run from the repository root where node_modules is installed:
 *
 *   bun scripts/native/gen-catalogs.ts
 *
 * The model catalog is read through the TypeScript exports of packages/model-bank:
 * LOBE_DEFAULT_MODEL_LIST from the aiModels index and the provider cards of
 * getDefaultModelProviderList() from the modelProviders index.
 *
 * The tool catalog records every packages/builtin-tool-* package directory as a
 * package record holding the BuiltinToolManifest objects the package exports.
 * Each package's non-test manifest modules are imported through Bun and every
 * exported value shaped like a BuiltinToolManifest (a non-empty identifier and
 * an api list) is recorded. A package that exports no manifest — for example
 * builtin-tool-claude-code, which is adapter-backed — is recorded with an empty
 * manifest list; no manifest is fabricated for it.
 *
 * The source fingerprint is a sha256 over the sorted repository-relative paths
 * and bytes of every file under packages/model-bank/src and, for every
 * packages/builtin-tool-* package directory (a directory under packages/ with
 * the prefix and a package.json), every file under its src plus its
 * package.json: for each file, the hash receives the path bytes, a NUL byte,
 * the file bytes, and a NUL byte.
 *
 * Output is deterministic: keys are sorted, packages are sorted by directory
 * name and their manifests by export name (then module path), and rerunning on
 * an unchanged tree rewrites identical bytes. The JSON assets are formatted
 * with the repository's prettier config so the committed files pass the
 * pre-commit hooks unchanged.
 */
import { createHash } from 'node:crypto';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const scriptDir = path.dirname(fileURLToPath(import.meta.url));
const repoRoot = path.resolve(scriptDir, '../..');
const catalogsDir = path.join(repoRoot, 'apps/desktop-mygo/internal/catalogs');

const MODEL_BANK_SOURCE_DIR = 'packages/model-bank/src';
const PACKAGES_DIR = 'packages';
const BUILTIN_TOOL_DIR_PREFIX = 'builtin-tool-';

process.chdir(repoRoot);

interface BuiltinToolManifestShape {
  [key: string]: unknown;
  api: unknown[];
  identifier: string;
}

interface ManifestRow {
  exportName: string;
  identifier: string;
  manifest: BuiltinToolManifestShape;
  module: string;
}

interface PackageRow {
  manifests: ManifestRow[];
  package: string;
  path: string;
}

function compareStrings(a: string, b: string): number {
  if (a < b) return -1;
  if (a > b) return 1;
  return 0;
}

function walkFiles(relDir: string): string[] {
  const files: string[] = [];
  const walk = (abs: string, rel: string): void => {
    const entries = fs
      .readdirSync(abs, { withFileTypes: true })
      .sort((a, b) => compareStrings(a.name, b.name));
    for (const entry of entries) {
      const childAbs = path.join(abs, entry.name);
      const childRel = `${rel}/${entry.name}`;
      if (entry.isDirectory()) {
        walk(childAbs, childRel);
      } else if (entry.isFile()) {
        files.push(childRel);
      }
    }
  };
  walk(path.join(repoRoot, relDir), relDir);
  return files;
}

/** A builtin tool package is a packages/builtin-tool-* directory with a package.json. */
function listBuiltinToolPackages(): string[] {
  const packagesDir = path.join(repoRoot, PACKAGES_DIR);
  return fs
    .readdirSync(packagesDir, { withFileTypes: true })
    .filter(
      (entry) =>
        entry.isDirectory() &&
        entry.name.startsWith(BUILTIN_TOOL_DIR_PREFIX) &&
        fs.existsSync(path.join(packagesDir, entry.name, 'package.json')),
    )
    .map((entry) => entry.name)
    .sort(compareStrings);
}

/** The files the source fingerprint hashes, sorted by repository-relative path. */
function catalogSourceFiles(packages: string[]): string[] {
  const files = [
    ...walkFiles(MODEL_BANK_SOURCE_DIR),
    ...packages.flatMap((pkg) => [
      `${PACKAGES_DIR}/${pkg}/package.json`,
      ...walkFiles(`${PACKAGES_DIR}/${pkg}/src`),
    ]),
  ];
  return [...new Set(files)].sort(compareStrings);
}

function computeSourceFingerprint(packages: string[]): { files: number; sha256: string } {
  const files = catalogSourceFiles(packages);
  const hash = createHash('sha256');
  for (const rel of files) {
    hash.update(rel, 'utf8');
    hash.update(Buffer.from([0]));
    hash.update(fs.readFileSync(path.join(repoRoot, rel)));
    hash.update(Buffer.from([0]));
  }
  return { files: files.length, sha256: hash.digest('hex') };
}

function isManifest(value: unknown): value is BuiltinToolManifestShape {
  if (!value || typeof value !== 'object' || Array.isArray(value)) return false;
  const candidate = value as Record<string, unknown>;
  return (
    typeof candidate.identifier === 'string' &&
    candidate.identifier.length > 0 &&
    Array.isArray(candidate.api)
  );
}

/**
 * The modules of a builtin-tool package that can export a BuiltinToolManifest:
 * manifest modules (manifest.ts, manifest.desktop.ts, manifest/base.ts, ...)
 * and modules that reference the BuiltinToolManifest type (for example
 * goal/src/report.ts and webhook/src/delivery.ts).
 */
function manifestModules(pkg: string): string[] {
  return walkFiles(`${PACKAGES_DIR}/${pkg}/src`).filter((rel) => {
    if (!rel.endsWith('.ts')) return false;
    if (rel.endsWith('.d.ts') || rel.endsWith('.test.ts') || rel.endsWith('.spec.ts')) {
      return false;
    }
    const base = path.posix.basename(rel);
    if (/^manifest(\..+)?\.ts$/.test(base)) return true;
    return fs.readFileSync(path.join(repoRoot, rel), 'utf8').includes('BuiltinToolManifest');
  });
}

async function loadPackageManifests(pkg: string): Promise<ManifestRow[]> {
  const rows: ManifestRow[] = [];
  for (const rel of manifestModules(pkg)) {
    let module: Record<string, unknown>;
    try {
      module = await import(path.join(repoRoot, rel));
    } catch (error) {
      console.error(`gen-catalogs: cannot load manifest module ${rel}`);
      throw error;
    }
    for (const [exportName, value] of Object.entries(module)) {
      if (!isManifest(value)) continue;
      rows.push({ exportName, identifier: value.identifier, manifest: value, module: rel });
    }
  }
  rows.sort(
    (a, b) => compareStrings(a.exportName, b.exportName) || compareStrings(a.module, b.module),
  );
  return rows;
}

function toJsonValue(value: unknown): unknown {
  return structuredClone(value);
}

function sortKeys(value: unknown): unknown {
  if (Array.isArray(value)) return value.map((item) => sortKeys(item));
  if (value && typeof value === 'object') {
    const sorted: Record<string, unknown> = {};
    for (const key of Object.keys(value as Record<string, unknown>).sort(compareStrings)) {
      sorted[key] = sortKeys((value as Record<string, unknown>)[key]);
    }
    return sorted;
  }
  return value;
}

/** Canonical JSON value: JSON types only, object keys sorted recursively. */
function canonicalize(value: unknown): unknown {
  return sortKeys(toJsonValue(value));
}

async function loadPrettier() {
  try {
    const prettierModule = await import('prettier');
    return prettierModule.default ?? prettierModule;
  } catch (error) {
    console.error(
      'gen-catalogs: cannot load prettier from the repository node_modules; install dependencies first (for example run .loop/init.sh)',
    );
    throw error;
  }
}

async function main(): Promise<void> {
  const prettier = await loadPrettier();

  const packages = listBuiltinToolPackages();
  if (packages.length === 0) {
    throw new Error('gen-catalogs: no packages/builtin-tool-* package directories found');
  }

  const aiModelsModule = await import(
    path.join(repoRoot, 'packages/model-bank/src/aiModels/index.ts')
  );
  const modelList: unknown = aiModelsModule.LOBE_DEFAULT_MODEL_LIST;
  if (!Array.isArray(modelList) || modelList.length === 0) {
    throw new Error('gen-catalogs: LOBE_DEFAULT_MODEL_LIST is missing or empty');
  }

  const modelProvidersModule = await import(
    path.join(repoRoot, 'packages/model-bank/src/modelProviders/index.ts')
  );
  const getDefaultModelProviderList = modelProvidersModule.getDefaultModelProviderList;
  if (typeof getDefaultModelProviderList !== 'function') {
    throw new Error('gen-catalogs: getDefaultModelProviderList() is missing');
  }
  const providerList: unknown = getDefaultModelProviderList();
  if (!Array.isArray(providerList) || providerList.length === 0) {
    throw new Error('gen-catalogs: getDefaultModelProviderList() returned no provider cards');
  }

  const packageRows: PackageRow[] = [];
  for (const pkg of packages) {
    const manifests = await loadPackageManifests(pkg);
    packageRows.push({ manifests, package: pkg, path: `${PACKAGES_DIR}/${pkg}` });
  }
  const manifestRows = packageRows.flatMap((row) => row.manifests);
  const distinctIdentifiers = new Set(manifestRows.map((row) => row.identifier)).size;
  const manifestPackages = packageRows.filter((row) => row.manifests.length > 0).length;

  const fingerprint = computeSourceFingerprint(packages);

  const modelCounts = { models: modelList.length, providers: providerList.length };
  const toolCounts = {
    distinctIdentifiers,
    manifestPackages,
    manifests: manifestRows.length,
    packages: packageRows.length,
  };

  const modelCatalog = canonicalize({
    counts: modelCounts,
    models: modelList,
    providers: providerList,
    sourceFingerprint: fingerprint.sha256,
  });
  const toolCatalog = canonicalize({
    counts: toolCounts,
    packages: packageRows,
    sourceFingerprint: fingerprint.sha256,
  });

  fs.mkdirSync(catalogsDir, { recursive: true });
  const modelCatalogPath = path.join(catalogsDir, 'model_catalog.gen.json');
  const toolCatalogPath = path.join(catalogsDir, 'tool_catalog.gen.json');

  const formatJson = async (filePath: string, data: unknown): Promise<string> => {
    const prettierConfig = (await prettier.resolveConfig(filePath)) ?? {};
    return prettier.format(JSON.stringify(data), { ...prettierConfig, parser: 'json' });
  };

  const generatedGo = `// Code generated by scripts/native/gen-catalogs.ts; DO NOT EDIT.

package catalogs

import _ "embed"

// CatalogSourceFingerprint is the sha256 of the catalog TypeScript sources
// (packages/model-bank/src and every packages/builtin-tool-*/src and
// packages/builtin-tool-*/package.json) when the catalogs were generated.
const CatalogSourceFingerprint = "${fingerprint.sha256}"

// Catalog counts of the generated catalogs.
const ModelCardCount = ${modelCounts.models}
const ProviderCardCount = ${modelCounts.providers}
const ToolPackageCount = ${toolCounts.packages}
const ToolManifestPackageCount = ${toolCounts.manifestPackages}
const ToolManifestCount = ${toolCounts.manifests}
const ToolDistinctIdentifierCount = ${toolCounts.distinctIdentifiers}

// generatedModelCatalogJSON is the committed model-bank catalog.
//
//go:embed model_catalog.gen.json
var generatedModelCatalogJSON []byte

// generatedToolCatalogJSON is the committed builtin tool manifest catalog.
//
//go:embed tool_catalog.gen.json
var generatedToolCatalogJSON []byte
`;

  fs.writeFileSync(modelCatalogPath, await formatJson(modelCatalogPath, modelCatalog));
  fs.writeFileSync(toolCatalogPath, await formatJson(toolCatalogPath, toolCatalog));
  fs.writeFileSync(path.join(catalogsDir, 'catalogs.gen.go'), generatedGo);
  fs.writeFileSync(path.join(catalogsDir, 'catalog_sources.sha256'), `${fingerprint.sha256}\n`);

  console.log(
    `gen-catalogs: generated ${modelCounts.models} model cards and ${modelCounts.providers} provider cards; ${toolCounts.packages} tool packages (${toolCounts.manifestPackages} manifest-bearing, ${toolCounts.manifests} manifests, ${toolCounts.distinctIdentifiers} distinct identifiers) from ${fingerprint.files} source files; source sha256 ${fingerprint.sha256}`,
  );
}

await main();
