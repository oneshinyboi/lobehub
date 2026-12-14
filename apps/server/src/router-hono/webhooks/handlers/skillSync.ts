import debug from 'debug';
import type { Context } from 'hono';

import { getServerDB } from '@/database/core/db-adaptor';
import { resolveSyncToken, touchSyncCredential } from '@/database/models/skillSyncCredential';
import { applySkillSyncPush, parseGitHubPushPayload } from '@/server/services/skill/skillSync';

const log = debug('lobe-server:skill-sync-webhook');

const bearerToken = (authorization?: string): string | null => {
  if (!authorization) return null;
  const match = /^Bearer\s+(\S+)$/i.exec(authorization.trim());
  return match?.[1] ?? null;
};

/**
 * GitHub Action push delivery for git-synced skills.
 *
 * The only authority is the sync token in `Authorization: Bearer <token>` —
 * never a query parameter or a body field, because those leak into logs and
 * browser history and have no session to fall back on.
 */
export const skillSyncWebhook = async (c: Context) => {
  const token = bearerToken(c.req.header('authorization'));
  if (!token) return c.json({ error: 'Unauthorized' }, 401);

  const db = await getServerDB();
  const credential = await resolveSyncToken(db, token);
  if (!credential) return c.json({ error: 'Unauthorized' }, 401);

  let body: unknown;
  try {
    body = await c.req.json();
  } catch {
    return c.json({ error: 'Invalid GitHub push payload' }, 400);
  }

  const push = parseGitHubPushPayload(body);
  if (!push) return c.json({ error: 'Invalid GitHub push payload' }, 400);

  await touchSyncCredential(db, credential.credentialId);

  try {
    const results = await applySkillSyncPush({ credential, db, push });
    return c.json({ results }, 200);
  } catch (error) {
    log('failed to process push for credential %s: %O', credential.credentialId, error);
    return c.json({ error: error instanceof Error ? error.message : String(error) }, 500);
  }
};
