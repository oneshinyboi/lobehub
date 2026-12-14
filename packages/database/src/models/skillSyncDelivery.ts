import type { SkillSyncDeliveryStatus } from '@lobechat/types';
import { and, eq, isNull } from 'drizzle-orm';

import { skillSyncDeliveries } from '../schemas';
import type { SkillSyncDeliveryRecord } from '../schemas/skillSync';
import type { LobeChatDatabase } from '../type';
import { normalizeWorkspaceId } from '../utils/workspace';

/** The idempotency key a delivery is deduplicated on. */
export interface SkillSyncDeliveryKey {
  commit: string;
  ref: string;
  repo: string;
  skillId: string | null;
}

export interface RecordSkillSyncDeliveryInput {
  commit: string;
  credentialId: string;
  error?: string | null;
  ref: string;
  repo: string;
  skillId?: string | null;
  status: SkillSyncDeliveryStatus;
}

export interface RecordSkillSyncDeliveryResult {
  delivery: SkillSyncDeliveryRecord;
  /** False when the same (repo, ref, commit, skill) was already delivered. */
  inserted: boolean;
}

const keyWhere = (key: SkillSyncDeliveryKey) =>
  and(
    eq(skillSyncDeliveries.repo, key.repo),
    eq(skillSyncDeliveries.ref, key.ref),
    eq(skillSyncDeliveries.commit, key.commit),
    key.skillId === null
      ? isNull(skillSyncDeliveries.skillId)
      : eq(skillSyncDeliveries.skillId, key.skillId),
  );

/**
 * The delivery log of GitHub push syncs, scoped to the credential owner.
 *
 * Writes are insert-if-new on the delivery key: a second delivery of the same
 * push reports `inserted: false` and returns the row already recorded.
 */
export class SkillSyncDeliveryModel {
  private db: LobeChatDatabase;
  private userId: string;
  private workspaceId?: string;

  constructor(db: LobeChatDatabase, userId: string, workspaceId?: string) {
    this.db = db;
    this.userId = userId;
    this.workspaceId = workspaceId;
  }

  findByKey = async (key: SkillSyncDeliveryKey): Promise<SkillSyncDeliveryRecord | undefined> => {
    const [row] = await this.db.select().from(skillSyncDeliveries).where(keyWhere(key)).limit(1);
    return row;
  };

  record = async (input: RecordSkillSyncDeliveryInput): Promise<RecordSkillSyncDeliveryResult> => {
    const skillId = input.skillId ?? null;
    const existing = await this.findByKey({
      commit: input.commit,
      ref: input.ref,
      repo: input.repo,
      skillId,
    });
    if (existing) return { delivery: existing, inserted: false };

    const [inserted] = await this.db
      .insert(skillSyncDeliveries)
      .values({
        commit: input.commit,
        credentialId: input.credentialId,
        error: input.error ?? null,
        ref: input.ref,
        repo: input.repo,
        skillId,
        status: input.status,
        userId: this.userId,
        workspaceId: normalizeWorkspaceId(this.workspaceId),
      })
      .onConflictDoNothing({
        target: [
          skillSyncDeliveries.repo,
          skillSyncDeliveries.ref,
          skillSyncDeliveries.commit,
          skillSyncDeliveries.skillId,
        ],
      })
      .returning();

    if (inserted) return { delivery: inserted, inserted: true };

    const raced = await this.findByKey({
      commit: input.commit,
      ref: input.ref,
      repo: input.repo,
      skillId,
    });
    if (!raced) throw new Error('Skill sync delivery could not be recorded');

    return { delivery: raced, inserted: false };
  };
}
