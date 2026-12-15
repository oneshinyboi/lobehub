import type { SkillSyncDeliveryStatus, SkillSyncDeliverySummary } from '@lobechat/types';
import { and, desc, eq, isNull } from 'drizzle-orm';

import { agentSkills, skillSyncDeliveries } from '../schemas';
import type { SkillSyncDeliveryRecord } from '../schemas/skillSync';
import type { LobeChatDatabase } from '../type';
import { normalizeWorkspaceId } from '../utils/workspace';

/** Rows a delivery list returns when the caller does not ask for a limit. */
export const SKILL_SYNC_DELIVERY_DEFAULT_LIMIT = 50;
/** Largest page a delivery list will ever return. */
export const SKILL_SYNC_DELIVERY_MAX_LIMIT = 200;

export interface ListSkillSyncDeliveriesOptions {
  /** 1..{@link SKILL_SYNC_DELIVERY_MAX_LIMIT}; defaults to 50. */
  limit?: number;
}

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

  /**
   * The caller's own rows in the caller's scope, like the credential model:
   * a personal request sees rows with `workspace_id IS NULL`, a workspace
   * request sees the caller's rows in that workspace.
   */
  private owner = () => {
    const workspaceId = normalizeWorkspaceId(this.workspaceId);

    return and(
      eq(skillSyncDeliveries.userId, this.userId),
      workspaceId
        ? eq(skillSyncDeliveries.workspaceId, workspaceId)
        : isNull(skillSyncDeliveries.workspaceId),
    );
  };

  findByKey = async (key: SkillSyncDeliveryKey): Promise<SkillSyncDeliveryRecord | undefined> => {
    const [row] = await this.db.select().from(skillSyncDeliveries).where(keyWhere(key)).limit(1);
    return row;
  };

  /**
   * The caller's deliveries, newest first. Accepts either a limit number or
   * `{ limit }`; the value is clamped to 1..200 and defaults to 50. Each row
   * carries the joined `agent_skills.name` as `skillName` (null without one).
   */
  list = async (
    options: ListSkillSyncDeliveriesOptions | number = {},
  ): Promise<SkillSyncDeliverySummary[]> => {
    const requested = typeof options === 'number' ? options : options.limit;
    const limit = Number.isFinite(requested)
      ? Math.min(Math.max(Math.trunc(requested as number), 1), SKILL_SYNC_DELIVERY_MAX_LIMIT)
      : SKILL_SYNC_DELIVERY_DEFAULT_LIMIT;

    return this.db
      .select({
        commit: skillSyncDeliveries.commit,
        createdAt: skillSyncDeliveries.createdAt,
        credentialId: skillSyncDeliveries.credentialId,
        error: skillSyncDeliveries.error,
        id: skillSyncDeliveries.id,
        ref: skillSyncDeliveries.ref,
        repo: skillSyncDeliveries.repo,
        skillId: skillSyncDeliveries.skillId,
        skillName: agentSkills.name,
        status: skillSyncDeliveries.status,
        userId: skillSyncDeliveries.userId,
        workspaceId: skillSyncDeliveries.workspaceId,
      })
      .from(skillSyncDeliveries)
      .leftJoin(agentSkills, eq(skillSyncDeliveries.skillId, agentSkills.id))
      .where(this.owner())
      .orderBy(desc(skillSyncDeliveries.createdAt), desc(skillSyncDeliveries.id))
      .limit(limit);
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
