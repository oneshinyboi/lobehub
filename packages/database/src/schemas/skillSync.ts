import type { SkillSyncDeliveryStatus } from '@lobechat/types';
import { index, pgTable, text, uniqueIndex, varchar } from 'drizzle-orm/pg-core';

import { createNanoId } from '../utils/idGenerator';
import { createdAt, timestamptz, updatedAt } from './_helpers';
import { agentSkills } from './agentSkill';
import { users } from './user';
import { workspaces } from './workspace';

/**
 * Bearer tokens that let a GitHub push authenticate to LobeHub as the person
 * who installed the skills it wants to update.
 *
 * Security shape:
 * - Only `sha256(token)` is stored. The plaintext is shown once, in the reply
 *   to the mint, and cannot be recovered afterwards.
 * - Ownership is `user_id` + nullable `workspace_id`, as for every content
 *   table: a personal credential carries `workspace_id NULL`, a workspace one
 *   carries that workspace's id. Resolution always answers with the stored
 *   owner, never with a caller-supplied one.
 * - Revocation stamps `revoked_at` instead of deleting the row, so the record
 *   of a token that stopped working survives for audit.
 */
export const skillSyncCredentials = pgTable(
  'skill_sync_credentials',
  {
    id: text('id')
      .$defaultFn(() => createNanoId(16)())
      .notNull()
      .primaryKey(),

    userId: text('user_id')
      .references(() => users.id, { onDelete: 'cascade' })
      .notNull(),
    workspaceId: text('workspace_id').references(() => workspaces.id, { onDelete: 'cascade' }),

    /** Human label so an owner can tell two tokens apart. Never secret. */
    label: text('label').notNull(),

    /** `sha256(token)` as 64 hex characters; the plaintext token is never stored. */
    tokenHash: varchar('token_hash', { length: 64 }).notNull().unique(),

    lastUsedAt: timestamptz('last_used_at'),
    revokedAt: timestamptz('revoked_at'),

    createdAt: createdAt(),
    updatedAt: updatedAt(),
  },
  (t) => [
    index('skill_sync_credentials_user_id_idx').on(t.userId),
    index('skill_sync_credentials_workspace_id_idx').on(t.workspaceId),
  ],
);

/**
 * One row per skill a GitHub push delivery touched (or intentionally ignored).
 *
 * The unique key makes a redelivered push idempotent: the same repository,
 * branch, commit and skill is recorded only once, so an Action retry cannot
 * apply the update twice.
 */
export const skillSyncDeliveries = pgTable(
  'skill_sync_deliveries',
  {
    id: text('id')
      .$defaultFn(() => createNanoId(16)())
      .notNull()
      .primaryKey(),

    credentialId: text('credential_id')
      .references(() => skillSyncCredentials.id, { onDelete: 'cascade' })
      .notNull(),
    userId: text('user_id')
      .references(() => users.id, { onDelete: 'cascade' })
      .notNull(),
    workspaceId: text('workspace_id').references(() => workspaces.id, { onDelete: 'cascade' }),

    /** `owner/name`, lowercased. */
    repo: text('repo').notNull(),
    /** Branch name without the `refs/heads/` prefix. */
    ref: text('ref').notNull(),
    /** The received `after` commit; kept verbatim even when ignored as malformed. */
    commit: text('commit').notNull(),
    skillId: text('skill_id').references(() => agentSkills.id, { onDelete: 'cascade' }),

    status: text('status').$type<SkillSyncDeliveryStatus>().notNull(),
    error: text('error'),

    createdAt: createdAt(),
  },
  (t) => [
    uniqueIndex('skill_sync_deliveries_repo_ref_commit_skill_id_unique').on(
      t.repo,
      t.ref,
      t.commit,
      t.skillId,
    ),
    index('skill_sync_deliveries_credential_id_idx').on(t.credentialId),
    index('skill_sync_deliveries_user_id_idx').on(t.userId),
    index('skill_sync_deliveries_workspace_id_idx').on(t.workspaceId),
    index('skill_sync_deliveries_skill_id_idx').on(t.skillId),
  ],
);

export type NewSkillSyncCredential = typeof skillSyncCredentials.$inferInsert;
export type SkillSyncCredentialRecord = typeof skillSyncCredentials.$inferSelect;
export type NewSkillSyncDelivery = typeof skillSyncDeliveries.$inferInsert;
export type SkillSyncDeliveryRecord = typeof skillSyncDeliveries.$inferSelect;
