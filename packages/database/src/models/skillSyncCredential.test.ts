// @vitest-environment node
import { createHash } from 'node:crypto';

import { eq } from 'drizzle-orm';
import { afterEach, beforeEach, describe, expect, it } from 'vitest';

import { getTestDB } from '../core/getTestDB';
import { deleteTestUsers } from '../core/testCleanup';
import { skillSyncCredentials, users, workspaces } from '../schemas';
import type { LobeChatDatabase } from '../type';
import {
  generateSkillSyncToken,
  resolveSyncToken,
  SkillSyncCredentialModel,
  touchSyncCredential,
} from './skillSyncCredential';

const serverDB: LobeChatDatabase = await getTestDB();

const userId = 'skill-sync-user';
const otherUserId = 'skill-sync-other-user';
const workspaceId = 'skill-sync-workspace';

const sha256 = (value: string) => createHash('sha256').update(value).digest('hex');

const readRow = async (id: string) => {
  const [row] = await serverDB
    .select()
    .from(skillSyncCredentials)
    .where(eq(skillSyncCredentials.id, id));
  return row;
};

beforeEach(async () => {
  await serverDB.delete(skillSyncCredentials);
  await deleteTestUsers(serverDB);
  await serverDB.insert(users).values([{ id: userId }, { id: otherUserId }]);
  await serverDB.insert(workspaces).values({
    id: workspaceId,
    name: 'Skill Sync',
    primaryOwnerId: userId,
    slug: 'skill-sync',
  });
});

afterEach(async () => {
  await serverDB.delete(skillSyncCredentials);
  await deleteTestUsers(serverDB);
});

describe('SkillSyncCredentialModel.mint', () => {
  it('returns a lhsk_ bearer token whose sha256 is the only thing stored', async () => {
    const minted = await new SkillSyncCredentialModel(serverDB, userId).mint({
      label: 'GitHub Actions',
    });

    expect(minted.token).toMatch(/^lhsk_[A-Za-z0-9_-]{43}$/);
    expect(minted).toEqual({
      id: expect.any(String),
      label: 'GitHub Actions',
      token: minted.token,
    });

    const row = await readRow(minted.id);
    expect(row.tokenHash).toBe(sha256(minted.token));
    expect(row.tokenHash).toMatch(/^[a-f0-9]{64}$/);
    expect(row).toMatchObject({
      label: 'GitHub Actions',
      revokedAt: null,
      userId,
      workspaceId: null,
    });

    // The plaintext token appears nowhere in what was persisted.
    const rows = await serverDB.select().from(skillSyncCredentials);
    expect(JSON.stringify(rows)).not.toContain(minted.token);
  });

  it('mints a distinct token every time', async () => {
    const model = new SkillSyncCredentialModel(serverDB, userId);
    const first = await model.mint({ label: 'First' });
    const second = await model.mint({ label: 'Second' });

    expect(first.token).not.toBe(second.token);
    expect(first.id).not.toBe(second.id);
  });

  it('stores the workspace id in a workspace context and null in personal mode', async () => {
    const personal = await new SkillSyncCredentialModel(serverDB, userId).mint({
      label: 'Personal',
    });
    const workspace = await new SkillSyncCredentialModel(serverDB, userId, workspaceId).mint({
      label: 'Workspace',
    });

    expect((await readRow(personal.id)).workspaceId).toBeNull();
    expect((await readRow(workspace.id)).workspaceId).toBe(workspaceId);
  });
});

describe('SkillSyncCredentialModel.list', () => {
  it("lists only the owner's credentials without token material", async () => {
    const mine = new SkillSyncCredentialModel(serverDB, userId);
    const other = new SkillSyncCredentialModel(serverDB, otherUserId);

    const first = await mine.mint({ label: 'First' });
    const second = await mine.mint({ label: 'Second' });
    await other.mint({ label: 'Not mine' });

    const listed = await mine.list();

    expect(listed.map((item) => item.id).sort()).toEqual([first.id, second.id].sort());
    expect(listed.map((item) => item.label).sort()).toEqual(['First', 'Second']);
    for (const item of listed) {
      expect(item).not.toHaveProperty('token');
      expect(item).not.toHaveProperty('tokenHash');
      expect(item.workspaceId).toBeNull();
    }
    expect(JSON.stringify(listed)).not.toContain(first.token);
    expect(JSON.stringify(listed)).not.toContain(second.token);

    // Another owner sees only their own row.
    expect(await other.list()).toHaveLength(1);
  });

  it('keeps personal and workspace credentials apart in the same account', async () => {
    const personal = new SkillSyncCredentialModel(serverDB, userId);
    const workspace = new SkillSyncCredentialModel(serverDB, userId, workspaceId);

    const personalMint = await personal.mint({ label: 'Personal' });
    const workspaceMint = await workspace.mint({ label: 'Workspace' });

    expect((await personal.list()).map((item) => item.id)).toEqual([personalMint.id]);
    expect((await workspace.list()).map((item) => item.id)).toEqual([workspaceMint.id]);
  });

  it('still lists a credential after it is revoked, with the revocation time', async () => {
    const model = new SkillSyncCredentialModel(serverDB, userId);
    const minted = await model.mint({ label: 'CI' });

    await model.revoke(minted.id);

    const [listed] = await model.list();
    expect(listed.id).toBe(minted.id);
    expect(listed.revokedAt).toBeInstanceOf(Date);
  });
});

describe('resolveSyncToken', () => {
  it('resolves a minted token to the owner it was minted for', async () => {
    const minted = await new SkillSyncCredentialModel(serverDB, userId).mint({ label: 'CI' });

    await expect(resolveSyncToken(serverDB, minted.token)).resolves.toEqual({
      credentialId: minted.id,
      userId,
      workspaceId: null,
    });
  });

  it('resolves a workspace credential to its workspace', async () => {
    const minted = await new SkillSyncCredentialModel(serverDB, userId, workspaceId).mint({
      label: 'Workspace CI',
    });

    await expect(resolveSyncToken(serverDB, minted.token)).resolves.toEqual({
      credentialId: minted.id,
      userId,
      workspaceId,
    });
  });

  it('returns null once the credential is revoked', async () => {
    const model = new SkillSyncCredentialModel(serverDB, userId);
    const minted = await model.mint({ label: 'CI' });

    await expect(model.revoke(minted.id)).resolves.toBe(true);

    await expect(resolveSyncToken(serverDB, minted.token)).resolves.toBeNull();
  });

  it('returns null for unknown and malformed tokens without throwing', async () => {
    const minted = await new SkillSyncCredentialModel(serverDB, userId).mint({ label: 'CI' });

    const unknown = generateSkillSyncToken();
    expect(unknown).not.toBe(minted.token);
    await expect(resolveSyncToken(serverDB, unknown)).resolves.toBeNull();

    const malformed = [
      '',
      'lhsk_',
      minted.token.slice(0, -1),
      `${minted.token.slice(0, -1)}!`,
      `lsk_${'a'.repeat(43)}`,
      minted.token.slice('lhsk_'.length),
    ];

    for (const token of malformed) {
      await expect(resolveSyncToken(serverDB, token)).resolves.toBeNull();
    }
  });
});

describe('SkillSyncCredentialModel.revoke', () => {
  it('refuses a credential that belongs to another owner', async () => {
    const minted = await new SkillSyncCredentialModel(serverDB, userId).mint({ label: 'Mine' });

    const other = new SkillSyncCredentialModel(serverDB, otherUserId);
    await expect(other.revoke(minted.id)).resolves.toBe(false);

    // Same workspace, other member: still the minting owner's alone.
    const otherInWorkspace = new SkillSyncCredentialModel(serverDB, otherUserId, workspaceId);
    const workspaceMinted = await new SkillSyncCredentialModel(serverDB, userId, workspaceId).mint({
      label: 'Workspace mine',
    });
    await expect(otherInWorkspace.revoke(workspaceMinted.id)).resolves.toBe(false);

    expect((await readRow(minted.id)).revokedAt).toBeNull();
    expect((await readRow(workspaceMinted.id)).revokedAt).toBeNull();
    await expect(resolveSyncToken(serverDB, minted.token)).resolves.toMatchObject({ userId });
  });

  it('is idempotent and answers false for an unknown id', async () => {
    const model = new SkillSyncCredentialModel(serverDB, userId);
    const minted = await model.mint({ label: 'Mine' });

    await expect(model.revoke(minted.id)).resolves.toBe(true);
    await expect(model.revoke(minted.id)).resolves.toBe(false);
    await expect(model.revoke('skill-sync-missing')).resolves.toBe(false);
  });
});

describe('touchSyncCredential', () => {
  it('records the last successful use', async () => {
    const model = new SkillSyncCredentialModel(serverDB, userId);
    const minted = await model.mint({ label: 'CI' });

    expect((await model.list())[0].lastUsedAt).toBeNull();
    expect((await readRow(minted.id)).lastUsedAt).toBeNull();

    await touchSyncCredential(serverDB, minted.id);

    const [listed] = await model.list();
    expect(listed.lastUsedAt).toBeInstanceOf(Date);
  });
});
