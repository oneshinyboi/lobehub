import type { SkillSyncCredentialSummary, SkillSyncDeliverySummary } from '@lobechat/types';
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter } from 'react-router';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { useSkillsNav } from '../useSkillsNav';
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
  status: 'applied',
  userId: 'user-1',
  workspaceId: null,
  ...overrides,
});

beforeEach(() => {
  vi.clearAllMocks();
  mocks.listSyncCredentials.mockResolvedValue([]);
  mocks.listSyncDeliveries.mockResolvedValue([]);
});

afterEach(cleanup);

describe('GitSyncPage', () => {
  it('shows the endpoint, wiring, empty state and mint form when there is no token', async () => {
    const onBack = vi.fn();
    render(<GitSyncPage onBack={onBack} />);

    expect(await screen.findByText('POST /api/webhooks/skills/github')).toBeTruthy();
    expect(screen.getByText(/market\.skills\.gitSync\.setup\.step1/)).toBeTruthy();
    expect(screen.getByText(/market\.skills\.gitSync\.setup\.step2/)).toBeTruthy();
    expect(await screen.findByText('market.skills.gitSync.empty')).toBeTruthy();
    expect(await screen.findByText('market.skills.gitSync.deliveries.empty')).toBeTruthy();
    expect(screen.getByLabelText('market.skills.gitSync.mint.label')).toBeTruthy();

    const mintButton = screen.getByRole('button', {
      name: 'market.skills.gitSync.mint.submit',
    });
    expect(mintButton).toBeDisabled();

    fireEvent.click(screen.getByRole('button', { name: /market\.back/ }));
    expect(onBack).toHaveBeenCalledTimes(1);
  });

  it('mints a token, shows it once with copy, refreshes the list and forgets it on remount', async () => {
    const token = `lhsk_${'a'.repeat(43)}`;
    mocks.listSyncCredentials.mockResolvedValueOnce([]).mockResolvedValue([credential()]);
    mocks.mintSyncCredential.mockResolvedValue({
      id: 'cred-1',
      label: 'personal-skills',
      token,
    });
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, 'clipboard', {
      configurable: true,
      value: { writeText },
    });

    const first = render(<GitSyncPage onBack={vi.fn()} />);
    await waitFor(() => expect(mocks.listSyncCredentials).toHaveBeenCalledTimes(1));

    const input = screen.getByLabelText('market.skills.gitSync.mint.label');
    fireEvent.change(input, { target: { value: 'personal-skills' } });
    const mintButton = screen.getByRole('button', {
      name: 'market.skills.gitSync.mint.submit',
    });
    expect(mintButton).not.toBeDisabled();
    fireEvent.click(mintButton);

    await waitFor(() =>
      expect(mocks.mintSyncCredential).toHaveBeenCalledWith({ label: 'personal-skills' }),
    );
    expect(await screen.findByText(token)).toBeTruthy();
    expect(screen.getByText('market.skills.gitSync.minted.once')).toBeTruthy();
    await waitFor(() => expect(mocks.listSyncCredentials).toHaveBeenCalledTimes(2));
    expect(await screen.findByText('personal-skills')).toBeTruthy();
    expect(screen.getByText('market.skills.gitSync.credentials.active')).toBeTruthy();

    fireEvent.click(screen.getByRole('button', { name: 'market.skills.gitSync.copy' }));
    await waitFor(() => expect(writeText).toHaveBeenCalledWith(token));
    expect(
      await screen.findByRole('button', { name: 'market.skills.gitSync.copied' }),
    ).toBeTruthy();

    first.unmount();
    render(<GitSyncPage onBack={vi.fn()} />);
    await waitFor(() => expect(mocks.listSyncCredentials).toHaveBeenCalledTimes(3));
    expect(await screen.findByText('personal-skills')).toBeTruthy();
    expect(screen.queryByText(token)).toBeNull();
  });

  it('revokes a live token and shows the row revoked without a revoke action', async () => {
    const live = credential();
    const revoked = credential({ revokedAt: new Date('2026-01-03T00:00:00Z') });
    mocks.listSyncCredentials.mockResolvedValueOnce([live]).mockResolvedValue([revoked]);
    mocks.revokeSyncCredential.mockResolvedValue({ revoked: true });

    render(<GitSyncPage onBack={vi.fn()} />);
    expect(await screen.findByText('personal-skills')).toBeTruthy();
    expect(screen.getByText('market.skills.gitSync.credentials.active')).toBeTruthy();

    fireEvent.click(
      screen.getByRole('button', { name: 'market.skills.gitSync.credentials.revoke' }),
    );

    await waitFor(() => expect(mocks.revokeSyncCredential).toHaveBeenCalledWith({ id: 'cred-1' }));
    await waitFor(() => expect(mocks.listSyncCredentials).toHaveBeenCalledTimes(2));
    expect(await screen.findByText('market.skills.gitSync.credentials.revoked')).toBeTruthy();
    expect(
      screen.queryByRole('button', { name: 'market.skills.gitSync.credentials.revoke' }),
    ).toBeNull();
    expect(screen.getByText('personal-skills')).toBeTruthy();
  });

  it('lists deliveries newest first with repo, branch, short commit, every status label and the error', async () => {
    const statuses = [
      'applied',
      'unchanged',
      'skipped_local_changes',
      'conflict',
      'failed',
      'ignored',
    ] as const;
    const base = Date.UTC(2026, 0, 1);
    // Deliberately oldest first: the view must present the newest on top.
    const rows = statuses.map((status, index) =>
      delivery({
        commit: `${index + 1}`.repeat(40),
        createdAt: new Date(base + index * 60_000),
        error: status === 'failed' ? 'SKILL.md is malformed' : null,
        id: `del-${index + 1}`,
        status,
      }),
    );
    mocks.listSyncDeliveries.mockResolvedValue(rows);

    const { container } = render(<GitSyncPage onBack={vi.fn()} />);
    await waitFor(() => expect(mocks.listSyncDeliveries).toHaveBeenCalledTimes(1));

    expect(await screen.findAllByTestId('git-sync-delivery-group')).toHaveLength(statuses.length);
    expect(await screen.findAllByText('acme-org/agent-skills')).toHaveLength(statuses.length);
    expect(screen.getAllByText('main')).toHaveLength(statuses.length);
    expect(screen.getByText('SKILL.md is malformed')).toBeTruthy();
    for (const status of statuses) {
      expect(
        await screen.findByText(`market.skills.gitSync.deliveryStatus.${status}`),
      ).toBeTruthy();
      expect(screen.getByText(`1 market.skills.gitSync.deliveryStatus.${status}`)).toBeTruthy();
    }
    for (let index = 1; index <= statuses.length; index++) {
      const short = `${index}`.repeat(7);
      const commitText = screen.getByText(short);
      expect(commitText.getAttribute('title')).toBe(`${index}`.repeat(40));
      expect(screen.queryByText(`${index}`.repeat(40))).toBeNull();
    }

    const text = container.textContent ?? '';
    for (let index = statuses.length; index > 1; index--) {
      expect(text.indexOf(`${index}`.repeat(7))).toBeLessThan(
        text.indexOf(`${index - 1}`.repeat(7)),
      );
    }
  });

  it('addresses the Git sync view in the URL so reload and Back keep it open', () => {
    const NavProbe = () => {
      const { gitSyncOpen, setGitSyncOpen } = useSkillsNav();
      return (
        <button type="button" onClick={() => setGitSyncOpen(!gitSyncOpen)}>
          {gitSyncOpen ? 'open' : 'closed'}
        </button>
      );
    };

    render(
      <MemoryRouter initialEntries={['/marketplace/skill']}>
        <NavProbe />
      </MemoryRouter>,
    );
    expect(screen.getByText('closed')).toBeTruthy();
    fireEvent.click(screen.getByText('closed'));
    expect(screen.getByText('open')).toBeTruthy();

    cleanup();
    render(
      <MemoryRouter initialEntries={['/marketplace/skill?gitSync=']}>
        <NavProbe />
      </MemoryRouter>,
    );
    expect(screen.getByText('open')).toBeTruthy();
  });
});
