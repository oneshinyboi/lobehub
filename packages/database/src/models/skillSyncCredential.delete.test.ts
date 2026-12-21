// @vitest-environment node
import { eq } from 'drizzle-orm';
import { afterEach, beforeEach, describe, expect, it } from 'vitest';

import { getTestDB } from '../core/getTestDB';
import { deleteTestUsers } from '../core/testCleanup';
import { skillSyncCredentials, skillSyncDeliveries, users, workspaces } from '../schemas';
import type { LobeChatDatabase } from '../type';
import { resolveSyncToken, SkillSyncCredentialModel } from './skillSyncCredential';
import { SkillSyncDeliveryModel } from './skillSyncDelivery';

const serverDB: LobeChatDatabase = await getTestDB();

const userId = 'skill-sync-delete-user';
const otherUserId = 'skill-sync-delete-other-user';
const workspaceId = 'skill-sync-delete-workspace';
const otherWorkspaceId = 'skill-sync-delete-other-workspace';

const readCredential = async (id: string) => {
  const [row] = await serverDB
    .select()
    .from(skillSyncCredentials)
    .where(eq(skillSyncCredentials.id, id));
  return row;
};

const readDeliveries = async (credentialId: string) =>
  serverDB
    .select()
    .from(skillSyncDeliveries)
    .where(eq(skillSyncDeliveries.credentialId, credentialId));

const clear = async () => {
  await serverDB.delete(skillSyncDeliveries);
  await serverDB.delete(skillSyncCredentials);
  await deleteTestUsers(serverDB);
};

beforeEach(async () => {
  await clear();
  await serverDB.insert(users).values([{ id: userId }, { id: otherUserId }]);
  await serverDB.insert(workspaces).values([
    {
      id: workspaceId,
      name: 'Skill Sync Delete',
      primaryOwnerId: userId,
      slug: 'skill-sync-delete',
    },
    {
      id: otherWorkspaceId,
      name: 'Skill Sync Delete Other',
      primaryOwnerId: userId,
      slug: 'skill-sync-delete-other',
    },
  ]);
});

afterEach(async () => {
  await clear();
});

describe('SkillSyncCredentialModel.delete', () => {
  it('deletes an active credential of the caller, removes it from list and stops resolving its token', async () => {
    const model = new SkillSyncCredentialModel(serverDB, userId);
    const minted = await model.mint({ label: 'Active' });

    await expect(resolveSyncToken(serverDB, minted.token)).resolves.toMatchObject({
      credentialId: minted.id,
    });

    await expect(model.delete(minted.id)).resolves.toBe(true);

    expect(await readCredential(minted.id)).toBeUndefined();
    await expect(model.list()).resolves.toEqual([]);
    await expect(resolveSyncToken(serverDB, minted.token)).resolves.toBeNull();

    // A second delete and an unknown id both answer false and change nothing.
    await expect(model.delete(minted.id)).resolves.toBe(false);
    await expect(model.delete('skill-sync-delete-missing')).resolves.toBe(false);
  });

  it('deletes an already revoked credential', async () => {
    const model = new SkillSyncCredentialModel(serverDB, userId);
    const minted = await model.mint({ label: 'Revoked' });

    await expect(model.revoke(minted.id)).resolves.toBe(true);
    await expect(resolveSyncToken(serverDB, minted.token)).resolves.toBeNull();

    await expect(model.delete(minted.id)).resolves.toBe(true);

    expect(await readCredential(minted.id)).toBeUndefined();
    await expect(model.list()).resolves.toEqual([]);
    await expect(model.delete(minted.id)).resolves.toBe(false);
  });

  it("refuses another owner's credential and leaves it intact", async () => {
    const mine = await new SkillSyncCredentialModel(serverDB, userId).mint({ label: 'Mine' });
    const workspaceMine = await new SkillSyncCredentialModel(serverDB, userId, workspaceId).mint({
      label: 'Workspace mine',
    });

    const other = new SkillSyncCredentialModel(serverDB, otherUserId);
    await expect(other.delete(mine.id)).resolves.toBe(false);

    // Same workspace, other member: credentials stay creator-scoped.
    const otherInWorkspace = new SkillSyncCredentialModel(serverDB, otherUserId, workspaceId);
    await expect(otherInWorkspace.delete(workspaceMine.id)).resolves.toBe(false);

    expect(await readCredential(mine.id)).toBeDefined();
    expect(await readCredential(workspaceMine.id)).toBeDefined();
    await expect(resolveSyncToken(serverDB, mine.token)).resolves.toMatchObject({ userId });
    await expect(resolveSyncToken(serverDB, workspaceMine.token)).resolves.toMatchObject({
      userId,
      workspaceId,
    });
  });

  it('refuses a credential of another workspace and keeps personal and workspace scopes apart', async () => {
    const personal = new SkillSyncCredentialModel(serverDB, userId);
    const workspace = new SkillSyncCredentialModel(serverDB, userId, workspaceId);
    const otherWorkspace = new SkillSyncCredentialModel(serverDB, userId, otherWorkspaceId);

    const personalMint = await personal.mint({ label: 'Personal' });
    const workspaceMint = await workspace.mint({ label: 'Workspace' });

    // A workspace request cannot delete the same user's personal credential.
    await expect(workspace.delete(personalMint.id)).resolves.toBe(false);
    expect(await readCredential(personalMint.id)).toBeDefined();

    // A personal request cannot delete that user's workspace credential.
    await expect(personal.delete(workspaceMint.id)).resolves.toBe(false);
    expect(await readCredential(workspaceMint.id)).toBeDefined();

    // Another workspace of the same user cannot delete it either.
    await expect(otherWorkspace.delete(workspaceMint.id)).resolves.toBe(false);
    expect(await readCredential(workspaceMint.id)).toBeDefined();

    // The owning scope can.
    await expect(workspace.delete(workspaceMint.id)).resolves.toBe(true);
    expect(await readCredential(workspaceMint.id)).toBeUndefined();
    await expect(personal.delete(personalMint.id)).resolves.toBe(true);
    expect(await readCredential(personalMint.id)).toBeUndefined();
  });

  it('removes the delivery rows recorded with the credential through the cascade', async () => {
    const model = new SkillSyncCredentialModel(serverDB, userId);
    const credential = await model.mint({ label: 'With deliveries' });
    const untouched = await model.mint({ label: 'Other token' });
    const deliveries = new SkillSyncDeliveryModel(serverDB, userId);

    await deliveries.record({
      commit: 'a'.repeat(40),
      credentialId: credential.id,
      ref: 'main',
      repo: 'acme-org/agent-skills',
      skillId: null,
      status: 'applied',
    });
    await deliveries.record({
      commit: 'b'.repeat(40),
      credentialId: credential.id,
      ref: 'main',
      repo: 'acme-org/agent-skills',
      skillId: null,
      status: 'ignored',
    });
    await deliveries.record({
      commit: 'c'.repeat(40),
      credentialId: untouched.id,
      ref: 'main',
      repo: 'acme-org/agent-skills',
      skillId: null,
      status: 'failed',
    });

    expect(await readDeliveries(credential.id)).toHaveLength(2);
    expect(await readDeliveries(untouched.id)).toHaveLength(1);

    await expect(model.delete(credential.id)).resolves.toBe(true);

    expect(await readCredential(credential.id)).toBeUndefined();
    expect(await readDeliveries(credential.id)).toHaveLength(0);
    expect(await readDeliveries(untouched.id)).toHaveLength(1);
    await expect(deliveries.list()).resolves.toHaveLength(1);
  });
});
