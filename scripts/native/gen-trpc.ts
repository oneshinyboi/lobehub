#!/usr/bin/env bun
/**
 * Generates the Go tRPC contract for the native desktop app:
 *
 *   apps/desktop-mygo/internal/trpc/inventory.gen.json
 *   apps/desktop-mygo/internal/trpc/inventory.gen.go
 *   apps/desktop-mygo/internal/trpc/router_source.sha256
 *
 * Run from the repository root where node_modules is installed:
 *
 *   NODE_ENV=test bun scripts/native/gen-trpc.ts
 *
 * The generator enumerates the lambda tRPC router with the same router object
 * the server uses (NODE_ENV=test avoids production env checks at import time)
 * and converts each procedure's zod input parser to JSON Schema.
 *
 * It also records a sha256 fingerprint of the router sources: for every .ts
 * file under apps/server/src/routers/lambda, packages/trpc/src/lambda,
 * packages/business-server/src/lambda-routers and selfhosted/server/routers,
 * sorted by repository-relative path, the hash receives the path bytes, a NUL
 * byte, the file bytes, and a NUL byte.
 *
 * Output is deterministic: rerunning on an unchanged tree rewrites identical
 * bytes. The inventory JSON is formatted with the repository's prettier config
 * so the committed file passes the pre-commit hooks unchanged.
 */
import { createHash } from 'node:crypto';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const scriptDir = path.dirname(fileURLToPath(import.meta.url));
const repoRoot = path.resolve(scriptDir, '../..');
const trpcDir = path.join(repoRoot, 'apps/desktop-mygo/internal/trpc');

const SOURCE_DIRS = [
  'apps/server/src/routers/lambda',
  'packages/trpc/src/lambda',
  'packages/business-server/src/lambda-routers',
  'selfhosted/server/routers',
];

// Must be set before the router module (and the server env it imports) loads.
process.env.NODE_ENV = 'test';
process.chdir(repoRoot);

interface ProcedureRow {
  inputSchema?: unknown;
  kind: 'mutation' | 'query' | 'subscription';
  name: string;
}

function walkTsFiles(dir: string): string[] {
  const files: string[] = [];
  const walk = (abs: string, rel: string): void => {
    for (const entry of fs.readdirSync(abs, { withFileTypes: true })) {
      const childAbs = path.join(abs, entry.name);
      const childRel = rel ? `${rel}/${entry.name}` : entry.name;
      if (entry.isDirectory()) {
        walk(childAbs, childRel);
      } else if (entry.isFile() && entry.name.endsWith('.ts')) {
        files.push(childRel);
      }
    }
  };
  walk(path.join(repoRoot, dir), dir);
  return files;
}

function computeSourceFingerprint(): { files: number; sha256: string } {
  const files = SOURCE_DIRS.flatMap((dir) => walkTsFiles(dir)).sort();
  const hash = createHash('sha256');
  for (const rel of files) {
    hash.update(rel, 'utf8');
    hash.update(Buffer.from([0]));
    hash.update(fs.readFileSync(path.join(repoRoot, rel)));
    hash.update(Buffer.from([0]));
  }
  return { files: files.length, sha256: hash.digest('hex') };
}

function mergeInputSchemas(schemas: unknown[]): unknown {
  if (schemas.length === 1) return schemas[0];
  const isObjectSchema = (schema: any): boolean =>
    Boolean(
      schema &&
      schema.type === 'object' &&
      schema.properties &&
      typeof schema.properties === 'object' &&
      !Array.isArray(schema.properties),
    );
  if (schemas.every((schema) => isObjectSchema(schema))) {
    const properties: Record<string, unknown> = {};
    const required = new Set<string>();
    for (const schema of schemas as any[]) {
      Object.assign(properties, schema.properties);
      for (const key of (schema.required ?? []) as string[]) required.add(key);
    }
    const merged: Record<string, unknown> = { ...(schemas[0] as object), properties };
    if (required.size > 0) {
      merged.required = [...required].sort();
    } else {
      delete merged.required;
    }
    if ((schemas as any[]).every((schema) => schema.additionalProperties === false)) {
      merged.additionalProperties = false;
    } else {
      delete merged.additionalProperties;
    }
    return merged;
  }
  return { allOf: schemas };
}

async function loadPrettier() {
  try {
    const prettierModule = await import('prettier');
    return prettierModule.default ?? prettierModule;
  } catch (error) {
    console.error(
      'gen-trpc: cannot load prettier from the repository node_modules; install dependencies first (for example run .loop/init.sh)',
    );
    throw error;
  }
}

async function loadZod() {
  try {
    return (await import('zod')).z;
  } catch (error) {
    console.error(
      'gen-trpc: cannot load zod from the repository node_modules; install dependencies first (for example run .loop/init.sh)',
    );
    throw error;
  }
}

async function main(): Promise<void> {
  const z = await loadZod();
  const prettier = await loadPrettier();

  let lambdaRouter: any;
  try {
    ({ lambdaRouter } = await import('../../apps/server/src/routers/lambda/index.ts'));
  } catch (error) {
    console.error('gen-trpc: cannot load apps/server/src/routers/lambda/index.ts');
    throw error;
  }

  const procedureMap = lambdaRouter?._def?.procedures as Record<string, any> | undefined;
  if (!procedureMap || typeof procedureMap !== 'object') {
    throw new Error('gen-trpc: lambdaRouter._def.procedures is not available');
  }

  const schemaOptions = {
    // Clients send the zod input shape, before output transforms run.
    io: 'input' as const,
    unrepresentable: ({ zodSchema }: { zodSchema?: any }) => {
      const type = zodSchema?._zod?.def?.type;
      if (type === 'date') {
        return {
          type: 'string',
          format: 'date-time',
          description: 'SuperJSON Date (ISO 8601 string)',
        };
      }
      if (type === 'undefined') {
        return {
          type: 'null',
          description: 'SuperJSON undefined (JSON null with superjson meta)',
        };
      }
      // Custom zod types cannot be expressed in JSON Schema; allow any JSON value.
      return {};
    },
  };

  const procedures: ProcedureRow[] = [];
  for (const name of Object.keys(procedureMap).sort()) {
    const def = procedureMap[name]?._def;
    if (!def) throw new Error(`gen-trpc: procedure ${name} has no definition`);
    const kind = def.type;
    if (kind !== 'query' && kind !== 'mutation' && kind !== 'subscription') {
      throw new Error(`gen-trpc: procedure ${name} has unsupported kind ${String(kind)}`);
    }
    const inputs = (def.inputs ?? []) as unknown[];
    const row: ProcedureRow = { name, kind };
    if (inputs.length > 0) {
      const schemas = inputs.map((input) => z.toJSONSchema(input as any, schemaOptions as any));
      row.inputSchema = mergeInputSchemas(schemas);
    }
    procedures.push(row);
  }

  const counts = {
    total: procedures.length,
    query: procedures.filter((procedure) => procedure.kind === 'query').length,
    mutation: procedures.filter((procedure) => procedure.kind === 'mutation').length,
    subscription: procedures.filter((procedure) => procedure.kind === 'subscription').length,
    withInput: procedures.filter((procedure) => procedure.inputSchema !== undefined).length,
  };

  const fingerprint = computeSourceFingerprint();

  const inventory = {
    sourceFingerprint: fingerprint.sha256,
    counts,
    procedures,
  };

  fs.mkdirSync(trpcDir, { recursive: true });
  const inventoryPath = path.join(trpcDir, 'inventory.gen.json');
  const prettierConfig = (await prettier.resolveConfig(inventoryPath)) ?? {};
  const inventoryJSON = await prettier.format(JSON.stringify(inventory), {
    ...prettierConfig,
    parser: 'json',
  });
  const generatedGo = `// Code generated by scripts/native/gen-trpc.ts; DO NOT EDIT.

package trpc

import _ "embed"

// RouterSourceFingerprint is the sha256 of the lambda router TypeScript sources
// (apps/server/src/routers/lambda and packages/trpc/src/lambda) when the
// inventory was generated.
const RouterSourceFingerprint = "${fingerprint.sha256}"

// Procedure counts of the generated inventory.
const TotalProcedureCount = ${counts.total}
const QueryProcedureCount = ${counts.query}
const MutationProcedureCount = ${counts.mutation}
const SubscriptionProcedureCount = ${counts.subscription}
const WithInputProcedureCount = ${counts.withInput}

// generatedInventoryJSON is the committed procedure inventory.
//
//go:embed inventory.gen.json
var generatedInventoryJSON []byte
`;

  fs.writeFileSync(inventoryPath, inventoryJSON);
  fs.writeFileSync(path.join(trpcDir, 'inventory.gen.go'), generatedGo);
  fs.writeFileSync(path.join(trpcDir, 'router_source.sha256'), `${fingerprint.sha256}\n`);

  console.log(
    `gen-trpc: generated ${counts.total} procedures (${counts.query} queries, ${counts.mutation} mutations, ${counts.subscription} subscriptions; ${counts.withInput} with input schema) from ${fingerprint.files} source files; source sha256 ${fingerprint.sha256}`,
  );
}

await main();
