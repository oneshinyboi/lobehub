// @vitest-environment node
import { randomUUID } from 'node:crypto';

import type { UserCredSummary } from '@lobechat/types';
import { eq } from 'drizzle-orm';
import { strToU8, zipSync } from 'fflate';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { getTestDB } from '@/database/core/getTestDB';
import { AgentSkillModel } from '@/database/models/agentSkill';
import { globalFiles, users } from '@/database/schemas';
import { Forgejo } from '@/server/modules/Forgejo';

import { SkillImportError } from './errors';
import { SkillImporter } from './importer';
import type { VaultCredsReader } from './vaultGitHubToken';
import { resolveVaultForgejoToken } from './vaultForgejoToken';

vi.mock('@/server/services/file/impls', () => ({
  createFileServiceModule: () => ({ uploadBuffer: vi.fn().mockResolvedValue({ key: 'test' }) }),
}));

const host = 'code.example.com';
const owner = 'owner';
const repo = 'collection';
const review = 'skills/team/review';
const other = 'skills/other/review';
const commitA = 'a'.repeat(40);
const commitB = 'b'.repeat(40);
const baseUrl = `https://${host}/${owner}/${repo}`;

const doc = (name: string, body = 'Review changes') =>
  strToU8(`---\nname: ${name}\ndescription: Tests\n---\n${body}`);

const zipFor = (commit: string, body = 'Review changes') =>
  Buffer.from(
    zipSync({
      [`${repo}-${commit}/${review}/SKILL.md`]: doc('review', body),
      [`${repo}-${commit}/${review}/scripts/run.sh`]: strToU8('echo run'),
      [`${repo}-${commit}/${other}/SKILL.md`]: doc('other'),
      [`${repo}-${commit}/skills/broken/SKILL.md`]: strToU8('---\nname: nope\n---'),
    }),
  );

interface FetchOptions {
  archives?: Record<string, Buffer>;
  commits?: Record<string, string>;
  defaultBranch?: string;
  rejectStatus?: number;
  token?: string;
}

const mockForgejoFetch = (options: FetchOptions = {}) => {
  const apiBase = `https://${host}/api/v1/repos/${owner}/${repo}`;
  const commits = options.commits ?? { HEAD: commitA, main: commitA };
  const archives = options.archives ?? { [commitA]: zipFor(commitA) };
  const calls: { init?: RequestInit; url: string }[] = [];
  const fetch = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
    const url = typeof input === 'string' ? input : input instanceof URL ? input.href : input.url;
    calls.push({ init, url });
    if (
      options.token &&
      new Headers(init?.headers).get('authorization') !== `token ${options.token}`
    ) {
      return new Response('denied', { status: options.rejectStatus ?? 401 });
    }
    if (url === apiBase) {
      return new Response(JSON.stringify({ default_branch: options.defaultBranch ?? 'main' }), {
        headers: { 'content-type': 'application/json' },
        status: 200,
      });
    }
    if (url.startsWith(`${apiBase}/git/commits/`)) {
      const ref = decodeURIComponent(url.slice(`${apiBase}/git/commits/`.length));
      const sha = commits[ref];
      if (!sha) return new Response('not found', { status: 404 });
      return new Response(JSON.stringify({ sha }), {
        headers: { 'content-type': 'application/json' },
        status: 200,
      });
    }
    if (url.startsWith(`${apiBase}/archive/`) && url.endsWith('.zip')) {
      const sha = url.slice(`${apiBase}/archive/`.length, -4);
      const archive = archives[sha];
      if (!archive) return new Response('not found', { status: 404 });
      return new Response(archive as unknown as BodyInit, { status: 200 });
    }
    return new Response('not found', { status: 404 });
  });
  vi.stubGlobal('fetch', fetch);
  return { calls, fetch };
};

describe('Forgejo skill import', () => {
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

  it('discovers and imports a Forgejo collection with a host-scoped upstream and identifier', async () => {
    const { calls } = mockForgejoFetch();
    const scan = await importer.discoverGitHubSkills(baseUrl);
    expect(scan.commit).toBe(commitA);
    expect(scan.candidates.map(({ path }) => path)).toEqual(['skills/broken', other, review]);
    expect(scan.candidates.find(({ path }) => path === 'skills/broken')?.status).toBe('invalid');
    expect(scan.candidates.find(({ path }) => path === review)).toMatchObject({
      description: 'Tests',
      name: 'review',
      revision: null,
      status: 'new',
    });
    expect(
      calls.filter(({ url }) => url === `https://${host}/api/v1/repos/${owner}/${repo}`),
    ).toHaveLength(1);
    expect(
      calls.some(
        ({ url }) => url === `https://${host}/api/v1/repos/${owner}/${repo}/git/commits/HEAD`,
      ),
    ).toBe(false);
    expect(
      calls.some(
        ({ url }) => url === `https://${host}/api/v1/repos/${owner}/${repo}/git/commits/main`,
      ),
    ).toBe(true);
    expect(
      calls.some(
        ({ url }) => url === `https://${host}/api/v1/repos/${owner}/${repo}/archive/${commitA}.zip`,
      ),
    ).toBe(true);
    expect(calls.every(({ url }) => url.startsWith(`https://${host}/`))).toBe(true);

    const results = await importer.importGitHubSkills({
      ...scan,
      gitUrl: baseUrl,
      selections: [{ path: review, revision: null }],
    });
    expect(results).toEqual([{ path: review, status: 'created' }]);

    const skill = (await model.findByName('review'))!;
    expect(skill.source).toBe('market');
    expect(skill.identifier).toMatch(
      /^forgejo-code-example-com-owner-collection-review-[a-f0-9]{20}$/,
    );
    expect(skill.identifier).not.toMatch(/^owner-collection-review-[a-f0-9]{20}$/);
    expect(skill.upstream).toEqual({
      host,
      installedCommit: commitA,
      installedFingerprint: expect.any(String),
      owner,
      path: review,
      provider: 'forgejo',
      ref: 'main',
      repo,
    });
    expect(skill.manifest.sourceUrl).toBe(`${baseUrl}/src/commit/${commitA}/${review}`);
    expect(skill.manifest.repository).toBe(baseUrl);
    expect(skill.resources?.['scripts/run.sh']).toBeDefined();
    expect(JSON.stringify(skill)).not.toContain('github.com');

    const rescanned = await importer.discoverGitHubSkills(baseUrl);
    const candidate = rescanned.candidates.find(({ path }) => path === review)!;
    expect(candidate.status).toBe('unchanged');
    expect(candidate.revision).toBe(`${skill.id}/${skill.updatedAt.toISOString()}`);
    expect(
      await importer.importGitHubSkills({
        ...rescanned,
        gitUrl: baseUrl,
        selections: [candidate],
      }),
    ).toEqual([{ path: review, status: 'unchanged' }]);
    expect((await model.findAll()).total).toBe(1);
  });

  it('imports through importFromGitHub with branch and tag URL forms', async () => {
    const { calls } = mockForgejoFetch({
      archives: { [commitA]: zipFor(commitA) },
      commits: { 'HEAD': commitA, 'main': commitA, 'v1.0.0': commitA },
    });

    const forgejo = new Forgejo();
    expect(forgejo.parseRepoUrl(baseUrl, 'develop')).toMatchObject({
      branch: 'develop',
      host,
      owner,
      provider: 'forgejo',
      repo,
    });
    expect(forgejo.parseRepoUrl(`${baseUrl}/src/tag/v1.0.0/${other}`)).toMatchObject({
      branch: 'v1.0.0',
      path: other,
    });
    expect(forgejo.parseRepoUrl(`${baseUrl}/src/commit/${commitA}/${review}`)).toMatchObject({
      branch: commitA,
      path: review,
    });

    const branchImport = await importer.importFromGitHub({
      gitUrl: `${baseUrl}/src/branch/main/${review}`,
    });
    expect(branchImport.status).toBe('created');
    expect(branchImport.skill.upstream).toMatchObject({
      host,
      installedCommit: commitA,
      owner,
      path: review,
      provider: 'forgejo',
      ref: 'main',
      repo,
    });
    expect(branchImport.skill.manifest.sourceUrl).toBe(
      `${baseUrl}/src/commit/${commitA}/${review}`,
    );
    expect(
      calls.some(
        ({ url }) => url === `https://${host}/api/v1/repos/${owner}/${repo}/git/commits/main`,
      ),
    ).toBe(true);

    const tagImport = await importer.importFromGitHub({
      gitUrl: `${baseUrl}/src/tag/v1.0.0/${other}`,
    });
    expect(tagImport.status).toBe('created');
    expect(tagImport.skill.upstream).toMatchObject({
      host,
      installedCommit: commitA,
      path: other,
      provider: 'forgejo',
      ref: 'v1.0.0',
    });
    expect(tagImport.skill.manifest.sourceUrl).toBe(`${baseUrl}/src/commit/${commitA}/${other}`);
    expect(
      calls.some(
        ({ url }) => url === `https://${host}/api/v1/repos/${owner}/${repo}/git/commits/v1.0.0`,
      ),
    ).toBe(true);
  });

  it.each([401, 403, 404])(
    'retries a private repository after HTTP %d with the Vault token and never stores it',
    async (status) => {
      const token = 'forgejo-secret-token';
      const { calls } = mockForgejoFetch({ rejectStatus: status, token });
      const forgejoToken = vi.fn(async (target: string) => (target === host ? token : undefined));
      const privateImporter = new SkillImporter(db, userId, undefined, { forgejoToken });

      const scan = await privateImporter.discoverGitHubSkills(baseUrl);
      expect(scan.candidates.map(({ path }) => path)).toContain(review);
      expect(forgejoToken).toHaveBeenCalledWith(host);
      const repoCalls = calls.filter(
        ({ url }) => url === `https://${host}/api/v1/repos/${owner}/${repo}`,
      );
      expect(repoCalls).toHaveLength(2);
      expect(new Headers(repoCalls[0].init?.headers).get('authorization')).toBeNull();
      expect(new Headers(repoCalls[1].init?.headers).get('authorization')).toBe(`token ${token}`);
      const commitCalls = calls.filter(({ url }) => url.includes('/git/commits/'));
      expect(commitCalls).toHaveLength(2);
      expect(new Headers(commitCalls[0].init?.headers).get('authorization')).toBeNull();
      expect(new Headers(commitCalls[1].init?.headers).get('authorization')).toBe(`token ${token}`);

      const imported = await privateImporter.importGitHubSkills({
        ...scan,
        gitUrl: baseUrl,
        selections: [{ path: review, revision: null }],
      });
      expect(imported).toEqual([{ path: review, status: 'created' }]);
      const skill = (await model.findByName('review'))!;
      expect(skill.upstream).toMatchObject({ host, provider: 'forgejo' });
      expect(JSON.stringify({ scan, skill })).not.toContain(token);
      expect(skill.identifier).not.toContain(token);
      expect(skill.manifest.sourceUrl).not.toContain(token);
      expect(Object.keys(skill.upstream ?? {})).not.toContain('token');
    },
  );

  it('reads a public repository without asking the Vault for a token', async () => {
    mockForgejoFetch();
    const forgejoToken = vi.fn(async () => 'unused-token');
    const publicImporter = new SkillImporter(db, userId, undefined, { forgejoToken });
    const scan = await publicImporter.discoverGitHubSkills(baseUrl);
    expect(scan.candidates.find(({ path }) => path === review)?.status).toBe('new');
    expect(forgejoToken).not.toHaveBeenCalled();
  });

  it('asks the shared Vault resolver with the Forgejo host when no forgejoToken is given', async () => {
    mockForgejoFetch({ token: 'shared-token' });
    const sharedResolver = vi.fn(async (host?: string) =>
      host === 'code.example.com' ? 'shared-token' : undefined,
    );
    const sharedImporter = new SkillImporter(db, userId, undefined, {
      githubToken: sharedResolver,
    });
    const scan = await sharedImporter.discoverGitHubSkills(baseUrl);
    expect(scan.candidates.find(({ path }) => path === review)?.status).toBe('new');
    expect(sharedResolver).toHaveBeenCalledWith(host);
  });

  it('fails with a typed NOT_FOUND error for a private repository without a token', async () => {
    mockForgejoFetch({ token: 'required-token' });
    const privateImporter = new SkillImporter(db, userId, undefined, {
      forgejoToken: async () => undefined,
    });
    await expect(privateImporter.discoverGitHubSkills(baseUrl)).rejects.toMatchObject({
      code: 'NOT_FOUND',
      name: 'SkillImportError',
    });
    expect((await model.findAll()).total).toBe(0);
  });

  it('checks updates and applies them on the Forgejo host while keeping provider and host', async () => {
    mockForgejoFetch({ archives: { [commitA]: zipFor(commitA) } });
    const { skill: installed } = await importer.importFromGitHub({
      gitUrl: `${baseUrl}/src/branch/main/${review}`,
    });
    expect(installed.upstream).toMatchObject({
      provider: 'forgejo',
      host,
      installedCommit: commitA,
    });

    const { calls: updateCalls } = mockForgejoFetch({
      archives: { [commitB]: zipFor(commitB, 'Use the updated instructions') },
      commits: { main: commitB },
    });
    const preview = (await importer.checkGitHubUpdates())[installed.id];
    expect(preview).toMatchObject({
      commit: commitB,
      localChanges: false,
      status: 'update',
    });
    if (preview.status !== 'update') throw new Error('Expected update');
    expect(updateCalls.length).toBeGreaterThan(0);
    expect(updateCalls.every(({ url }) => url.startsWith(`https://${host}/`))).toBe(true);
    expect(updateCalls.some(({ url }) => url.includes('api.github.com'))).toBe(false);
    expect(updateCalls.some(({ url }) => url.includes('/git/commits/main'))).toBe(true);

    const { skill: updated, status } = await importer.applyGitHubUpdate({
      commit: preview.commit,
      id: installed.id,
      revision: preview.revision,
    });
    expect(status).toBe('updated');
    expect(updated).toMatchObject({
      id: installed.id,
      identifier: installed.identifier,
    });
    expect(updated.content).toContain('Use the updated instructions');
    expect(updated.upstream).toEqual({
      host,
      installedCommit: commitB,
      installedFingerprint: expect.any(String),
      owner,
      path: review,
      provider: 'forgejo',
      ref: 'main',
      repo,
    });
    expect(updated.manifest.sourceUrl).toBe(`${baseUrl}/src/commit/${commitB}/${review}`);
    expect(JSON.stringify(updated)).not.toContain('github.com');
    expect((await importer.checkGitHubUpdates())[installed.id]).toEqual({ status: 'current' });

    vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new Error('offline')));
    expect((await importer.checkGitHubUpdates())[installed.id]).toEqual({ status: 'unavailable' });
  });

  it('keeps an explicit commit URL install pinned', async () => {
    mockForgejoFetch({
      archives: { [commitA]: zipFor(commitA) },
      commits: { [commitA]: commitA },
    });
    const { skill } = await importer.importFromGitHub({
      gitUrl: `${baseUrl}/src/commit/${commitA}/${review}`,
    });
    expect(skill.upstream).toMatchObject({
      installedCommit: commitA,
      provider: 'forgejo',
      ref: commitA,
    });
    expect((await importer.checkGitHubUpdates())[skill.id]).toEqual({ status: 'pinned' });
  });

  it('fails with NOT_FOUND when the host does not answer like a Forgejo API', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue(
        new Response('<!doctype html><html><body>Not Forgejo</body></html>', {
          headers: { 'content-type': 'text/html' },
          status: 200,
        }),
      ),
    );
    await expect(
      importer.discoverGitHubSkills('https://not-forgejo.example/owner/repo'),
    ).rejects.toMatchObject({ code: 'NOT_FOUND', name: 'SkillImportError' });

    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response('', { status: 404 })));
    await expect(
      importer.importFromGitHub({ gitUrl: 'https://not-forgejo.example/owner/repo' }),
    ).rejects.toMatchObject({ code: 'NOT_FOUND', name: 'SkillImportError' });
    await expect(
      importer.importFromGitHub({ gitUrl: 'https://not-forgejo.example/owner/repo' }),
    ).rejects.toBeInstanceOf(SkillImportError);

    await expect(
      importer.importFromGitHub({ gitUrl: 'https://not-forgejo.example/only-owner' }),
    ).rejects.toMatchObject({ code: 'INVALID_URL' });
  });
});

describe('resolveVaultForgejoToken', () => {
  const cred = (id: number, patch: Partial<UserCredSummary>): UserCredSummary => ({
    createdAt: '',
    id,
    key: `key-${id}`,
    name: `Cred ${id}`,
    type: 'kv-env',
    updatedAt: '',
    ...patch,
  });
  const reader = (
    creds: UserCredSummary[],
    plaintext: Record<number, Record<string, string>>,
  ): VaultCredsReader & { get: ReturnType<typeof vi.fn> } => ({
    get: vi.fn(async (id: number) => ({ plaintext: plaintext[id] })),
    list: async () => ({ data: creds }),
  });

  it('matches a credential by Forgejo key or host name and reads FORGEJO_TOKEN names', async () => {
    const vault = reader(
      [
        cred(1, { key: 'openai' }),
        cred(2, { key: 'code.example.com', name: 'Code host' }),
        cred(3, { key: 'forgejo', name: 'Forgejo' }),
      ],
      {
        2: { FORGEJO_PAT: 'pat' },
        3: { OTHER: 'x', FORGEJO_TOKEN: ' main-token ' },
      },
    );
    await expect(resolveVaultForgejoToken([vault], 'code.example.com')).resolves.toBe('main-token');
    expect(vault.get).toHaveBeenCalledWith(3, { decrypt: true });
  });

  it('accepts FORGEJO_ACCESS_TOKEN, FORGEJO_PAT or the only value', async () => {
    const byName = reader([cred(1, { key: 'my-forgejo' })], {
      1: { FORGEJO_ACCESS_TOKEN: 'access' },
    });
    await expect(resolveVaultForgejoToken([byName], 'other.example')).resolves.toBe('access');

    const pat = reader([cred(1, { name: 'git.example.com token' })], {
      1: { FORGEJO_PAT: 'pat' },
    });
    await expect(resolveVaultForgejoToken([pat], 'git.example.com')).resolves.toBe('pat');

    const only = reader([cred(1, { key: 'git.example.com' })], { 1: { TOKEN: ' only ' } });
    await expect(resolveVaultForgejoToken([only], 'git.example.com')).resolves.toBe('only');
  });

  it('ignores unrelated, OAuth and multi-value unnamed credentials and survives errors', async () => {
    const unrelated = reader(
      [cred(1, { key: 'openai' }), cred(2, { key: 'forgejo', type: 'oauth' })],
      {
        1: { FORGEJO_TOKEN: 'wrong' },
        2: { FORGEJO_TOKEN: 'oauth' },
      },
    );
    await expect(
      resolveVaultForgejoToken([unrelated], 'code.example.com'),
    ).resolves.toBeUndefined();
    expect(unrelated.get).not.toHaveBeenCalled();

    const broken = reader([cred(1, { key: 'forgejo' }), cred(2, { name: 'Forgejo backup' })], {
      2: { FORGEJO_TOKEN: 'backup' },
    });
    broken.get.mockRejectedValueOnce(new Error('forbidden'));
    await expect(resolveVaultForgejoToken([broken], 'code.example.com')).resolves.toBe('backup');
  });
});
