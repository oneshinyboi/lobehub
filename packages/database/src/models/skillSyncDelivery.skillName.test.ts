// @vitest-environment node
import { afterEach, beforeEach, describe, expect, it } from 'vitest';

import { getTestDB } from '../core/getTestDB';
import { deleteTestUsers } from '../core/testCleanup';
import { agentSkills, skillSyncCredentials, skillSyncDeliveries, users } from '../schemas';
import type { LobeChatDatabase } from '../type';
import { SkillSyncCredentialModel } from './skillSyncCredential';
import { SkillSyncDeliveryModel } from './skillSyncDelivery';

const serverDB: LobeChatDatabase = await getTestDB();

const userId = 'skill-sync-delivery-skill-name-user';
const repo = 'oneshinyboi/lobehub-skills';
const ref = 'main';

const clear = async () => {
  await serverDB.delete(skillSyncDeliveries);
  await serverDB.delete(agentSkills);
  await serverDB.delete(skillSyncCredentials);
  await deleteTestUsers(serverDB);
};

beforeEach(async () => {
  await clear();
  await serverDB.insert(users).values({ id: userId });
});

afterEach(async () => {
  await clear();
});

describe('SkillSyncDeliveryModel.list skillName', () => {
  it('returns the joined agent skill name and null when the delivery has no skill', async () => {
    const credential = await new SkillSyncCredentialModel(serverDB, userId).mint({ label: 'CI' });
    const [skill] = await serverDB
      .insert(agentSkills)
      .values({
        content: 'Do the work',
        description: 'Create agent skills from a repository',
        identifier: 'creating-agent-skills',
        manifest: {
          description: 'Create agent skills from a repository',
          name: 'Creating Agent Skills',
        },
        name: 'Creating Agent Skills',
        source: 'market',
        userId,
      })
      .returning();

    const at = (minute: number) => new Date(Date.UTC(2026, 0, 1, 0, minute));
    await serverDB.insert(skillSyncDeliveries).values([
      {
        commit: '1'.repeat(40),
        createdAt: at(1),
        credentialId: credential.id,
        error: null,
        ref,
        repo,
        skillId: null,
        status: 'ignored',
        userId,
        workspaceId: null,
      },
      {
        commit: '2'.repeat(40),
        createdAt: at(2),
        credentialId: credential.id,
        error: null,
        ref,
        repo,
        skillId: skill.id,
        status: 'applied',
        userId,
        workspaceId: null,
      },
    ]);

    const rows = await new SkillSyncDeliveryModel(serverDB, userId).list();

    expect(rows).toHaveLength(2);
    expect(rows[0]).toMatchObject({
      commit: '2'.repeat(40),
      skillId: skill.id,
      skillName: 'Creating Agent Skills',
      status: 'applied',
    });
    expect(rows[1]).toMatchObject({
      commit: '1'.repeat(40),
      skillId: null,
      skillName: null,
      status: 'ignored',
    });
  });
});
