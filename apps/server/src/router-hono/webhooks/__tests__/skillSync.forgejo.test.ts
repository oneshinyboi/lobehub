// @vitest-environment node
import { randomUUID } from 'node:crypto';

import { eq } from 'drizzle-orm';
import { Hono } from 'hono';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { getTestDB } from '@/database/core/getTestDB';
import { SkillSyncCredentialModel } from '@/database/models/skillSyncCredential';
import { agentSkills, skillSyncCredentials, skillSyncDeliveries, users } from '@/database/schemas';
import type { LobeChatDatabase } from '@/database/type';
import { installedFingerprint, revisionOf } from '@/server/services/skill/githubUpdates';
import type * as SkillSyncModule from '@/server/services/skill/skillSync';
import {
  applySkillSyncPush,
  createSkillSyncImporter,
  type GitHubPushPayload,
  parseForgejoPushPayload,
} from '@/server/services/skill/skillSync';

import { skillSyncWebhook } from '../handlers/skillSync';
import { skillSyncForgejoWebhook } from '../handlers/skillSyncForgejo';

const mocks = vi.hoisted(() => ({
  applyError: null as Error | null,
  importerApply: vi.fn(),
  importerCtor: vi.fn(),
  importerDiscover: vi.fn(),
  importerImport: vi.fn(),
  marketCtor: vi.fn(),
  orgCreds: { kind: 'workspace-creds' },
  personalCreds: { kind: 'personal-creds' },
  proxyOAuthRequest: vi.fn(),
  resolveMarketUserContext: vi.fn(),
  resolveVaultForgejoToken: vi.fn(),
  resolveVaultGitHubToken: vi.fn(),
  workspaceOwned: vi.fn(),
}));

vi.mock('@/database/core/db-adaptor', () => ({
  getServerDB: vi.fn(async () => serverDB),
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

vi.mock('@/server/services/skill/vaultForgejoToken', () => ({
  resolveVaultForgejoToken: mocks.resolveVaultForgejoToken,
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

// Keep the real service for every test; only the 500-path test flips applyError.
vi.mock('@/server/services/skill/skillSync', async (importOriginal) => {
  const actual = await importOriginal<typeof SkillSyncModule>();
  return {
    ...actual,
    applySkillSyncPush: (
      params: Parameters<typeof actual.applySkillSyncPush>[0],
    ): ReturnType<typeof actual.applySkillSyncPush> => {
      if (mocks.applyError) return Promise.reject(mocks.applyError);
      return actual.applySkillSyncPush(params);
    },
  };
});

const serverDB: LobeChatDatabase = await getTestDB();

const userId = 'skill-sync-forgejo-webhook-user';
const host = 'forgejo.veryshiny.net';
const installedCommit = '1'.repeat(40);
const pushedCommit = '2'.repeat(40);
const zeroSha = '0'.repeat(40);

const app = new Hono().basePath('/api/webhooks');
app.post('/skills/github', skillSyncWebhook);
app.post('/skills/forgejo', skillSyncForgejoWebhook);

const clear = async () => {
  await serverDB.delete(skillSyncDeliveries);
  await serverDB.delete(agentSkills);
  await serverDB.delete(skillSyncCredentials);
  await serverDB.delete(users);
};

beforeEach(async () => {
  vi.clearAllMocks();
  mocks.applyError = null;
  await clear();
  await serverDB.insert(users).values({ id: userId });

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
});

afterEach(async () => {
  await clear();
});

const mint = async () => new SkillSyncCredentialModel(serverDB, userId).mint({ label: 'Forgejo' });

const bearer = (token: string) => ({ authorization: `Bearer ${token}` });

const payload = (overrides: Record<string, unknown> = {}) => ({
  after: pushedCommit,
  ref: 'refs/heads/main',
  repository: {
    full_name: 'Acme-Org/Agent-Skills',
    html_url: `https://${host}/Acme-Org/Agent-Skills`,
  },
  ...overrides,
});

const githubPayload = (overrides: Record<string, unknown> = {}) => ({
  after: pushedCommit,
  deleted: false,
  ref: 'refs/heads/main',
  repository: { full_name: 'Acme-Org/Agent-Skills' },
  ...overrides,
});

const post = (
  body: unknown,
  options: {
    headers?: Record<string, string>;
    path?: string;
    rawBody?: string;
    url?: string;
  } = {},
) =>
  app.request(options.url ?? `/api/webhooks${options.path ?? '/skills/forgejo'}`, {
    body: options.rawBody ?? JSON.stringify(body),
    headers: { 'content-type': 'application/json', ...options.headers },
    method: 'POST',
  });

const makeSkill = async (
  options: {
    content?: string;
    fingerprint?: string | null;
    host?: string;
    installedCommit?: string;
    name?: string;
    provider?: 'github' | 'forgejo';
    ref?: string;
    updatedAt?: Date;
  } = {},
) => {
  const name = options.name ?? 'demo';
  const description = 'A demo skill';
  const content = options.content ?? 'Do the work';
  const manifest = { description, name };
  const resources = {};
  const fingerprint = installedFingerprint({ content, description, manifest, name, resources });
  const upstream = {
    installedCommit: options.installedCommit ?? installedCommit,
    owner: 'Acme-Org',
    path: `skills/${name}`,
    ref: options.ref ?? 'main',
    repo: 'Agent-Skills',
    ...(options.provider ? { provider: options.provider } : {}),
    ...(options.host ? { host: options.host } : {}),
    ...(options.fingerprint === null
      ? {}
      : { installedFingerprint: options.fingerprint ?? fingerprint }),
  };
  const [skill] = await serverDB
    .insert(agentSkills)
    .values({
      content,
      description,
      identifier: `forgejo-${name}-${randomUUID()}`,
      manifest,
      name,
      resources,
      source: 'market',
      upstream,
      updatedAt: options.updatedAt,
      userId,
    })
    .returning();
  return skill;
};

const makeCredential = async () => {
  const minted = await mint();
  return { credentialId: minted.id, userId, workspaceId: null as string | null };
};

const lastUsedAt = async (credentialId: string) => {
  const [row] = await serverDB
    .select({ lastUsedAt: skillSyncCredentials.lastUsedAt })
    .from(skillSyncCredentials)
    .where(eq(skillSyncCredentials.id, credentialId));
  return row.lastUsedAt;
};

describe('parseForgejoPushPayload', () => {
  it('reads the host from repository.html_url (lowercased), the branch and the commit', () => {
    expect(
      parseForgejoPushPayload({
        after: pushedCommit,
        ref: 'refs/heads/main',
        repository: {
          full_name: 'Acme-Org/Agent-Skills',
          html_url: 'https://Forgejo.Veryshiny.net/Acme-Org/Agent-Skills',
        },
      }),
    ).toEqual({
      after: pushedCommit,
      branch: 'main',
      deleted: false,
      host,
      name: 'Agent-Skills',
      owner: 'Acme-Org',
      provider: 'forgejo',
    });
  });

  it('falls back to repository.owner.login + repository.name and keeps slashes in branch names', () => {
    expect(
      parseForgejoPushPayload({
        after: pushedCommit,
        ref: 'refs/heads/feature/sync',
        repository: {
          html_url: `https://${host}/acme-org/agent-skills/src/branch/main`,
          name: 'agent-skills',
          owner: { login: 'acme-org' },
        },
      }),
    ).toEqual({
      after: pushedCommit,
      branch: 'feature/sync',
      deleted: false,
      host,
      name: 'agent-skills',
      owner: 'acme-org',
      provider: 'forgejo',
    });
  });

  it('treats an after of 40 zeros as a deletion defensively (Forgejo has no deleted flag)', () => {
    expect(parseForgejoPushPayload(payload({ after: zeroSha }))).toMatchObject({
      after: zeroSha,
      branch: 'main',
      deleted: true,
      host,
      provider: 'forgejo',
    });
    expect(parseForgejoPushPayload(payload({ after: 'f'.repeat(40) }))?.deleted).toBe(false);
  });

  it('returns a null branch for tag and other non-branch refs', () => {
    expect(parseForgejoPushPayload(payload({ ref: 'refs/tags/v1.0.0' }))).toMatchObject({
      branch: null,
      deleted: false,
      host,
      provider: 'forgejo',
    });
    expect(parseForgejoPushPayload(payload({ ref: 'refs/heads/' }))?.branch).toBeNull();
    expect(parseForgejoPushPayload(payload({ ref: 'refs/pull/12/head' }))?.branch).toBeNull();
  });

  it('rejects a Forgejo 17 delete event payload (no after, before or deleted)', () => {
    expect(
      parseForgejoPushPayload({
        pusher_type: 'user',
        ref: 'refs/heads/main',
        ref_type: 'branch',
        repository: {
          full_name: 'Acme-Org/Agent-Skills',
          html_url: `https://${host}/Acme-Org/Agent-Skills`,
        },
      }),
    ).toBeNull();
  });

  it.each([
    null,
    [],
    'body',
    {},
    payload({ after: undefined }),
    payload({ after: 123 }),
    payload({ ref: undefined }),
    payload({ ref: 123 }),
    payload({ repository: undefined }),
    payload({ repository: {} }),
    payload({ repository: { full_name: 'acme-org/agent-skills' } }),
    payload({
      repository: { full_name: 'acme-org/agent-skills', html_url: 'not-a-url' },
    }),
    payload({
      repository: {
        full_name: 'acme-org/agent-skills',
        html_url: `http://${host}/acme-org/agent-skills`,
      },
    }),
    payload({
      repository: {
        full_name: 'acme-org/agent-skills',
        html_url: 'https://github.com/acme-org/agent-skills',
      },
    }),
    payload({ repository: { html_url: `https://${host}/acme-org/agent-skills` } }),
    payload({
      repository: { html_url: `https://${host}/acme-org/agent-skills`, name: 'agent-skills' },
    }),
  ])('rejects an invalid Forgejo push payload %#', (body) => {
    expect(parseForgejoPushPayload(body)).toBeNull();
  });
});

describe('createSkillSyncImporter (Forgejo Vault token)', () => {
  it('asks resolveVaultForgejoToken with the host and keeps the GitHub token for no host', async () => {
    const credential = { credentialId: 'cred-forgejo', userId, workspaceId: null };
    await createSkillSyncImporter(serverDB, credential);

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
      githubToken: (host?: string) => Promise<string | undefined>;
    };

    await expect(options.githubToken(host)).resolves.toBe('forgejo_vault');
    expect(mocks.resolveVaultForgejoToken).toHaveBeenCalledWith([mocks.personalCreds], host);
    expect(mocks.resolveVaultGitHubToken).not.toHaveBeenCalled();

    mocks.resolveVaultForgejoToken.mockClear();
    await expect(options.githubToken()).resolves.toBe('ghp_vault');
    expect(mocks.resolveVaultGitHubToken).toHaveBeenCalledWith([mocks.personalCreds]);
    expect(mocks.resolveVaultForgejoToken).not.toHaveBeenCalled();
  });

  it('never falls back to the GitHub token when a Forgejo host has no Vault token', async () => {
    const credential = { credentialId: 'cred-forgejo-missing', userId, workspaceId: null };
    await createSkillSyncImporter(serverDB, credential);
    const options = mocks.importerCtor.mock.calls[0][3] as {
      githubToken: (host?: string) => Promise<string | undefined>;
    };
    mocks.resolveVaultForgejoToken.mockResolvedValueOnce(undefined);

    await expect(options.githubToken(host)).resolves.toBeUndefined();
    expect(mocks.resolveVaultForgejoToken).toHaveBeenCalledWith([mocks.personalCreds], host);
    expect(mocks.resolveVaultGitHubToken).not.toHaveBeenCalled();
  });

  it('adds workspace-shared Vault credentials for a Forgejo host without falling back to GitHub', async () => {
    const workspaceId = 'skill-sync-forgejo-workspace';
    const credential = { credentialId: 'cred-forgejo-workspace', userId, workspaceId };
    await createSkillSyncImporter(serverDB, credential);

    const options = mocks.importerCtor.mock.calls[0][3] as {
      githubToken: (host?: string) => Promise<string | undefined>;
    };

    await expect(options.githubToken(host)).resolves.toBe('forgejo_vault');
    expect(mocks.workspaceOwned).toHaveBeenCalledWith({
      ...mocks.orgCreds,
      params: { workspaceId },
    });
    expect(mocks.resolveVaultForgejoToken).toHaveBeenCalledWith(
      [mocks.personalCreds, { owned: { ...mocks.orgCreds, params: { workspaceId } } }],
      host,
    );
    expect(mocks.resolveVaultGitHubToken).not.toHaveBeenCalled();
  });
});

describe('applySkillSyncPush (Forgejo)', () => {
  it('applies a Forgejo push and records a host/owner/repo delivery', async () => {
    const credential = await makeCredential();
    const skill = await makeSkill({
      host: 'FORGEJO.VERYSHINY.NET',
      name: 'forgejo-skill',
      provider: 'forgejo',
    });
    const push = parseForgejoPushPayload(payload())!;

    const results = await applySkillSyncPush({ credential, db: serverDB, push });

    expect(results).toEqual([{ skillId: skill.id, status: 'applied' }]);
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
        repo: 'forgejo.veryshiny.net/acme-org/agent-skills',
        skillId: skill.id,
        status: 'applied',
        userId,
        workspaceId: null,
      }),
    ]);
  });

  it('never matches a GitHub-tracked skill with the same owner/repo/ref', async () => {
    const credential = await makeCredential();
    const githubSkill = await makeSkill({ name: 'github-skill' });
    const explicitGithubSkill = await makeSkill({
      host: 'github.com',
      name: 'explicit-github-skill',
      provider: 'github',
    });
    const forgejoSkill = await makeSkill({
      host,
      name: 'forgejo-skill',
      provider: 'forgejo',
    });
    const push = parseForgejoPushPayload(payload())!;

    const results = await applySkillSyncPush({ credential, db: serverDB, push });

    expect(results).toEqual([{ skillId: forgejoSkill.id, status: 'applied' }]);
    expect(mocks.importerApply).toHaveBeenCalledTimes(1);
    expect(mocks.importerApply).toHaveBeenCalledWith(
      expect.objectContaining({ id: forgejoSkill.id }),
    );

    const rows = await serverDB.select().from(skillSyncDeliveries);
    expect(rows).toHaveLength(1);
    expect(rows[0]).toMatchObject({ skillId: forgejoSkill.id });
    expect(rows.some((row) => row.skillId === githubSkill.id)).toBe(false);
    expect(rows.some((row) => row.skillId === explicitGithubSkill.id)).toBe(false);
  });

  it('never matches a Forgejo skill from a GitHub push with the same owner/repo/ref', async () => {
    const credential = await makeCredential();
    const forgejoSkill = await makeSkill({ host, name: 'forgejo-skill', provider: 'forgejo' });
    const push: GitHubPushPayload = {
      after: pushedCommit,
      branch: 'main',
      deleted: false,
      name: 'Agent-Skills',
      owner: 'Acme-Org',
    };

    await expect(applySkillSyncPush({ credential, db: serverDB, push })).resolves.toEqual([]);

    expect(mocks.importerCtor).not.toHaveBeenCalled();
    expect(mocks.importerApply).not.toHaveBeenCalled();
    expect(await serverDB.select().from(skillSyncDeliveries)).toHaveLength(0);
    const [stored] = await serverDB
      .select()
      .from(agentSkills)
      .where(eq(agentSkills.id, forgejoSkill.id));
    expect(stored.upstream).toEqual(forgejoSkill.upstream);
  });

  it('does not match a Forgejo skill on another host', async () => {
    const credential = await makeCredential();
    await makeSkill({ host: 'code.example.com', name: 'other-host', provider: 'forgejo' });
    const push = parseForgejoPushPayload(payload())!;

    await expect(applySkillSyncPush({ credential, db: serverDB, push })).resolves.toEqual([]);

    expect(mocks.importerCtor).not.toHaveBeenCalled();
    expect(await serverDB.select().from(skillSyncDeliveries)).toHaveLength(0);
  });

  it('records ignored for a zero-sha delete and a non-commit after without applying', async () => {
    const credential = await makeCredential();
    const updatedAt = new Date('2026-01-01T00:00:00.000Z');
    const skill = await makeSkill({
      host,
      name: 'ignored-skill',
      provider: 'forgejo',
      updatedAt,
    });

    const deleted = await applySkillSyncPush({
      credential,
      db: serverDB,
      push: parseForgejoPushPayload(payload({ after: zeroSha }))!,
    });
    expect(deleted).toEqual([{ skillId: skill.id, status: 'ignored' }]);

    const nonCommit = await applySkillSyncPush({
      credential,
      db: serverDB,
      push: parseForgejoPushPayload(payload({ after: 'not-a-sha' }))!,
    });
    expect(nonCommit).toEqual([{ skillId: skill.id, status: 'ignored' }]);

    expect(mocks.importerCtor).not.toHaveBeenCalled();
    expect(mocks.importerApply).not.toHaveBeenCalled();

    const rows = await serverDB.select().from(skillSyncDeliveries);
    expect(rows).toHaveLength(2);
    expect(rows.find((row) => row.commit === zeroSha)).toMatchObject({
      error: null,
      ref: 'main',
      repo: 'forgejo.veryshiny.net/acme-org/agent-skills',
      skillId: skill.id,
      status: 'ignored',
    });
    expect(rows.find((row) => row.commit === 'not-a-sha')).toMatchObject({
      error: null,
      repo: 'forgejo.veryshiny.net/acme-org/agent-skills',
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

  it('records unchanged when the installed commit already equals after', async () => {
    const credential = await makeCredential();
    const skill = await makeSkill({
      host,
      installedCommit: pushedCommit,
      name: 'unchanged-skill',
      provider: 'forgejo',
    });

    const results = await applySkillSyncPush({
      credential,
      db: serverDB,
      push: parseForgejoPushPayload(payload())!,
    });

    expect(results).toEqual([{ skillId: skill.id, status: 'unchanged' }]);
    expect(mocks.importerCtor).toHaveBeenCalled();
    expect(mocks.importerDiscover).toHaveBeenCalledWith({
      branch: 'main',
      commit: pushedCommit,
      host,
      owner: 'Acme-Org',
      provider: 'forgejo',
      repo: 'Agent-Skills',
    });
    expect(mocks.importerImport).not.toHaveBeenCalled();
    const [row] = await serverDB.select().from(skillSyncDeliveries);
    expect(row).toMatchObject({
      error: null,
      repo: 'forgejo.veryshiny.net/acme-org/agent-skills',
      status: 'unchanged',
    });
  });

  it('records skipped_local_changes for a locally edited Forgejo skill and leaves it untouched', async () => {
    const credential = await makeCredential();
    const updatedAt = new Date('2026-01-02T00:00:00.000Z');
    const skill = await makeSkill({
      content: 'Local edit',
      fingerprint: installedFingerprint({
        content: 'Installed body',
        description: 'A demo skill',
        manifest: { description: 'A demo skill', name: 'edited-skill' },
        name: 'edited-skill',
        resources: {},
      }),
      host,
      name: 'edited-skill',
      provider: 'forgejo',
      updatedAt,
    });

    const results = await applySkillSyncPush({
      credential,
      db: serverDB,
      push: parseForgejoPushPayload(payload())!,
    });

    expect(results).toEqual([{ skillId: skill.id, status: 'skipped_local_changes' }]);
    expect(mocks.importerCtor).toHaveBeenCalled();
    expect(mocks.importerDiscover).toHaveBeenCalledWith({
      branch: 'main',
      commit: pushedCommit,
      host,
      owner: 'Acme-Org',
      provider: 'forgejo',
      repo: 'Agent-Skills',
    });
    expect(mocks.importerImport).not.toHaveBeenCalled();
    expect(mocks.importerApply).not.toHaveBeenCalled();

    const [row] = await serverDB.select().from(skillSyncDeliveries);
    expect(row).toMatchObject({
      error: null,
      repo: 'forgejo.veryshiny.net/acme-org/agent-skills',
      status: 'skipped_local_changes',
    });

    const [stored] = await serverDB.select().from(agentSkills).where(eq(agentSkills.id, skill.id));
    expect(stored).toMatchObject({
      content: 'Local edit',
      upstream: skill.upstream,
    });
    expect(stored.updatedAt.getTime()).toBe(updatedAt.getTime());
  });

  it('records a failed delivery when the importer throws', async () => {
    const credential = await makeCredential();
    const skill = await makeSkill({ host, name: 'failed-skill', provider: 'forgejo' });
    mocks.importerApply.mockRejectedValueOnce(new Error('forgejo reader failed'));

    const results = await applySkillSyncPush({
      credential,
      db: serverDB,
      push: parseForgejoPushPayload(payload())!,
    });

    expect(results).toEqual([{ skillId: skill.id, status: 'failed' }]);
    const [row] = await serverDB.select().from(skillSyncDeliveries);
    expect(row).toMatchObject({
      error: 'forgejo reader failed',
      repo: 'forgejo.veryshiny.net/acme-org/agent-skills',
      skillId: skill.id,
      status: 'failed',
    });
  });

  it('returns [] and writes nothing for a non-branch ref or an untracked branch', async () => {
    const credential = await makeCredential();
    await makeSkill({ host, name: 'demo', provider: 'forgejo' });

    await expect(
      applySkillSyncPush({
        credential,
        db: serverDB,
        push: parseForgejoPushPayload(payload({ ref: 'refs/tags/v1.0.0' }))!,
      }),
    ).resolves.toEqual([]);
    await expect(
      applySkillSyncPush({
        credential,
        db: serverDB,
        push: parseForgejoPushPayload(payload({ ref: 'refs/heads/release' }))!,
      }),
    ).resolves.toEqual([]);

    expect(await serverDB.select().from(skillSyncDeliveries)).toHaveLength(0);
    expect(mocks.importerCtor).not.toHaveBeenCalled();
  });
});

describe('POST /api/webhooks/skills/forgejo', () => {
  it('answers 401 for missing, other-scheme, malformed, unknown and revoked bearer tokens', async () => {
    const minted = await mint();
    const revoked = await mint();
    await new SkillSyncCredentialModel(serverDB, userId).revoke(revoked.id);

    const headersCases: Array<Record<string, string> | undefined> = [
      undefined,
      { authorization: `Basic ${minted.token}` },
      { authorization: `Token ${minted.token}` },
      { authorization: 'Bearer' },
      { authorization: `Bearer ${minted.token} extra` },
      { authorization: `Bearer lhsk_${'a'.repeat(43)}` },
      { authorization: `Bearer ${minted.token.slice(0, -1)}!` },
      bearer(revoked.token),
    ];

    for (const headers of headersCases) {
      const response = await post(payload(), { headers });
      expect(response.status).toBe(401);
      await expect(response.json()).resolves.toEqual({ error: expect.any(String) });
    }

    expect(await serverDB.select().from(skillSyncDeliveries)).toHaveLength(0);
    expect(await lastUsedAt(minted.id)).toBeNull();
    expect(await lastUsedAt(revoked.id)).toBeNull();
  });

  it('never accepts a token from the query string or request body', async () => {
    const minted = await mint();

    const inQuery = await post(payload(), {
      url: `/api/webhooks/skills/forgejo?token=${encodeURIComponent(minted.token)}`,
    });
    expect(inQuery.status).toBe(401);

    const inBody = await post(payload({ token: minted.token }));
    expect(inBody.status).toBe(401);

    const inBodyWithWrongHeader = await post(payload({ token: minted.token }), {
      headers: { authorization: `Bearer lhsk_${'b'.repeat(43)}` },
    });
    expect(inBodyWithWrongHeader.status).toBe(401);

    expect(await serverDB.select().from(skillSyncDeliveries)).toHaveLength(0);
    expect(await lastUsedAt(minted.id)).toBeNull();
  });

  it('answers 400 for non-JSON or incomplete payloads and leaves the credential untouched', async () => {
    const minted = await mint();
    const headers = bearer(minted.token);

    const invalid: Array<{ body?: unknown; rawBody?: string }> = [
      { rawBody: '{' },
      { body: null },
      { body: {} },
      { body: payload({ after: undefined }) },
      { body: payload({ ref: undefined }) },
      { body: payload({ repository: undefined }) },
      { body: payload({ repository: { html_url: `https://${host}/acme-org/agent-skills` } }) },
      {
        body: {
          pusher_type: 'user',
          ref: 'refs/heads/main',
          ref_type: 'branch',
          repository: {
            full_name: 'Acme-Org/Agent-Skills',
            html_url: `https://${host}/Acme-Org/Agent-Skills`,
          },
        },
      },
    ];

    for (const item of invalid) {
      const response = await post(item.body, { headers, rawBody: item.rawBody });
      expect(response.status).toBe(400);
      await expect(response.json()).resolves.toEqual({ error: expect.any(String) });
    }

    expect(await serverDB.select().from(skillSyncDeliveries)).toHaveLength(0);
    expect(await lastUsedAt(minted.id)).toBeNull();

    // Authentication still comes first for an unauthenticated invalid body.
    const unauthenticated = await post(undefined, { rawBody: '{' });
    expect(unauthenticated.status).toBe(401);
  });

  it('answers 400 without touching the skill for a Forgejo 17 delete event payload', async () => {
    const minted = await mint();
    const updatedAt = new Date('2026-01-04T00:00:00.000Z');
    const skill = await makeSkill({
      host,
      name: 'delete-event-skill',
      provider: 'forgejo',
      updatedAt,
    });

    const response = await post(
      {
        pusher_type: 'user',
        ref: 'refs/heads/main',
        ref_type: 'branch',
        repository: {
          full_name: 'Acme-Org/Agent-Skills',
          html_url: `https://${host}/Acme-Org/Agent-Skills`,
        },
        sender: { login: 'oneshinyboi' },
      },
      { headers: { ...bearer(minted.token), 'x-forgejo-event': 'delete' } },
    );

    expect(response.status).toBe(400);
    await expect(response.json()).resolves.toEqual({ error: expect.any(String) });
    expect(await lastUsedAt(minted.id)).toBeNull();
    expect(await serverDB.select().from(skillSyncDeliveries)).toHaveLength(0);
    const [stored] = await serverDB.select().from(agentSkills).where(eq(agentSkills.id, skill.id));
    expect(stored).toMatchObject({
      content: skill.content,
      upstream: skill.upstream,
    });
    expect(stored.updatedAt.getTime()).toBe(updatedAt.getTime());
  });

  it('returns [] and touches the credential for a tag push or an untracked branch', async () => {
    const minted = await mint();
    await makeSkill({ host, name: 'tag-skill', provider: 'forgejo' });

    const tagPush = await post(payload({ ref: 'refs/tags/v1.0.0' }), {
      headers: bearer(minted.token),
    });
    expect(tagPush.status).toBe(200);
    await expect(tagPush.json()).resolves.toEqual({ results: [] });

    const untrackedBranch = await post(payload({ ref: 'refs/heads/release' }), {
      headers: bearer(minted.token),
    });
    expect(untrackedBranch.status).toBe(200);
    await expect(untrackedBranch.json()).resolves.toEqual({ results: [] });

    expect(await lastUsedAt(minted.id)).toBeInstanceOf(Date);
    expect(await serverDB.select().from(skillSyncDeliveries)).toHaveLength(0);
    expect(mocks.importerCtor).not.toHaveBeenCalled();
  });

  it('applies a matched push through the importer and records the host/owner/repo delivery', async () => {
    const minted = await mint();
    const skill = await makeSkill({ host, name: 'applied-skill', provider: 'forgejo' });

    const response = await post(payload(), { headers: bearer(minted.token) });

    expect(response.status).toBe(200);
    await expect(response.json()).resolves.toEqual({
      results: [{ skillId: skill.id, status: 'applied' }],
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
    expect(mocks.importerApply).toHaveBeenCalledWith({
      commit: pushedCommit,
      id: skill.id,
      revision: `${skill.id}/${skill.updatedAt.toISOString()}`,
    });
    expect(await lastUsedAt(minted.id)).toBeInstanceOf(Date);

    // The importer's token resolver is host-aware: a Forgejo host asks the Vault
    // for that host's Forgejo token, never the GitHub token.
    const options = mocks.importerCtor.mock.calls[0][3] as {
      githubToken: (host?: string) => Promise<string | undefined>;
    };
    await expect(options.githubToken(host)).resolves.toBe('forgejo_vault');
    expect(mocks.resolveVaultForgejoToken).toHaveBeenCalledWith([mocks.personalCreds], host);
    expect(mocks.resolveVaultGitHubToken).not.toHaveBeenCalled();

    const rows = await serverDB.select().from(skillSyncDeliveries);
    expect(rows).toHaveLength(1);
    expect(rows[0]).toMatchObject({
      commit: pushedCommit,
      credentialId: minted.id,
      error: null,
      ref: 'main',
      repo: 'forgejo.veryshiny.net/acme-org/agent-skills',
      skillId: skill.id,
      status: 'applied',
      userId,
      workspaceId: null,
    });
  });

  it('leaves a GitHub-tracked skill with the same owner/repo/ref untouched', async () => {
    const minted = await mint();
    const githubSkill = await makeSkill({ name: 'github-skill' });
    const forgejoSkill = await makeSkill({ host, name: 'forgejo-skill', provider: 'forgejo' });

    const response = await post(payload(), { headers: bearer(minted.token) });

    expect(response.status).toBe(200);
    await expect(response.json()).resolves.toEqual({
      results: [{ skillId: forgejoSkill.id, status: 'applied' }],
    });

    const rows = await serverDB.select().from(skillSyncDeliveries);
    expect(rows).toHaveLength(1);
    expect(rows[0]).toMatchObject({
      repo: 'forgejo.veryshiny.net/acme-org/agent-skills',
      skillId: forgejoSkill.id,
      status: 'applied',
    });
    const [stored] = await serverDB
      .select()
      .from(agentSkills)
      .where(eq(agentSkills.id, githubSkill.id));
    expect(stored.upstream).toEqual(githubSkill.upstream);
    expect(stored.content).toBe(githubSkill.content);
  });

  it('leaves a Forgejo-tracked skill untouched when the GitHub route receives a push', async () => {
    const minted = await mint();
    const forgejoSkill = await makeSkill({ host, name: 'forgejo-skill', provider: 'forgejo' });

    const response = await post(githubPayload(), {
      headers: bearer(minted.token),
      path: '/skills/github',
    });

    expect(response.status).toBe(200);
    await expect(response.json()).resolves.toEqual({ results: [] });
    expect(mocks.importerCtor).not.toHaveBeenCalled();
    expect(await serverDB.select().from(skillSyncDeliveries)).toHaveLength(0);
    const [stored] = await serverDB
      .select()
      .from(agentSkills)
      .where(eq(agentSkills.id, forgejoSkill.id));
    expect(stored.upstream).toEqual(forgejoSkill.upstream);
    expect(stored.content).toBe(forgejoSkill.content);
  });

  it('records ignored for zero-sha deletes and non-commit pushes without applying', async () => {
    const minted = await mint();
    const updatedAt = new Date('2026-01-03T00:00:00.000Z');
    const skill = await makeSkill({
      host,
      name: 'ignored-skill',
      provider: 'forgejo',
      updatedAt,
    });

    for (const after of [zeroSha, 'not-a-sha']) {
      const response = await post(payload({ after }), { headers: bearer(minted.token) });
      expect(response.status).toBe(200);
      await expect(response.json()).resolves.toEqual({
        results: [{ skillId: skill.id, status: 'ignored' }],
      });
    }

    expect(mocks.importerCtor).not.toHaveBeenCalled();
    const rows = await serverDB.select().from(skillSyncDeliveries);
    expect(rows).toHaveLength(2);
    for (const row of rows) {
      expect(row).toMatchObject({
        credentialId: minted.id,
        error: null,
        ref: 'main',
        repo: 'forgejo.veryshiny.net/acme-org/agent-skills',
        skillId: skill.id,
        status: 'ignored',
      });
    }
    const [stored] = await serverDB.select().from(agentSkills).where(eq(agentSkills.id, skill.id));
    expect(stored).toMatchObject({
      content: skill.content,
      manifest: skill.manifest,
      resources: skill.resources,
      upstream: skill.upstream,
    });
    expect(stored.updatedAt.getTime()).toBe(updatedAt.getTime());
  });

  it('records skipped_local_changes for a locally edited Forgejo skill', async () => {
    const minted = await mint();
    const skill = await makeSkill({
      content: 'Local edit',
      fingerprint: installedFingerprint({
        content: 'Original body',
        description: 'A demo skill',
        manifest: { description: 'A demo skill', name: 'edited-skill' },
        name: 'edited-skill',
        resources: {},
      }),
      host,
      name: 'edited-skill',
      provider: 'forgejo',
    });

    const response = await post(payload(), { headers: bearer(minted.token) });

    expect(response.status).toBe(200);
    await expect(response.json()).resolves.toEqual({
      results: [{ skillId: skill.id, status: 'skipped_local_changes' }],
    });
    expect(mocks.importerCtor).toHaveBeenCalled();
    expect(mocks.importerDiscover).toHaveBeenCalledWith({
      branch: 'main',
      commit: pushedCommit,
      host,
      owner: 'Acme-Org',
      provider: 'forgejo',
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
  });

  it('answers 500 when applying the push throws', async () => {
    const minted = await mint();
    await makeSkill({ host, name: 'boom-skill', provider: 'forgejo' });
    mocks.applyError = new Error('apply exploded');

    const response = await post(payload(), { headers: bearer(minted.token) });

    expect(response.status).toBe(500);
    await expect(response.json()).resolves.toEqual({ error: 'apply exploded' });
  });
});
