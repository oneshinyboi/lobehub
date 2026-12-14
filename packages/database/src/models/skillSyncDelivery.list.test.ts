// @vitest-environment node
import { afterEach, beforeEach, describe, expect, it } from 'vitest';

import { getTestDB } from '../core/getTestDB';
import { deleteTestUsers } from '../core/testCleanup';
import { skillSyncCredentials, skillSyncDeliveries, users, workspaces } from '../schemas';
import type { LobeChatDatabase } from '../type';
import { SkillSyncCredentialModel } from './skillSyncCredential';
import { SkillSyncDeliveryModel } from './skillSyncDelivery';

const serverDB: LobeChatDatabase = await getTestDB();

const userId = 'skill-sync-delivery-list-user';
const otherUserId = 'skill-sync-delivery-list-other-user';
const workspaceId = 'skill-sync-delivery-list-workspace';
const otherWorkspaceId = 'skill-sync-delivery-list-other-workspace';

const repo = 'acme-org/agent-skills';
const ref = 'main';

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
      name: 'Skill Sync Delivery List',
      primaryOwnerId: userId,
      slug: 'skill-sync-delivery-list',
    },
    {
      id: otherWorkspaceId,
      name: 'Skill Sync Delivery List Other',
      primaryOwnerId: userId,
      slug: 'skill-sync-delivery-list-other',
    },
  ]);
});

afterEach(async () => {
  await clear();
});

describe('SkillSyncDeliveryModel.list', () => {
  it("returns only the caller's deliveries in the caller's scope, newest first", async () => {
    const userPersonalCredential = await new SkillSyncCredentialModel(serverDB, userId).mint({
      label: 'Personal',
    });
    const userWorkspaceCredential = await new SkillSyncCredentialModel(
      serverDB,
      userId,
      workspaceId,
    ).mint({ label: 'Workspace' });
    const otherWorkspaceCredential = await new SkillSyncCredentialModel(
      serverDB,
      userId,
      otherWorkspaceId,
    ).mint({ label: 'Other workspace' });
    const otherUserCredential = await new SkillSyncCredentialModel(serverDB, otherUserId).mint({
      label: 'Other user',
    });
    const otherUserWorkspaceCredential = await new SkillSyncCredentialModel(
      serverDB,
      otherUserId,
      workspaceId,
    ).mint({ label: 'Other user workspace' });

    const at = (minutes: number) => new Date(Date.UTC(2026, 0, 1, 0, minutes));
    const commit = (digit: string) => digit.repeat(40);

    await serverDB.insert(skillSyncDeliveries).values([
      {
        commit: commit('1'),
        createdAt: at(1),
        credentialId: userPersonalCredential.id,
        error: null,
        ref,
        repo,
        skillId: null,
        status: 'applied',
        userId,
        workspaceId: null,
      },
      {
        commit: commit('2'),
        createdAt: at(3),
        credentialId: userPersonalCredential.id,
        error: 'SKILL.md is malformed',
        ref,
        repo: 'acme-org/other',
        skillId: null,
        status: 'failed',
        userId,
        workspaceId: null,
      },
      {
        commit: commit('3'),
        createdAt: at(2),
        credentialId: userWorkspaceCredential.id,
        error: null,
        ref,
        repo,
        skillId: null,
        status: 'unchanged',
        userId,
        workspaceId,
      },
      {
        commit: commit('4'),
        createdAt: at(4),
        credentialId: otherWorkspaceCredential.id,
        error: null,
        ref,
        repo,
        skillId: null,
        status: 'ignored',
        userId,
        workspaceId: otherWorkspaceId,
      },
      {
        commit: commit('5'),
        createdAt: at(5),
        credentialId: otherUserCredential.id,
        error: null,
        ref,
        repo,
        skillId: null,
        status: 'applied',
        userId: otherUserId,
        workspaceId: null,
      },
      {
        commit: commit('6'),
        createdAt: at(6),
        credentialId: otherUserWorkspaceCredential.id,
        error: null,
        ref,
        repo,
        skillId: null,
        status: 'applied',
        userId: otherUserId,
        workspaceId,
      },
    ]);

    const personal = await new SkillSyncDeliveryModel(serverDB, userId).list();

    expect(personal).toHaveLength(2);
    expect(personal.map((row) => row.commit)).toEqual([commit('2'), commit('1')]);
    expect(personal[0]).toMatchObject({
      commit: commit('2'),
      credentialId: userPersonalCredential.id,
      error: 'SKILL.md is malformed',
      id: expect.any(String),
      ref,
      repo: 'acme-org/other',
      skillId: null,
      status: 'failed',
      userId,
      workspaceId: null,
    });
    expect(personal[0].createdAt).toBeInstanceOf(Date);
    expect(personal[1]).toMatchObject({
      commit: commit('1'),
      error: null,
      status: 'applied',
    });

    const workspace = await new SkillSyncDeliveryModel(serverDB, userId, workspaceId).list();
    expect(workspace).toHaveLength(1);
    expect(workspace[0]).toMatchObject({
      commit: commit('3'),
      credentialId: userWorkspaceCredential.id,
      status: 'unchanged',
      userId,
      workspaceId,
    });

    // Another workspace in the same account stays separate.
    const otherWorkspace = await new SkillSyncDeliveryModel(
      serverDB,
      userId,
      otherWorkspaceId,
    ).list();
    expect(otherWorkspace.map((row) => row.commit)).toEqual([commit('4')]);

    // Another owner sees only their own rows, even in a shared workspace id.
    const otherPersonal = await new SkillSyncDeliveryModel(serverDB, otherUserId).list();
    expect(otherPersonal.map((row) => row.commit)).toEqual([commit('5')]);
    const otherInWorkspace = await new SkillSyncDeliveryModel(
      serverDB,
      otherUserId,
      workspaceId,
    ).list();
    expect(otherInWorkspace.map((row) => row.commit)).toEqual([commit('6')]);

    // A scope with no deliveries is an empty list.
    await expect(
      new SkillSyncDeliveryModel(serverDB, 'skill-sync-delivery-list-empty-user').list(),
    ).resolves.toEqual([]);
  });

  it('defaults to 50 rows, honors a smaller limit and caps the limit at 200', async () => {
    const minted = await new SkillSyncCredentialModel(serverDB, userId).mint({ label: 'Bulk' });
    const total = 205;
    const rows = Array.from({ length: total }, (_, index) => ({
      commit: index.toString(16).padStart(40, '0'),
      createdAt: new Date(Date.UTC(2026, 0, 1, 0, 0, index)),
      credentialId: minted.id,
      error: null,
      ref,
      repo,
      skillId: null,
      status: 'applied' as const,
      userId,
      workspaceId: null,
    }));
    await serverDB.insert(skillSyncDeliveries).values(rows);

    const model = new SkillSyncDeliveryModel(serverDB, userId);
    const newestCommit = (index: number) => index.toString(16).padStart(40, '0');

    const defaultPage = await model.list();
    expect(defaultPage).toHaveLength(50);
    expect(defaultPage[0].commit).toBe(newestCommit(total - 1));
    expect(defaultPage.at(-1)?.commit).toBe(newestCommit(total - 50));

    const small = await model.list({ limit: 10 });
    expect(small).toHaveLength(10);
    expect(small[0].commit).toBe(newestCommit(total - 1));

    const numbered = await model.list(5);
    expect(numbered).toHaveLength(5);
    expect(numbered[0].commit).toBe(newestCommit(total - 1));

    const capped = await model.list({ limit: 999 });
    expect(capped).toHaveLength(200);
    expect(capped[0].commit).toBe(newestCommit(total - 1));
    expect(capped.at(-1)?.commit).toBe(newestCommit(total - 200));

    const minimum = await model.list({ limit: 0 });
    expect(minimum).toHaveLength(1);
    expect(minimum[0].commit).toBe(newestCommit(total - 1));
  });
});
