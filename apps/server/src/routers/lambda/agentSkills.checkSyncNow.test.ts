// @vitest-environment node
import { eq } from 'drizzle-orm';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { getTestDB } from '@/database/core/getTestDB';
import { SkillSyncCredentialModel } from '@/database/models/skillSyncCredential';
import { skillSyncCredentials, users, workspaces } from '@/database/schemas';
import type { LobeChatDatabase } from '@/database/type';

import { agentSkillsRouter } from './agentSkills';

const testDB = vi.hoisted(() => ({ current: undefined as unknown }));
const syncMock = vi.hoisted(() => ({ checkSkillSyncNow: vi.fn() }));

vi.mock('@/database/core/db-adaptor', () => ({
  getServerDB: vi.fn(async () => testDB.current),
}));

vi.mock('@/libs/trpc/lambda', async () => {
  const { trpc } = await import('@/libs/trpc/lambda/init');
  return { router: trpc.router };
});

vi.mock('@/libs/trpc/lambda/middleware', async () => {
  const { trpc } = await import('@/libs/trpc/lambda/init');
  const { getServerDB } = await import('@/database/core/db-adaptor');
  return {
    resolveMarketUserContext: vi.fn(async () => ({ marketUserInfo: undefined })),
    serverDatabase: trpc.middleware(async (opts) => {
      const serverDB = await getServerDB();
      return opts.next({ ctx: { serverDB } });
    }),
  };
});

vi.mock('@/business/server/trpc-middlewares/workspaceAuth', async () => {
  const { trpc } = await import('@/libs/trpc/lambda/init');
  return { wsCompatProcedure: trpc.procedure };
});

vi.mock('@/business/server/trpc-middlewares/rbacPermission', async () => {
  const { trpc } = await import('@/libs/trpc/lambda/init');
  return {
    withScopedPermission: () => trpc.middleware((opts) => opts.next()),
  };
});

vi.mock('@/database/models/agentSkill', () => ({ AgentSkillModel: class {} }));
vi.mock('@/database/models/file', () => ({ FileModel: class {} }));
vi.mock('@/server/services/file', () => ({ FileService: class {} }));
vi.mock('@/server/services/market', () => ({ MarketService: class {} }));
vi.mock('@/server/services/skill', () => ({
  ensureMarketSkills: vi.fn(),
  ensureMarketSkillsInputSchema: { parse: (value: unknown) => value },
  SkillImporter: class {},
  SkillImportError: class extends Error {},
  SkillResourceError: class extends Error {},
  SkillResourceService: class {},
}));
vi.mock('@/server/services/skill/skillSync', () => ({
  checkSkillSyncNow: syncMock.checkSkillSyncNow,
}));
vi.mock('@/server/services/skill/vaultGitHubToken', () => ({
  resolveVaultGitHubToken: vi.fn(),
  workspaceOwned: vi.fn(),
}));
vi.mock('@/server/services/skillRegistry', () => ({
  SkillRegistryError: class extends Error {},
  SkillRegistryService: class {},
}));

const serverDB: LobeChatDatabase = await getTestDB();
testDB.current = serverDB;

const userId = 'skill-check-router-user';
const otherUserId = 'skill-check-router-other-user';
const workspaceId = 'skill-check-router-workspace';

const clear = async () => {
  await serverDB.delete(skillSyncCredentials);
  await serverDB.delete(users);
};

beforeEach(async () => {
  vi.clearAllMocks();
  await clear();
  await serverDB.insert(users).values([{ id: userId }, { id: otherUserId }]);
  await serverDB.insert(workspaces).values({
    id: workspaceId,
    name: 'Skill Check Router',
    primaryOwnerId: userId,
    slug: 'skill-check-router',
  });
});

afterEach(async () => {
  await clear();
});

const caller = (options: { userId?: string; workspaceId?: string } = {}) =>
  agentSkillsRouter.createCaller({
    userId: options.userId ?? userId,
    workspaceId: options.workspaceId,
  } as Parameters<typeof agentSkillsRouter.createCaller>[0]);

const mint = async (owner: string, workspace?: string, label = 'CI') =>
  new SkillSyncCredentialModel(serverDB, owner, workspace).mint({ label });

const revoke = (id: string) => new SkillSyncCredentialModel(serverDB, userId).revoke(id);

const setCreatedAt = async (id: string, at: Date) => {
  await serverDB
    .update(skillSyncCredentials)
    .set({ createdAt: at })
    .where(eq(skillSyncCredentials.id, id));
};

const SUMMARY = {
  checked: 1,
  outcomes: [
    {
      commit: 'a'.repeat(40),
      deliveries: [{ skillId: 'skill-1', status: 'applied' as const }],
      repo: 'acme-org/agent-skills',
      ref: 'main',
    },
  ],
};

describe('agentSkills.checkSyncNow', () => {
  it('refuses with PRECONDITION_FAILED when the caller has no sync token', async () => {
    await expect(caller().checkSyncNow()).rejects.toMatchObject({
      code: 'PRECONDITION_FAILED',
      message: 'Create a sync token before checking for changes.',
    });
    expect(syncMock.checkSkillSyncNow).not.toHaveBeenCalled();
  });

  it('refuses when every own token is revoked, never using another owner token', async () => {
    const revoked = await mint(userId, undefined, 'Revoked');
    await revoke(revoked.id);
    await mint(otherUserId, undefined, 'Other user');

    await expect(caller().checkSyncNow()).rejects.toMatchObject({
      code: 'PRECONDITION_FAILED',
      message: 'Create a sync token before checking for changes.',
    });
    expect(syncMock.checkSkillSyncNow).not.toHaveBeenCalled();
  });

  it('does not use the caller personal token for a workspace request', async () => {
    await mint(userId, undefined, 'Personal');

    await expect(caller({ workspaceId }).checkSyncNow()).rejects.toMatchObject({
      code: 'PRECONDITION_FAILED',
      message: 'Create a sync token before checking for changes.',
    });
    expect(syncMock.checkSkillSyncNow).not.toHaveBeenCalled();
  });

  it('uses the newest active token, skipping a newer revoked one, and returns the summary', async () => {
    const oldActive = await mint(userId, undefined, 'Old active');
    const revokedNewest = await mint(userId, undefined, 'Revoked newest');
    const activeMid = await mint(userId, undefined, 'Active mid');
    await setCreatedAt(oldActive.id, new Date('2026-01-01T00:00:01Z'));
    await setCreatedAt(activeMid.id, new Date('2026-01-01T00:00:02Z'));
    await setCreatedAt(revokedNewest.id, new Date('2026-01-01T00:00:03Z'));
    await revoke(revokedNewest.id);
    syncMock.checkSkillSyncNow.mockResolvedValue(SUMMARY);

    const result = await caller().checkSyncNow();

    expect(result).toEqual(SUMMARY);
    expect(syncMock.checkSkillSyncNow).toHaveBeenCalledTimes(1);
    expect(syncMock.checkSkillSyncNow).toHaveBeenCalledWith({
      credential: { credentialId: activeMid.id, userId, workspaceId: null },
      db: serverDB,
    });
  });

  it('passes the workspace id when a workspace token is active', async () => {
    await mint(userId, undefined, 'Personal');
    const workspaceCredential = await mint(userId, workspaceId, 'Workspace');
    syncMock.checkSkillSyncNow.mockResolvedValue({ checked: 0, outcomes: [] });

    await expect(caller({ workspaceId }).checkSyncNow()).resolves.toEqual({
      checked: 0,
      outcomes: [],
    });
    expect(syncMock.checkSkillSyncNow).toHaveBeenCalledWith({
      credential: { credentialId: workspaceCredential.id, userId, workspaceId },
      db: serverDB,
    });
  });
});
