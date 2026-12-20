import { cleanup, render, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { GIT_SYNC_ENDPOINT, GIT_SYNC_FORGEJO_ENDPOINT } from './gitSyncFormat';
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

beforeEach(() => {
  vi.clearAllMocks();
  mocks.listSyncCredentials.mockResolvedValue([]);
  mocks.listSyncDeliveries.mockResolvedValue([]);
});

afterEach(cleanup);

describe('GitSyncPage Forgejo wiring', () => {
  it('shows both push endpoints, keeps the GitHub steps and adds the Forgejo steps', async () => {
    const { container } = render(<GitSyncPage onBack={vi.fn()} />);

    expect(await screen.findByText(GIT_SYNC_ENDPOINT)).toBeTruthy();
    expect(await screen.findByText(GIT_SYNC_FORGEJO_ENDPOINT)).toBeTruthy();
    expect(GIT_SYNC_ENDPOINT).toBe('POST /api/webhooks/skills/github');
    expect(GIT_SYNC_FORGEJO_ENDPOINT).toBe('POST /api/webhooks/skills/forgejo');
    expect(screen.getAllByText(GIT_SYNC_ENDPOINT)).toHaveLength(1);
    expect(screen.getAllByText(GIT_SYNC_FORGEJO_ENDPOINT)).toHaveLength(1);

    expect(screen.getByText('market.skills.gitSync.setup.github')).toBeTruthy();
    expect(screen.getByText('market.skills.gitSync.setup.forgejo')).toBeTruthy();

    expect(screen.getByText(/market\.skills\.gitSync\.setup\.step1/)).toBeTruthy();
    expect(screen.getByText(/market\.skills\.gitSync\.setup\.step2/)).toBeTruthy();

    for (const key of ['forgejoStep1', 'forgejoStep2', 'forgejoStep3', 'forgejoStep4']) {
      expect(
        screen.getByText(new RegExp(`market\\.skills\\.gitSync\\.setup\\.${key}`)),
      ).toBeTruthy();
    }

    const text = container.textContent ?? '';
    expect(text.indexOf(GIT_SYNC_ENDPOINT)).toBeLessThan(text.indexOf(GIT_SYNC_FORGEJO_ENDPOINT));
    expect(text.indexOf('market.skills.gitSync.setup.step1')).toBeLessThan(
      text.indexOf('market.skills.gitSync.setup.step2'),
    );
    expect(text.indexOf('market.skills.gitSync.setup.step2')).toBeLessThan(
      text.indexOf('market.skills.gitSync.setup.forgejoStep1'),
    );
  });
});
