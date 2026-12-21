// @vitest-environment node
import { createHash, randomUUID } from 'node:crypto';

import { eq } from 'drizzle-orm';
import { strToU8, zipSync } from 'fflate';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { getTestDB } from '@/database/core/getTestDB';
import { AgentSkillModel } from '@/database/models/agentSkill';
import { globalFiles, users } from '@/database/schemas';
import { GitHub } from '@/server/modules/GitHub';

import { SkillImportError } from './errors';
import { SkillImporter } from './importer';

vi.mock('@/server/services/file/impls', () => ({
  createFileServiceModule: () => ({ uploadBuffer: vi.fn().mockResolvedValue({ key: 'test' }) }),
}));

const host = 'code.example.com';
const owner = 'owner';
const repo = 'collection';
const skillPath = 'skills/team/review';
const commit = 'a'.repeat(40);
const forgejoBase = `https://${host}/${owner}/${repo}`;
const forgejoApi = `https://${host}/api/v1/repos/${owner}/${repo}`;
const githubBase = `https://github.com/${owner}/${repo}`;
const githubApi = `https://api.github.com/repos/${owner}/${repo}`;

const doc = (name: string, body = 'Review changes') =>
  strToU8(`---\nname: ${name}\ndescription: Tests\n---\n${body}`);

const collectionZip = () =>
  Buffer.from(
    zipSync({
      [`${repo}-${commit}/${skillPath}/SKILL.md`]: doc('review'),
      [`${repo}-${commit}/${skillPath}/scripts/run.sh`]: strToU8('echo run'),
    }),
  );

const rootZip = (name: string) =>
  Buffer.from(zipSync({ [`${repo}-${commit}/SKILL.md`]: doc(name) }));

const identifierFor = (legacy: string, key: string[]) => {
  const digest = createHash('sha256').update(JSON.stringify(key)).digest('hex').slice(0, 20);
  return `${legacy}-${digest}`;
};

interface FetchCall {
  init?: RequestInit;
  url: string;
}

const requestUrl = (input: RequestInfo | URL) =>
  typeof input === 'string' ? input : input instanceof URL ? input.href : input.url;

interface ForgejoFetchOptions {
  archives?: Record<string, Buffer>;
  commits?: Record<string, string>;
  defaultBranch?: string;
  defaultBranchStatus?: number;
  networkError?: boolean;
  token?: string;
}

const mockForgejoFetch = (options: ForgejoFetchOptions = {}) => {
  const defaultBranch = options.defaultBranch ?? 'main';
  const commits = options.commits ?? { [defaultBranch]: commit, release: commit };
  const archives = options.archives ?? { [commit]: collectionZip() };
  const calls: FetchCall[] = [];
  const fetch = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
    const url = requestUrl(input);
    calls.push({ init, url });
    if (!url.startsWith(forgejoApi)) return new Response('not found', { status: 404 });
    if (
      options.token &&
      new Headers(init?.headers).get('authorization') !== `token ${options.token}`
    ) {
      return new Response('denied', { status: 401 });
    }
    if (url === forgejoApi) {
      if (options.networkError) throw new TypeError('fetch failed');
      if (options.defaultBranchStatus) {
        return new Response('', { status: options.defaultBranchStatus });
      }
      return new Response(JSON.stringify({ default_branch: defaultBranch }), {
        headers: { 'content-type': 'application/json' },
        status: 200,
      });
    }
    if (url.startsWith(`${forgejoApi}/git/commits/`)) {
      const ref = decodeURIComponent(url.slice(`${forgejoApi}/git/commits/`.length));
      const sha = commits[ref];
      if (!sha) return new Response('not found', { status: 404 });
      return new Response(JSON.stringify({ sha }), {
        headers: { 'content-type': 'application/json' },
        status: 200,
      });
    }
    if (url.startsWith(`${forgejoApi}/archive/`) && url.endsWith('.zip')) {
      const sha = url.slice(`${forgejoApi}/archive/`.length, -4);
      const archive = archives[sha];
      if (!archive) return new Response('not found', { status: 404 });
      return new Response(archive as unknown as BodyInit, { status: 200 });
    }
    return new Response('not found', { status: 404 });
  });
  vi.stubGlobal('fetch', fetch);
  return { calls, fetch };
};

interface GitHubFetchOptions {
  defaultBranch?: string;
  networkError?: boolean;
  status?: number;
  token?: string;
}

const mockGitHubFetch = (options: GitHubFetchOptions = {}) => {
  const calls: FetchCall[] = [];
  const fetch = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
    const url = requestUrl(input);
    calls.push({ init, url });
    if (url !== githubApi) return new Response('not found', { status: 404 });
    if (options.networkError) throw new TypeError('fetch failed');
    if (
      options.token &&
      new Headers(init?.headers).get('authorization') !== `Bearer ${options.token}`
    ) {
      return new Response('', { status: 404 });
    }
    if (options.status) return new Response('', { status: options.status });
    return new Response(JSON.stringify({ default_branch: options.defaultBranch ?? 'main' }), {
      headers: { 'content-type': 'application/json' },
      status: 200,
    });
  });
  vi.stubGlobal('fetch', fetch);
  return { calls, fetch };
};

describe('default branch resolution for bare repository URLs', () => {
  let userId: string;
  let db: Awaited<ReturnType<typeof getTestDB>>;
  let importer: SkillImporter;
  let model: AgentSkillModel;

  beforeEach(async () => {
    userId = randomUUID();
    db = await getTestDB();
    await db.insert(users).values({ id: userId });
    importer = new SkillImporter(db, userId);
    model = new AgentSkillModel(db, userId);
  });

  afterEach(async () => {
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
    await db.delete(users).where(eq(users.id, userId));
    await db.delete(globalFiles).where(eq(globalFiles.creator, userId));
  });

  it('discovers and batch-imports a bare GitHub URL with its default branch, not HEAD', async () => {
    const { calls } = mockGitHubFetch({ defaultBranch: 'main' });
    const resolveCommit = vi.spyOn(GitHub.prototype, 'resolveCommit').mockResolvedValue(commit);
    vi.spyOn(GitHub.prototype, 'downloadCommitZip').mockResolvedValue(collectionZip());

    const scan = await importer.discoverGitHubSkills(githubBase);
    expect(scan.commit).toBe(commit);
    expect(scan.candidates.map(({ path }) => path)).toEqual([skillPath]);
    expect(resolveCommit).toHaveBeenCalledWith(
      expect.objectContaining({ branch: 'main', owner, repo }),
    );
    expect(calls).toHaveLength(1);
    expect(calls[0].url).toBe(githubApi);
    expect(new Headers(calls[0].init?.headers).get('accept')).toBe('application/vnd.github+json');
    expect(new Headers(calls[0].init?.headers).get('authorization')).toBeNull();

    const results = await importer.importGitHubSkills({
      ...scan,
      gitUrl: githubBase,
      selections: [{ path: skillPath, revision: null }],
    });
    expect(results).toEqual([{ path: skillPath, status: 'created' }]);
    expect(calls.filter(({ url }) => url === githubApi)).toHaveLength(2);

    const skill = (await model.findByName('review'))!;
    expect(skill.upstream).toMatchObject({
      installedCommit: commit,
      owner,
      path: skillPath,
      ref: 'main',
      repo,
    });
    expect(skill.upstream?.ref).not.toBe('HEAD');
    expect(skill.manifest.sourceUrl).toBe(
      `https://github.com/${owner}/${repo}/tree/${commit}/${skillPath}`,
    );
    expect(skill.identifier).toBe(
      identifierFor('owner-collection-review', [owner, repo, skillPath]),
    );
  });

  it('imports a bare GitHub URL and resolves the default branch through the Vault token', async () => {
    const token = 'ghp_secretToken';
    const { calls } = mockGitHubFetch({ defaultBranch: 'main', token });
    vi.spyOn(GitHub.prototype, 'resolveCommit').mockResolvedValue(commit);
    vi.spyOn(GitHub.prototype, 'downloadCommitZip').mockResolvedValue(rootZip('root-skill'));
    const githubToken = vi.fn(async () => token);
    const privateImporter = new SkillImporter(db, userId, undefined, { githubToken });

    const { skill, status } = await privateImporter.importFromGitHub({ gitUrl: githubBase });

    expect(status).toBe('created');
    expect(skill.upstream).toMatchObject({
      installedCommit: commit,
      owner,
      path: '',
      ref: 'main',
      repo,
    });
    expect(skill.upstream?.ref).not.toBe('HEAD');
    expect(skill.identifier).toBe(identifierFor('owner-collection', [owner, repo, '']));
    expect(calls.map(({ url }) => url)).toEqual([githubApi, githubApi]);
    expect(new Headers(calls[0].init?.headers).get('authorization')).toBeNull();
    expect(new Headers(calls[1].init?.headers).get('authorization')).toBe(`Bearer ${token}`);
    expect(githubToken).toHaveBeenCalled();
    expect(JSON.stringify(skill)).not.toContain(token);
  });

  it('resolves a private GitHub default branch through the connector when no Vault token exists', async () => {
    mockGitHubFetch({ status: 404 });
    vi.spyOn(GitHub.prototype, 'resolveCommit').mockResolvedValue(commit);
    vi.spyOn(GitHub.prototype, 'downloadCommitZip').mockResolvedValue(rootZip('connected'));
    const githubProxy = vi.fn().mockResolvedValue({
      data: { default_branch: 'trunk' },
      status: 200,
    });
    const connectedImporter = new SkillImporter(db, userId, undefined, { githubProxy });

    const { skill, status } = await connectedImporter.importFromGitHub({ gitUrl: githubBase });

    expect(status).toBe('created');
    expect(skill.upstream?.ref).toBe('trunk');
    expect(githubProxy).toHaveBeenCalledWith(
      expect.objectContaining({
        endpoint: `/repos/${owner}/${repo}`,
        method: 'GET',
        provider: 'github',
      }),
    );
  });

  it('discovers and batch-imports a bare Forgejo URL with its default branch, not HEAD', async () => {
    const { calls } = mockForgejoFetch({ defaultBranch: 'main' });

    const scan = await importer.discoverGitHubSkills(forgejoBase);
    expect(scan.commit).toBe(commit);
    expect(scan.candidates.map(({ path }) => path)).toEqual([skillPath]);
    expect(calls.some(({ url }) => url === `${forgejoApi}/git/commits/main`)).toBe(true);
    expect(calls.some(({ url }) => url === `${forgejoApi}/git/commits/HEAD`)).toBe(false);

    const results = await importer.importGitHubSkills({
      ...scan,
      gitUrl: forgejoBase,
      selections: [{ path: skillPath, revision: null }],
    });
    expect(results).toEqual([{ path: skillPath, status: 'created' }]);
    expect(calls.filter(({ url }) => url === forgejoApi)).toHaveLength(2);

    const skill = (await model.findByName('review'))!;
    expect(skill.upstream).toEqual({
      host,
      installedCommit: commit,
      installedFingerprint: expect.any(String),
      owner,
      path: skillPath,
      provider: 'forgejo',
      ref: 'main',
      repo,
    });
    expect(skill.manifest.sourceUrl).toBe(`${forgejoBase}/src/commit/${commit}/${skillPath}`);
    expect(skill.identifier).toBe(
      identifierFor('forgejo-code-example-com-owner-collection-review', [
        'forgejo',
        host,
        owner,
        repo,
        skillPath,
      ]),
    );
    expect(calls.every(({ url }) => url.startsWith(`https://${host}/`))).toBe(true);
  });

  it('imports a bare Forgejo URL with its default branch and retries with the host Vault token', async () => {
    const token = 'forgejo_secretToken';
    const { calls } = mockForgejoFetch({
      archives: { [commit]: rootZip('root-skill') },
      defaultBranch: 'trunk',
      token,
    });
    const forgejoToken = vi.fn(async (target: string) => (target === host ? token : undefined));
    const privateImporter = new SkillImporter(db, userId, undefined, { forgejoToken });

    const { skill, status } = await privateImporter.importFromGitHub({ gitUrl: forgejoBase });

    expect(status).toBe('created');
    expect(skill.upstream).toMatchObject({
      host,
      installedCommit: commit,
      path: '',
      provider: 'forgejo',
      ref: 'trunk',
    });
    expect(skill.upstream?.ref).not.toBe('HEAD');
    expect(skill.identifier).toBe(
      identifierFor('forgejo-code-example-com-owner-collection', [
        'forgejo',
        host,
        owner,
        repo,
        '',
      ]),
    );
    expect(forgejoToken).toHaveBeenCalledWith(host);
    const repoCalls = calls.filter(({ url }) => url === forgejoApi);
    expect(repoCalls).toHaveLength(2);
    expect(new Headers(repoCalls[0].init?.headers).get('authorization')).toBeNull();
    expect(new Headers(repoCalls[1].init?.headers).get('authorization')).toBe(`token ${token}`);
    expect(calls.some(({ url }) => url === `${forgejoApi}/git/commits/HEAD`)).toBe(false);
    expect(calls.some(({ url }) => url === `${forgejoApi}/git/commits/trunk`)).toBe(true);
    expect(calls.every(({ url }) => url.startsWith(`https://${host}/`))).toBe(true);
    expect(JSON.stringify(skill)).not.toContain(token);
  });

  it.each([
    { description: 'HTTP 404', status: 404 },
    { description: 'HTTP 403', status: 403 },
  ])(
    'fails a bare GitHub import on a default-branch $description lookup and stores nothing',
    async ({ status }) => {
      mockGitHubFetch({ status });
      const resolveCommit = vi.spyOn(GitHub.prototype, 'resolveCommit');
      const download = vi.spyOn(GitHub.prototype, 'downloadCommitZip');

      await expect(importer.importFromGitHub({ gitUrl: githubBase })).rejects.toMatchObject({
        code: 'NOT_FOUND',
        name: 'SkillImportError',
      });
      await expect(importer.discoverGitHubSkills(githubBase)).rejects.toMatchObject({
        code: 'NOT_FOUND',
        name: 'SkillImportError',
      });
      expect(resolveCommit).not.toHaveBeenCalled();
      expect(download).not.toHaveBeenCalled();
      expect((await model.findAll()).total).toBe(0);
    },
  );

  it('fails a bare GitHub import on a network default-branch lookup and stores nothing', async () => {
    const { calls } = mockGitHubFetch({ networkError: true });
    await expect(importer.importFromGitHub({ gitUrl: githubBase })).rejects.toMatchObject({
      code: 'DOWNLOAD_FAILED',
      name: 'SkillImportError',
    });
    expect(calls).toHaveLength(1);
    expect((await model.findAll()).total).toBe(0);
  });

  it('failed Forgejo default-branch lookups fail with the existing typed import error', async () => {
    mockForgejoFetch({ defaultBranchStatus: 403 });
    await expect(importer.importFromGitHub({ gitUrl: forgejoBase })).rejects.toMatchObject({
      code: 'NOT_FOUND',
      name: 'SkillImportError',
    });
    expect((await model.findAll()).total).toBe(0);

    mockForgejoFetch({ networkError: true });
    await expect(importer.importFromGitHub({ gitUrl: forgejoBase })).rejects.toMatchObject({
      code: 'DOWNLOAD_FAILED',
      name: 'SkillImportError',
    });
    expect((await model.findAll()).total).toBe(0);
  });

  it('reports an unconnected GitHub account when the connector cannot read the default branch', async () => {
    mockGitHubFetch({ status: 404 });
    const githubProxy = vi.fn().mockResolvedValue({
      data: { error: { code: 'NOT_CONNECTED' } },
      status: 403,
    });
    const connectedImporter = new SkillImporter(db, userId, undefined, { githubProxy });

    const failure = await connectedImporter
      .importFromGitHub({ gitUrl: githubBase })
      .catch((error) => error);

    expect(failure).toBeInstanceOf(SkillImportError);
    expect(failure).toMatchObject({ code: 'CONNECT_GITHUB' });
    expect((await model.findAll()).total).toBe(0);
  });

  it('keeps an explicit GitHub ref URL unchanged without a default-branch lookup', async () => {
    const fetch = vi.fn(() => {
      throw new Error('default branch lookup must not run for an explicit ref');
    });
    vi.stubGlobal('fetch', fetch);
    const resolveCommit = vi.spyOn(GitHub.prototype, 'resolveCommit').mockResolvedValue(commit);
    vi.spyOn(GitHub.prototype, 'downloadCommitZip').mockResolvedValue(collectionZip());

    const { skill } = await importer.importFromGitHub({
      gitUrl: `${githubBase}/tree/release/${skillPath}`,
    });

    expect(skill.upstream?.ref).toBe('release');
    expect(resolveCommit).toHaveBeenCalledWith(
      expect.objectContaining({ branch: 'release', owner, repo }),
    );
    expect(fetch).not.toHaveBeenCalled();
  });

  it('keeps an explicit importFromGitHub branch argument without a default-branch lookup', async () => {
    const fetch = vi.fn(() => {
      throw new Error('default branch lookup must not run for an explicit branch');
    });
    vi.stubGlobal('fetch', fetch);
    vi.spyOn(GitHub.prototype, 'resolveCommit').mockResolvedValue(commit);
    vi.spyOn(GitHub.prototype, 'downloadCommitZip').mockResolvedValue(rootZip('explicit'));

    const { skill } = await importer.importFromGitHub({ branch: 'release', gitUrl: githubBase });

    expect(skill.upstream?.ref).toBe('release');
    expect(fetch).not.toHaveBeenCalled();
  });

  it('keeps an explicit Forgejo ref URL unchanged without a default-branch lookup', async () => {
    const { calls } = mockForgejoFetch({ defaultBranch: 'main' });

    const { skill } = await importer.importFromGitHub({
      gitUrl: `${forgejoBase}/src/branch/release/${skillPath}`,
    });

    expect(skill.upstream?.ref).toBe('release');
    expect(calls.filter(({ url }) => url === forgejoApi)).toHaveLength(0);
    expect(calls.some(({ url }) => url === `${forgejoApi}/git/commits/release`)).toBe(true);
  });

  it('keeps existing HEAD-ref rows valid for update checks', async () => {
    const fetch = vi.fn(() => {
      throw new Error('update checks must not resolve the default branch');
    });
    vi.stubGlobal('fetch', fetch);
    const resolveCommit = vi.spyOn(GitHub.prototype, 'resolveCommit').mockResolvedValue(commit);
    vi.spyOn(GitHub.prototype, 'downloadCommitZip').mockResolvedValue(collectionZip());
    const legacy = await model.create({
      content: 'Review changes',
      description: 'Tests',
      identifier: identifierFor('owner-collection-review', [owner, repo, skillPath]),
      manifest: { description: 'Tests', name: 'review' },
      name: 'review',
      source: 'market',
      upstream: {
        installedCommit: commit,
        installedFingerprint: 'legacy-fingerprint',
        owner,
        path: skillPath,
        ref: 'HEAD',
        repo,
      },
    });

    expect((await importer.checkGitHubUpdates())[legacy.id]).toEqual({ status: 'current' });
    expect(resolveCommit).toHaveBeenCalledWith(
      expect.objectContaining({ branch: 'HEAD', owner, repo }),
    );
    expect(fetch).not.toHaveBeenCalled();
  });
});
