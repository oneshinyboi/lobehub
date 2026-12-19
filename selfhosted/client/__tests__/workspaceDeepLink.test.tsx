/**
 * @vitest-environment happy-dom
 */
import { render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import BusinessGlobalProvider from '@/business/client/BusinessGlobalProvider';
import { getBusinessTrpcHeaders } from '@/business/client/trpc-headers';
import { useWorkspaceStore, type WorkspaceListItem } from '@/selfhosted/client/store/workspace';

const workspace = (id: string, slug: string): WorkspaceListItem =>
  ({ id, name: slug, role: 'member', slug }) as WorkspaceListItem;

const workspaces = [workspace('ws-1', 'team-a'), workspace('ws-2', 'team-b')];

vi.mock('@/business/client/hooks/useWorkspaces', () => ({
  useWorkspaces: () => useWorkspaceStore((state) => state.workspaces),
}));
vi.mock('@/business/client/hooks/useIsWorkspaceLoading', () => ({
  useIsWorkspaceLoading: () => useWorkspaceStore((state) => state.isWorkspaceLoading),
}));

const renderAt = (path: string) =>
  render(
    <MemoryRouter initialEntries={[path]}>
      <BusinessGlobalProvider>
        <div data-testid="app-content">workspace app</div>
      </BusinessGlobalProvider>
    </MemoryRouter>,
  );

beforeEach(() => {
  localStorage.clear();
  useWorkspaceStore.setState({
    activeWorkspaceId: null,
    isWorkspaceListLoaded: false,
    isWorkspaceLoading: false,
    workspaces: [],
  });
  useWorkspaceStore.getState().applyWorkspaces(workspaces);
});

describe('BusinessGlobalProvider mounts workspace URL sync', () => {
  it('activates the workspace named by a deep link and scopes outbound requests to it', async () => {
    renderAt('/team-a/agent/inbox');

    expect(screen.getByTestId('app-content').textContent).toBe('workspace app');
    expect(useWorkspaceStore.getState().activeWorkspaceId).toBe('ws-1');
    await expect(getBusinessTrpcHeaders()).resolves.toEqual({ 'X-Workspace-Id': 'ws-1' });
  });

  it('keeps personal routes in personal mode with no workspace header', async () => {
    renderAt('/agent/inbox');

    expect(screen.getByTestId('app-content').textContent).toBe('workspace app');
    expect(useWorkspaceStore.getState().activeWorkspaceId).toBeNull();
    await expect(getBusinessTrpcHeaders()).resolves.toEqual({});
  });
});
