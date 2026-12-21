// @vitest-environment node
import { randomUUID } from 'node:crypto';

import type { GitHubSkillCandidate, GitHubSkillUpstream } from '@lobechat/types';
import { eq } from 'drizzle-orm';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { getTestDB } from '@/database/core/getTestDB';
import { deleteTestUsers } from '@/database/core/testCleanup';
import { SkillSyncCredentialModel } from '@/database/models/skillSyncCredential';
import { agentSkills, skillSyncDeliveries, users, workspaces } from '@/database/schemas';
import type { LobeChatDatabase } from '@/database/type';

import { installedFingerprint, revisionOf } from './githubUpdates';
import { applySkillSyncPush, type SkillSyncPushPayload } from './skillSync';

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

vi.mock('@/server/services/skill/importer', () => ({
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

const userId = 'skill-sync-auto-install-user';
const workspaceId = 'skill-sync-auto-install-workspace';
const installedCommit = '1'.repeat(40);
const pushedCommit = '2'.repeat(40);
const zeroSha = '0'.repeat(40);
const forgejoHost = 'forgejo.veryshiny.net';

const clear = async () => {
  await serverDB.delete(skillSyncDeliveries);
  await serverDB.delete(agentSkills);
  await deleteTestUsers(serverDB);
  await serverDB.delete(workspaces);
};

beforeEach(async () => {
  vi.clearAllMocks();
  await clear();
  await serverDB.insert(users).values({ id: userId });
  await serverDB.insert(workspaces).values({
    id: workspaceId,
    name: 'Skill Sync Auto Install',
    primaryOwnerId: userId,
    slug: workspaceId,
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

const push = (overrides: Partial<SkillSyncPushPayload> = {}): SkillSyncPushPayload => ({
  after: pushedCommit,
  branch: 'main',
  deleted: false,
  name: 'Agent-Skills',
  owner: 'Acme-Org',
  ...overrides,
});

const forgejoPush = (overrides: Partial<SkillSyncPushPayload> = {}): SkillSyncPushPayload => ({
  ...push(),
  host: forgejoHost,
  provider: 'forgejo',
  ...overrides,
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

const makeCredential = async (scope?: string) => {
  const minted = await new SkillSyncCredentialModel(serverDB, userId, scope).mint({
    label: 'GitHub Actions',
  });
  return { credentialId: minted.id, userId, workspaceId: scope ?? null };
};

const candidate = (
  path: string,
  status: GitHubSkillCandidate['status'] = 'new',
  name = path.split('/').at(-1) || 'skill',
): GitHubSkillCandidate => ({
  description: `${name} description`,
  name,
  path,
  revision: status === 'new' ? null : `${name}-revision`,
  status,
});

const scanOf = (candidates: GitHubSkillCandidate[]) => ({
  candidates,
  commit: pushedCommit,
  scope: 'scope',
});

const githubSource = {
  branch: 'main',
  commit: pushedCommit,
  owner: 'Acme-Org',
  provider: 'github' as const,
  repo: 'Agent-Skills',
};

const forgejoSource = {
  branch: 'main',
  commit: pushedCommit,
  host: forgejoHost,
  owner: 'Acme-Org',
  provider: 'forgejo' as const,
  repo: 'Agent-Skills',
};

describe('applySkillSyncPush auto-install of new candidates', () => {
  it('installs new candidates in path order, records applied rows and appends their results', async () => {
    const credential = await makeCredential();
    const installed = await makeSkill({ name: 'installed-skill', path: 'skills/installed' });
    const freshA = await makeSkill({ name: 'fresh-a', repo: 'Other-Repo' });
    const freshB = await makeSkill({ name: 'fresh-b', repo: 'Other-Repo' });

    mocks.importerDiscover.mockResolvedValue(
      scanOf([
        candidate('skills/b'),
        candidate('skills/installed', 'unchanged', 'installed-skill'),
        candidate('skills/a'),
      ]),
    );
    mocks.importerImport.mockResolvedValue([
      { path: 'skills/b', skillId: freshB.id, status: 'created' },
      { path: 'skills/a', skillId: freshA.id, status: 'created' },
    ]);

    const results = await applySkillSyncPush({ credential, db: serverDB, push: push() });

    expect(results).toEqual([
      { skillId: installed.id, status: 'applied' },
      { skillId: freshA.id, status: 'applied' },
      { skillId: freshB.id, status: 'applied' },
    ]);
    expect(mocks.importerApply).toHaveBeenCalledWith({
      commit: pushedCommit,
      id: installed.id,
      revision: revisionOf(installed),
    });
    expect(mocks.importerDiscover).toHaveBeenCalledWith(githubSource);
    expect(mocks.importerImport).toHaveBeenCalledWith(githubSource, ['skills/a', 'skills/b']);

    const rows = await serverDB.select().from(skillSyncDeliveries);
    expect(rows).toHaveLength(3);
    expect(rows.find((row) => row.skillId === installed.id)).toMatchObject({
      commit: pushedCommit,
      error: null,
      ref: 'main',
      repo: 'acme-org/agent-skills',
      skillId: installed.id,
      status: 'applied',
      userId,
      workspaceId: null,
    });
    expect(rows.find((row) => row.skillId === freshA.id)).toMatchObject({
      commit: pushedCommit,
      error: null,
      ref: 'main',
      repo: 'acme-org/agent-skills',
      skillId: freshA.id,
      status: 'applied',
      userId,
      workspaceId: null,
    });
    expect(rows.find((row) => row.skillId === freshB.id)).toMatchObject({
      commit: pushedCommit,
      error: null,
      ref: 'main',
      repo: 'acme-org/agent-skills',
      skillId: freshB.id,
      status: 'applied',
      userId,
      workspaceId: null,
    });
  });

  it('does not import or record candidates whose discovery status is not new', async () => {
    const credential = await makeCredential();
    const installed = await makeSkill({ name: 'installed-skill' });
    mocks.importerDiscover.mockResolvedValue(
      scanOf([
        candidate('skills/unchanged', 'unchanged'),
        candidate('skills/update', 'update'),
        candidate('skills/conflict', 'conflict'),
        candidate('skills/invalid', 'invalid'),
        candidate('skills/forbidden', 'forbidden'),
      ]),
    );

    const results = await applySkillSyncPush({ credential, db: serverDB, push: push() });

    expect(results).toEqual([{ skillId: installed.id, status: 'applied' }]);
    expect(mocks.importerDiscover).toHaveBeenCalledWith(githubSource);
    expect(mocks.importerImport).not.toHaveBeenCalled();
    const rows = await serverDB.select().from(skillSyncDeliveries);
    expect(rows).toHaveLength(1);
    expect(rows[0]).toMatchObject({ skillId: installed.id, status: 'applied' });
  });

  it('records a conflict candidate with skillId null while another candidate installs', async () => {
    const credential = await makeCredential();
    const installed = await makeSkill({ name: 'installed-skill' });
    const fresh = await makeSkill({ name: 'fresh-skill', repo: 'Other-Repo' });
    mocks.importerDiscover.mockResolvedValue(
      scanOf([candidate('skills/a-conflict'), candidate('skills/z-fresh')]),
    );
    mocks.importerImport.mockResolvedValue([
      { error: 'Skill name already in use', path: 'skills/a-conflict', status: 'conflict' },
      { path: 'skills/z-fresh', skillId: fresh.id, status: 'created' },
    ]);

    const results = await applySkillSyncPush({ credential, db: serverDB, push: push() });

    expect(results).toEqual([
      { skillId: installed.id, status: 'applied' },
      { skillId: null, status: 'conflict' },
      { skillId: fresh.id, status: 'applied' },
    ]);
    const rows = await serverDB.select().from(skillSyncDeliveries);
    expect(rows).toHaveLength(3);
    expect(rows.find((row) => row.skillId === null)).toMatchObject({
      commit: pushedCommit,
      error: 'skills/a-conflict: Skill name already in use',
      ref: 'main',
      repo: 'acme-org/agent-skills',
      skillId: null,
      status: 'conflict',
      userId,
    });
    expect(rows.find((row) => row.skillId === fresh.id)).toMatchObject({
      error: null,
      status: 'applied',
    });
  });

  it('records a failed candidate with skillId null and an error naming its path', async () => {
    const credential = await makeCredential();
    const installed = await makeSkill({ name: 'installed-skill' });
    const fresh = await makeSkill({ name: 'fresh-skill', repo: 'Other-Repo' });
    mocks.importerDiscover.mockResolvedValue(
      scanOf([candidate('skills/a-broken'), candidate('skills/z-fresh')]),
    );
    mocks.importerImport.mockResolvedValue([
      { error: 'network exploded', path: 'skills/a-broken', status: 'failed' },
      { path: 'skills/z-fresh', skillId: fresh.id, status: 'updated' },
    ]);

    const results = await applySkillSyncPush({ credential, db: serverDB, push: push() });

    expect(results).toEqual([
      { skillId: installed.id, status: 'applied' },
      { skillId: null, status: 'failed' },
      { skillId: fresh.id, status: 'applied' },
    ]);
    const rows = await serverDB.select().from(skillSyncDeliveries);
    expect(rows).toHaveLength(3);
    expect(rows.find((row) => row.skillId === null)).toMatchObject({
      commit: pushedCommit,
      error: 'skills/a-broken: network exploded',
      skillId: null,
      status: 'failed',
    });
    expect(rows.find((row) => row.skillId === fresh.id)).toMatchObject({
      error: null,
      status: 'applied',
    });
  });

  it('records a forbidden outcome as a conflict delivery for its candidate path', async () => {
    const credential = await makeCredential();
    const installed = await makeSkill({ name: 'installed-skill' });
    mocks.importerDiscover.mockResolvedValue(scanOf([candidate('skills/teammate')]));
    mocks.importerImport.mockResolvedValue([
      {
        error: 'Only the creator or a workspace owner can update this skill',
        path: 'skills/teammate',
        status: 'forbidden',
      },
    ]);

    const results = await applySkillSyncPush({ credential, db: serverDB, push: push() });

    expect(results).toEqual([
      { skillId: installed.id, status: 'applied' },
      { skillId: null, status: 'conflict' },
    ]);
    const rows = await serverDB.select().from(skillSyncDeliveries);
    expect(rows.find((row) => row.skillId === null)).toMatchObject({
      error: 'skills/teammate: Only the creator or a workspace owner can update this skill',
      skillId: null,
      status: 'conflict',
    });
  });

  it('keeps one skillId-null failure row per push using the first failing path', async () => {
    const credential = await makeCredential();
    const installed = await makeSkill({ name: 'installed-skill' });
    mocks.importerDiscover.mockResolvedValue(
      scanOf([candidate('skills/z-second'), candidate('skills/a-first')]),
    );
    mocks.importerImport.mockResolvedValue([
      { error: 'second failed', path: 'skills/z-second', status: 'failed' },
      { error: 'first conflict', path: 'skills/a-first', status: 'conflict' },
    ]);

    const results = await applySkillSyncPush({ credential, db: serverDB, push: push() });

    expect(results).toEqual([
      { skillId: installed.id, status: 'applied' },
      { skillId: null, status: 'conflict' },
    ]);
    expect(mocks.importerImport).toHaveBeenCalledWith(githubSource, [
      'skills/a-first',
      'skills/z-second',
    ]);
    const rows = await serverDB.select().from(skillSyncDeliveries);
    expect(rows.filter((row) => row.skillId === null)).toHaveLength(1);
    expect(rows.find((row) => row.skillId === null)).toMatchObject({
      error: 'skills/a-first: first conflict',
      status: 'conflict',
    });
  });

  it('records a scan failure without losing the matched skill delivery', async () => {
    const credential = await makeCredential();
    const installed = await makeSkill({ name: 'installed-skill' });
    mocks.importerDiscover.mockRejectedValue(new Error('archive download failed'));

    const results = await applySkillSyncPush({ credential, db: serverDB, push: push() });

    expect(results).toEqual([
      { skillId: installed.id, status: 'applied' },
      { skillId: null, status: 'failed' },
    ]);
    expect(mocks.importerImport).not.toHaveBeenCalled();
    const rows = await serverDB.select().from(skillSyncDeliveries);
    expect(rows).toHaveLength(2);
    expect(rows.find((row) => row.skillId === installed.id)).toMatchObject({
      error: null,
      status: 'applied',
    });
    expect(rows.find((row) => row.skillId === null)).toMatchObject({
      commit: pushedCommit,
      error: 'archive download failed',
      ref: 'main',
      repo: 'acme-org/agent-skills',
      skillId: null,
      status: 'failed',
      userId,
    });
  });

  it('records a candidate archive download failure as one failed row after the matched skills', async () => {
    const credential = await makeCredential();
    const installed = await makeSkill({ name: 'installed-skill' });
    mocks.importerDiscover.mockResolvedValue(scanOf([candidate('skills/fresh')]));
    mocks.importerImport.mockRejectedValue(new Error('archive read failed'));

    const results = await applySkillSyncPush({ credential, db: serverDB, push: push() });

    expect(results).toEqual([
      { skillId: installed.id, status: 'applied' },
      { skillId: null, status: 'failed' },
    ]);
    const rows = await serverDB.select().from(skillSyncDeliveries);
    expect(rows).toHaveLength(2);
    expect(rows.find((row) => row.skillId === null)).toMatchObject({
      error: 'archive read failed',
      skillId: null,
      status: 'failed',
    });
  });

  it('scans and installs a new candidate even when the matched skill has local changes', async () => {
    const credential = await makeCredential();
    const edited = await makeSkill({
      content: 'Local edit',
      fingerprint: installedFingerprint({
        content: 'Installed body',
        description: 'A demo skill',
        manifest: { description: 'A demo skill', name: 'edited-skill' },
        name: 'edited-skill',
        resources: {},
      }),
      name: 'edited-skill',
    });
    const fresh = await makeSkill({ name: 'fresh-skill', repo: 'Other-Repo' });
    mocks.importerDiscover.mockResolvedValue(scanOf([candidate('skills/fresh')]));
    mocks.importerImport.mockResolvedValue([
      { path: 'skills/fresh', skillId: fresh.id, status: 'created' },
    ]);

    const results = await applySkillSyncPush({ credential, db: serverDB, push: push() });

    expect(results).toEqual([
      { skillId: edited.id, status: 'skipped_local_changes' },
      { skillId: fresh.id, status: 'applied' },
    ]);
    expect(mocks.importerApply).not.toHaveBeenCalled();
    const rows = await serverDB.select().from(skillSyncDeliveries);
    expect(rows).toHaveLength(2);
    expect(rows.find((row) => row.skillId === edited.id)).toMatchObject({
      status: 'skipped_local_changes',
    });
    expect(rows.find((row) => row.skillId === fresh.id)).toMatchObject({ status: 'applied' });
  });

  it('installs into the workspace scope of a workspace credential', async () => {
    const credential = await makeCredential(workspaceId);
    const installed = await makeSkill({ name: 'workspace-installed', workspaceId });
    const fresh = await makeSkill({
      name: 'workspace-fresh',
      repo: 'Other-Repo',
      workspaceId,
    });
    mocks.importerDiscover.mockResolvedValue(scanOf([candidate('skills/workspace-fresh')]));
    mocks.importerImport.mockResolvedValue([
      { path: 'skills/workspace-fresh', skillId: fresh.id, status: 'created' },
    ]);

    const results = await applySkillSyncPush({ credential, db: serverDB, push: push() });

    expect(results).toEqual([
      { skillId: installed.id, status: 'applied' },
      { skillId: fresh.id, status: 'applied' },
    ]);
    expect(mocks.importerCtor).toHaveBeenCalledWith(
      serverDB,
      userId,
      workspaceId,
      expect.any(Object),
    );
    expect(mocks.importerDiscover).toHaveBeenCalledWith(githubSource);
    const rows = await serverDB.select().from(skillSyncDeliveries);
    expect(rows).toHaveLength(2);
    expect(rows.every((row) => row.workspaceId === workspaceId)).toBe(true);
    expect(rows.find((row) => row.skillId === fresh.id)).toMatchObject({
      skillId: fresh.id,
      status: 'applied',
      workspaceId,
    });
    const [stored] = await serverDB.select().from(agentSkills).where(eq(agentSkills.id, fresh.id));
    expect(stored.workspaceId).toBe(workspaceId);
  });

  it('redelivers without installing twice or adding duplicate rows', async () => {
    const credential = await makeCredential();
    const installed = await makeSkill({ name: 'installed-skill' });
    const fresh = await makeSkill({ name: 'fresh-skill', repo: 'Other-Repo' });
    mocks.importerDiscover
      .mockResolvedValueOnce(scanOf([candidate('skills/fresh')]))
      .mockResolvedValueOnce(scanOf([candidate('skills/fresh', 'unchanged', 'fresh-skill')]));
    mocks.importerImport.mockResolvedValue([
      { path: 'skills/fresh', skillId: fresh.id, status: 'created' },
    ]);

    const first = await applySkillSyncPush({ credential, db: serverDB, push: push() });
    const second = await applySkillSyncPush({ credential, db: serverDB, push: push() });

    expect(first).toEqual([
      { skillId: installed.id, status: 'applied' },
      { skillId: fresh.id, status: 'applied' },
    ]);
    expect(second).toEqual([]);
    expect(mocks.importerApply).toHaveBeenCalledTimes(1);
    expect(mocks.importerDiscover).toHaveBeenCalledTimes(2);
    expect(mocks.importerImport).toHaveBeenCalledTimes(1);
    const rows = await serverDB.select().from(skillSyncDeliveries);
    expect(rows).toHaveLength(2);
    expect(rows.filter((row) => row.skillId === fresh.id)).toHaveLength(1);
  });

  it('performs no scan for a non-branch ref, an untracked repository or an untracked branch', async () => {
    const credential = await makeCredential();
    await makeSkill({ name: 'tracked-skill', repo: 'Agent-Skills', ref: 'main' });

    await expect(
      applySkillSyncPush({ credential, db: serverDB, push: push({ branch: null }) }),
    ).resolves.toEqual([]);
    await expect(
      applySkillSyncPush({ credential, db: serverDB, push: push({ name: 'Other-Repo' }) }),
    ).resolves.toEqual([]);
    await expect(
      applySkillSyncPush({ credential, db: serverDB, push: push({ branch: 'release' }) }),
    ).resolves.toEqual([]);

    expect(mocks.importerCtor).not.toHaveBeenCalled();
    expect(mocks.importerDiscover).not.toHaveBeenCalled();
    expect(mocks.importerImport).not.toHaveBeenCalled();
    expect(await serverDB.select().from(skillSyncDeliveries)).toHaveLength(0);
  });

  it.each([
    { after: pushedCommit, deleted: true, description: 'a deleted push' },
    { after: 'not-a-sha', deleted: false, description: 'a non-sha after' },
  ])('performs no scan for $description', async ({ after, deleted }) => {
    const credential = await makeCredential();
    const skill = await makeSkill({ name: 'ignored-skill' });

    const results = await applySkillSyncPush({
      credential,
      db: serverDB,
      push: push({ after, deleted }),
    });

    expect(results).toEqual([{ skillId: skill.id, status: 'ignored' }]);
    expect(mocks.importerCtor).not.toHaveBeenCalled();
    expect(mocks.importerDiscover).not.toHaveBeenCalled();
    expect(mocks.importerImport).not.toHaveBeenCalled();
    const rows = await serverDB.select().from(skillSyncDeliveries);
    expect(rows).toHaveLength(1);
    expect(rows[0]).toMatchObject({ commit: after, skillId: skill.id, status: 'ignored' });
  });

  it('scans a Forgejo push on its lowercased host with provider coordinates', async () => {
    const credential = await makeCredential();
    const installed = await makeSkill({
      host: forgejoHost,
      name: 'forgejo-installed',
      provider: 'forgejo',
    });
    const fresh = await makeSkill({
      host: forgejoHost,
      name: 'forgejo-fresh',
      provider: 'forgejo',
      repo: 'Other-Repo',
    });
    mocks.importerDiscover.mockResolvedValue(scanOf([candidate('skills/forgejo-new')]));
    mocks.importerImport.mockResolvedValue([
      { path: 'skills/forgejo-new', skillId: fresh.id, status: 'created' },
    ]);

    const results = await applySkillSyncPush({
      credential,
      db: serverDB,
      push: forgejoPush({ host: 'FORGEJO.VERYSHINY.NET' }),
    });

    expect(results).toEqual([
      { skillId: installed.id, status: 'applied' },
      { skillId: fresh.id, status: 'applied' },
    ]);
    expect(mocks.importerDiscover).toHaveBeenCalledWith(forgejoSource);
    expect(mocks.importerImport).toHaveBeenCalledWith(forgejoSource, ['skills/forgejo-new']);
    const rows = await serverDB.select().from(skillSyncDeliveries);
    expect(rows).toHaveLength(2);
    expect(rows.find((row) => row.skillId === fresh.id)).toMatchObject({
      commit: pushedCommit,
      error: null,
      ref: 'main',
      repo: 'forgejo.veryshiny.net/acme-org/agent-skills',
      skillId: fresh.id,
      status: 'applied',
    });
  });

  it('treats a Forgejo zero-sha push as a deletion without scanning', async () => {
    const credential = await makeCredential();
    const installed = await makeSkill({
      host: forgejoHost,
      name: 'forgejo-skill',
      provider: 'forgejo',
    });

    const results = await applySkillSyncPush({
      credential,
      db: serverDB,
      push: forgejoPush({ after: zeroSha, host: forgejoHost }),
    });

    expect(results).toEqual([{ skillId: installed.id, status: 'ignored' }]);
    expect(mocks.importerCtor).not.toHaveBeenCalled();
    expect(mocks.importerDiscover).not.toHaveBeenCalled();
    expect(mocks.importerImport).not.toHaveBeenCalled();
    const rows = await serverDB.select().from(skillSyncDeliveries);
    expect(rows).toHaveLength(1);
    expect(rows[0]).toMatchObject({
      commit: zeroSha,
      repo: 'forgejo.veryshiny.net/acme-org/agent-skills',
      skillId: installed.id,
      status: 'ignored',
    });
  });
});
