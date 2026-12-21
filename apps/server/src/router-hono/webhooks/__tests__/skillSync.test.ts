// @vitest-environment node
import { randomUUID } from 'node:crypto';

import type { GitHubSkillUpstream } from '@lobechat/types';
import { eq } from 'drizzle-orm';
import { Hono } from 'hono';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { getTestDB } from '@/database/core/getTestDB';
import { SkillSyncCredentialModel } from '@/database/models/skillSyncCredential';
import { agentSkills, skillSyncCredentials, skillSyncDeliveries, users } from '@/database/schemas';
import type { LobeChatDatabase } from '@/database/type';
import { installedFingerprint } from '@/server/services/skill/githubUpdates';

import { skillSyncWebhook } from '../handlers/skillSync';

const mocks = vi.hoisted(() => ({
  importerApply: vi.fn(),
  importerCtor: vi.fn(),
  importerDiscover: vi.fn(),
  importerImport: vi.fn(),
  marketCtor: vi.fn(),
  proxyOAuthRequest: vi.fn(),
  resolveMarketUserContext: vi.fn(),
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
      creds: { kind: 'personal-creds' },
      organizations: { creds: () => ({ kind: 'workspace-creds' }) },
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

const userId = 'skill-sync-webhook-user';
const installedCommit = '1'.repeat(40);
const pushedCommit = '2'.repeat(40);

const app = new Hono().basePath('/api/webhooks');
app.post('/skills/github', skillSyncWebhook);

const clear = async () => {
  await serverDB.delete(skillSyncDeliveries);
  await serverDB.delete(agentSkills);
  await serverDB.delete(skillSyncCredentials);
  await serverDB.delete(users);
};

beforeEach(async () => {
  vi.clearAllMocks();
  await clear();
  await serverDB.insert(users).values({ id: userId });

  mocks.resolveMarketUserContext.mockResolvedValue({
    marketAccessToken: 'market-token',
    marketUserInfo: { email: 'owner@example.com', userId },
  });
  mocks.resolveVaultGitHubToken.mockResolvedValue('ghp_vault');
  mocks.workspaceOwned.mockImplementation((reader) => reader);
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

const mint = async () => new SkillSyncCredentialModel(serverDB, userId).mint({ label: 'CI' });

const bearer = (token: string) => ({ authorization: `Bearer ${token}` });

const payload = (overrides: Record<string, unknown> = {}) => ({
  after: pushedCommit,
  ref: 'refs/heads/main',
  repository: { full_name: 'Acme-Org/Agent-Skills' },
  ...overrides,
});

const post = (
  body: unknown,
  options: { headers?: Record<string, string>; rawBody?: string; url?: string } = {},
) =>
  app.request(options.url ?? '/api/webhooks/skills/github', {
    body: options.rawBody ?? JSON.stringify(body),
    headers: { 'content-type': 'application/json', ...options.headers },
    method: 'POST',
  });

const makeSkill = async (options: { name?: string; fingerprint?: string | null } = {}) => {
  const name = options.name ?? 'demo';
  const description = 'A demo skill';
  const content = 'Do the work';
  const manifest = { description, name };
  const resources = {};
  const fingerprint = installedFingerprint({ content, description, manifest, name, resources });
  const upstream = {
    installedCommit,
    owner: 'acme-org',
    path: `skills/${name}`,
    ref: 'main',
    repo: 'agent-skills',
    ...(options.fingerprint === null
      ? {}
      : { installedFingerprint: options.fingerprint ?? fingerprint }),
  };
  const [skill] = await serverDB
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
      userId,
    })
    .returning();
  return skill;
};

const lastUsedAt = async (credentialId: string) => {
  const [row] = await serverDB
    .select({ lastUsedAt: skillSyncCredentials.lastUsedAt })
    .from(skillSyncCredentials)
    .where(eq(skillSyncCredentials.id, credentialId));
  return row.lastUsedAt;
};

describe('POST /api/webhooks/skills/github', () => {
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
      url: `/api/webhooks/skills/github?token=${encodeURIComponent(minted.token)}`,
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
      { body: payload({ ref: 123 }) },
      { body: payload({ deleted: 'yes' }) },
      { body: payload({ repository: undefined }) },
      { body: payload({ repository: { name: 'agent-skills' } }) },
    ];

    for (const item of invalid) {
      const response = await post(item.body, {
        headers,
        rawBody: item.rawBody,
      });
      expect(response.status).toBe(400);
      await expect(response.json()).resolves.toEqual({ error: expect.any(String) });
    }

    expect(await serverDB.select().from(skillSyncDeliveries)).toHaveLength(0);
    expect(await lastUsedAt(minted.id)).toBeNull();

    // Authentication still comes first for an unauthenticated invalid body.
    const unauthenticated = await post(undefined, { rawBody: '{' });
    expect(unauthenticated.status).toBe(401);
  });

  it('returns [] and touches the credential for a valid push with no tracked branch', async () => {
    const minted = await mint();
    await makeSkill({ name: 'demo' });

    const tagPush = await post(payload({ ref: 'refs/tags/v1.0.0' }), {
      headers: bearer(minted.token),
    });
    expect(tagPush.status).toBe(200);
    await expect(tagPush.json()).resolves.toEqual({ results: [] });

    const untrackedBranch = await post(
      payload({ ref: 'refs/heads/release', repository: { full_name: 'acme-org/agent-skills' } }),
      { headers: bearer(minted.token) },
    );
    expect(untrackedBranch.status).toBe(200);
    await expect(untrackedBranch.json()).resolves.toEqual({ results: [] });

    expect(await lastUsedAt(minted.id)).toBeInstanceOf(Date);
    expect(await serverDB.select().from(skillSyncDeliveries)).toHaveLength(0);
  });

  it('records unchanged once for a matched commit and answers [] when the push is redelivered', async () => {
    const minted = await mint();
    const skill = await makeSkill({ name: 'unchanged-skill' });
    await serverDB
      .update(agentSkills)
      .set({
        upstream: { ...(skill.upstream as GitHubSkillUpstream), installedCommit: pushedCommit },
      })
      .where(eq(agentSkills.id, skill.id));

    const first = await post(payload(), { headers: bearer(minted.token) });
    expect(first.status).toBe(200);
    await expect(first.json()).resolves.toEqual({
      results: [{ skillId: skill.id, status: 'unchanged' }],
    });
    expect(await lastUsedAt(minted.id)).toBeInstanceOf(Date);
    expect(mocks.importerDiscover).toHaveBeenCalledWith({
      branch: 'main',
      commit: pushedCommit,
      owner: 'Acme-Org',
      provider: 'github',
      repo: 'Agent-Skills',
    });
    expect(mocks.importerApply).not.toHaveBeenCalled();

    const rows = await serverDB.select().from(skillSyncDeliveries);
    expect(rows).toHaveLength(1);
    expect(rows[0]).toMatchObject({
      commit: pushedCommit,
      credentialId: minted.id,
      error: null,
      ref: 'main',
      repo: 'acme-org/agent-skills',
      skillId: skill.id,
      status: 'unchanged',
      userId,
      workspaceId: null,
    });

    const second = await post(payload(), { headers: bearer(minted.token) });
    expect(second.status).toBe(200);
    await expect(second.json()).resolves.toEqual({ results: [] });
    expect(await serverDB.select().from(skillSyncDeliveries)).toHaveLength(1);
  });

  it('applies a matched push through the importer and returns the written result', async () => {
    const minted = await mint();
    const skill = await makeSkill({ name: 'applied-skill' });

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

    const rows = await serverDB.select().from(skillSyncDeliveries);
    expect(rows).toHaveLength(1);
    expect(rows[0]).toMatchObject({
      commit: pushedCommit,
      credentialId: minted.id,
      error: null,
      ref: 'main',
      repo: 'acme-org/agent-skills',
      skillId: skill.id,
      status: 'applied',
      userId,
      workspaceId: null,
    });
  });

  it('records ignored pushes without changing the skill', async () => {
    const minted = await mint();
    const skill = await makeSkill({ name: 'ignored-skill' });

    const invalidSha = await post(payload({ after: 'not-a-sha' }), {
      headers: bearer(minted.token),
    });
    expect(invalidSha.status).toBe(200);
    await expect(invalidSha.json()).resolves.toEqual({
      results: [{ skillId: skill.id, status: 'ignored' }],
    });

    const deleted = await post(payload({ deleted: true }), {
      headers: bearer(minted.token),
    });
    expect(deleted.status).toBe(200);
    await expect(deleted.json()).resolves.toEqual({
      results: [{ skillId: skill.id, status: 'ignored' }],
    });

    expect(mocks.importerCtor).not.toHaveBeenCalled();
    const rows = await serverDB.select().from(skillSyncDeliveries);
    expect(rows).toHaveLength(2);
    expect(rows.find((row) => row.commit === 'not-a-sha')).toMatchObject({
      error: null,
      status: 'ignored',
    });
    expect(rows.find((row) => row.commit === pushedCommit)).toMatchObject({
      error: null,
      status: 'ignored',
    });

    const [stored] = await serverDB.select().from(agentSkills).where(eq(agentSkills.id, skill.id));
    expect(stored).toMatchObject({
      content: skill.content,
      manifest: skill.manifest,
      resources: skill.resources,
      upstream: skill.upstream,
    });
  });

  it('records skipped_local_changes for a locally edited skill and leaves it untouched', async () => {
    const minted = await mint();
    const skill = await makeSkill({
      fingerprint: installedFingerprint({
        content: 'Original body',
        description: 'A demo skill',
        manifest: { description: 'A demo skill', name: 'edited-skill' },
        name: 'edited-skill',
        resources: {},
      }),
      name: 'edited-skill',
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
      owner: 'Acme-Org',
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
      content: skill.content,
      manifest: skill.manifest,
      resources: skill.resources,
      updatedAt: skill.updatedAt,
      upstream: skill.upstream,
    });
  });
});
