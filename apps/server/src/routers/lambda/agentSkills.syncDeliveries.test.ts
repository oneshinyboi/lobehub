// @vitest-environment node
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { getTestDB } from '@/database/core/getTestDB';
import { SkillSyncCredentialModel } from '@/database/models/skillSyncCredential';
import {
  agentSkills,
  skillSyncCredentials,
  skillSyncDeliveries,
  users,
  workspaces,
} from '@/database/schemas';
import type { LobeChatDatabase } from '@/database/type';

import { agentSkillsRouter } from './agentSkills';

const testDB = vi.hoisted(() => ({ current: undefined as unknown }));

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

const userId = 'skill-sync-router-user';
const otherUserId = 'skill-sync-router-other-user';
const workspaceId = 'skill-sync-router-workspace';
const otherWorkspaceId = 'skill-sync-router-other-workspace';
const repo = 'acme-org/agent-skills';
const ref = 'main';

const clear = async () => {
  await serverDB.delete(skillSyncDeliveries);
  await serverDB.delete(agentSkills);
  await serverDB.delete(skillSyncCredentials);
  await serverDB.delete(users);
};

beforeEach(async () => {
  await clear();
  await serverDB.insert(users).values([{ id: userId }, { id: otherUserId }]);
  await serverDB.insert(workspaces).values([
    {
      id: workspaceId,
      name: 'Skill Sync Router',
      primaryOwnerId: userId,
      slug: 'skill-sync-router',
    },
    {
      id: otherWorkspaceId,
      name: 'Skill Sync Router Other',
      primaryOwnerId: userId,
      slug: 'skill-sync-router-other',
    },
  ]);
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

const insertDeliveries = async (
  rows: {
    commit: string;
    createdAt: Date;
    credentialId: string;
    error?: string | null;
    repo?: string;
    ref?: string;
    skillId?: string | null;
    status: 'applied' | 'unchanged' | 'skipped_local_changes' | 'conflict' | 'failed' | 'ignored';
    userId: string;
    workspaceId: string | null;
  }[],
) =>
  serverDB.insert(skillSyncDeliveries).values(
    rows.map((row) => ({
      error: null,
      ref,
      repo,
      skillId: null,
      ...row,
    })),
  );

describe('agentSkills.listSyncDeliveries', () => {
  it("returns only the caller's own deliveries in scope, newest first, with every row field", async () => {
    const personalCredential = await mint(userId, undefined, 'Personal');
    const workspaceCredential = await mint(userId, workspaceId, 'Workspace');
    const otherWorkspaceCredential = await mint(userId, otherWorkspaceId, 'Other workspace');
    const otherUserCredential = await mint(otherUserId, undefined, 'Other user');
    const otherUserWorkspaceCredential = await mint(otherUserId, workspaceId, 'Other user ws');

    const at = (minute: number) => new Date(Date.UTC(2026, 0, 1, 0, minute));
    const commit = (digit: string) => digit.repeat(40);
    const [skill] = await serverDB
      .insert(agentSkills)
      .values({
        content: 'Do the work',
        description: 'Create agent skills from a repository',
        identifier: 'creating-agent-skills',
        manifest: {
          description: 'Create agent skills from a repository',
          name: 'Creating Agent Skills',
        },
        name: 'Creating Agent Skills',
        source: 'market',
        userId,
      })
      .returning();

    await insertDeliveries([
      {
        commit: commit('1'),
        createdAt: at(1),
        credentialId: personalCredential.id,
        skillId: skill.id,
        status: 'applied',
        userId,
        workspaceId: null,
      },
      {
        commit: commit('2'),
        createdAt: at(3),
        credentialId: personalCredential.id,
        error: 'SKILL.md is malformed',
        ref: 'release',
        repo: 'acme-org/other',
        status: 'failed',
        userId,
        workspaceId: null,
      },
      {
        commit: commit('3'),
        createdAt: at(2),
        credentialId: workspaceCredential.id,
        status: 'unchanged',
        userId,
        workspaceId,
      },
      {
        commit: commit('4'),
        createdAt: at(4),
        credentialId: otherWorkspaceCredential.id,
        status: 'ignored',
        userId,
        workspaceId: otherWorkspaceId,
      },
      {
        commit: commit('5'),
        createdAt: at(5),
        credentialId: otherUserCredential.id,
        status: 'applied',
        userId: otherUserId,
        workspaceId: null,
      },
      {
        commit: commit('6'),
        createdAt: at(6),
        credentialId: otherUserWorkspaceCredential.id,
        status: 'applied',
        userId: otherUserId,
        workspaceId,
      },
    ]);

    const personal = await caller().listSyncDeliveries();

    expect(personal).toHaveLength(2);
    expect(personal.map((row) => row.commit)).toEqual([commit('2'), commit('1')]);
    expect(personal[0]).toMatchObject({
      commit: commit('2'),
      credentialId: personalCredential.id,
      error: 'SKILL.md is malformed',
      id: expect.any(String),
      ref: 'release',
      repo: 'acme-org/other',
      skillId: null,
      skillName: null,
      status: 'failed',
      userId,
      workspaceId: null,
    });
    expect(new Date(personal[0].createdAt)).toBeInstanceOf(Date);
    expect(personal[0]).not.toHaveProperty('token');
    expect(personal[0]).not.toHaveProperty('tokenHash');
    expect(personal[1]).toMatchObject({
      commit: commit('1'),
      error: null,
      skillId: skill.id,
      skillName: 'Creating Agent Skills',
      status: 'applied',
    });

    const workspace = await caller({ workspaceId }).listSyncDeliveries();
    expect(workspace).toHaveLength(1);
    expect(workspace[0]).toMatchObject({
      commit: commit('3'),
      credentialId: workspaceCredential.id,
      status: 'unchanged',
      userId,
      workspaceId,
    });

    const otherWorkspace = await caller({ workspaceId: otherWorkspaceId }).listSyncDeliveries();
    expect(otherWorkspace.map((row) => row.commit)).toEqual([commit('4')]);

    // Another owner never sees this user's rows, even inside a shared workspace.
    const otherPersonal = await caller({ userId: otherUserId }).listSyncDeliveries();
    expect(otherPersonal.map((row) => row.commit)).toEqual([commit('5')]);
    const otherInWorkspace = await caller({
      userId: otherUserId,
      workspaceId,
    }).listSyncDeliveries();
    expect(otherInWorkspace.map((row) => row.commit)).toEqual([commit('6')]);
  });

  it('defaults to 50 rows and enforces the integer 1..200 limit', async () => {
    const credential = await mint(userId, undefined, 'Bulk');
    const total = 55;
    await insertDeliveries(
      Array.from({ length: total }, (_, index) => ({
        commit: index.toString(16).padStart(40, '0'),
        createdAt: new Date(Date.UTC(2026, 0, 1, 0, 0, index)),
        credentialId: credential.id,
        status: 'applied',
        userId,
        workspaceId: null,
      })),
    );
    const newestCommit = (index: number) => index.toString(16).padStart(40, '0');

    const def = await caller().listSyncDeliveries();
    expect(def).toHaveLength(50);
    expect(def[0].commit).toBe(newestCommit(total - 1));
    expect(def.at(-1)?.commit).toBe(newestCommit(total - 50));

    const empty = await caller().listSyncDeliveries({});
    expect(empty).toHaveLength(50);
    expect(empty[0].commit).toBe(newestCommit(total - 1));

    const limited = await caller().listSyncDeliveries({ limit: 2 });
    expect(limited.map((row) => row.commit)).toEqual([
      newestCommit(total - 1),
      newestCommit(total - 2),
    ]);

    const max = await caller().listSyncDeliveries({ limit: 200 });
    expect(max).toHaveLength(total);

    for (const limit of [0, 201, 1.5, -1]) {
      await expect(caller().listSyncDeliveries({ limit })).rejects.toMatchObject({
        code: 'BAD_REQUEST',
      });
    }
  });
});
