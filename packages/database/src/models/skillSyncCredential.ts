import { createHash, randomBytes } from 'node:crypto';

import type { MintedSkillSyncCredential, SkillSyncCredentialSummary } from '@lobechat/types';
import { and, desc, eq, isNull } from 'drizzle-orm';

import { skillSyncCredentials } from '../schemas';
import type { LobeChatDatabase } from '../type';
import { normalizeWorkspaceId } from '../utils/workspace';

/** Every sync token starts with this so an accidental leak is recognisable. */
export const SKILL_SYNC_TOKEN_PREFIX = 'lhsk_';

/**
 * `lhsk_` + 32 random bytes as base64url (43 chars). Only a token of exactly
 * this shape is hashed and looked up: anything else is malformed and never
 * reaches the database.
 */
const TOKEN_PATTERN = /^lhsk_[A-Za-z0-9_-]{43}$/;

/** `sha256(token)` as 64 hex characters — the only form of the token stored. */
export const hashSkillSyncToken = (token: string): string =>
  createHash('sha256').update(token).digest('hex');

export const generateSkillSyncToken = (): string =>
  `${SKILL_SYNC_TOKEN_PREFIX}${randomBytes(32).toString('base64url')}`;

/** Who a bearer token authenticated as. Always read from the row, never the caller. */
export interface ResolvedSkillSyncToken {
  credentialId: string;
  userId: string;
  workspaceId: string | null;
}

/**
 * Resolve a sync bearer token outside a TRPC request — a webhook or a route
 * handler has no session, only the `Authorization` header. Returns null for a
 * malformed, unknown or revoked token; the owner it answers with is the one
 * the token was minted for.
 */
export const resolveSyncToken = async (
  db: LobeChatDatabase,
  token: string,
): Promise<ResolvedSkillSyncToken | null> => {
  if (typeof token !== 'string' || !TOKEN_PATTERN.test(token)) return null;

  const [row] = await db
    .select({
      id: skillSyncCredentials.id,
      userId: skillSyncCredentials.userId,
      workspaceId: skillSyncCredentials.workspaceId,
    })
    .from(skillSyncCredentials)
    .where(
      and(
        eq(skillSyncCredentials.tokenHash, hashSkillSyncToken(token)),
        isNull(skillSyncCredentials.revokedAt),
      ),
    )
    .limit(1);

  return row ? { credentialId: row.id, userId: row.userId, workspaceId: row.workspaceId } : null;
};

/** Record a successful use of the credential a token resolved to. */
export const touchSyncCredential = async (db: LobeChatDatabase, id: string): Promise<void> => {
  await db
    .update(skillSyncCredentials)
    .set({ lastUsedAt: new Date() })
    .where(eq(skillSyncCredentials.id, id));
};

/**
 * A person's skill sync credentials, scoped to the mode the caller runs in.
 *
 * Minting is the only time the plaintext token exists outside the request that
 * asked for it: the row keeps its sha256 hash. Reads never return token
 * material, and revocation only ever touches the caller's own live rows.
 */
export class SkillSyncCredentialModel {
  private db: LobeChatDatabase;
  private userId: string;
  private workspaceId?: string;

  constructor(db: LobeChatDatabase, userId: string, workspaceId?: string) {
    this.db = db;
    this.userId = userId;
    this.workspaceId = workspaceId;
  }

  /**
   * The caller's own rows in the caller's scope. Credentials are bearer
   * secrets, so unlike ordinary content they stay creator-scoped inside a
   * workspace — another member cannot list or revoke them.
   */
  private owner = () => {
    const workspaceId = normalizeWorkspaceId(this.workspaceId);

    return and(
      eq(skillSyncCredentials.userId, this.userId),
      workspaceId
        ? eq(skillSyncCredentials.workspaceId, workspaceId)
        : isNull(skillSyncCredentials.workspaceId),
    );
  };

  /** Create a credential and reveal its token, exactly once. */
  mint = async ({ label }: { label: string }): Promise<MintedSkillSyncCredential> => {
    const token = generateSkillSyncToken();

    const [row] = await this.db
      .insert(skillSyncCredentials)
      .values({
        label,
        tokenHash: hashSkillSyncToken(token),
        userId: this.userId,
        workspaceId: normalizeWorkspaceId(this.workspaceId),
      })
      .returning({ id: skillSyncCredentials.id, label: skillSyncCredentials.label });

    return { id: row.id, label: row.label, token };
  };

  /** The caller's credentials, metadata only — no token or hash ever leaves the row. */
  list = async (): Promise<SkillSyncCredentialSummary[]> =>
    this.db
      .select({
        createdAt: skillSyncCredentials.createdAt,
        id: skillSyncCredentials.id,
        label: skillSyncCredentials.label,
        lastUsedAt: skillSyncCredentials.lastUsedAt,
        revokedAt: skillSyncCredentials.revokedAt,
        workspaceId: skillSyncCredentials.workspaceId,
      })
      .from(skillSyncCredentials)
      .where(this.owner())
      .orderBy(desc(skillSyncCredentials.createdAt));

  /**
   * Revoke one of the caller's credentials. Answers false when the row is not
   * the caller's or is already revoked, so a second call changes nothing.
   */
  revoke = async (id: string): Promise<boolean> => {
    const revoked = await this.db
      .update(skillSyncCredentials)
      .set({ revokedAt: new Date() })
      .where(
        and(eq(skillSyncCredentials.id, id), isNull(skillSyncCredentials.revokedAt), this.owner()),
      )
      .returning({ id: skillSyncCredentials.id });

    return revoked.length > 0;
  };

  /**
   * Hard-delete one of the caller's credentials, active or already revoked.
   * Scoped like list and revoke (userId + workspaceId), so another owner's or
   * another workspace's row is never touched. Answers false when no row of the
   * caller's was removed. Delivery rows recorded with the credential go with
   * it through the existing `skill_sync_deliveries.credential_id` cascade.
   */
  delete = async (id: string): Promise<boolean> => {
    const deleted = await this.db
      .delete(skillSyncCredentials)
      .where(and(eq(skillSyncCredentials.id, id), this.owner()))
      .returning({ id: skillSyncCredentials.id });

    return deleted.length > 0;
  };
}
