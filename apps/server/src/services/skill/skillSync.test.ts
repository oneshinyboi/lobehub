// @vitest-environment node
import { randomUUID } from 'node:crypto';

import type { GitHubSkillUpstream } from '@lobechat/types';
import { eq } from 'drizzle-orm';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { getTestDB } from '@/database/core/getTestDB';
import { deleteTestUsers } from '@/database/core/testCleanup';
import { SkillSyncCredentialModel } from '@/database/models/skillSyncCredential';
import { agentSkills, skillSyncDeliveries, users, workspaces } from '@/database/schemas';
import type { LobeChatDatabase } from '@/database/type';

import { SkillImportError } from './errors';
import { installedFingerprint, revisionOf } from './githubUpdates';
import {
  applySkillSyncPush,
  createSkillSyncImporter,
  type GitHubPushPayload,
  parseGitHubPushPayload,
} from './skillSync';

const mocks = vi.hoisted(() => ({
  importerApply: vi.fn(),
  importerCtor: vi.fn(),
  importerDiscover: vi.fn(),
  importerImport: vi.fn(),
  marketCtor: vi.fn(),
  orgCreds: { kind: 'workspace-creds' },
  personalCreds: { kind: 'personal-creds' },
  proxyOAuthRequest: vi.fn(),
  resolveMarketUserContext: vi.fn(),
  resolveVaultGitHubToken: vi.fn(),
  workspaceOwned: vi.fn(),
}));

vi.mock('@/libs/trpc/lambda/middleware', () => ({
  resolveMarketUserContext: mocks.resolveMarketUserContext,
}));

vi.mock('@/server/services/market', () => ({
  MarketService: class {
    market = {
      creds: mocks.personalCreds,
      organizations: {
        creds: (params: unknown) => ({ ...mocks.orgCreds, params }),
      },
    };
    proxyOAuthRequest = mocks.proxyOAuthRequest;

    constructor(options: unknown) {
      mocks.marketCtor(options);
    }
  },
}));

vi.mock('@/server/services/skill/vaultGitHubToken', () => ({
  resolveVaultGitHubToken: mocks.resolveVaultGitHubToken,
  workspaceOwned: mocks.workspaceOwned,
}));

vi.mock('./importer', () => ({
  SkillImporter: class {
    applyGitHubUpdate = mocks.importerApply;
    discoverRepoSkillsAtCommit = mocks.importerDiscover;
    importRepoSkillsAtCommit = mocks.importerImport;

    constructor(...args: unknown[]) {
      mocks.importerCtor(...args);
    }
  },
}));

const serverDB: LobeChatDatabase = await getTestDB();

const userId = 'skill-sync-service-user';
const otherUserId = 'skill-sync-service-other-user';
const workspaceId = 'skill-sync-service-workspace';
const installedCommit = '1'.repeat(40);
const pushedCommit = '2'.repeat(40);

const clear = async () => {
  await serverDB.delete(skillSyncDeliveries);
  await serverDB.delete(agentSkills);
  await deleteTestUsers(serverDB);
};

beforeEach(async () => {
  await clear();
  await serverDB.insert(users).values([{ id: userId }, { id: otherUserId }]);
  await serverDB.insert(workspaces).values({
    id: workspaceId,
    name: 'Skill Sync Service',
    primaryOwnerId: userId,
    slug: 'skill-sync-service',
  });

  mocks.resolveMarketUserContext.mockResolvedValue({
    marketAccessToken: 'market-token',
    marketUserInfo: { email: 'owner@example.com', userId },
  });
  mocks.resolveVaultGitHubToken.mockResolvedValue('ghp_vault');
  mocks.workspaceOwned.mockImplementation((reader) => ({ owned: reader }));
  mocks.proxyOAuthRequest.mockResolvedValue({ data: {}, status: 200 });
  mocks.importerApply.mockResolvedValue({ skill: {}, status: 'updated' });
  mocks.importerDiscover.mockResolvedValue({
    candidates: [],
    commit: pushedCommit,
    scope: 'scope',
  });
  mocks.importerImport.mockResolvedValue([]);
});

afterEach(async () => {
  await clear();
});

const push = (overrides: Partial<GitHubPushPayload> = {}): GitHubPushPayload => ({
  after: pushedCommit,
  branch: 'main',
  deleted: false,
  name: 'Agent-Skills',
  owner: 'acme-org',
  ...overrides,
});

interface MakeSkillOptions {
  content?: string;
  description?: string;
  /** Pass null to omit the recorded fingerprint (legacy install). */
  fingerprint?: string | null;
  installedCommit?: string;
  manifest?: { description: string; name: string; [key: string]: unknown };
  name?: string;
  owner?: string;
  ref?: string;
  repo?: string;
  resources?: Record<string, any>;
  updatedAt?: Date;
  userId?: string;
  workspaceId?: string | null;
}

const makeSkill = async (options: MakeSkillOptions = {}) => {
  const name = options.name ?? 'demo';
  const description = options.description ?? 'A demo skill';
  const content = options.content ?? 'Do the work';
  const manifest = options.manifest ?? { description, name };
  const resources = options.resources ?? {};
  const fingerprint = installedFingerprint({ content, description, manifest, name, resources });
  const upstream = {
    installedCommit: options.installedCommit ?? installedCommit,
    owner: options.owner ?? 'Acme-Org',
    path: 'skills/demo',
    ref: options.ref ?? 'main',
    repo: options.repo ?? 'Agent-Skills',
    ...(options.fingerprint === null
      ? {}
      : { installedFingerprint: options.fingerprint ?? fingerprint }),
  };
  const [row] = await serverDB
    .insert(agentSkills)
    .values({
      content,
      description,
      identifier: `github-${name}-${randomUUID()}`,
      manifest,
      name,
      resources,
      source: 'market',
      upstream,
      updatedAt: options.updatedAt,
      userId: options.userId ?? userId,
      workspaceId: options.workspaceId ?? null,
    })
    .returning();
  return row;
};

const makeCredential = async (scope?: string) => {
  const minted = await new SkillSyncCredentialModel(serverDB, userId, scope).mint({
    label: 'GitHub Actions',
  });
  return { credentialId: minted.id, userId, workspaceId: scope ?? null };
};

describe('parseGitHubPushPayload', () => {
  it('reads repository.full_name, branch, commit and deleted', () => {
    expect(
      parseGitHubPushPayload({
        after: pushedCommit,
        deleted: false,
        ref: 'refs/heads/main',
        repository: { full_name: 'Acme-Org/Agent-Skills' },
      }),
    ).toEqual({
      after: pushedCommit,
      branch: 'main',
      deleted: false,
      name: 'Agent-Skills',
      owner: 'Acme-Org',
    });
  });

  it('falls back to repository.owner.login + repository.name and keeps slashes in branch names', () => {
    expect(
      parseGitHubPushPayload({
        after: pushedCommit,
        ref: 'refs/heads/feature/sync',
        repository: { name: 'agent-skills', owner: { login: 'acme-org' } },
      }),
    ).toEqual({
      after: pushedCommit,
      branch: 'feature/sync',
      deleted: false,
      name: 'agent-skills',
      owner: 'acme-org',
    });
  });

  it('returns a null branch for a non-branch ref', () => {
    expect(
      parseGitHubPushPayload({
        after: pushedCommit,
        ref: 'refs/tags/v1.0.0',
        repository: { full_name: 'acme-org/agent-skills' },
      })?.branch,
    ).toBeNull();
    expect(
      parseGitHubPushPayload({
        after: pushedCommit,
        ref: 'refs/heads/',
        repository: { full_name: 'acme-org/agent-skills' },
      })?.branch,
    ).toBeNull();
  });

  it.each([
    null,
    [],
    'body',
    {},
    { after: pushedCommit, repository: { full_name: 'acme-org/agent-skills' } },
    { ref: 'refs/heads/main', repository: { full_name: 'acme-org/agent-skills' } },
    {
      after: 123,
      ref: 'refs/heads/main',
      repository: { full_name: 'acme-org/agent-skills' },
    },
    {
      after: pushedCommit,
      deleted: 'yes',
      ref: 'refs/heads/main',
      repository: { full_name: 'acme-org/agent-skills' },
    },
    { after: pushedCommit, ref: 'refs/heads/main' },
    { after: pushedCommit, ref: 'refs/heads/main', repository: {} },
    { after: pushedCommit, ref: 'refs/heads/main', repository: { name: 'agent-skills' } },
  ])('rejects an invalid push payload %#', (body) => {
    expect(parseGitHubPushPayload(body)).toBeNull();
  });
});

describe('createSkillSyncImporter', () => {
  it('builds a personal importer with the Market proxy and the owner Vault token', async () => {
    const credential = await makeCredential();
    const importer = await createSkillSyncImporter(serverDB, credential);
    expect(importer).toBeDefined();

    expect(mocks.resolveMarketUserContext).toHaveBeenCalledWith({
      serverDB,
      userId,
      workspaceId: null,
    });
    expect(mocks.importerCtor).toHaveBeenCalledWith(
      serverDB,
      userId,
      undefined,
      expect.objectContaining({
        githubProxy: expect.any(Function),
        githubToken: expect.any(Function),
      }),
    );

    const options = mocks.importerCtor.mock.calls[0][3] as {
      githubProxy: (request: Record<string, unknown>) => Promise<unknown>;
      githubToken: () => Promise<string | undefined>;
    };
    const request = { endpoint: '/x', method: 'GET', provider: 'github' };
    await options.githubProxy(request);
    expect(mocks.marketCtor).toHaveBeenCalledWith({
      accessToken: 'market-token',
      userInfo: { email: 'owner@example.com', userId },
    });
    expect(mocks.proxyOAuthRequest).toHaveBeenCalledWith(request);

    await expect(options.githubToken()).resolves.toBe('ghp_vault');
    expect(mocks.resolveVaultGitHubToken).toHaveBeenCalledWith([mocks.personalCreds]);
    expect(mocks.workspaceOwned).not.toHaveBeenCalled();
  });

  it('adds the workspace-shared Vault credentials and drops the personal token from the proxy', async () => {
    const credential = {
      credentialId: 'cred-workspace',
      userId,
      workspaceId,
    };
    await createSkillSyncImporter(serverDB, credential);

    expect(mocks.resolveMarketUserContext).toHaveBeenCalledWith({
      serverDB,
      userId,
      workspaceId,
    });
    expect(mocks.importerCtor).toHaveBeenCalledWith(
      serverDB,
      userId,
      workspaceId,
      expect.objectContaining({
        githubProxy: expect.any(Function),
        githubToken: expect.any(Function),
      }),
    );

    const options = mocks.importerCtor.mock.calls[0][3] as {
      githubProxy: (request: Record<string, unknown>) => Promise<unknown>;
      githubToken: () => Promise<string | undefined>;
    };
    await options.githubProxy({ endpoint: '/x', method: 'GET', provider: 'github' });
    expect(mocks.marketCtor).toHaveBeenCalledWith({
      accessToken: undefined,
      userInfo: { email: 'owner@example.com', userId },
    });

    mocks.workspaceOwned.mockClear();
    await options.githubToken();
    expect(mocks.workspaceOwned).toHaveBeenCalledWith({
      ...mocks.orgCreds,
      params: { workspaceId },
    });
    expect(mocks.resolveVaultGitHubToken).toHaveBeenCalledWith([
      mocks.personalCreds,
      { owned: { ...mocks.orgCreds, params: { workspaceId } } },
    ]);
  });
});

describe('applySkillSyncPush', () => {
  it('applies a matching push case-insensitively and records an applied delivery', async () => {
    const credential = await makeCredential();
    const skill = await makeSkill();
    const otherBranch = await makeSkill({ name: 'other-branch', ref: 'release' });

    const results = await applySkillSyncPush({
      credential,
      db: serverDB,
      push: push(),
    });

    expect(results).toEqual([{ skillId: skill.id, status: 'applied' }]);
    expect(mocks.importerCtor).toHaveBeenCalledWith(
      serverDB,
      userId,
      undefined,
      expect.any(Object),
    );
    expect(mocks.importerApply).toHaveBeenCalledWith({
      commit: pushedCommit,
      id: skill.id,
      revision: revisionOf(skill),
    });

    const rows = await serverDB.select().from(skillSyncDeliveries);
    expect(rows).toEqual([
      expect.objectContaining({
        commit: pushedCommit,
        credentialId: credential.credentialId,
        error: null,
        ref: 'main',
        repo: 'acme-org/agent-skills',
        skillId: skill.id,
        status: 'applied',
        userId,
        workspaceId: null,
      }),
    ]);
    expect(rows.some((row) => row.skillId === otherBranch.id)).toBe(false);
  });

  it('records unchanged when the importer finds the pushed commit has the same content', async () => {
    const credential = await makeCredential();
    const skill = await makeSkill();
    mocks.importerApply.mockResolvedValueOnce({ skill, status: 'unchanged' });

    await expect(applySkillSyncPush({ credential, db: serverDB, push: push() })).resolves.toEqual([
      { skillId: skill.id, status: 'unchanged' },
    ]);

    const [row] = await serverDB.select().from(skillSyncDeliveries);
    expect(row).toMatchObject({ error: null, skillId: skill.id, status: 'unchanged' });
  });

  it.each([
    { deleted: true, description: 'deleted push', after: pushedCommit },
    { deleted: false, description: 'non-sha after', after: 'not-a-sha' },
  ])('records ignored for a $description without downloading', async ({ after, deleted }) => {
    const credential = await makeCredential();
    const updatedAt = new Date('2026-01-01T00:00:00.000Z');
    const skill = await makeSkill({ updatedAt });

    const results = await applySkillSyncPush({
      credential,
      db: serverDB,
      push: push({ after, deleted }),
    });

    expect(results).toEqual([{ skillId: skill.id, status: 'ignored' }]);
    expect(mocks.importerCtor).not.toHaveBeenCalled();
    expect(mocks.importerApply).not.toHaveBeenCalled();

    const [row] = await serverDB.select().from(skillSyncDeliveries);
    expect(row).toMatchObject({
      commit: after,
      error: null,
      ref: 'main',
      repo: 'acme-org/agent-skills',
      skillId: skill.id,
      status: 'ignored',
    });

    const [stored] = await serverDB.select().from(agentSkills).where(eq(agentSkills.id, skill.id));
    expect(stored).toMatchObject({
      content: skill.content,
      manifest: skill.manifest,
      resources: skill.resources,
      upstream: skill.upstream,
    });
    expect(stored.updatedAt.getTime()).toBe(updatedAt.getTime());
  });

  it('records unchanged without downloading when the installed commit already equals after', async () => {
    const credential = await makeCredential();
    const skill = await makeSkill({
      fingerprint: 'stale-fingerprint',
      installedCommit: pushedCommit,
    });

    const results = await applySkillSyncPush({ credential, db: serverDB, push: push() });

    expect(results).toEqual([{ skillId: skill.id, status: 'unchanged' }]);
    expect(mocks.importerCtor).toHaveBeenCalledWith(
      serverDB,
      userId,
      undefined,
      expect.any(Object),
    );
    expect(mocks.importerDiscover).toHaveBeenCalledWith({
      branch: 'main',
      commit: pushedCommit,
      owner: 'acme-org',
      provider: 'github',
      repo: 'Agent-Skills',
    });
    expect(mocks.importerImport).not.toHaveBeenCalled();
    expect(mocks.importerApply).not.toHaveBeenCalled();

    const [row] = await serverDB.select().from(skillSyncDeliveries);
    expect(row).toMatchObject({ error: null, skillId: skill.id, status: 'unchanged' });
  });

  it('skips a locally edited skill and leaves its content, manifest, resources and updatedAt untouched', async () => {
    const credential = await makeCredential();
    const updatedAt = new Date('2026-01-02T00:00:00.000Z');
    const resources = { 'scripts/run.sh': { fileHash: 'hash', size: 12 } };
    const manifest = { description: 'A demo skill', name: 'demo' };
    const skill = await makeSkill({
      content: 'Local edit',
      fingerprint: installedFingerprint({
        content: 'Installed body',
        description: 'A demo skill',
        manifest,
        name: 'demo',
        resources,
      }),
      manifest,
      resources,
      updatedAt,
    });

    const results = await applySkillSyncPush({ credential, db: serverDB, push: push() });

    expect(results).toEqual([{ skillId: skill.id, status: 'skipped_local_changes' }]);
    expect(mocks.importerCtor).toHaveBeenCalled();
    expect(mocks.importerDiscover).toHaveBeenCalledWith({
      branch: 'main',
      commit: pushedCommit,
      owner: 'acme-org',
      provider: 'github',
      repo: 'Agent-Skills',
    });
    expect(mocks.importerImport).not.toHaveBeenCalled();
    expect(mocks.importerApply).not.toHaveBeenCalled();

    const [row] = await serverDB.select().from(skillSyncDeliveries);
    expect(row).toMatchObject({
      error: null,
      skillId: skill.id,
      status: 'skipped_local_changes',
    });

    const [stored] = await serverDB.select().from(agentSkills).where(eq(agentSkills.id, skill.id));
    expect(stored).toMatchObject({
      content: 'Local edit',
      manifest,
      resources,
      upstream: skill.upstream,
    });
    expect(stored.updatedAt.getTime()).toBe(updatedAt.getTime());
  });

  it('treats a legacy skill with no recorded fingerprint as having local changes', async () => {
    const credential = await makeCredential();
    const skill = await makeSkill({ fingerprint: null });

    const results = await applySkillSyncPush({ credential, db: serverDB, push: push() });

    expect(results).toEqual([{ skillId: skill.id, status: 'skipped_local_changes' }]);
    expect(mocks.importerCtor).toHaveBeenCalled();
    expect(mocks.importerDiscover).toHaveBeenCalledWith({
      branch: 'main',
      commit: pushedCommit,
      owner: 'acme-org',
      provider: 'github',
      repo: 'Agent-Skills',
    });
    expect(mocks.importerImport).not.toHaveBeenCalled();
    expect(mocks.importerApply).not.toHaveBeenCalled();
  });

  it('isolates per-skill failures as conflict and failed with their messages', async () => {
    const credential = await makeCredential();
    const conflictSkill = await makeSkill({ name: 'conflict-skill' });
    const failedSkill = await makeSkill({ name: 'failed-skill' });
    mocks.importerApply.mockImplementation(async ({ id }: { id: string }) => {
      if (id === conflictSkill.id) {
        throw new SkillImportError('The installed skill changed', 'CONFLICT');
      }
      throw new SkillImportError('SKILL.md is malformed', 'DOWNLOAD_FAILED');
    });

    const results = await applySkillSyncPush({ credential, db: serverDB, push: push() });

    expect(results).toEqual(
      expect.arrayContaining([
        { skillId: conflictSkill.id, status: 'conflict' },
        { skillId: failedSkill.id, status: 'failed' },
      ]),
    );
    expect(results).toHaveLength(2);

    const rows = await serverDB.select().from(skillSyncDeliveries);
    expect(rows).toHaveLength(2);
    expect(rows.find((row) => row.skillId === conflictSkill.id)).toMatchObject({
      error: 'The installed skill changed',
      status: 'conflict',
    });
    expect(rows.find((row) => row.skillId === failedSkill.id)).toMatchObject({
      error: 'SKILL.md is malformed',
      status: 'failed',
    });
  });

  it('records a generic apply failure as failed with its message', async () => {
    const credential = await makeCredential();
    const skill = await makeSkill();
    mocks.importerApply.mockRejectedValueOnce(new Error('network exploded'));

    await expect(applySkillSyncPush({ credential, db: serverDB, push: push() })).resolves.toEqual([
      { skillId: skill.id, status: 'failed' },
    ]);

    const [row] = await serverDB.select().from(skillSyncDeliveries);
    expect(row).toMatchObject({
      error: 'network exploded',
      skillId: skill.id,
      status: 'failed',
    });
  });

  it('applies a push once and answers [] for the redelivered push', async () => {
    const credential = await makeCredential();
    const skill = await makeSkill();

    await expect(applySkillSyncPush({ credential, db: serverDB, push: push() })).resolves.toEqual([
      { skillId: skill.id, status: 'applied' },
    ]);
    await expect(applySkillSyncPush({ credential, db: serverDB, push: push() })).resolves.toEqual(
      [],
    );

    expect(mocks.importerApply).toHaveBeenCalledTimes(1);
    expect(await serverDB.select().from(skillSyncDeliveries)).toHaveLength(1);
  });

  it('does not match a Forgejo-tracked skill with the same owner, repo and ref', async () => {
    const credential = await makeCredential();
    const skill = await makeSkill({ name: 'forgejo-skill' });
    await serverDB
      .update(agentSkills)
      .set({
        upstream: {
          ...(skill.upstream as GitHubSkillUpstream),
          host: 'code.example.com',
          provider: 'forgejo' as const,
        },
      })
      .where(eq(agentSkills.id, skill.id));

    await expect(applySkillSyncPush({ credential, db: serverDB, push: push() })).resolves.toEqual(
      [],
    );

    expect(mocks.importerCtor).not.toHaveBeenCalled();
    expect(mocks.importerApply).not.toHaveBeenCalled();
    expect(await serverDB.select().from(skillSyncDeliveries)).toHaveLength(0);
  });

  it('records one row per matched skill with its own outcome', async () => {
    const credential = await makeCredential();
    const appliedSkill = await makeSkill({ name: 'applied-skill' });
    const skippedSkill = await makeSkill({
      content: 'Edited locally',
      fingerprint: installedFingerprint({
        content: 'Original',
        description: 'A demo skill',
        manifest: { description: 'A demo skill', name: 'skipped-skill' },
        name: 'skipped-skill',
        resources: {},
      }),
      name: 'skipped-skill',
    });
    mocks.importerApply.mockResolvedValueOnce({ skill: appliedSkill, status: 'updated' });

    const results = await applySkillSyncPush({ credential, db: serverDB, push: push() });

    expect(results).toEqual(
      expect.arrayContaining([
        { skillId: appliedSkill.id, status: 'applied' },
        { skillId: skippedSkill.id, status: 'skipped_local_changes' },
      ]),
    );
    expect(results).toHaveLength(2);
    expect(await serverDB.select().from(skillSyncDeliveries)).toHaveLength(2);
  });

  it('returns [] and writes nothing for a non-branch ref or an untracked branch', async () => {
    const credential = await makeCredential();
    await makeSkill();

    await expect(
      applySkillSyncPush({ credential, db: serverDB, push: push({ branch: null }) }),
    ).resolves.toEqual([]);
    await expect(
      applySkillSyncPush({ credential, db: serverDB, push: push({ branch: 'not-tracked' }) }),
    ).resolves.toEqual([]);

    expect(await serverDB.select().from(skillSyncDeliveries)).toHaveLength(0);
    expect(mocks.importerCtor).not.toHaveBeenCalled();
  });

  it('keeps personal and workspace credential scopes apart', async () => {
    const personalSkill = await makeSkill({ name: 'personal-skill' });
    const workspaceSkill = await makeSkill({
      name: 'workspace-skill',
      workspaceId,
    });
    const otherPersonalSkill = await makeSkill({
      name: 'other-personal-skill',
      userId: otherUserId,
    });

    const personalCredential = await makeCredential();
    const workspaceCredential = await makeCredential(workspaceId);

    await expect(
      applySkillSyncPush({ credential: personalCredential, db: serverDB, push: push() }),
    ).resolves.toEqual([{ skillId: personalSkill.id, status: 'applied' }]);

    await expect(
      applySkillSyncPush({ credential: workspaceCredential, db: serverDB, push: push() }),
    ).resolves.toEqual([{ skillId: workspaceSkill.id, status: 'applied' }]);

    const rows = await serverDB.select().from(skillSyncDeliveries);
    expect(rows).toHaveLength(2);
    expect(rows.find((row) => row.skillId === personalSkill.id)).toMatchObject({
      workspaceId: null,
    });
    expect(rows.find((row) => row.skillId === workspaceSkill.id)).toMatchObject({ workspaceId });
    expect(rows.some((row) => row.skillId === otherPersonalSkill.id)).toBe(false);
  });
});
