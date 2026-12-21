// @vitest-environment node
import { randomUUID } from 'node:crypto';

import type { GitHubSkillCandidate, GitHubSkillUpstream } from '@lobechat/types';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { getTestDB } from '@/database/core/getTestDB';
import { deleteTestUsers } from '@/database/core/testCleanup';
import { SkillSyncCredentialModel } from '@/database/models/skillSyncCredential';
import { agentSkills, skillSyncDeliveries, users, workspaces } from '@/database/schemas';
import type { LobeChatDatabase } from '@/database/type';

import { installedFingerprint, revisionOf } from './githubUpdates';
import { checkSkillSyncNow } from './skillSync';

const mocks = vi.hoisted(() => ({
  importerApply: vi.fn(),
  importerCtor: vi.fn(),
  importerDiscover: vi.fn(),
  importerImport: vi.fn(),
  importerResolveDefaultBranch: vi.fn(),
  importerResolveHead: vi.fn(),
  marketCtor: vi.fn(),
  orgCreds: { kind: 'workspace-creds' },
  personalCreds: { kind: 'personal-creds' },
  proxyOAuthRequest: vi.fn(),
  resolveMarketUserContext: vi.fn(),
  resolveVaultForgejoToken: vi.fn(),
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

vi.mock('@/server/services/skill/vaultForgejoToken', () => ({
  resolveVaultForgejoToken: mocks.resolveVaultForgejoToken,
}));

vi.mock('./importer', () => ({
  SkillImporter: class {
    applyGitHubUpdate = mocks.importerApply;
    discoverRepoSkillsAtCommit = mocks.importerDiscover;
    importRepoSkillsAtCommit = mocks.importerImport;
    resolveBranchHead = mocks.importerResolveHead;
    resolveDefaultBranch = mocks.importerResolveDefaultBranch;

    constructor(...args: unknown[]) {
      mocks.importerCtor(...args);
    }
  },
}));

const serverDB: LobeChatDatabase = await getTestDB();

const userId = 'skill-sync-check-user';
const otherUserId = 'skill-sync-check-other-user';
const workspaceId = 'skill-sync-check-workspace';
const installedCommit = '1'.repeat(40);
const pushedCommit = '2'.repeat(40);
const forgejoHost = 'code.example.com';

const clear = async () => {
  await serverDB.delete(skillSyncDeliveries);
  await serverDB.delete(agentSkills);
  await deleteTestUsers(serverDB);
  await serverDB.delete(workspaces);
};

beforeEach(async () => {
  vi.clearAllMocks();
  await clear();
  await serverDB.insert(users).values([{ id: userId }, { id: otherUserId }]);
  await serverDB.insert(workspaces).values({
    id: workspaceId,
    name: 'Skill Sync Check',
    primaryOwnerId: userId,
    slug: workspaceId,
  });

  mocks.resolveMarketUserContext.mockResolvedValue({
    marketAccessToken: 'market-token',
    marketUserInfo: { email: 'owner@example.com', userId },
  });
  mocks.resolveVaultGitHubToken.mockResolvedValue('ghp_vault');
  mocks.resolveVaultForgejoToken.mockResolvedValue('forgejo_vault');
  mocks.workspaceOwned.mockImplementation((reader) => ({ owned: reader }));
  mocks.proxyOAuthRequest.mockResolvedValue({ data: {}, status: 200 });
  mocks.importerApply.mockResolvedValue({ skill: {}, status: 'updated' });
  mocks.importerDiscover.mockResolvedValue({
    candidates: [],
    commit: pushedCommit,
    scope: 'scope',
  });
  mocks.importerImport.mockResolvedValue([]);
  mocks.importerResolveDefaultBranch.mockResolvedValue('main');
  mocks.importerResolveHead.mockResolvedValue(pushedCommit);
});

afterEach(async () => {
  await clear();
});

interface MakeSkillOptions {
  content?: string;
  description?: string;
  fingerprint?: string | null;
  host?: string;
  installedCommit?: string;
  name?: string;
  owner?: string;
  path?: string;
  provider?: 'github' | 'forgejo';
  ref?: string;
  repo?: string;
  updatedAt?: Date;
  userId?: string;
  workspaceId?: string | null;
}

const makeSkill = async (options: MakeSkillOptions = {}) => {
  const name = options.name ?? 'demo';
  const description = options.description ?? 'A demo skill';
  const content = options.content ?? 'Do the work';
  const manifest = { description, name };
  const resources = {};
  const fingerprint = installedFingerprint({ content, description, manifest, name, resources });
  const upstream: GitHubSkillUpstream = {
    installedCommit: options.installedCommit ?? installedCommit,
    owner: options.owner ?? 'Acme-Org',
    path: options.path ?? `skills/${name}`,
    ref: options.ref ?? 'main',
    repo: options.repo ?? 'Agent-Skills',
    ...(options.provider ? { provider: options.provider } : {}),
    ...(options.host ? { host: options.host } : {}),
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

/** A skill row with no upstream (skipped by the check) that a mocked import can return. */
const makeUpstreamlessSkill = async (name: string) => {
  const [row] = await serverDB
    .insert(agentSkills)
    .values({
      content: 'Fresh skill body',
      description: `${name} description`,
      identifier: `market-${name}-${randomUUID()}`,
      manifest: {
        description: `${name} description`,
        name,
        sourceUrl: `https://github.com/Acme-Org/Agent-Skills/tree/${pushedCommit}/skills/${name}`,
      },
      name,
      source: 'market',
      userId,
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

const candidate = (
  path: string,
  status: GitHubSkillCandidate['status'] = 'new',
): GitHubSkillCandidate => ({
  description: `${path} description`,
  name: path.split('/').at(-1) || 'skill',
  path,
  revision: status === 'new' ? null : `${path}-revision`,
  status,
});

describe('checkSkillSyncNow', () => {
  it('resolves the tracked branch head and applies it as a push, installing new skill folders too', async () => {
    const credential = await makeCredential();
    const installed = await makeSkill({ name: 'installed-skill' });
    const fresh = await makeUpstreamlessSkill('fresh-skill');
    mocks.importerDiscover.mockResolvedValue({
      candidates: [candidate('skills/fresh-skill')],
      commit: pushedCommit,
      scope: 'scope',
    });
    mocks.importerImport.mockResolvedValue([
      { path: 'skills/fresh-skill', skillId: fresh.id, status: 'created' },
    ]);

    const summary = await checkSkillSyncNow({ credential, db: serverDB });

    expect(summary).toEqual({
      checked: 1,
      outcomes: [
        {
          commit: pushedCommit,
          deliveries: [
            { skillId: installed.id, status: 'applied' },
            { skillId: fresh.id, status: 'applied' },
          ],
          repo: 'acme-org/agent-skills',
          ref: 'main',
        },
      ],
    });
    expect(mocks.importerResolveDefaultBranch).not.toHaveBeenCalled();
    expect(mocks.importerResolveHead).toHaveBeenCalledTimes(1);
    expect(mocks.importerResolveHead).toHaveBeenCalledWith({
      branch: 'main',
      owner: 'Acme-Org',
      provider: 'github',
      repo: 'Agent-Skills',
    });
    expect(mocks.importerApply).toHaveBeenCalledWith({
      commit: pushedCommit,
      id: installed.id,
      revision: revisionOf(installed),
    });
    expect(mocks.importerDiscover).toHaveBeenCalledWith({
      branch: 'main',
      commit: pushedCommit,
      owner: 'Acme-Org',
      provider: 'github',
      repo: 'Agent-Skills',
    });
    expect(mocks.importerImport).toHaveBeenCalledWith(
      {
        branch: 'main',
        commit: pushedCommit,
        owner: 'Acme-Org',
        provider: 'github',
        repo: 'Agent-Skills',
      },
      ['skills/fresh-skill'],
    );

    const rows = await serverDB.select().from(skillSyncDeliveries);
    expect(rows).toHaveLength(2);
    for (const row of rows) {
      expect(row).toMatchObject({
        commit: pushedCommit,
        credentialId: credential.credentialId,
        error: null,
        ref: 'main',
        repo: 'acme-org/agent-skills',
        userId,
        workspaceId: null,
      });
    }
    expect(rows.map((row) => [row.skillId, row.status])).toEqual(
      expect.arrayContaining([
        [installed.id, 'applied'],
        [fresh.id, 'applied'],
      ]),
    );
  });

  it('records nothing new when the same head is checked again', async () => {
    const credential = await makeCredential();
    const skill = await makeSkill();

    const first = await checkSkillSyncNow({ credential, db: serverDB });
    const second = await checkSkillSyncNow({ credential, db: serverDB });

    expect(first).toEqual({
      checked: 1,
      outcomes: [
        {
          commit: pushedCommit,
          deliveries: [{ skillId: skill.id, status: 'applied' }],
          repo: 'acme-org/agent-skills',
          ref: 'main',
        },
      ],
    });
    expect(second).toEqual({
      checked: 1,
      outcomes: [
        {
          commit: pushedCommit,
          deliveries: [],
          repo: 'acme-org/agent-skills',
          ref: 'main',
        },
      ],
    });
    expect(mocks.importerResolveHead).toHaveBeenCalledTimes(2);
    expect(mocks.importerApply).toHaveBeenCalledTimes(1);
    expect(await serverDB.select().from(skillSyncDeliveries)).toHaveLength(1);
  });

  it('resolves a legacy HEAD ref to the default branch and uses it as the branch', async () => {
    const credential = await makeCredential();
    const skill = await makeSkill({ ref: 'HEAD' });
    mocks.importerResolveDefaultBranch.mockResolvedValue('trunk');

    const summary = await checkSkillSyncNow({ credential, db: serverDB });

    expect(summary).toEqual({
      checked: 1,
      outcomes: [
        {
          commit: pushedCommit,
          deliveries: [{ skillId: skill.id, status: 'applied' }],
          repo: 'acme-org/agent-skills',
          ref: 'trunk',
        },
      ],
    });
    expect(mocks.importerResolveDefaultBranch).toHaveBeenCalledWith(
      expect.objectContaining({
        owner: 'Acme-Org',
        provider: 'github',
        repo: 'Agent-Skills',
      }),
    );
    expect(mocks.importerResolveHead).toHaveBeenCalledWith({
      branch: 'trunk',
      owner: 'Acme-Org',
      provider: 'github',
      repo: 'Agent-Skills',
    });
    const rows = await serverDB.select().from(skillSyncDeliveries);
    expect(rows).toHaveLength(1);
    expect(rows[0]).toMatchObject({ ref: 'trunk', skillId: skill.id, status: 'applied' });
  });

  it('checks a Forgejo repository with its lowercased host and provider', async () => {
    const credential = await makeCredential();
    const skill = await makeSkill({
      host: 'CODE.EXAMPLE.COM',
      name: 'forgejo-skill',
      provider: 'forgejo',
    });

    const summary = await checkSkillSyncNow({ credential, db: serverDB });

    expect(summary).toEqual({
      checked: 1,
      outcomes: [
        {
          commit: pushedCommit,
          deliveries: [{ skillId: skill.id, status: 'applied' }],
          repo: `${forgejoHost}/acme-org/agent-skills`,
          ref: 'main',
        },
      ],
    });
    expect(mocks.importerResolveHead).toHaveBeenCalledWith({
      branch: 'main',
      host: forgejoHost,
      owner: 'Acme-Org',
      provider: 'forgejo',
      repo: 'Agent-Skills',
    });
    expect(mocks.importerApply).toHaveBeenCalledWith({
      commit: pushedCommit,
      id: skill.id,
      revision: revisionOf(skill),
    });
    expect(mocks.importerDiscover).toHaveBeenCalledWith({
      branch: 'main',
      commit: pushedCommit,
      host: forgejoHost,
      owner: 'Acme-Org',
      provider: 'forgejo',
      repo: 'Agent-Skills',
    });
    const rows = await serverDB.select().from(skillSyncDeliveries);
    expect(rows).toHaveLength(1);
    expect(rows[0]).toMatchObject({
      commit: pushedCommit,
      error: null,
      ref: 'main',
      repo: `${forgejoHost}/acme-org/agent-skills`,
      skillId: skill.id,
      status: 'applied',
    });
  });

  it('isolates a head resolution failure on one group and still checks the others in repo order', async () => {
    const credential = await makeCredential();
    await makeSkill({ name: 'unresolved-skill', repo: 'Agent-Skills' });
    const healthy = await makeSkill({ name: 'healthy-skill', repo: 'Other-Skills' });
    mocks.importerResolveHead.mockImplementation(async ({ repo }: { repo: string }) => {
      if (repo === 'Agent-Skills') throw new Error('branch main not found');
      return pushedCommit;
    });

    const summary = await checkSkillSyncNow({ credential, db: serverDB });

    expect(summary.checked).toBe(2);
    expect(summary.outcomes).toEqual([
      {
        deliveries: [],
        error: 'branch main not found',
        repo: 'acme-org/agent-skills',
        ref: 'main',
      },
      {
        commit: pushedCommit,
        deliveries: [{ skillId: healthy.id, status: 'applied' }],
        repo: 'acme-org/other-skills',
        ref: 'main',
      },
    ]);
    expect(summary.outcomes[0]).not.toHaveProperty('commit');
    expect(mocks.importerApply).toHaveBeenCalledTimes(1);
    expect(mocks.importerApply).toHaveBeenCalledWith({
      commit: pushedCommit,
      id: healthy.id,
      revision: revisionOf(healthy),
    });
    const rows = await serverDB.select().from(skillSyncDeliveries);
    expect(rows).toHaveLength(1);
    expect(rows[0]).toMatchObject({ skillId: healthy.id, status: 'applied' });
  });

  it('records a default branch resolution failure as an error outcome without a commit', async () => {
    const credential = await makeCredential();
    await makeSkill({ name: 'legacy-skill', ref: 'HEAD' });
    mocks.importerResolveDefaultBranch.mockRejectedValueOnce(
      new Error('default branch unavailable'),
    );

    const summary = await checkSkillSyncNow({ credential, db: serverDB });

    expect(summary).toEqual({
      checked: 1,
      outcomes: [
        {
          deliveries: [],
          error: 'default branch unavailable',
          repo: 'acme-org/agent-skills',
          ref: 'HEAD',
        },
      ],
    });
    expect(mocks.importerResolveHead).not.toHaveBeenCalled();
    expect(mocks.importerApply).not.toHaveBeenCalled();
    expect(await serverDB.select().from(skillSyncDeliveries)).toHaveLength(0);
  });

  it('records an apply failure as an error outcome that keeps the resolved commit', async () => {
    await makeSkill();
    const credential = { credentialId: 'missing-credential', userId, workspaceId: null };

    const summary = await checkSkillSyncNow({ credential, db: serverDB });

    expect(summary.checked).toBe(1);
    expect(summary.outcomes).toHaveLength(1);
    expect(summary.outcomes[0]).toMatchObject({
      commit: pushedCommit,
      deliveries: [],
      error: expect.any(String),
      repo: 'acme-org/agent-skills',
      ref: 'main',
    });
    expect(summary.outcomes[0].error).not.toBe('');
    expect(await serverDB.select().from(skillSyncDeliveries)).toHaveLength(0);
  });

  it('checks one group per repository and branch in a stable order', async () => {
    const credential = await makeCredential();
    const release = await makeSkill({ name: 'release-skill', ref: 'release' });
    const main = await makeSkill({ name: 'main-skill', ref: 'main' });
    const sameMain = await makeSkill({ name: 'second-main-skill', ref: 'main' });

    const summary = await checkSkillSyncNow({ credential, db: serverDB });

    expect(summary.checked).toBe(2);
    expect(summary.outcomes.map(({ ref, repo }) => ({ ref, repo }))).toEqual([
      { ref: 'main', repo: 'acme-org/agent-skills' },
      { ref: 'release', repo: 'acme-org/agent-skills' },
    ]);
    expect(mocks.importerResolveHead).toHaveBeenCalledTimes(2);
    expect(mocks.importerResolveHead).toHaveBeenNthCalledWith(1, {
      branch: 'main',
      owner: 'Acme-Org',
      provider: 'github',
      repo: 'Agent-Skills',
    });
    expect(mocks.importerResolveHead).toHaveBeenNthCalledWith(2, {
      branch: 'release',
      owner: 'Acme-Org',
      provider: 'github',
      repo: 'Agent-Skills',
    });
    expect(summary.outcomes[0].deliveries).toEqual(
      expect.arrayContaining([
        { skillId: main.id, status: 'applied' },
        { skillId: sameMain.id, status: 'applied' },
      ]),
    );
    expect(summary.outcomes[0].deliveries).toHaveLength(2);
    expect(summary.outcomes[1].deliveries).toEqual([{ skillId: release.id, status: 'applied' }]);
    expect(mocks.importerApply).toHaveBeenCalledTimes(3);
    const rows = await serverDB.select().from(skillSyncDeliveries);
    expect(rows).toHaveLength(3);
    expect(
      rows
        .filter((row) => row.ref === 'main')
        .map((row) => row.skillId)
        .sort(),
    ).toEqual([main.id, sameMain.id].sort());
  });

  it('returns checked 0 and builds no importer when no repository is tracked', async () => {
    const credential = await makeCredential();

    await expect(checkSkillSyncNow({ credential, db: serverDB })).resolves.toEqual({
      checked: 0,
      outcomes: [],
    });
    expect(mocks.importerCtor).not.toHaveBeenCalled();
    expect(mocks.importerResolveHead).not.toHaveBeenCalled();
    expect(mocks.importerResolveDefaultBranch).not.toHaveBeenCalled();
    expect(await serverDB.select().from(skillSyncDeliveries)).toHaveLength(0);
  });

  it('skips pinned installs, skills without upstream and Forgejo installs without a host', async () => {
    const credential = await makeCredential();
    await makeSkill({ name: 'pinned-skill', ref: 'a'.repeat(40) });
    await makeSkill({ name: 'no-host-forgejo', provider: 'forgejo' });
    await makeUpstreamlessSkill('legacy-skill');

    await expect(checkSkillSyncNow({ credential, db: serverDB })).resolves.toEqual({
      checked: 0,
      outcomes: [],
    });
    expect(mocks.importerCtor).not.toHaveBeenCalled();
    expect(mocks.importerResolveHead).not.toHaveBeenCalled();
    expect(await serverDB.select().from(skillSyncDeliveries)).toHaveLength(0);
  });

  it('checks the tracked skill beside a pinned install and leaves the pinned skill alone', async () => {
    const credential = await makeCredential();
    await makeSkill({ name: 'pinned-skill', ref: 'a'.repeat(40) });
    const tracked = await makeSkill({ name: 'tracked-skill' });

    const summary = await checkSkillSyncNow({ credential, db: serverDB });

    expect(summary).toEqual({
      checked: 1,
      outcomes: [
        {
          commit: pushedCommit,
          deliveries: [{ skillId: tracked.id, status: 'applied' }],
          repo: 'acme-org/agent-skills',
          ref: 'main',
        },
      ],
    });
    expect(mocks.importerResolveHead).toHaveBeenCalledTimes(1);
    const rows = await serverDB.select().from(skillSyncDeliveries);
    expect(rows).toHaveLength(1);
    expect(rows[0].skillId).toBe(tracked.id);
  });

  it('keeps locally edited skills as skipped_local_changes and records their row', async () => {
    const credential = await makeCredential();
    const skill = await makeSkill({
      content: 'Edited locally',
      fingerprint: installedFingerprint({
        content: 'Do the work',
        description: 'A demo skill',
        manifest: { description: 'A demo skill', name: 'demo' },
        name: 'demo',
        resources: {},
      }),
    });

    const summary = await checkSkillSyncNow({ credential, db: serverDB });

    expect(summary).toEqual({
      checked: 1,
      outcomes: [
        {
          commit: pushedCommit,
          deliveries: [{ skillId: skill.id, status: 'skipped_local_changes' }],
          repo: 'acme-org/agent-skills',
          ref: 'main',
        },
      ],
    });
    expect(mocks.importerApply).not.toHaveBeenCalled();
    const rows = await serverDB.select().from(skillSyncDeliveries);
    expect(rows).toHaveLength(1);
    expect(rows[0]).toMatchObject({
      commit: pushedCommit,
      error: null,
      ref: 'main',
      repo: 'acme-org/agent-skills',
      skillId: skill.id,
      status: 'skipped_local_changes',
    });
  });

  it('checks only the workspace scope and records rows with the workspace id', async () => {
    const personal = await makeSkill({ name: 'personal-skill' });
    const workspaceSkill = await makeSkill({ name: 'workspace-skill', workspaceId });
    const otherUserSkill = await makeSkill({ name: 'other-user-skill', userId: otherUserId });
    const credential = await makeCredential(workspaceId);

    const summary = await checkSkillSyncNow({ credential, db: serverDB });

    expect(summary).toEqual({
      checked: 1,
      outcomes: [
        {
          commit: pushedCommit,
          deliveries: [{ skillId: workspaceSkill.id, status: 'applied' }],
          repo: 'acme-org/agent-skills',
          ref: 'main',
        },
      ],
    });
    expect(mocks.importerCtor).toHaveBeenCalledWith(
      serverDB,
      userId,
      workspaceId,
      expect.any(Object),
    );
    expect(mocks.importerResolveHead).toHaveBeenCalledTimes(1);
    expect(mocks.importerApply).toHaveBeenCalledTimes(1);
    expect(mocks.importerApply).toHaveBeenCalledWith({
      commit: pushedCommit,
      id: workspaceSkill.id,
      revision: revisionOf(workspaceSkill),
    });
    const rows = await serverDB.select().from(skillSyncDeliveries);
    expect(rows).toHaveLength(1);
    expect(rows[0]).toMatchObject({
      commit: pushedCommit,
      error: null,
      ref: 'main',
      repo: 'acme-org/agent-skills',
      skillId: workspaceSkill.id,
      status: 'applied',
      userId,
      workspaceId,
    });
    expect(
      rows.some((row) => row.skillId === personal.id || row.skillId === otherUserSkill.id),
    ).toBe(false);
  });
});
