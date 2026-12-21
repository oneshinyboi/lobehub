import type { SkillSyncCredentialSummary, SkillSyncDeliverySummary } from '@lobechat/types';
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import type { ReactNode } from 'react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import GitSyncPage from './GitSyncPage';

const mocks = vi.hoisted(() => ({
  confirmModal: vi.fn(),
  deleteSyncCredential: vi.fn(),
  listSyncCredentials: vi.fn(),
  listSyncDeliveries: vi.fn(),
  mintSyncCredential: vi.fn(),
  revokeSyncCredential: vi.fn(),
}));

vi.mock('@lobehub/ui', async (importOriginal) => {
  const actual = (await importOriginal()) as Record<string, unknown>;
  const Button = ({
    children,
    disabled,
    htmlType,
    loading,
    onClick,
  }: {
    children?: ReactNode;
    disabled?: boolean;
    htmlType?: 'button' | 'reset' | 'submit';
    loading?: boolean;
    onClick?: () => void;
  }) => (
    <button
      aria-busy={loading || undefined}
      disabled={disabled || loading}
      type={htmlType ?? 'button'}
      onClick={onClick}
    >
      {children}
    </button>
  );

  return { ...actual, Button, confirmModal: mocks.confirmModal };
});

vi.mock('@/services/skill', () => ({
  agentSkillService: {
    deleteSyncCredential: mocks.deleteSyncCredential,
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

const deferred = () => {
  let resolve!: (value: { deleted: boolean }) => void;
  let reject!: (reason?: unknown) => void;
  const promise = new Promise<{ deleted: boolean }>((res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, reject, resolve };
};

const confirmOptions = (index = 0) =>
  mocks.confirmModal.mock.calls[index][0] as {
    content: string;
    okButtonProps?: { danger?: boolean };
    okText: string;
    onOk: () => Promise<void> | void;
    title: string;
  };

beforeEach(() => {
  vi.clearAllMocks();
  mocks.listSyncCredentials.mockResolvedValue([]);
  mocks.listSyncDeliveries.mockResolvedValue([]);
  mocks.mintSyncCredential.mockResolvedValue(undefined);
  mocks.revokeSyncCredential.mockResolvedValue({ revoked: true });
  mocks.deleteSyncCredential.mockResolvedValue({ deleted: true });
});

afterEach(cleanup);

describe('GitSyncPage deleting sync tokens', () => {
  it('offers Delete on active and revoked rows, keeps Revoke only on active, confirms and deletes the active row', async () => {
    const active = credential({ id: 'cred-active', label: 'active-token' });
    const revoked = credential({
      id: 'cred-revoked',
      label: 'revoked-token',
      revokedAt: new Date('2026-01-03T00:00:00Z'),
    });
    mocks.listSyncCredentials.mockResolvedValueOnce([active, revoked]).mockResolvedValue([revoked]);
    mocks.listSyncDeliveries
      .mockResolvedValueOnce([delivery({ credentialId: active.id })])
      .mockResolvedValue([]);
    const pending = deferred();
    mocks.deleteSyncCredential.mockReturnValue(pending.promise);

    render(<GitSyncPage onBack={vi.fn()} />);

    expect(await screen.findByText('active-token')).toBeTruthy();
    expect(screen.getByText('revoked-token')).toBeTruthy();
    expect(screen.getByText('acme-org/agent-skills')).toBeTruthy();

    // Revoke only on the active row; Delete on every row.
    expect(
      screen.getAllByRole('button', { name: 'market.skills.gitSync.credentials.revoke' }),
    ).toHaveLength(1);
    const deleteButtons = screen.getAllByRole('button', {
      name: 'market.skills.gitSync.credentials.delete',
    });
    expect(deleteButtons).toHaveLength(2);

    // Delete only opens the confirmation; nothing is deleted before confirming.
    fireEvent.click(deleteButtons[0]);
    expect(mocks.confirmModal).toHaveBeenCalledTimes(1);
    expect(mocks.deleteSyncCredential).not.toHaveBeenCalled();
    expect(screen.getByText('active-token')).toBeTruthy();

    expect(confirmOptions()).toMatchObject({
      content: 'market.skills.gitSync.credentials.deleteConfirmContent',
      okButtonProps: { danger: true },
      okText: 'market.skills.gitSync.credentials.delete',
      title: 'market.skills.gitSync.credentials.deleteConfirmTitle',
    });

    const confirmation = confirmOptions().onOk();
    await waitFor(() =>
      expect(mocks.deleteSyncCredential).toHaveBeenCalledWith({ id: 'cred-active' }),
    );

    // Loading shows on the row being deleted while the service call runs.
    const deletingButton = screen.getAllByRole('button', {
      name: 'market.skills.gitSync.credentials.delete',
    })[0] as HTMLButtonElement;
    expect(deletingButton.disabled).toBe(true);
    expect(deletingButton.getAttribute('aria-busy')).toBe('true');

    pending.resolve({ deleted: true });
    await confirmation;

    await waitFor(() => expect(mocks.listSyncCredentials).toHaveBeenCalledTimes(2));
    await waitFor(() => expect(mocks.listSyncDeliveries).toHaveBeenCalledTimes(2));
    await waitFor(() => expect(screen.queryByText('active-token')).toBeNull());
    expect(screen.getByText('revoked-token')).toBeTruthy();
    expect(
      screen.getAllByRole('button', { name: 'market.skills.gitSync.credentials.delete' }),
    ).toHaveLength(1);
    await waitFor(() => expect(screen.queryByText('acme-org/agent-skills')).toBeNull());
  });

  it('deletes a revoked row after confirmation and refetches the list without it', async () => {
    const revoked = credential({
      id: 'cred-revoked',
      label: 'revoked-token',
      revokedAt: new Date('2026-01-03T00:00:00Z'),
    });
    mocks.listSyncCredentials.mockResolvedValueOnce([revoked]).mockResolvedValue([]);

    render(<GitSyncPage onBack={vi.fn()} />);

    expect(await screen.findByText('revoked-token')).toBeTruthy();
    expect(
      screen.queryByRole('button', { name: 'market.skills.gitSync.credentials.revoke' }),
    ).toBeNull();
    fireEvent.click(
      screen.getByRole('button', { name: 'market.skills.gitSync.credentials.delete' }),
    );

    expect(mocks.confirmModal).toHaveBeenCalledTimes(1);
    expect(confirmOptions()).toMatchObject({
      content: 'market.skills.gitSync.credentials.deleteConfirmContent',
      okButtonProps: { danger: true },
      okText: 'market.skills.gitSync.credentials.delete',
      title: 'market.skills.gitSync.credentials.deleteConfirmTitle',
    });
    // Cancelling the dialog (not invoking onOk) leaves the row and calls nothing.
    expect(mocks.deleteSyncCredential).not.toHaveBeenCalled();
    expect(screen.getByText('revoked-token')).toBeTruthy();

    await confirmOptions().onOk();

    await waitFor(() =>
      expect(mocks.deleteSyncCredential).toHaveBeenCalledWith({ id: 'cred-revoked' }),
    );
    await waitFor(() => expect(mocks.listSyncCredentials).toHaveBeenCalledTimes(2));
    await waitFor(() => expect(screen.queryByText('revoked-token')).toBeNull());
    expect(await screen.findByText('market.skills.gitSync.empty')).toBeTruthy();
  });

  it('shows a delete error message and keeps the row when the delete fails', async () => {
    const active = credential({ id: 'cred-active', label: 'active-token' });
    mocks.listSyncCredentials.mockResolvedValue([active]);
    mocks.deleteSyncCredential.mockRejectedValueOnce(new Error('offline'));

    render(<GitSyncPage onBack={vi.fn()} />);

    expect(await screen.findByText('active-token')).toBeTruthy();
    fireEvent.click(
      screen.getByRole('button', { name: 'market.skills.gitSync.credentials.delete' }),
    );
    await confirmOptions().onOk();

    await waitFor(() =>
      expect(mocks.deleteSyncCredential).toHaveBeenCalledWith({ id: 'cred-active' }),
    );
    expect(
      await screen.findByText((content) =>
        content.includes('market.skills.gitSync.credentials.deleteFailed'),
      ),
    ).toBeTruthy();
    expect(screen.getByText(/offline/)).toBeTruthy();
    expect(screen.getByText('active-token')).toBeTruthy();
    // The failed delete does not refetch away the row.
    expect(mocks.listSyncCredentials).toHaveBeenCalledTimes(1);

    await waitFor(() => {
      const button = screen.getByRole('button', {
        name: 'market.skills.gitSync.credentials.delete',
      }) as HTMLButtonElement;
      expect(button.disabled).toBe(false);
      expect(button.getAttribute('aria-busy')).toBeNull();
    });
  });
});
