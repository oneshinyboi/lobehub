import type * as Constants from '@lobechat/const';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import {
  getBrowserNotificationPermission,
  requestBrowserNotificationPermission,
  setBrowserBadgeCount,
  showBrowserNotification,
} from './browserNotification';

class FakeNotification {
  static instances: FakeNotification[] = [];
  static permission: NotificationPermission = 'granted';
  static requestPermission = vi.fn(async () => 'granted' as NotificationPermission);

  close = vi.fn();
  onclick: (() => void) | null = null;

  constructor(
    public title: string,
    public options?: NotificationOptions,
  ) {
    FakeNotification.instances.push(this);
  }
}

vi.mock('@lobechat/const', async (importOriginal) => ({
  ...(await importOriginal<typeof Constants>()),
  isDesktop: false,
}));

describe('browserNotification', () => {
  beforeEach(() => {
    FakeNotification.instances = [];
    FakeNotification.permission = 'granted';
    FakeNotification.requestPermission.mockReset().mockResolvedValue('granted');
    vi.stubGlobal('Notification', FakeNotification);
    vi.spyOn(document, 'hasFocus').mockReturnValue(false);
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it('reports the current permission', () => {
    expect(getBrowserNotificationPermission()).toBe('granted');
  });

  it('reports unsupported when the browser has no Notification API', () => {
    Object.defineProperty(window, 'Notification', { configurable: true, value: undefined });

    expect(getBrowserNotificationPermission()).toBe('unsupported');
  });

  it('requests permission only while the browser has not decided', async () => {
    FakeNotification.permission = 'default';

    await expect(requestBrowserNotificationPermission()).resolves.toBe('granted');
    expect(FakeNotification.requestPermission).toHaveBeenCalledTimes(1);

    FakeNotification.permission = 'granted';
    await requestBrowserNotificationPermission();
    expect(FakeNotification.requestPermission).toHaveBeenCalledTimes(1);
  });

  it('shows a banner when the window is in the background', () => {
    expect(showBrowserNotification({ body: 'Done', tag: 'topic-1', title: 'My topic' })).toBe(true);
    expect(FakeNotification.instances[0]).toMatchObject({
      options: { body: 'Done', renotify: true, tag: 'topic-1' },
      title: 'My topic',
    });
  });

  it('stays quiet while the window is focused, unless forced', () => {
    vi.spyOn(document, 'hasFocus').mockReturnValue(true);

    expect(showBrowserNotification({ body: 'Done', title: 'My topic' })).toBe(false);
    expect(FakeNotification.instances).toHaveLength(0);

    expect(showBrowserNotification({ body: 'Done', force: true, title: 'My topic' })).toBe(true);
    expect(FakeNotification.instances).toHaveLength(1);
  });

  it('does nothing without permission', () => {
    FakeNotification.permission = 'denied';

    expect(showBrowserNotification({ body: 'Done', title: 'My topic' })).toBe(false);
    expect(FakeNotification.instances).toHaveLength(0);
  });

  it('sets and clears the app badge', () => {
    const setAppBadge = vi.fn().mockResolvedValue(undefined);
    const clearAppBadge = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, 'setAppBadge', { configurable: true, value: setAppBadge });
    Object.defineProperty(navigator, 'clearAppBadge', { configurable: true, value: clearAppBadge });

    setBrowserBadgeCount(2);
    expect(setAppBadge).toHaveBeenCalledWith(2);

    setBrowserBadgeCount(0);
    expect(clearAppBadge).toHaveBeenCalledTimes(1);

    delete (navigator as { setAppBadge?: unknown }).setAppBadge;
    delete (navigator as { clearAppBadge?: unknown }).clearAppBadge;
  });

  it('logs a rejected badge update instead of leaving it unhandled', async () => {
    const error = new Error('badge refused');
    const setAppBadge = vi.fn().mockRejectedValue(error);
    const consoleError = vi.spyOn(console, 'error').mockImplementation(() => {});
    Object.defineProperty(navigator, 'setAppBadge', { configurable: true, value: setAppBadge });

    setBrowserBadgeCount(1);

    await vi.waitFor(() =>
      expect(consoleError).toHaveBeenCalledWith('Failed to update the browser badge:', error),
    );

    delete (navigator as { setAppBadge?: unknown }).setAppBadge;
  });
});
