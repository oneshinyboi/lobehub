import type * as Constants from '@lobechat/const';
import { act, renderHook, waitFor } from '@testing-library/react';
import { useSyncExternalStore } from 'react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import type { MentionNotificationRow } from './mentionNotification';

const mocks = vi.hoisted(() => ({
  enableBusinessFeatures: true,
  list: vi.fn(),
  listeners: new Set<() => void>(),
  rows: [] as MentionNotificationRow[],
  showBrowserNotification: vi.fn(() => true),
  showDesktopNotification: vi.fn(),
  swrKey: undefined as unknown,
  workspaceId: 'ws_1' as string | null,
}));

vi.mock('@lobechat/const', async (importOriginal) => ({
  ...(await importOriginal<typeof Constants>()),
  isDesktop: false,
}));
vi.mock('@/business/client/hooks/useActiveWorkspaceId', () => ({
  useActiveWorkspaceId: () => mocks.workspaceId,
}));
vi.mock('@/business/client/hooks/useActiveWorkspaceSlug', () => ({
  getActiveWorkspaceSlug: () => 'acme',
}));
vi.mock('@/libs/swr', () => ({
  useClientPollingSWR: (key: unknown) => {
    mocks.swrKey = key;
    const rows = useSyncExternalStore(
      (listener) => {
        mocks.listeners.add(listener);
        return () => mocks.listeners.delete(listener);
      },
      () => mocks.rows,
    );
    return { data: key ? rows : undefined };
  },
}));
vi.mock('@/services/browserNotification', () => ({
  showBrowserNotification: mocks.showBrowserNotification,
}));
vi.mock('@/services/electron/desktopNotification', () => ({
  desktopNotificationService: { showNotification: mocks.showDesktopNotification },
}));
vi.mock('@/services/notification', () => ({ notificationService: { list: mocks.list } }));
vi.mock('@/store/serverConfig', () => ({
  serverConfigSelectors: { enableBusinessFeatures: () => mocks.enableBusinessFeatures },
  useServerConfigStore: (selector: (s: unknown) => unknown) => selector({}),
}));
vi.mock('@/store/user', () => ({
  useUserStore: (selector: (s: unknown) => unknown) => selector({}),
}));
vi.mock('@/store/user/selectors', () => ({ authSelectors: { isLogin: () => true } }));

const { useWorkspaceMentionNotifier } = await import('./useWorkspaceMentionNotifier');

const poll = (rows: MentionNotificationRow[]) =>
  act(() => {
    mocks.rows = rows;
    for (const listener of mocks.listeners) listener();
  });

const row = (id: string): MentionNotificationRow => ({
  actionUrl: `/page/${id}`,
  content: `Bob: ping ${id}`,
  createdAt: new Date(Date.UTC(2026, 0, 1, 0, 0, Number(id.slice(1)))),
  id,
  title: 'Bob mentioned you',
});

describe('useWorkspaceMentionNotifier on web', () => {
  beforeEach(() => {
    mocks.enableBusinessFeatures = true;
    mocks.listeners.clear();
    mocks.rows = [];
    mocks.showBrowserNotification.mockReset().mockReturnValue(true);
    mocks.showDesktopNotification.mockReset();
    mocks.swrKey = undefined;
    mocks.workspaceId = 'ws_1';
  });

  it('shows a browser notification for a mention that arrives after the baseline', async () => {
    mocks.rows = [row('n1')];
    renderHook(() => useWorkspaceMentionNotifier());

    poll([row('n2'), row('n1')]);

    await waitFor(() => expect(mocks.showBrowserNotification).toHaveBeenCalledTimes(1));
    expect(mocks.showBrowserNotification).toHaveBeenCalledWith({
      body: 'Bob: ping n2',
      navigate: { escape: true, path: '/acme/page/n2' },
      tag: 'lobehub:mention:n2',
      title: 'Bob mentioned you',
    });
    expect(mocks.showDesktopNotification).not.toHaveBeenCalled();
  });
});
