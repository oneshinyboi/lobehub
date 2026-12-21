import type {
  SkillSyncCheckOutcome,
  SkillSyncCheckSummary,
  SkillSyncCredentialSummary,
  SkillSyncDeliverySummary,
} from '@lobechat/types';
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import GitSyncPage from './GitSyncPage';

const mocks = vi.hoisted(() => ({
  checkSyncNow: vi.fn(),
  listSyncCredentials: vi.fn(),
  listSyncDeliveries: vi.fn(),
  mintSyncCredential: vi.fn(),
  revokeSyncCredential: vi.fn(),
}));

const translations = vi.hoisted(() => ({
  calls: [] as { key: string; options?: Record<string, unknown> }[],
}));

vi.mock('react-i18next', () => ({
  useTranslation: () => ({
    t: (key: string, options?: Record<string, unknown>) => {
      if (key.startsWith('market.skills.gitSync.check.')) {
        translations.calls.push({ key, ...(options ? { options } : {}) });
      }
      return key;
    },
  }),
}));

vi.mock('@/services/skill', () => ({
  agentSkillService: {
    checkSyncNow: mocks.checkSyncNow,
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

const outcome = (overrides: Partial<SkillSyncCheckOutcome> = {}): SkillSyncCheckOutcome => ({
  commit: 'b'.repeat(40),
  deliveries: [{ skillId: 'skill-1', status: 'applied' }],
  repo: 'acme-org/agent-skills',
  ref: 'main',
  ...overrides,
});

const deferred = <T,>() => {
  let resolve!: (value: T) => void;
  let reject!: (reason?: unknown) => void;
  const promise = new Promise<T>((res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, reject, resolve };
};

const CHECK_BUTTON = 'market.skills.gitSync.check.button';

const clickCheck = async () => {
  const button = await screen.findByRole('button', { name: CHECK_BUTTON });
  await waitFor(() => expect(button).not.toBeDisabled());
  fireEvent.click(button);
  return button;
};

beforeEach(() => {
  vi.clearAllMocks();
  translations.calls.length = 0;
  mocks.listSyncCredentials.mockResolvedValue([credential()]);
  mocks.listSyncDeliveries.mockResolvedValue([]);
  mocks.checkSyncNow.mockResolvedValue({ checked: 0, outcomes: [] });
});

afterEach(cleanup);

describe('GitSyncPage check for changes now', () => {
  it('keeps the action disabled with the needsToken hint when no token is active', async () => {
    mocks.listSyncCredentials.mockResolvedValue([
      credential({
        id: 'cred-revoked',
        label: 'revoked-token',
        revokedAt: new Date('2026-01-03T00:00:00Z'),
      }),
    ]);

    render(<GitSyncPage onBack={vi.fn()} />);

    expect(await screen.findByText('revoked-token')).toBeTruthy();
    await waitFor(() => expect(mocks.listSyncCredentials).toHaveBeenCalledTimes(1));
    expect(mocks.listSyncDeliveries).toHaveBeenCalledTimes(1);
    expect(mocks.checkSyncNow).not.toHaveBeenCalled();

    const button = screen.getByRole('button', { name: CHECK_BUTTON });
    expect(button).toBeDisabled();
    expect(screen.getByText('market.skills.gitSync.check.needsToken')).toBeTruthy();

    fireEvent.click(button);
    expect(mocks.checkSyncNow).not.toHaveBeenCalled();
  });

  it('disables the action and shows the hint when the caller has no tokens at all', async () => {
    mocks.listSyncCredentials.mockResolvedValue([]);

    render(<GitSyncPage onBack={vi.fn()} />);
    await waitFor(() => expect(mocks.listSyncCredentials).toHaveBeenCalledTimes(1));

    expect(await screen.findByText('market.skills.gitSync.check.needsToken')).toBeTruthy();
    const button = screen.getByRole('button', { name: CHECK_BUTTON });
    expect(button).toBeDisabled();
    expect(mocks.checkSyncNow).not.toHaveBeenCalled();
  });

  it('calls checkSyncNow, shows loading, reports the summary and refreshes the delivery list', async () => {
    mocks.listSyncDeliveries
      .mockResolvedValueOnce([delivery({ id: 'del-1', skillName: 'before-check' })])
      .mockResolvedValueOnce([
        delivery({
          commit: 'b'.repeat(40),
          id: 'del-2',
          skillName: 'after-check',
        }),
      ]);
    const pending = deferred<SkillSyncCheckSummary>();
    mocks.checkSyncNow.mockReturnValue(pending.promise);

    render(<GitSyncPage onBack={vi.fn()} />);

    expect(await screen.findByText('before-check')).toBeTruthy();
    await waitFor(() => expect(mocks.listSyncDeliveries).toHaveBeenCalledTimes(1));
    expect(mocks.checkSyncNow).not.toHaveBeenCalled();
    expect(screen.queryByText('market.skills.gitSync.check.needsToken')).toBeNull();

    const button = await clickCheck();
    await waitFor(() => expect(mocks.checkSyncNow).toHaveBeenCalledTimes(1));
    const busy = screen.getByRole('button', { name: CHECK_BUTTON });
    expect(busy).toBeDisabled();
    expect(busy.getAttribute('aria-busy')).toBe('true');
    expect(mocks.listSyncDeliveries).toHaveBeenCalledTimes(1);

    pending.resolve({
      checked: 2,
      outcomes: [
        outcome({
          deliveries: [
            { skillId: 'skill-1', status: 'applied' },
            { skillId: 'skill-2', status: 'unchanged' },
          ],
        }),
        outcome({
          deliveries: [{ skillId: 'skill-3', status: 'applied' }],
          repo: 'acme-org/other-skills',
          ref: 'release',
        }),
      ],
    });

    expect(await screen.findByText('market.skills.gitSync.check.summary')).toBeTruthy();
    expect(translations.calls).toContainEqual({
      key: 'market.skills.gitSync.check.summary',
      options: { applied: 2, repos: 2 },
    });
    await waitFor(() => expect(mocks.listSyncDeliveries).toHaveBeenCalledTimes(2));
    expect(await screen.findByText('after-check')).toBeTruthy();
    expect(screen.queryByText('before-check')).toBeNull();
    await waitFor(() =>
      expect(screen.getByRole('button', { name: CHECK_BUTTON })).not.toBeDisabled(),
    );
    expect(button).toBeDefined();
  });

  it('shows upToDate when a check recorded no applied deliveries', async () => {
    mocks.checkSyncNow.mockResolvedValue({
      checked: 1,
      outcomes: [
        outcome({
          deliveries: [
            { skillId: 'skill-1', status: 'unchanged' },
            { skillId: 'skill-2', status: 'skipped_local_changes' },
          ],
        }),
      ],
    });

    render(<GitSyncPage onBack={vi.fn()} />);
    await clickCheck();

    expect(await screen.findByText('market.skills.gitSync.check.upToDate')).toBeTruthy();
    expect(screen.queryByText('market.skills.gitSync.check.summary')).toBeNull();
    expect(translations.calls).toContainEqual({
      key: 'market.skills.gitSync.check.upToDate',
      options: { repos: 1 },
    });
    await waitFor(() => expect(mocks.listSyncDeliveries).toHaveBeenCalledTimes(2));
  });

  it('shows the empty line when no repository is tracked', async () => {
    mocks.checkSyncNow.mockResolvedValue({ checked: 0, outcomes: [] });

    render(<GitSyncPage onBack={vi.fn()} />);
    await clickCheck();

    expect(await screen.findByText('market.skills.gitSync.check.empty')).toBeTruthy();
    expect(screen.queryByText('market.skills.gitSync.check.summary')).toBeNull();
    expect(screen.queryByText('market.skills.gitSync.check.upToDate')).toBeNull();
    await waitFor(() => expect(mocks.listSyncDeliveries).toHaveBeenCalledTimes(2));
  });

  it('lists one repoFailed line per errored outcome', async () => {
    mocks.checkSyncNow.mockResolvedValue({
      checked: 2,
      outcomes: [
        outcome({
          deliveries: [],
          error: 'branch main not found',
          repo: 'acme-org/agent-skills',
          ref: 'main',
        }),
        outcome({
          deliveries: [],
          error: 'repository not found',
          repo: 'acme-org/other-skills',
          ref: 'release',
        }),
      ],
    });

    render(<GitSyncPage onBack={vi.fn()} />);
    await clickCheck();

    expect(await screen.findAllByText('market.skills.gitSync.check.repoFailed')).toHaveLength(2);
    expect(translations.calls).toContainEqual({
      key: 'market.skills.gitSync.check.repoFailed',
      options: {
        error: 'branch main not found',
        ref: 'main',
        repo: 'acme-org/agent-skills',
      },
    });
    expect(translations.calls).toContainEqual({
      key: 'market.skills.gitSync.check.repoFailed',
      options: {
        error: 'repository not found',
        ref: 'release',
        repo: 'acme-org/other-skills',
      },
    });
    expect(screen.queryByText('market.skills.gitSync.check.summary')).toBeNull();
    expect(screen.queryByText('market.skills.gitSync.check.upToDate')).toBeNull();
    await waitFor(() => expect(mocks.listSyncDeliveries).toHaveBeenCalledTimes(2));
  });

  it('shows the failed line with the error message when the check rejects and keeps deliveries', async () => {
    mocks.listSyncDeliveries.mockResolvedValue([delivery({ skillName: 'existing-delivery' })]);
    mocks.checkSyncNow.mockRejectedValueOnce(
      new Error('Create a sync token before checking for changes.'),
    );

    render(<GitSyncPage onBack={vi.fn()} />);
    expect(await screen.findByText('existing-delivery')).toBeTruthy();
    await waitFor(() => expect(mocks.listSyncDeliveries).toHaveBeenCalledTimes(1));

    await clickCheck();

    expect(
      await screen.findByText((content) => content.includes('market.skills.gitSync.check.failed')),
    ).toBeTruthy();
    expect(screen.getByText(/Create a sync token before checking for changes\./)).toBeTruthy();
    expect(screen.getByText('existing-delivery')).toBeTruthy();
    expect(mocks.listSyncDeliveries).toHaveBeenCalledTimes(1);
    expect(screen.queryByText('market.skills.gitSync.check.summary')).toBeNull();
    expect(screen.queryByText('market.skills.gitSync.check.upToDate')).toBeNull();
    await waitFor(() =>
      expect(screen.getByRole('button', { name: CHECK_BUTTON })).not.toBeDisabled(),
    );
  });
});
