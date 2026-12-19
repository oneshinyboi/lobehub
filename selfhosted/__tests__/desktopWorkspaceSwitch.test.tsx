/**
 * @vitest-environment happy-dom
 */
import type * as LobeUI from '@lobehub/ui';
import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { type ReactNode } from 'react';
import { createMemoryRouter, RouterProvider } from 'react-router';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import * as useSwitchWorkspaceModule from '@/business/client/hooks/useSwitchWorkspace';
import { selectActiveTabUrl } from '@/features/Electron/shell/activeTabUrl';
import { TabIdContext } from '@/features/Electron/TabHost/TabIdContext';
import TabLocationReporter from '@/features/Electron/TabHost/TabLocationReporter';
import {
  getOrCreateTabRouter,
  resetTabRouterManager,
} from '@/features/Electron/TabHost/tabRouterManager';
import { type TabItem } from '@/features/Electron/titlebar/TabBar/types';
import { useWorkspaceUrlSync } from '@/features/Workspace/useWorkspaceUrlSync';
import UserPanelWorkspaceSection from '@/selfhosted/client/features/WorkspaceSwitcher';
import CreateWorkspaceModal from '@/selfhosted/client/features/WorkspaceSwitcher/CreateWorkspaceModal';
import { useWorkspaceStore, type WorkspaceListItem } from '@/selfhosted/client/store/workspace';
import { useElectronStore } from '@/store/electron';
import { initialState } from '@/store/electron/initialState';

const mocks = vi.hoisted(() => ({
  checkSlug: vi.fn(),
  close: vi.fn(),
  create: vi.fn(),
}));

vi.mock('@lobehub/ui', async (importOriginal) => {
  const actual = await importOriginal<typeof LobeUI>();
  return {
    ...actual,
    useModalContext: () => ({ close: mocks.close }),
  };
});

vi.mock('@/libs/trpc/client', () => ({
  lambdaClient: {
    workspace: {
      checkSlugAvailable: { query: mocks.checkSlug },
      create: { mutate: mocks.create },
      list: { query: vi.fn().mockResolvedValue([]) },
    },
  },
}));

// NOTICE:
// Exercise the same platform module replacement as the Electron renderer.
// Vitest otherwise resolves the Web twins used by the shared shell components.
// Source: the `.desktop.ts` twins and the Vite platform resolver.
// Remove when this test project resolves desktop twins automatically.
vi.mock('@/features/Workspace/useWorkspaceAwareNavigate', () =>
  vi.importActual('@/features/Workspace/useWorkspaceAwareNavigate.desktop'),
);

vi.mock('@/features/Electron/navigation/appNavigate', () =>
  vi.importActual('@/features/Electron/navigation/appNavigate.desktop'),
);

vi.mock('@/features/Workspace/useWorkspaceSyncPathname', () =>
  vi.importActual('@/features/Workspace/useWorkspaceSyncPathname.desktop'),
);

const TAB_ID = 'tab-1';
const WORKSPACE_ID = 'ws-1';

const workspace = {
  avatar: null,
  description: null,
  id: WORKSPACE_ID,
  name: 'Acme',
  primaryOwnerId: 'user-1',
  role: 'owner',
  settings: {},
  slug: 'acme',
} as WorkspaceListItem;

const makeRouter = (url: string) =>
  createMemoryRouter([{ element: null, path: '*' }], { initialEntries: [url] });

const ReporterRoot = () => <TabLocationReporter />;

const makeReporterRouter = (url: string) =>
  createMemoryRouter([{ element: <ReporterRoot />, path: '*' }], { initialEntries: [url] });

const renderTab = (tabId: string, router: ReturnType<typeof makeRouter>) =>
  render(
    <TabIdContext value={tabId}>
      <RouterProvider router={router} />
    </TabIdContext>,
  );

// The shell (sidebar / user panel / global modals) renders in the root router,
// outside every per-tab memory router. The root router is frozen on desktop.
const Shell = ({ children }: { children?: ReactNode }) => {
  useWorkspaceUrlSync();
  return <>{children}</>;
};

const renderShell = (children?: ReactNode) => {
  const rootRouter = createMemoryRouter([{ element: <Shell>{children}</Shell>, path: '*' }], {
    initialEntries: ['/'],
  });

  return { rootRouter, ...render(<RouterProvider router={rootRouter} />) };
};

const setElectronTabs = (tabs: { id: string; url: string }[], activeTabId: string | null) => {
  useElectronStore.setState({
    ...initialState,
    activeTabId,
    activeTabScope: { type: 'personal' },
    tabs: tabs.map((tab, index) => ({ ...tab, lastVisited: index + 1 })) as TabItem[],
  });
};

const setWorkspaceState = (
  overrides: Partial<ReturnType<typeof useWorkspaceStore.getState>> = {},
) => {
  useWorkspaceStore.setState({
    activeWorkspaceId: null,
    isWorkspaceListLoaded: true,
    isWorkspaceLoading: false,
    workspaces: [workspace],
    ...overrides,
  });
};

const trackActiveWorkspaceIds = () => {
  const ids: (null | string)[] = [];
  const unsubscribe = useWorkspaceStore.subscribe((state, prev) => {
    if (state.activeWorkspaceId !== prev.activeWorkspaceId) ids.push(state.activeWorkspaceId);
  });
  return { ids, unsubscribe };
};

beforeEach(() => {
  localStorage.clear();
  resetTabRouterManager();
  mocks.checkSlug.mockReset().mockResolvedValue({ available: true });
  mocks.create.mockReset();
  mocks.close.mockReset();
  setWorkspaceState();
  setElectronTabs([{ id: TAB_ID, url: '/' }], TAB_ID);
});

afterEach(() => {
  cleanup();
  resetTabRouterManager();
  vi.restoreAllMocks();
  localStorage.clear();
});

describe('desktop workspace switch', () => {
  it('keeps the workspace active and moves the active tab URL when clicking a workspace row', async () => {
    const tabRouter = getOrCreateTabRouter(TAB_ID, '/', makeReporterRouter);
    const { rootRouter } = renderShell(<UserPanelWorkspaceSection />);
    renderTab(TAB_ID, tabRouter);
    const { ids, unsubscribe } = trackActiveWorkspaceIds();

    fireEvent.click(screen.getByText('Acme'));

    expect(useWorkspaceStore.getState().activeWorkspaceId).toBe(WORKSPACE_ID);
    await waitFor(() => expect(tabRouter.state.location.pathname).toBe('/acme'));
    await waitFor(() => expect(selectActiveTabUrl(useElectronStore.getState())).toBe('/acme'));
    expect(useWorkspaceStore.getState().activeWorkspaceId).toBe(WORKSPACE_ID);
    // The switch set the store once; the tab URL arriving afterwards must not
    // trigger a silent flip back to personal.
    expect(ids).toEqual([WORKSPACE_ID]);
    // The frozen root router never moved.
    expect(rootRouter.state.location.pathname).toBe('/');
    unsubscribe();
  });

  it('does not flip back to personal while the active tab URL report is delayed', async () => {
    // The tab router has navigated, but its location report has not happened yet.
    const tabRouter = getOrCreateTabRouter(TAB_ID, '/', makeReporterRouter);
    renderShell(<UserPanelWorkspaceSection />);
    const { ids, unsubscribe } = trackActiveWorkspaceIds();

    fireEvent.click(screen.getByText('Acme'));

    expect(useWorkspaceStore.getState().activeWorkspaceId).toBe(WORKSPACE_ID);
    expect(ids).toEqual([WORKSPACE_ID]);
    await waitFor(() => expect(tabRouter.state.location.pathname).toBe('/acme'));
    // Until the tab reports, the electron-store tab URL is still personal.
    expect(selectActiveTabUrl(useElectronStore.getState())).toBe('/');
    expect(useWorkspaceStore.getState().activeWorkspaceId).toBe(WORKSPACE_ID);
    expect(ids).toEqual([WORKSPACE_ID]);

    // The delayed report still lands in the workspace URL without reverting.
    renderTab(TAB_ID, tabRouter);
    await waitFor(() => expect(selectActiveTabUrl(useElectronStore.getState())).toBe('/acme'));
    expect(useWorkspaceStore.getState().activeWorkspaceId).toBe(WORKSPACE_ID);
    expect(ids).toEqual([WORKSPACE_ID]);
    unsubscribe();
  });

  it('does not call the silent switchToPersonal on an active-id-only change', () => {
    const switchToPersonal = vi.fn(() => {
      useWorkspaceStore.setState({ activeWorkspaceId: null });
    });
    const switchWorkspace = vi.fn((id: string) => {
      useWorkspaceStore.setState({ activeWorkspaceId: id });
    });
    vi.spyOn(useSwitchWorkspaceModule, 'useSilentSwitchWorkspace').mockReturnValue({
      switchToPersonal: switchToPersonal as never,
      switchWorkspace: switchWorkspace as never,
    });

    // Active tab is still on a personal URL while the store moves to a workspace.
    renderShell();

    act(() => {
      useWorkspaceStore.setState({ activeWorkspaceId: WORKSPACE_ID });
    });

    expect(switchToPersonal).not.toHaveBeenCalled();
    expect(switchWorkspace).not.toHaveBeenCalled();
    expect(useWorkspaceStore.getState().activeWorkspaceId).toBe(WORKSPACE_ID);
  });

  it('navigates the active tab to the new slug when creating a workspace', async () => {
    mocks.create.mockResolvedValue({
      avatar: null,
      description: null,
      id: 'ws-new',
      name: 'Acme Team',
      primaryOwnerId: 'user-1',
      settings: {},
      slug: 'acme-team',
    });
    const tabRouter = getOrCreateTabRouter(TAB_ID, '/', makeReporterRouter);
    const onCreated = vi.fn();
    renderShell(<CreateWorkspaceModal onCreated={onCreated} />);
    renderTab(TAB_ID, tabRouter);

    fireEvent.change(screen.getByPlaceholderText('e.g. Design team'), {
      target: { value: 'Acme Team' },
    });
    await waitFor(() => expect(mocks.checkSlug).toHaveBeenCalledWith({ slug: 'acme-team' }));
    expect(await screen.findByText('This URL is available.')).toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: 'Create workspace' }));

    await waitFor(() => expect(tabRouter.state.location.pathname).toBe('/acme-team'));
    await waitFor(() => expect(selectActiveTabUrl(useElectronStore.getState())).toBe('/acme-team'));
    await waitFor(() => expect(useWorkspaceStore.getState().activeWorkspaceId).toBe('ws-new'));
    expect(mocks.close).toHaveBeenCalledTimes(1);
    expect(onCreated).toHaveBeenCalledTimes(1);
  });
});
