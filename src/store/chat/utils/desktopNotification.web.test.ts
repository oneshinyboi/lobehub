import type * as Constants from '@lobechat/const';
import type { ChatMessageError } from '@lobechat/types';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import type { ChatStore } from '@/store/chat/store';

import {
  notifyDesktopAgentCompleted,
  notifyDesktopAgentFailed,
  notifyDesktopHumanApprovalRequired,
} from './desktopNotification';

const mocks = vi.hoisted(() => ({
  setBrowserBadgeCount: vi.fn(),
  showBrowserNotification: vi.fn(() => true),
  showDesktopNotification: vi.fn(),
}));

vi.mock('@lobechat/const', async (importOriginal) => ({
  ...(await importOriginal<typeof Constants>()),
  isDesktop: false,
}));
vi.mock('@/services/browserNotification', () => ({
  setBrowserBadgeCount: mocks.setBrowserBadgeCount,
  showBrowserNotification: mocks.showBrowserNotification,
}));
vi.mock('@/services/electron/desktopNotification', () => ({
  desktopNotificationService: { showNotification: mocks.showDesktopNotification },
}));
vi.mock('@/services/electron/completionSound', () => ({
  completionSoundService: { getNotificationSoundFile: vi.fn(), play: vi.fn() },
}));
vi.mock('@/store/agent', () => ({ getAgentStoreState: () => ({}) }));
vi.mock('@/store/agent/selectors', () => ({
  agentSelectors: {
    getAgentMetaById: (agentId: string) => () =>
      agentId === 'agent-named' ? { avatar: '🤖', title: 'My Agent' } : undefined,
  },
}));
vi.mock('./notificationAvatar', () => ({
  renderAvatarToDataUrl: vi.fn(async () => 'data:image/png;base64,MOCK'),
}));

const getStore = () => ({}) as ChatStore;

describe('web notification fallbacks', () => {
  beforeEach(() => {
    mocks.setBrowserBadgeCount.mockReset();
    mocks.showBrowserNotification.mockReset().mockReturnValue(true);
    mocks.showDesktopNotification.mockReset();
  });

  it('shows a browser banner for a completed run', async () => {
    await notifyDesktopAgentCompleted(getStore, {
      content: '**Done** with the task',
      context: { agentId: 'agent-named', topicId: 't1' },
    });

    expect(mocks.showBrowserNotification).toHaveBeenCalledWith({
      body: 'Done with the task',
      navigate: { escape: true, path: '/agent/agent-named/t1' },
      tag: 'lobehub:completed:agent-named:t1',
      title: 'My Agent',
    });
    expect(mocks.showDesktopNotification).not.toHaveBeenCalled();
  });

  it('bumps the browser badge for a background run', async () => {
    await notifyDesktopAgentCompleted(getStore, {
      badge: true,
      context: { agentId: 'agent-named', topicId: 't1' },
    });

    expect(mocks.setBrowserBadgeCount).toHaveBeenCalledWith(1);
  });

  it('shows a browser banner for a failed run', async () => {
    await notifyDesktopAgentFailed(getStore, {
      context: { agentId: 'agent-named', topicId: 't1' },
      error: { message: 'boom' } as ChatMessageError,
    });

    expect(mocks.showBrowserNotification).toHaveBeenCalledWith(
      expect.objectContaining({ body: 'boom', tag: 'lobehub:failed:agent-named:t1' }),
    );
    expect(mocks.showDesktopNotification).not.toHaveBeenCalled();
  });

  it('forces the approval banner and sets the badge', async () => {
    await notifyDesktopHumanApprovalRequired(getStore, {
      agentId: 'agent-named',
      topicId: 't1',
    });

    expect(mocks.setBrowserBadgeCount).toHaveBeenCalledWith(1);
    expect(mocks.showBrowserNotification).toHaveBeenCalledWith(
      expect.objectContaining({ force: true, tag: 'lobehub:approval:agent-named:t1' }),
    );
    expect(mocks.showDesktopNotification).not.toHaveBeenCalled();
  });
});
