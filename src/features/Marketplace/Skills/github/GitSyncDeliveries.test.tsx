import type { SkillSyncCredentialSummary, SkillSyncDeliverySummary } from '@lobechat/types';
import { cleanup, render, screen, waitFor, within } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { formatGitSyncTime } from './gitSyncFormat';
import GitSyncPage from './GitSyncPage';

const mocks = vi.hoisted(() => ({
  listSyncCredentials: vi.fn(),
  listSyncDeliveries: vi.fn(),
  mintSyncCredential: vi.fn(),
  revokeSyncCredential: vi.fn(),
}));

vi.mock('@/services/skill', () => ({
  agentSkillService: {
    listSyncCredentials: mocks.listSyncCredentials,
    listSyncDeliveries: mocks.listSyncDeliveries,
    mintSyncCredential: mocks.mintSyncCredential,
    revokeSyncCredential: mocks.revokeSyncCredential,
  },
}));

const credential = (
  overrides: Partial<SkillSyncCredentialSummary> = {},
): SkillSyncCredentialSummary => ({
  createdAt: new Date('2026-01-02T03:04:05Z'),
  id: 'cred-1',
  label: 'personal-skills',
  lastUsedAt: null,
  revokedAt: null,
  workspaceId: null,
  ...overrides,
});

const delivery = (overrides: Partial<SkillSyncDeliverySummary> = {}): SkillSyncDeliverySummary => ({
  commit: 'a'.repeat(40),
  createdAt: new Date('2026-01-02T03:04:05Z'),
  credentialId: 'cred-1',
  error: null,
  id: 'del-1',
  ref: 'main',
  repo: 'acme-org/agent-skills',
  skillId: 'skill-1',
  skillName: 'creating-agent-skills',
  status: 'unchanged',
  userId: 'user-1',
  workspaceId: null,
  ...overrides,
});

beforeEach(() => {
  vi.clearAllMocks();
  mocks.listSyncCredentials.mockResolvedValue([credential()]);
  mocks.listSyncDeliveries.mockResolvedValue([]);
});

afterEach(cleanup);

describe('GitSyncDeliveries grouped by push', () => {
  it('renders deliveries sharing a push as one group with per-status counts and skill-led rows', async () => {
    const commit = 'a'.repeat(40);
    const at = (minute: number) => new Date(Date.UTC(2026, 0, 2, 3, minute));
    mocks.listSyncDeliveries.mockResolvedValue([
      delivery({
        commit,
        createdAt: at(4),
        id: 'del-1',
        skillName: 'creating-agent-skills',
        status: 'applied',
      }),
      delivery({
        commit,
        createdAt: at(3),
        id: 'del-2',
        skillName: 'code-review',
        status: 'unchanged',
      }),
      delivery({
        commit,
        createdAt: at(2),
        id: 'del-3',
        skillId: null,
        skillName: null,
        status: 'unchanged',
      }),
      delivery({
        commit,
        createdAt: at(1),
        error: 'SKILL.md is malformed',
        id: 'del-4',
        skillName: 'skill-writer',
        status: 'failed',
      }),
    ]);

    render(<GitSyncPage onBack={vi.fn()} />);
    await waitFor(() => expect(mocks.listSyncDeliveries).toHaveBeenCalledTimes(1));

    expect(await screen.findAllByTestId('git-sync-delivery-group')).toHaveLength(1);
    const group = screen.getByTestId('git-sync-delivery-group');

    expect(within(group).getByText('acme-org/agent-skills')).toBeTruthy();
    expect(within(group).getByText('main')).toBeTruthy();
    expect(within(group).getByText('aaaaaaa').getAttribute('title')).toBe(commit);
    expect(within(group).getByText(formatGitSyncTime(at(4)))).toBeTruthy();
    expect(
      within(group).getByText(
        [
          '1 market.skills.gitSync.deliveryStatus.applied',
          '2 market.skills.gitSync.deliveryStatus.unchanged',
          '1 market.skills.gitSync.deliveryStatus.failed',
        ].join(' · '),
      ),
    ).toBeTruthy();

    const rows = within(group).getAllByTestId('git-sync-delivery-row');
    expect(rows).toHaveLength(4);

    expect(rows[0].textContent?.startsWith('creating-agent-skills')).toBe(true);
    expect(rows[0].textContent).toContain('market.skills.gitSync.deliveryStatus.applied');
    expect(rows[1].textContent?.startsWith('code-review')).toBe(true);
    expect(rows[1].textContent).toContain('market.skills.gitSync.deliveryStatus.unchanged');
    expect(rows[2].textContent?.startsWith('—')).toBe(true);
    expect(rows[2].textContent).toContain('market.skills.gitSync.deliveryStatus.unchanged');
    expect(rows[3].textContent?.startsWith('skill-writer')).toBe(true);
    expect(rows[3].textContent).toContain('market.skills.gitSync.deliveryStatus.failed');
    expect(rows[3].textContent).toContain('SKILL.md is malformed');
    expect(rows[3].textContent!.indexOf('SKILL.md is malformed')).toBeGreaterThan(
      rows[3].textContent!.indexOf('skill-writer'),
    );
  });

  it('forms separate groups for different commits and orders groups by newest delivery', async () => {
    const commitA = 'a'.repeat(40);
    const commitB = 'b'.repeat(40);
    const at = (minute: number) => new Date(Date.UTC(2026, 0, 2, 3, minute));
    mocks.listSyncDeliveries.mockResolvedValue([
      delivery({
        commit: commitA,
        createdAt: at(4),
        id: 'del-a1',
        skillName: 'skill-a-new',
        status: 'applied',
      }),
      delivery({
        commit: commitB,
        createdAt: at(3),
        id: 'del-b1',
        skillName: 'skill-b-old',
        status: 'conflict',
      }),
      delivery({
        commit: commitA,
        createdAt: at(2),
        id: 'del-a2',
        skillName: 'skill-a-old',
        status: 'unchanged',
      }),
    ]);

    render(<GitSyncPage onBack={vi.fn()} />);
    await waitFor(() => expect(mocks.listSyncDeliveries).toHaveBeenCalledTimes(1));

    const groups = await screen.findAllByTestId('git-sync-delivery-group');
    expect(groups).toHaveLength(2);

    const [newer, older] = groups;
    expect(within(newer).getByText('aaaaaaa').getAttribute('title')).toBe(commitA);
    expect(within(newer).getByText(formatGitSyncTime(at(4)))).toBeTruthy();
    expect(within(newer).queryByText(formatGitSyncTime(at(2)))).toBeNull();
    expect(
      within(newer).getByText(
        [
          '1 market.skills.gitSync.deliveryStatus.applied',
          '1 market.skills.gitSync.deliveryStatus.unchanged',
        ].join(' · '),
      ),
    ).toBeTruthy();
    expect(within(newer).queryByText('skill-b-old')).toBeNull();
    const newerRows = within(newer).getAllByTestId('git-sync-delivery-row');
    expect(newerRows).toHaveLength(2);
    expect(newerRows[0].textContent?.startsWith('skill-a-new')).toBe(true);
    expect(newerRows[1].textContent?.startsWith('skill-a-old')).toBe(true);

    expect(within(older).getByText('bbbbbbb').getAttribute('title')).toBe(commitB);
    expect(within(older).getByText(formatGitSyncTime(at(3)))).toBeTruthy();
    expect(within(older).getByText('1 market.skills.gitSync.deliveryStatus.conflict')).toBeTruthy();
    expect(within(older).queryByText('skill-a-new')).toBeNull();
    const olderRows = within(older).getAllByTestId('git-sync-delivery-row');
    expect(olderRows).toHaveLength(1);
    expect(olderRows[0].textContent?.startsWith('skill-b-old')).toBe(true);
  });
});
