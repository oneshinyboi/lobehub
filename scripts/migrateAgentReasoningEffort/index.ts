/**
 * One-time backfill: move the old user-level, per-model reasoning pick
 * (`ai_models.config.chatConfig.reasoningEffort/reasoningMode`) onto every agent
 * that uses that model (`agents.chat_config`).
 *
 * Reasoning effort now lives in each agent's own config. For each agent:
 * - copy `reasoningEffort` / `reasoningMode` from the owner's personal
 *   `ai_models` row for the agent's `(model, provider)`, when one exists;
 * - clear both fields otherwise, so a stale pre-migration agent value cannot
 *   resurface now that the agent config is authoritative.
 *
 * Topic pins (`topics.metadata.reasoningConfig`) are left untouched.
 *
 * Run this **before deploying** the change that reads agent reasoning fields:
 * the previous app ignored those fields, so until the backfill clears stale
 * values a leftover pre-migration agent pick could surface after the deploy.
 * Once the new version can write agent picks, do not re-run — it would copy
 * the old model default over them.
 *
 * Safe to resume after an interruption (`--cursor=<last printed id>`) and a
 * fresh run before any new-version writes finds nothing left to change — every
 * write is guarded by the fields it read. Dry-run by default; pass --apply to
 * write. Batched by `agents.id`.
 *
 *   bun scripts/migrateAgentReasoningEffort/index.ts
 *   bun scripts/migrateAgentReasoningEffort/index.ts --apply [--batch-size=200] [--cursor=<id>]
 */
import pg from 'pg';

import { backfillAgentChatConfig, pickModelChatConfig } from './transform';

const { Pool } = pg;

const DEFAULT_BATCH_SIZE = 200;

const argValue = (name: string) => {
  const prefix = `--${name}=`;
  const arg = process.argv.find((item) => item.startsWith(prefix));
  return arg ? arg.slice(prefix.length) : undefined;
};

const apply = process.argv.includes('--apply');
const batchArg = argValue('batch-size');
const batchSize = batchArg ? Number.parseInt(batchArg, 10) : DEFAULT_BATCH_SIZE;
const startCursor = argValue('cursor') ?? '';

if (!Number.isInteger(batchSize) || batchSize < 1 || batchSize > 2000) {
  throw new Error('--batch-size must be an integer between 1 and 2000');
}

const connectionString = process.env.DATABASE_URL;
if (!connectionString) throw new Error('DATABASE_URL is required');

const pool = new Pool({ connectionString });

interface AgentRow {
  chat_config: unknown;
  id: string;
  model: string | null;
  provider: string | null;
}

interface ModelConfigRow {
  agent_id: string;
  config: unknown;
}

const run = async () => {
  let cursor = startCursor;
  let scanned = 0;
  let affected = 0;
  let updated = 0;

  console.log(`--- migrateAgentReasoningEffort ---`);
  console.log(`Mode: ${apply ? 'apply' : 'dry-run'}`);
  console.log(`Batch size: ${batchSize}`);

  for (;;) {
    const client = await pool.connect();

    let rows: AgentRow[] = [];

    try {
      await client.query('BEGIN');

      const result = await client.query<AgentRow>(
        `SELECT id, chat_config, model, provider
         FROM agents
         WHERE id > $1
         ORDER BY id
         LIMIT $2
         FOR UPDATE SKIP LOCKED`,
        [cursor, batchSize],
      );
      rows = result.rows;
      scanned += rows.length;

      if (rows.length === 0) {
        await client.query('COMMIT');
        break;
      }

      const modelResult = await client.query<ModelConfigRow>(
        `SELECT a.id AS agent_id, m.config AS config
         FROM agents a
         JOIN ai_models m
           ON m.id = a.model
          AND m.provider_id = a.provider
          AND m.user_id = a.user_id
          AND m.workspace_id IS NULL
         WHERE a.id = ANY($1::text[])`,
        [rows.map((row) => row.id)],
      );
      const modelChatConfigByAgent = new Map(
        modelResult.rows.map((row) => [row.agent_id, pickModelChatConfig(row.config)]),
      );

      for (const row of rows) {
        const result = backfillAgentChatConfig(row.chat_config, modelChatConfigByAgent.get(row.id));
        if (!result.changed) continue;
        affected += 1;

        if (apply && result.next !== undefined) {
          await client.query(`UPDATE agents SET chat_config = $2::jsonb WHERE id = $1`, [
            row.id,
            result.next === null ? null : JSON.stringify(result.next),
          ]);
          updated += 1;
        }
      }

      await client.query('COMMIT');
      cursor = rows.at(-1)!.id;
    } catch (error) {
      await client.query('ROLLBACK');
      throw error;
    } finally {
      client.release();
    }

    console.log(`scanned=${scanned} affected=${affected} updated=${updated} cursor=${cursor}`);

    if (rows.length < batchSize) break;
  }

  console.log(
    apply
      ? `Done. scanned=${scanned} affected=${affected} updated=${updated}`
      : `Dry run. scanned=${scanned} affected=${affected} (pass --apply to write)`,
  );
};

run()
  .catch((error) => {
    console.error(error);
    process.exitCode = 1;
  })
  .finally(async () => {
    await pool.end();
  });
