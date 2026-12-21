// @vitest-environment node
import { randomUUID } from 'node:crypto';

import { eq } from 'drizzle-orm';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { getTestDB } from '@/database/core/getTestDB';
import { deleteTestUsers } from '@/database/core/testCleanup';
import { SkillSyncCredentialModel } from '@/database/models/skillSyncCredential';
import { agentSkills, skillSyncDeliveries, users } from '@/database/schemas';
import type { LobeChatDatabase } from '@/database/type';

import { installedFingerprint, revisionOf } from './githubUpdates';
import { SkillImporter } from './importer';
import { applySkillSyncPush, type SkillSyncPushPayload } from './skillSync';

const mocks = vi.hoisted(() => ({
  creds: { kind: 'personal-creds' },
  orgCreds: { kind: 'workspace-creds' },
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
      creds: mocks.creds,
      organizations: {
        creds: () => mocks.orgCreds,
      },
    };
    proxyOAuthRequest = mocks.proxyOAuthRequest;
  },
}));

vi.mock('@/server/services/skill/vaultGitHubToken', () => ({
  resolveVaultGitHubToken: mocks.resolveVaultGitHubToken,
  workspaceOwned: mocks.workspaceOwned,
}));

vi.mock('@/server/services/skill/vaultForgejoToken', () => ({
  resolveVaultForgejoToken: mocks.resolveVaultForgejoToken,
}));

vi.mock('@/server/services/file/impls', () => ({
  createFileServiceModule: () => ({ uploadBuffer: vi.fn().mockResolvedValue({ key: 'test' }) }),
}));

const serverDB: LobeChatDatabase = await getTestDB();

const userId = 'skill-sync-default-branch-user';
const owner = 'Acme-Org';
const repo = 'Agent-Skills';
const host = 'code.example.com';
const installedCommit = '1'.repeat(40);
const pushedCommit = '2'.repeat(40);
const githubApi = `https://api.github.com/repos/${owner}/${repo}`;

const clear = async () => {
  await serverDB.delete(skillSyncDeliveries);
  await serverDB.delete(agentSkills);
  await deleteTestUsers(serverDB);
};

const makeSkill = async (
  options: {
    host?: string;
    installedCommit?: string;
    name?: string;
    provider?: 'github' | 'forgejo';
    ref?: string;
  } = {},
) => {
  const name = options.name ?? 'demo';
  const description = 'A demo skill';
  const content = 'Do the work';
  const manifest = { description, name };
  const resources = {};
  const fingerprint = installedFingerprint({ content, description, manifest, name, resources });
  const [row] = await serverDB
    .insert(agentSkills)
    .values({
      content,
      description,
      identifier: `skill-${name}-${randomUUID()}`,
      manifest,
      name,
      resources,
      source: 'market',
      upstream: {
        installedCommit: options.installedCommit ?? installedCommit,
        installedFingerprint: fingerprint,
        owner,
        path: `skills/${name}`,
        ref: options.ref ?? 'HEAD',
        repo,
        ...(options.provider ? { provider: options.provider } : {}),
        ...(options.host ? { host: options.host } : {}),
      },
      userId,
    })
    .returning();
  return row;
};

const makeCredential = async () => {
  const minted = await new SkillSyncCredentialModel(serverDB, userId).mint({
    label: 'GitHub Actions',
  });
  return { credentialId: minted.id, userId, workspaceId: null as string | null };
};

const push = (
  branch: string,
  options: { host?: string; provider?: 'github' | 'forgejo' } = {},
): SkillSyncPushPayload => ({
  after: pushedCommit,
  branch,
  deleted: false,
  name: repo,
  owner,
  ...options,
});

const requestUrl = (input: RequestInfo | URL) =>
  typeof input === 'string' ? input : input instanceof URL ? input.href : input.url;

/** Serve only the repository metadata read, asserting no other host is contacted. */
const mockDefaultBranchFetch = (
  expectedUrl: string,
  defaultBranch: string,
  options: { requiredAuthorization?: string } = {},
) => {
  const calls: { init?: RequestInit; url: string }[] = [];
  const fetch = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
    const url = requestUrl(input);
    calls.push({ init, url });
    if (url !== expectedUrl) throw new Error(`unexpected repository fetch: ${url}`);
    if (options.requiredAuthorization) {
      const auth = new Headers(init?.headers).get('authorization');
      if (auth !== options.requiredAuthorization) {
        return new Response('denied', { status: 404 });
      }
    }
    return new Response(JSON.stringify({ default_branch: defaultBranch }), {
      headers: { 'content-type': 'application/json' },
      status: 200,
    });
  });
  vi.stubGlobal('fetch', fetch);
  return { calls, fetch };
};

describe('applySkillSyncPush default-branch matching for HEAD-ref skills', () => {
  const applyUpdate = () =>
    vi
      .spyOn(SkillImporter.prototype, 'applyGitHubUpdate')
      .mockImplementation(async () => ({ skill: {} as never, status: 'updated' }));
  // The real importer's fetch stub rejects every non-metadata URL; the scan
  // after the matched skills is stubbed so no archive is requested.
  const scanAtCommit = () =>
    vi.spyOn(SkillImporter.prototype, 'discoverRepoSkillsAtCommit').mockResolvedValue({
      candidates: [],
      commit: pushedCommit,
      scope: 'scope',
    });
  const importAtCommit = () =>
    vi.spyOn(SkillImporter.prototype, 'importRepoSkillsAtCommit').mockResolvedValue([]);

  beforeEach(async () => {
    vi.clearAllMocks();
    await clear();
    await serverDB.insert(users).values({ id: userId });

    mocks.resolveMarketUserContext.mockResolvedValue({
      marketAccessToken: 'market-token',
      marketUserInfo: { email: 'owner@example.com', userId },
    });
    mocks.resolveVaultGitHubToken.mockResolvedValue('ghp_vaultToken');
    mocks.resolveVaultForgejoToken.mockResolvedValue('forgejo_vaultToken');
    mocks.workspaceOwned.mockImplementation((reader) => ({ owned: reader }));
    mocks.proxyOAuthRequest.mockResolvedValue({ data: {}, status: 200 });
    applyUpdate();
    scanAtCommit();
    importAtCommit();
  });

  afterEach(async () => {
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
    await clear();
  });

  it('matches a HEAD-ref GitHub skill on a push to the repository default branch', async () => {
    const credential = await makeCredential();
    const skill = await makeSkill({ ref: 'HEAD' });
    const { fetch } = mockDefaultBranchFetch(githubApi, 'main');

    const results = await applySkillSyncPush({
      credential,
      db: serverDB,
      push: push('main'),
    });

    expect(results).toEqual([{ skillId: skill.id, status: 'applied' }]);
    expect(fetch).toHaveBeenCalledTimes(1);
    expect(mocks.resolveVaultGitHubToken).not.toHaveBeenCalled();
    expect(SkillImporter.prototype.applyGitHubUpdate).toHaveBeenCalledWith({
      commit: pushedCommit,
      id: skill.id,
      revision: revisionOf(skill),
    });

    const rows = await serverDB.select().from(skillSyncDeliveries);
    expect(rows).toEqual([
      expect.objectContaining({
        commit: pushedCommit,
        error: null,
        ref: 'main',
        repo: 'acme-org/agent-skills',
        skillId: skill.id,
        status: 'applied',
      }),
    ]);
  });

  it('does not match a HEAD-ref GitHub skill on a push to another branch', async () => {
    const credential = await makeCredential();
    const skill = await makeSkill({ ref: 'HEAD' });
    mockDefaultBranchFetch(githubApi, 'main');

    const results = await applySkillSyncPush({
      credential,
      db: serverDB,
      push: push('feature'),
    });

    expect(results).toEqual([]);
    expect(SkillImporter.prototype.applyGitHubUpdate).not.toHaveBeenCalled();
    expect(await serverDB.select().from(skillSyncDeliveries)).toHaveLength(0);
    const [stored] = await serverDB.select().from(agentSkills).where(eq(agentSkills.id, skill.id));
    expect(stored.upstream).toEqual(skill.upstream);
  });

  it('resolves a private GitHub default branch with the Vault token path', async () => {
    const credential = await makeCredential();
    const skill = await makeSkill({ ref: 'HEAD' });
    const { calls } = mockDefaultBranchFetch(githubApi, 'main', {
      requiredAuthorization: 'Bearer ghp_vaultToken',
    });

    const results = await applySkillSyncPush({
      credential,
      db: serverDB,
      push: push('main'),
    });

    expect(results).toEqual([{ skillId: skill.id, status: 'applied' }]);
    expect(mocks.resolveVaultGitHubToken).toHaveBeenCalledWith([mocks.creds]);
    expect(mocks.resolveVaultForgejoToken).not.toHaveBeenCalled();
    expect(calls).toHaveLength(2);
    expect(new Headers(calls[0].init?.headers).get('authorization')).toBeNull();
    expect(new Headers(calls[1].init?.headers).get('authorization')).toBe('Bearer ghp_vaultToken');
  });

  it('matches a HEAD-ref Forgejo skill on its default branch with the host Vault token', async () => {
    const credential = await makeCredential();
    const skill = await makeSkill({ host, provider: 'forgejo', ref: 'HEAD' });
    const forgejoApi = `https://${host}/api/v1/repos/${owner}/${repo}`;
    const { calls } = mockDefaultBranchFetch(forgejoApi, 'main', {
      requiredAuthorization: 'token forgejo_vaultToken',
    });

    const results = await applySkillSyncPush({
      credential,
      db: serverDB,
      push: push('main', { host, provider: 'forgejo' }),
    });

    expect(results).toEqual([{ skillId: skill.id, status: 'applied' }]);
    expect(mocks.resolveVaultForgejoToken).toHaveBeenCalledWith([mocks.creds], host);
    expect(mocks.resolveVaultGitHubToken).not.toHaveBeenCalled();
    expect(calls).toHaveLength(2);
    expect(new Headers(calls[0].init?.headers).get('authorization')).toBeNull();
    expect(new Headers(calls[1].init?.headers).get('authorization')).toBe(
      'token forgejo_vaultToken',
    );
    expect(calls.every(({ url }) => url.startsWith(`https://${host}/`))).toBe(true);
    const [row] = await serverDB.select().from(skillSyncDeliveries);
    expect(row).toMatchObject({
      ref: 'main',
      repo: `${host}/acme-org/agent-skills`,
      skillId: skill.id,
      status: 'applied',
    });
  });

  it('does not match a HEAD-ref Forgejo skill on another branch', async () => {
    const credential = await makeCredential();
    await makeSkill({ host, provider: 'forgejo', ref: 'HEAD' });
    mockDefaultBranchFetch(`https://${host}/api/v1/repos/${owner}/${repo}`, 'main');

    const results = await applySkillSyncPush({
      credential,
      db: serverDB,
      push: push('feature', { host, provider: 'forgejo' }),
    });

    expect(results).toEqual([]);
    expect(SkillImporter.prototype.applyGitHubUpdate).not.toHaveBeenCalled();
    expect(await serverDB.select().from(skillSyncDeliveries)).toHaveLength(0);
  });

  it('keeps a named-ref skill matching only its branch without resolving the default branch', async () => {
    const credential = await makeCredential();
    const skill = await makeSkill({ ref: 'release' });
    const fetch = vi.fn(() => {
      throw new Error('default branch must not be resolved for a named ref');
    });
    vi.stubGlobal('fetch', fetch);

    const matched = await applySkillSyncPush({
      credential,
      db: serverDB,
      push: push('release'),
    });
    expect(matched).toEqual([{ skillId: skill.id, status: 'applied' }]);

    const ignored = await applySkillSyncPush({
      credential,
      db: serverDB,
      push: push('main'),
    });
    expect(ignored).toEqual([]);
    expect(fetch).not.toHaveBeenCalled();
    expect(SkillImporter.prototype.applyGitHubUpdate).toHaveBeenCalledTimes(1);
    const rows = await serverDB.select().from(skillSyncDeliveries);
    expect(rows).toHaveLength(1);
    expect(rows[0]).toMatchObject({ ref: 'release', skillId: skill.id, status: 'applied' });
  });

  it('resolves the default branch once for several HEAD-ref skills of the repository', async () => {
    const credential = await makeCredential();
    const first = await makeSkill({ name: 'first', ref: 'HEAD' });
    const second = await makeSkill({ name: 'second', ref: 'HEAD' });
    const { fetch } = mockDefaultBranchFetch(githubApi, 'main');

    const results = await applySkillSyncPush({
      credential,
      db: serverDB,
      push: push('main'),
    });

    expect(results).toEqual(
      expect.arrayContaining([
        { skillId: first.id, status: 'applied' },
        { skillId: second.id, status: 'applied' },
      ]),
    );
    expect(results).toHaveLength(2);
    expect(fetch).toHaveBeenCalledTimes(1);
  });

  it('still matches named refs when the default-branch lookup fails, leaving HEAD-ref skills untouched', async () => {
    const credential = await makeCredential();
    const legacy = await makeSkill({ name: 'legacy', ref: 'HEAD' });
    const exact = await makeSkill({ name: 'exact', ref: 'main' });
    mocks.resolveVaultGitHubToken.mockResolvedValue(undefined);
    mocks.proxyOAuthRequest.mockResolvedValue({
      data: { error: { code: 'NOT_FOUND' } },
      status: 404,
    });
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response('not found', { status: 404 })));

    const results = await applySkillSyncPush({
      credential,
      db: serverDB,
      push: push('main'),
    });

    expect(results).toEqual([{ skillId: exact.id, status: 'applied' }]);
    expect(SkillImporter.prototype.applyGitHubUpdate).toHaveBeenCalledTimes(1);
    expect(SkillImporter.prototype.applyGitHubUpdate).toHaveBeenCalledWith(
      expect.objectContaining({ id: exact.id }),
    );
    expect(results.some((result) => result.skillId === legacy.id)).toBe(false);
    const rows = await serverDB.select().from(skillSyncDeliveries);
    expect(rows).toHaveLength(1);
    expect(rows[0]).toMatchObject({ skillId: exact.id, status: 'applied' });
  });
});
