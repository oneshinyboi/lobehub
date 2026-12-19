/**
 * @vitest-environment happy-dom
 */
import type * as LobeUI from '@lobehub/ui';
import { act, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { TRPCClientError } from '@trpc/client';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { useWorkspaceStore, type WorkspaceListItem } from '../../store/workspace';
import WorkspaceGeneral from './index';

const mocks = vi.hoisted(() => ({
  checkSlug: vi.fn(),
  confirmModal: vi.fn(),
  copyToClipboard: vi.fn(),
  list: vi.fn(),
  navigate: vi.fn(),
  toastError: vi.fn(),
  toastSuccess: vi.fn(),
  update: vi.fn(),
}));

vi.mock('@lobehub/ui', async (importOriginal) => {
  const actual = await importOriginal<typeof LobeUI>();

  return {
    ...actual,
    confirmModal: mocks.confirmModal,
    copyToClipboard: mocks.copyToClipboard,
    toast: { error: mocks.toastError, success: mocks.toastSuccess },
  };
});

vi.mock('@/libs/trpc/client', () => ({
  lambdaClient: {
    workspace: {
      checkSlugAvailable: { query: mocks.checkSlug },
      list: { query: mocks.list },
      update: { mutate: mocks.update },
    },
  },
}));

vi.mock('@/features/Workspace/useWorkspaceAwareNavigate', () => ({
  useWorkspaceAwareNavigate: () => mocks.navigate,
}));

const workspace = (overrides: Partial<WorkspaceListItem> = {}): WorkspaceListItem =>
  ({
    avatar: null,
    description: null,
    id: 'ws-1',
    name: 'Acme',
    role: 'owner',
    settings: {},
    slug: 'acme',
    ...overrides,
  }) as WorkspaceListItem;

const seedWorkspace = (item: WorkspaceListItem = workspace()) => {
  useWorkspaceStore.setState({
    activeWorkspaceId: item.id,
    isWorkspaceListLoaded: true,
    isWorkspaceLoading: false,
    workspaces: [item],
  });
};

const nameInput = () => screen.getByLabelText('workspace.general.name.title') as HTMLInputElement;
const slugInput = () => screen.getByLabelText('workspace.general.url.title') as HTMLInputElement;
const saveButton = () =>
  screen.getByRole('button', { name: 'workspace.general.save' }) as HTMLButtonElement;

const confirmPendingSlugChange = async () => {
  expect(mocks.confirmModal).toHaveBeenCalledTimes(1);
  const options = mocks.confirmModal.mock.calls[0][0] as {
    onOk: () => Promise<void>;
    title: string;
  };
  expect(options.title).toBe('workspace.general.url.confirm.title');

  await act(async () => {
    await options.onOk();
  });
};

beforeEach(() => {
  vi.clearAllMocks();
  localStorage.clear();
  mocks.checkSlug.mockResolvedValue({ available: true });
  mocks.copyToClipboard.mockResolvedValue(undefined);
  mocks.list.mockResolvedValue([workspace()]);
  mocks.update.mockResolvedValue(undefined);
  seedWorkspace();
});

describe('WorkspaceGeneral page', () => {
  it('prefills the active workspace, shows role and ID, and keeps Save disabled while unchanged', () => {
    render(<WorkspaceGeneral />);

    expect(screen.getByText('workspace.general.title')).toBeInTheDocument();
    expect(screen.getByText('workspace.general.subtitle')).toBeInTheDocument();
    expect(nameInput().value).toBe('Acme');
    expect(slugInput().value).toBe('acme');
    expect(screen.getByText('workspace.general.role.label')).toBeInTheDocument();
    expect(screen.getByText('Owner')).toBeInTheDocument();
    expect(screen.getByText('ws-1')).toBeInTheDocument();
    expect(saveButton()).toBeDisabled();
    // The current slug is this workspace's own; it is never queried as taken.
    expect(mocks.checkSlug).not.toHaveBeenCalled();
  });

  it('copies the workspace ID from the read-only row', async () => {
    render(<WorkspaceGeneral />);

    fireEvent.click(screen.getByRole('button', { name: 'copy' }));

    await waitFor(() => expect(mocks.copyToClipboard).toHaveBeenCalledWith('ws-1'));
    await waitFor(() =>
      expect(mocks.toastSuccess).toHaveBeenCalledWith('workspace.general.id.copied'),
    );
  });

  it('shows the checking state then the taken hint for an unavailable slug and blocks Save', async () => {
    mocks.checkSlug.mockResolvedValue({ available: false });

    render(<WorkspaceGeneral />);
    fireEvent.change(slugInput(), { target: { value: 'taken-slug' } });

    expect(screen.getByText('Checking availability…')).toBeInTheDocument();

    expect(await screen.findByText('workspace.general.url.taken')).toBeInTheDocument();
    expect(mocks.checkSlug).toHaveBeenCalledWith({ slug: 'taken-slug' });
    expect(screen.getByText('workspace.general.url.renameWarning')).toBeInTheDocument();
    expect(saveButton()).toBeDisabled();
  });

  it('explains an invalid slug instead of asking the server', async () => {
    render(<WorkspaceGeneral />);
    fireEvent.change(slugInput(), { target: { value: '-bad-' } });

    expect(screen.getByText('workspace.general.url.invalidPattern')).toBeInTheDocument();
    expect(saveButton()).toBeDisabled();

    await new Promise((resolve) => setTimeout(resolve, 450));
    expect(mocks.checkSlug).not.toHaveBeenCalled();
  });

  it('confirms a slug change, saves name and slug, refreshes the store and navigates to the new URL', async () => {
    mocks.list.mockResolvedValue([workspace({ name: 'Acme Team', slug: 'acme-team' })]);

    render(<WorkspaceGeneral />);

    fireEvent.change(nameInput(), { target: { value: 'Acme Team' } });
    fireEvent.change(slugInput(), { target: { value: 'Acme Team' } });

    expect(slugInput().value).toBe('acme-team');
    expect(await screen.findByText('This URL is available.')).toBeInTheDocument();

    expect(saveButton()).toBeEnabled();
    fireEvent.click(saveButton());

    expect(mocks.update).not.toHaveBeenCalled();
    await confirmPendingSlugChange();

    expect(mocks.update).toHaveBeenCalledWith({ name: 'Acme Team', slug: 'acme-team' });
    expect(mocks.list).toHaveBeenCalledTimes(1);
    expect(mocks.toastSuccess).toHaveBeenCalledWith('workspace.general.updateSuccess');
    expect(mocks.navigate).toHaveBeenCalledWith('/acme-team/settings/general', {
      escape: true,
    });
    expect(useWorkspaceStore.getState().workspaces[0]).toMatchObject({
      name: 'Acme Team',
      slug: 'acme-team',
    });
  });

  it('saves only the changed name without confirmation or navigation', async () => {
    mocks.list.mockResolvedValue([workspace({ name: 'Acme Renamed' })]);

    render(<WorkspaceGeneral />);

    fireEvent.change(nameInput(), { target: { value: 'Acme Renamed' } });

    expect(saveButton()).toBeEnabled();
    fireEvent.click(saveButton());

    expect(mocks.confirmModal).not.toHaveBeenCalled();
    await waitFor(() => expect(mocks.update).toHaveBeenCalledWith({ name: 'Acme Renamed' }));
    expect(mocks.list).toHaveBeenCalledTimes(1);
    expect(mocks.toastSuccess).toHaveBeenCalledWith('workspace.general.updateSuccess');
    expect(mocks.navigate).not.toHaveBeenCalled();
  });

  it('surfaces a server taken-slug refusal on the URL field', async () => {
    mocks.update.mockRejectedValue(new TRPCClientError('Workspace slug is already taken'));

    render(<WorkspaceGeneral />);

    fireEvent.change(slugInput(), { target: { value: 'race' } });
    expect(await screen.findByText('This URL is available.')).toBeInTheDocument();

    fireEvent.click(saveButton());
    await confirmPendingSlugChange();

    expect(await screen.findByText('workspace.general.url.taken')).toBeInTheDocument();
    expect(mocks.toastError).toHaveBeenCalledWith('workspace.general.updateFailed');
    expect(mocks.navigate).not.toHaveBeenCalled();
    expect(saveButton()).toBeDisabled();
  });

  it('blocks a non-admin member with the WorkspaceAdminOnly gate', () => {
    seedWorkspace(workspace({ role: 'member' }));

    render(<WorkspaceGeneral />);

    expect(screen.getByText('403')).toBeInTheDocument();
    expect(screen.getByText('forbidden.title')).toBeInTheDocument();
    expect(screen.queryByLabelText('workspace.general.name.title')).not.toBeInTheDocument();
    expect(screen.queryByText('workspace.general.save')).not.toBeInTheDocument();
  });
});
