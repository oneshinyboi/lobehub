// @vitest-environment node
import { afterEach, beforeEach, describe, expect, it } from 'vitest';

import { getTestDB } from '../core/getTestDB';
import { deleteTestUsers } from '../core/testCleanup';
import {
  agentSkills,
  skillSyncCredentials,
  skillSyncDeliveries,
  users,
  workspaces,
} from '../schemas';
import type { LobeChatDatabase } from '../type';
import { SkillSyncCredentialModel } from './skillSyncCredential';
import { SkillSyncDeliveryModel } from './skillSyncDelivery';

const serverDB: LobeChatDatabase = await getTestDB();

const userId = 'skill-sync-delivery-user';
const otherUserId = 'skill-sync-delivery-other-user';
const workspaceId = 'skill-sync-delivery-workspace';
const repo = 'acme-org/agent-skills';
const ref = 'main';
const commit = 'a'.repeat(40);
const nextCommit = 'b'.repeat(40);

const clear = async () => {
  await serverDB.delete(skillSyncDeliveries);
  await serverDB.delete(agentSkills);
  await serverDB.delete(skillSyncCredentials);
  await deleteTestUsers(serverDB);
};

beforeEach(async () => {
  await clear();
  await serverDB.insert(users).values([{ id: userId }, { id: otherUserId }]);
  await serverDB.insert(workspaces).values({
    id: workspaceId,
    name: 'Skill Sync Delivery',
    primaryOwnerId: userId,
    slug: 'skill-sync-delivery',
  });
});

afterEach(async () => {
  await clear();
});

const createSkill = async (
  overrides: { name?: string; userId?: string; workspaceId?: string } = {},
) => {
  const [skill] = await serverDB
    .insert(agentSkills)
    .values({
      description: 'A skill',
      identifier: `github-${overrides.name ?? 'demo'}`,
      manifest: { description: 'A skill', name: overrides.name ?? 'demo' },
      name: overrides.name ?? 'demo',
      source: 'market',
      userId: overrides.userId ?? userId,
      workspaceId: overrides.workspaceId ?? null,
      content: 'Do the work',
    })
    .returning();
  return skill;
};

describe('SkillSyncDeliveryModel.record', () => {
  it('inserts a scoped delivery row and returns it', async () => {
    const minted = await new SkillSyncCredentialModel(serverDB, userId).mint({ label: 'CI' });
    const skill = await createSkill();
    const model = new SkillSyncDeliveryModel(serverDB, userId);

    const result = await model.record({
      commit,
      credentialId: minted.id,
      error: null,
      ref,
      repo,
      skillId: skill.id,
      status: 'applied',
    });

    expect(result.inserted).toBe(true);
    expect(result.delivery).toMatchObject({
      commit,
      credentialId: minted.id,
      error: null,
      id: expect.any(String),
      ref,
      repo,
      skillId: skill.id,
      status: 'applied',
      userId,
      workspaceId: null,
    });
    expect(result.delivery.createdAt).toBeInstanceOf(Date);

    const rows = await serverDB.select().from(skillSyncDeliveries);
    expect(rows).toHaveLength(1);
    expect(rows[0]).toEqual(result.delivery);
  });

  it('records the credential owner scope, error and a workspace id', async () => {
    const minted = await new SkillSyncCredentialModel(serverDB, userId, workspaceId).mint({
      label: 'Workspace CI',
    });
    const skill = await createSkill({ workspaceId });
    const model = new SkillSyncDeliveryModel(serverDB, userId, workspaceId);

    const result = await model.record({
      commit,
      credentialId: minted.id,
      error: 'SKILL.md is malformed',
      ref,
      repo,
      skillId: skill.id,
      status: 'failed',
    });

    expect(result.inserted).toBe(true);
    expect(result.delivery).toMatchObject({
      credentialId: minted.id,
      error: 'SKILL.md is malformed',
      status: 'failed',
      userId,
      workspaceId,
    });
  });

  it('leaves the original row when the same delivery key is recorded twice', async () => {
    const minted = await new SkillSyncCredentialModel(serverDB, userId).mint({ label: 'CI' });
    const otherMinted = await new SkillSyncCredentialModel(serverDB, otherUserId).mint({
      label: 'Other',
    });
    const skill = await createSkill();
    const model = new SkillSyncDeliveryModel(serverDB, userId);

    const first = await model.record({
      commit,
      credentialId: minted.id,
      ref,
      repo,
      skillId: skill.id,
      status: 'applied',
    });

    const second = await model.record({
      commit,
      credentialId: otherMinted.id,
      error: 'should not overwrite',
      ref,
      repo,
      skillId: skill.id,
      status: 'failed',
    });

    expect(first.inserted).toBe(true);
    expect(second.inserted).toBe(false);
    expect(second.delivery).toEqual(first.delivery);

    const rows = await serverDB.select().from(skillSyncDeliveries);
    expect(rows).toHaveLength(1);
    expect(rows[0]).toMatchObject({
      credentialId: minted.id,
      error: null,
      status: 'applied',
      userId,
    });
  });

  it('treats a different skill, commit, ref or repo as a different delivery', async () => {
    const minted = await new SkillSyncCredentialModel(serverDB, userId).mint({ label: 'CI' });
    const skill = await createSkill({ name: 'one' });
    const otherSkill = await createSkill({ name: 'two' });
    const model = new SkillSyncDeliveryModel(serverDB, userId);

    const base = {
      commit,
      credentialId: minted.id,
      ref,
      repo,
      skillId: skill.id,
      status: 'applied' as const,
    };

    expect((await model.record(base)).inserted).toBe(true);
    expect((await model.record({ ...base, skillId: otherSkill.id })).inserted).toBe(true);
    expect((await model.record({ ...base, commit: nextCommit })).inserted).toBe(true);
    expect((await model.record({ ...base, ref: 'release' })).inserted).toBe(true);
    expect((await model.record({ ...base, repo: 'acme-org/other' })).inserted).toBe(true);

    expect(await serverDB.select().from(skillSyncDeliveries)).toHaveLength(5);
  });

  it('supports a null skill id and deduplicates on the same four-column key', async () => {
    const minted = await new SkillSyncCredentialModel(serverDB, userId).mint({ label: 'CI' });
    const model = new SkillSyncDeliveryModel(serverDB, userId);

    const first = await model.record({
      commit,
      credentialId: minted.id,
      ref,
      repo,
      skillId: null,
      status: 'ignored',
    });
    const second = await model.record({
      commit,
      credentialId: minted.id,
      ref,
      repo,
      skillId: null,
      status: 'unchanged',
    });

    expect(first.inserted).toBe(true);
    expect(first.delivery.skillId).toBeNull();
    expect(second.inserted).toBe(false);
    expect(second.delivery.status).toBe('ignored');
    expect(await serverDB.select().from(skillSyncDeliveries)).toHaveLength(1);
  });

  it('keeps every status in the export union storable', async () => {
    const minted = await new SkillSyncCredentialModel(serverDB, userId).mint({ label: 'CI' });
    const model = new SkillSyncDeliveryModel(serverDB, userId);
    const statuses = [
      'applied',
      'unchanged',
      'skipped_local_changes',
      'conflict',
      'failed',
      'ignored',
    ] as const;

    for (const [index, status] of statuses.entries()) {
      const skill = await createSkill({ name: `status-${index}` });
      const result = await model.record({
        commit: `${index}`.repeat(40),
        credentialId: minted.id,
        ref,
        repo,
        skillId: skill.id,
        status,
      });
      expect(result.inserted).toBe(true);
      expect(result.delivery.status).toBe(status);
    }

    const rows = await serverDB.select().from(skillSyncDeliveries);
    expect(rows.map((row) => row.status).sort()).toEqual([...statuses].sort());
  });
});

describe('SkillSyncDeliveryModel.findByKey', () => {
  it('finds a recorded delivery and returns undefined for a missing key', async () => {
    const minted = await new SkillSyncCredentialModel(serverDB, userId).mint({ label: 'CI' });
    const skill = await createSkill();
    const model = new SkillSyncDeliveryModel(serverDB, userId);
    await model.record({
      commit,
      credentialId: minted.id,
      ref,
      repo,
      skillId: skill.id,
      status: 'unchanged',
    });

    await expect(model.findByKey({ commit, ref, repo, skillId: skill.id })).resolves.toMatchObject({
      status: 'unchanged',
    });
    await expect(
      model.findByKey({ commit: nextCommit, ref, repo, skillId: skill.id }),
    ).resolves.toBeUndefined();
  });
});
