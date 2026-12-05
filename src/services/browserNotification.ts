import { isDesktop } from '@lobechat/const';

type BadgingNavigator = Navigator & {
  clearAppBadge?: () => Promise<void>;
  setAppBadge?: (contents?: number) => Promise<void>;
};

export interface BrowserNotificationNavigate {
  escape?: boolean;
  path: string;
}

export interface BrowserNotificationParams {
  /** Plain-text body, already stripped of markdown and length-capped by the caller. */
  body: string;
  /** Show the banner even while the page is focused. High-priority reminders only. */
  force?: boolean;
  navigate?: BrowserNotificationNavigate;
  /** Replaces an earlier banner with the same tag instead of stacking a second one. */
  tag?: string;
  title: string;
}

export type BrowserNotificationPermission = NotificationPermission | 'unsupported';

const getNotificationApi = (): typeof Notification | undefined => {
  if (typeof window === 'undefined' || !('Notification' in window)) return undefined;

  return window.Notification;
};

export const getBrowserNotificationPermission = (): BrowserNotificationPermission => {
  const api = getNotificationApi();

  return api ? api.permission : 'unsupported';
};

export const requestBrowserNotificationPermission =
  async (): Promise<BrowserNotificationPermission> => {
    const api = getNotificationApi();
    if (!api) return 'unsupported';
    if (api.permission !== 'default') return api.permission;

    return api.requestPermission();
  };

/** Mirrors the desktop main process: stay quiet while the window has focus. */
export const isWindowFocused = (): boolean =>
  typeof document !== 'undefined' && document.visibilityState === 'visible' && document.hasFocus();

export const showBrowserNotification = (params: BrowserNotificationParams): boolean => {
  const api = getNotificationApi();
  if (!api || api.permission !== 'granted') return false;
  if (!params.force && isWindowFocused()) return false;

  try {
    const notification = new api(params.title, {
      body: params.body,
      renotify: Boolean(params.tag),
      tag: params.tag,
    } as NotificationOptions);

    notification.onclick = () => {
      window.focus();
      if (params.navigate?.path) window.location.assign(params.navigate.path);
      notification.close();
    };

    return true;
  } catch (error) {
    console.error('Failed to show browser notification:', error);

    return false;
  }
};

export const setBrowserBadgeCount = (count: number): void => {
  if (typeof navigator === 'undefined') return;

  const badging = navigator as BadgingNavigator;

  try {
    const update = count > 0 ? badging.setAppBadge?.(count) : badging.clearAppBadge?.();

    void update?.catch((error) => {
      console.error('Failed to update the browser badge:', error);
    });
  } catch (error) {
    console.error('Failed to update the browser badge:', error);
  }
};

if (!isDesktop && typeof window !== 'undefined') {
  // The desktop shell clears its dock/taskbar badge on focus; do the same for the
  // Badging API where the browser supports it.
  const clearBadge = () => setBrowserBadgeCount(0);

  window.addEventListener('focus', clearBadge);
  document.addEventListener('visibilitychange', () => {
    if (document.visibilityState === 'visible') clearBadge();
  });
}
