import { ensureElectronIpc } from '@/utils/electron/ipc';

const BROWSER_PARTITION = 'persist:lobe-browser-app';
const HIDDEN_HOST_ID = 'lobe-browser-retained-webviews';
const PORTAL_ROOT_ID = 'lobe-ui-theme-app';
export const MAX_RETAINED_BROWSER_WEBVIEWS = 3;
/** A parked guest untouched for this long is destroyed (at most 60 s). */
export const PARKED_IDLE_TIMEOUT_MS = 45_000;
/** A guest a browser-control call touched inside this window is not evicted. */
const RETAINED_IN_USE_GRACE_MS = PARKED_IDLE_TIMEOUT_MS;
const BOUNDS_POLL_INTERVAL_MS = 100;
const RESIZE_BRIDGE_WIDTH = 10;
/** How long presenting a guest for a capture waits for a compositor frame. */
const PRESENT_FRAME_TIMEOUT_MS = 50;
/**
 * Where a parked guest waits while no pane shows it and no browser-control call
 * is using it. It is hidden (`visibility: hidden`) and moved outside the
 * rendered viewport, so Chromium stops drawing and compositing it and throttles
 * the off-screen guest, while it never intercepts pointer events. Its layout
 * box stays 1200x800 so the guest's viewport (and scroll position) survive
 * parking and a capture only has to bring it back on screen — `capturePage`
 * needs a composited frame, so a control call presents the guest in
 * `PRESENTED_STYLE` while it runs and parks it again afterwards. We never
 * override the `webview` tag's internal `display: flex`.
 */
const PARKED_STYLE = {
  height: '800px',
  left: '-10000px',
  pointerEvents: 'none',
  position: 'fixed',
  top: '-10000px',
  visibility: 'hidden',
  width: '1200px',
} as const;
/**
 * Hidden but inside the viewport, so Chromium composites the guest again for
 * the duration of a browser-control call while it stays invisible and inert.
 */
const PRESENTED_STYLE = {
  height: '800px',
  left: '0px',
  opacity: '0',
  pointerEvents: 'none',
  position: 'fixed',
  top: '0px',
  visibility: 'visible',
  width: '1200px',
} as const;
// `lobe-` is the published block prefix from @lobehub/ui v6.2; the `base-`
// names stay as a fallback until that release is what this app resolves.
const PANEL_SELECTOR = '.lobe-draggable-panel, .base-draggable-panel';
const RESIZE_HANDLE_SELECTOR = '.lobe-draggable-panel__handle, .base-draggable-panel-handle';

interface BrowserWebviewElement extends HTMLElement {
  getWebContentsId: () => number;
}

interface RetainedWebview {
  /** In-flight browser-control calls; the guest must stay alive and presented. */
  activeControls: number;
  boundsFrame?: number;
  boundsPollTimer?: number;
  host?: HTMLElement;
  idleTimer?: number;
  interactionBridge?: HTMLDivElement;
  lastBoundsKey?: string;
  /** Last time a browser-control call touched this guest. */
  lastControlAt?: number;
  /** Last panel size sent to the main process, so a fixed viewport refits on resize. */
  lastPanelSizeKey?: string;
  lastUsedAt: number;
  ready: Promise<BrowserWebviewElement>;
  resizeObserver?: ResizeObserver;
  restoreInteraction?: () => void;
  sessionId: string;
  syncBounds?: () => void;
  /** Whether the guest is currently on screen in its pane. */
  visible: boolean;
  webview: BrowserWebviewElement;
}

/** A host whose idle guest was destroyed; showing it again reopens the page. */
interface DormantHost {
  check: () => void;
  host: HTMLElement;
  observer?: ResizeObserver;
}

const getHiddenHost = () => {
  const existing = document.querySelector(`#${HIDDEN_HOST_ID}`);
  if (existing instanceof HTMLDivElement) return existing;

  const host = document.createElement('div');
  host.id = HIDDEN_HOST_ID;
  host.setAttribute('aria-hidden', 'true');
  Object.assign(host.style, {
    inset: '0',
    overflow: 'visible',
    pointerEvents: 'none',
    position: 'fixed',
  });
  // Keep the guest and application overlays in the same composition subtree.
  // Electron guests can otherwise paint above a portal even when the portal has
  // a larger CSS z-index. The theme root already contains the application
  // surface when this registry is first used; appending the guest here puts it
  // above that surface, while subsequently opened portals paint above the
  // guest. The host never moves again, so the browsing context stays intact.
  const portalRoot = document.querySelector(`#${PORTAL_ROOT_ID}`);
  if (portalRoot) portalRoot.append(host);
  else document.body.append(host);
  return host;
};

class BrowserWebviewRegistry {
  private dormant = new Map<string, DormantHost>();
  private retained = new Map<string, RetainedWebview>();

  async attach(sessionId: string, host: HTMLElement): Promise<BrowserWebviewElement> {
    this.clearDormant(sessionId);
    const webview = await this.ensure(sessionId);
    const retained = this.retained.get(sessionId);
    if (retained) {
      this.stopBoundsSync(retained);
      this.clearIdleDestruction(retained);
      retained.host = host;
      retained.lastUsedAt = Date.now();
      retained.visible = true;
      retained.syncBounds = () => this.scheduleBoundsSync(retained);
      retained.resizeObserver = new ResizeObserver(retained.syncBounds);
      retained.resizeObserver.observe(host);
      window.addEventListener('resize', retained.syncBounds);
      window.addEventListener('scroll', retained.syncBounds, true);
      retained.boundsPollTimer = window.setInterval(retained.syncBounds, BOUNDS_POLL_INTERVAL_MS);
      this.mountResizeBridge(retained);
    }

    Object.assign(webview.style, {
      opacity: '1',
      pointerEvents: 'auto',
      position: 'fixed',
      visibility: 'visible',
      zIndex: '',
    });
    if (retained) this.syncBounds(retained);
    return webview;
  }

  async detach(sessionId: string, host?: HTMLElement): Promise<void> {
    const dormant = this.dormant.get(sessionId);
    if (dormant && (!host || dormant.host === host)) this.clearDormant(sessionId);

    const retained = this.retained.get(sessionId);
    if (!retained) return;

    await retained.ready;
    if (this.retained.get(sessionId) !== retained) return;
    if (host && retained.host !== host) return;

    this.stopBoundsSync(retained);
    retained.host = undefined;
    retained.lastUsedAt = Date.now();
    retained.lastBoundsKey = undefined;
    retained.visible = false;
    // A browser-control call may be presenting the guest right now; release parks it.
    if (retained.activeControls === 0) this.park(retained);
    this.scheduleIdleDestruction(retained);
  }

  ensure(sessionId: string): Promise<BrowserWebviewElement> {
    const existing = this.retained.get(sessionId);
    if (existing) {
      existing.lastUsedAt = Date.now();
      if (!existing.visible) this.scheduleIdleDestruction(existing);
      return existing.ready;
    }

    this.evictColdWebviews();

    const webview = document.createElement('webview') as BrowserWebviewElement;
    webview.dataset.browserSessionId = sessionId;
    webview.setAttribute('partition', BROWSER_PARTITION);
    const initialUrl = 'about:blank';
    webview.setAttribute('src', initialUrl);
    webview.setAttribute('webpreferences', 'contextIsolation=yes,nodeIntegration=no,sandbox=yes');

    const ready = new Promise<BrowserWebviewElement>((resolve, reject) => {
      const onDestroyed = () => reject(new Error(`Browser webview was destroyed: ${sessionId}`));
      webview.addEventListener('destroyed', onDestroyed, { once: true });
      webview.addEventListener(
        'dom-ready',
        () => {
          webview.removeEventListener('destroyed', onDestroyed);
          // Electron dispatches `dom-ready` before the <webview> wrapper has
          // finished exposing its guest WebContents to getWebContentsId().
          // Leave the event stack before registering the guest with main.
          window.setTimeout(() => {
            void this.activate(sessionId, webview).then(() => resolve(webview), reject);
          }, 0);
        },
        { once: true },
      );
    });

    const retained: RetainedWebview = {
      activeControls: 0,
      lastUsedAt: Date.now(),
      ready,
      sessionId,
      visible: false,
      webview,
    };
    this.retained.set(sessionId, retained);
    getHiddenHost().append(webview);
    Object.assign(webview.style, PARKED_STYLE);
    this.scheduleIdleDestruction(retained);

    // A pane that stayed mounted behind another sidebar tab keeps its host;
    // bind the fresh webview to it so showing the pane displays the page again.
    const dormant = this.dormant.get(sessionId);
    if (dormant) {
      this.clearDormant(sessionId);
      const { host } = dormant;
      void ready
        .then(() => {
          if (this.retained.get(sessionId) !== retained) return;
          return this.attach(sessionId, host);
        })
        .catch(() => {});
    }

    return ready;
  }

  /**
   * Marks the guest as in use by a browser-control call — keeping it out of
   * eviction and idle destruction — and, while its pane is parked, exposes it
   * to the compositor for the duration of the call. Returns a release callback
   * that parks the guest again (never used for the visible pane).
   */
  touch(sessionId: string): (() => void) | undefined {
    const retained = this.retained.get(sessionId);
    if (!retained) return undefined;
    // Refresh whether the pane is on screen before deciding to present it.
    if (retained.host) this.syncBounds(retained);
    return this.beginUse(retained, true);
  }

  /**
   * Presents a parked guest for another renderer browser call (a navigation):
   * the guest stays recently used and is composed at its fixed layout size for
   * the duration of the call, without counting as a browser-control touch.
   */
  present(sessionId: string): (() => void) | undefined {
    const retained = this.retained.get(sessionId);
    if (!retained) return undefined;
    if (retained.host) this.syncBounds(retained);
    return this.beginUse(retained, false);
  }

  /**
   * Same as `touch`, but waits until the presented guest had a chance to draw a
   * compositor frame — a screenshot of a guest that was just shown would
   * otherwise be rejected or empty.
   */
  async presentForCapture(sessionId: string): Promise<(() => void) | undefined> {
    const retained = this.retained.get(sessionId);
    if (!retained) return undefined;
    if (retained.host) this.syncBounds(retained);
    const wasParked = !retained.visible && retained.activeControls === 0;
    const release = this.beginUse(retained, true);
    if (wasParked) await this.waitForCompositorFrame();
    return release;
  }

  private beginUse(retained: RetainedWebview, control: boolean): () => void {
    const now = Date.now();
    retained.activeControls += 1;
    retained.lastUsedAt = now;
    if (control) retained.lastControlAt = now;
    this.clearIdleDestruction(retained);
    if (!retained.visible) Object.assign(retained.webview.style, PRESENTED_STYLE);

    let released = false;
    return () => {
      if (released) return;
      released = true;
      retained.activeControls -= 1;
      if (retained.activeControls > 0) return;
      if (this.retained.get(retained.sessionId) !== retained) return;
      if (retained.visible) {
        this.syncBounds(retained);
      } else {
        this.park(retained);
        this.scheduleIdleDestruction(retained);
      }
      this.evictColdWebviews(0);
    };
  }

  private waitForCompositorFrame(): Promise<void> {
    return new Promise((resolve) => {
      let settled = false;
      const finish = () => {
        if (settled) return;
        settled = true;
        window.clearTimeout(timer);
        resolve();
      };
      // Bounded so a hidden app window (no animation frames) never hangs a capture.
      const timer = window.setTimeout(finish, PRESENT_FRAME_TIMEOUT_MS);
      const raf =
        typeof window.requestAnimationFrame === 'function'
          ? window.requestAnimationFrame.bind(window)
          : (callback: FrameRequestCallback) => window.setTimeout(() => callback(Date.now()), 16);
      raf(() => raf(finish));
    });
  }

  private async activate(sessionId: string, webview: BrowserWebviewElement): Promise<void> {
    const result = await ensureElectronIpc().browserSidebar.registerWebview({
      sessionId,
      webContentsId: webview.getWebContentsId(),
    });
    if (!result.success) throw new Error(result.error || 'Failed to register browser webview');
  }

  private reportPanelSize(retained: RetainedWebview, bounds: DOMRect): void {
    const height = Math.round(bounds.height);
    const width = Math.round(bounds.width);
    const sizeKey = `${width}x${height}`;
    if (retained.lastPanelSizeKey === sizeKey) return;
    retained.lastPanelSizeKey = sizeKey;
    ensureElectronIpc()
      .browserControl.reportPanelSize({ height, sessionId: retained.sessionId, width })
      .catch(() => {});
  }

  private scheduleBoundsSync(retained: RetainedWebview): void {
    if (retained.boundsFrame !== undefined) return;
    retained.boundsFrame = window.requestAnimationFrame(() => {
      retained.boundsFrame = undefined;
      this.syncBounds(retained);
    });
  }

  private stopBoundsSync(retained: RetainedWebview): void {
    retained.restoreInteraction?.();
    retained.restoreInteraction = undefined;
    retained.interactionBridge?.remove();
    retained.interactionBridge = undefined;
    retained.resizeObserver?.disconnect();
    retained.resizeObserver = undefined;
    if (retained.boundsPollTimer !== undefined) {
      window.clearInterval(retained.boundsPollTimer);
      retained.boundsPollTimer = undefined;
    }
    if (retained.syncBounds) {
      window.removeEventListener('resize', retained.syncBounds);
      window.removeEventListener('scroll', retained.syncBounds, true);
    }
    retained.syncBounds = undefined;
    if (retained.boundsFrame !== undefined) {
      window.cancelAnimationFrame(retained.boundsFrame);
      retained.boundsFrame = undefined;
    }
  }

  private park(retained: RetainedWebview): void {
    Object.assign(retained.webview.style, PARKED_STYLE);
  }

  private clearIdleDestruction(retained: RetainedWebview): void {
    if (retained.idleTimer === undefined) return;
    window.clearTimeout(retained.idleTimer);
    retained.idleTimer = undefined;
  }

  private scheduleIdleDestruction(retained: RetainedWebview): void {
    this.clearIdleDestruction(retained);
    if (retained.visible || retained.activeControls > 0) return;
    retained.idleTimer = window.setTimeout(() => {
      retained.idleTimer = undefined;
      if (retained.visible || retained.activeControls > 0) return;
      if (this.retained.get(retained.sessionId) !== retained) return;
      this.destroyRetained(retained);
    }, PARKED_IDLE_TIMEOUT_MS);
  }

  private destroyRetained(retained: RetainedWebview): void {
    this.clearIdleDestruction(retained);
    this.stopBoundsSync(retained);
    const { host, sessionId, webview } = retained;
    if (this.retained.get(sessionId) === retained) this.retained.delete(sessionId);
    // Removing the <webview> destroys its guest WebContents; the main process
    // releases the session page on the guest's `destroyed` event.
    webview.remove();
    if (host?.isConnected) this.watchDormantHost(sessionId, host);
  }

  private clearDormant(sessionId: string): void {
    const dormant = this.dormant.get(sessionId);
    if (!dormant) return;
    dormant.observer?.disconnect();
    this.dormant.delete(sessionId);
  }

  /**
   * A pane that stayed mounted while hidden (e.g. another sidebar tab was
   * selected) keeps its host element; when the pane is shown again the host
   * regains a size and the session gets a fresh webview and page.
   */
  private watchDormantHost(sessionId: string, host: HTMLElement): void {
    this.clearDormant(sessionId);
    const check = () => {
      const current = this.dormant.get(sessionId);
      if (!current || current.host !== host) return;
      if (!host.isConnected || this.retained.has(sessionId)) {
        this.clearDormant(sessionId);
        return;
      }
      if (!this.isHostOnScreen(host)) return;
      this.clearDormant(sessionId);
      void this.attach(sessionId, host).catch((error) => {
        console.error('[BrowserWebviewRegistry] Failed to reopen browser webview:', error);
      });
    };
    const observer = new ResizeObserver(check);
    observer.observe(host);
    this.dormant.set(sessionId, { check, host, observer });
  }

  private isHostOnScreen(host: HTMLElement): boolean {
    const bounds = host.getBoundingClientRect();
    if (bounds.width <= 0 || bounds.height <= 0) return false;
    return !this.isClippedByCollapsedAncestor(host);
  }

  private syncBounds(retained: RetainedWebview): void {
    if (!retained.host) return;
    const bounds = retained.host.getBoundingClientRect();
    const clippedByAncestor = this.isClippedByCollapsedAncestor(retained.host);
    const boundsKey = `${clippedByAncestor},${bounds.left},${bounds.top},${bounds.width},${bounds.height}`;
    if (retained.lastBoundsKey === boundsKey) return;
    retained.lastBoundsKey = boundsKey;

    // The draggable panel keeps its fixed-width child mounted while its clipping
    // ancestor collapses to zero. Checking the host alone therefore misses the
    // closed state and leaves the guest's last compositor frame on screen.
    if (clippedByAncestor || bounds.width <= 0 || bounds.height <= 0) {
      const wasVisible = retained.visible;
      retained.visible = false;
      // A control call may be presenting the guest right now; keep that box.
      if (retained.activeControls === 0) this.park(retained);
      if (retained.interactionBridge) {
        retained.interactionBridge.style.pointerEvents = 'none';
        retained.interactionBridge.style.visibility = 'hidden';
      }
      if (wasVisible || retained.idleTimer === undefined) {
        this.scheduleIdleDestruction(retained);
      }
      return;
    }

    retained.visible = true;
    this.clearIdleDestruction(retained);
    Object.assign(retained.webview.style, {
      height: `${bounds.height}px`,
      left: `${bounds.left}px`,
      opacity: '1',
      top: `${bounds.top}px`,
      visibility: 'visible',
      width: `${bounds.width}px`,
    });
    this.reportPanelSize(retained, bounds);
    if (!retained.restoreInteraction) retained.webview.style.pointerEvents = 'auto';
    if (retained.interactionBridge) {
      const isRtl = getComputedStyle(retained.host).direction === 'rtl';
      const bridgeLeft = isRtl ? bounds.right - RESIZE_BRIDGE_WIDTH / 2 : bounds.left - 5;
      Object.assign(retained.interactionBridge.style, {
        height: `${bounds.height}px`,
        left: `${bridgeLeft}px`,
        visibility: 'visible',
        top: `${bounds.top}px`,
      });
      if (!retained.restoreInteraction) retained.interactionBridge.style.pointerEvents = 'auto';
    }
  }

  private isClippedByCollapsedAncestor(host: HTMLElement): boolean {
    let element = host.parentElement;
    while (element && element !== document.body) {
      const bounds = element.getBoundingClientRect();
      const style = getComputedStyle(element);
      if (
        (bounds.width <= 0 && style.overflowX !== 'visible') ||
        (bounds.height <= 0 && style.overflowY !== 'visible')
      ) {
        return true;
      }
      element = element.parentElement;
    }
    return false;
  }

  private mountResizeBridge(retained: RetainedWebview): void {
    const overlayHost = getHiddenHost().parentElement;
    if (!overlayHost) return;

    const bridge = document.createElement('div');
    bridge.setAttribute('aria-hidden', 'true');
    bridge.dataset.browserResizeBridge = 'true';
    Object.assign(bridge.style, {
      cursor: 'col-resize',
      pointerEvents: 'auto',
      position: 'fixed',
      width: `${RESIZE_BRIDGE_WIDTH}px`,
      zIndex: '1',
    });

    // The guest swallows every pointer event over its bounds, so an edge drag has
    // to be replayed onto the panel's own resize handle. The handle drags on
    // pointer events and reads its origin from the first `pointerdown`, so a bare
    // `mousedown` starts nothing -- the whole gesture is forwarded instead.
    const PointerEventCtor = (
      typeof PointerEvent === 'undefined' ? MouseEvent : PointerEvent
    ) as typeof MouseEvent;

    // `replay` dispatches a bubbling event on the handle, which reaches this same
    // capture listener on the way back up to `window`. Re-entrancy is cut here:
    // without it the first forwarded move re-dispatches itself from inside its
    // own dispatch until the stack overflows and the panel never resizes.
    let replaying = false;

    const replay = (handle: HTMLElement, type: string, source: PointerEvent) => {
      if (replaying) return;

      replaying = true;
      try {
        handle.dispatchEvent(
          new PointerEventCtor(type, {
            bubbles: true,
            button: source.button,
            buttons: source.buttons,
            cancelable: true,
            clientX: source.clientX,
            clientY: source.clientY,
            composed: true,
          }),
        );
      } finally {
        replaying = false;
      }
    };

    let stopForwarding: (() => void) | undefined;

    const restoreInteraction = () => {
      window.removeEventListener('blur', restoreInteraction);
      window.removeEventListener('pointerup', restoreInteraction, true);
      stopForwarding?.();
      stopForwarding = undefined;
      retained.restoreInteraction = undefined;
      bridge.style.pointerEvents = 'auto';
      if (retained.visible && retained.webview.style.opacity === '1') {
        retained.webview.style.pointerEvents = 'auto';
      }
    };

    bridge.addEventListener('pointerdown', (event) => {
      if (event.button !== 0) return;
      event.preventDefault();

      retained.webview.style.pointerEvents = 'none';
      bridge.style.pointerEvents = 'none';
      retained.restoreInteraction = restoreInteraction;

      const resizeHandle = retained.host
        ?.closest(PANEL_SELECTOR)
        ?.querySelector<HTMLElement>(RESIZE_HANDLE_SELECTOR);
      if (!resizeHandle) {
        restoreInteraction();
        return;
      }

      // Registered before the restore listeners so the final `pointerup` still
      // reaches the handle before the bridge lets go of the pointer.
      const forward = (moveEvent: PointerEvent) => replay(resizeHandle, moveEvent.type, moveEvent);
      window.addEventListener('pointermove', forward, true);
      window.addEventListener('pointerup', forward, true);
      window.addEventListener('pointercancel', forward, true);
      stopForwarding = () => {
        window.removeEventListener('pointermove', forward, true);
        window.removeEventListener('pointerup', forward, true);
        window.removeEventListener('pointercancel', forward, true);
      };

      window.addEventListener('blur', restoreInteraction, { once: true });
      window.addEventListener('pointerup', restoreInteraction, { capture: true, once: true });

      replay(resizeHandle, 'pointerdown', event);
    });

    overlayHost.append(bridge);
    retained.interactionBridge = bridge;
  }

  /**
   * Enforce the cap: a new session evicts the least-recently-used parked guest
   * right away (no grace blocking it), skipping the visible pane, guests still
   * in a control call, and — when possible — guests a control call touched
   * inside the in-use grace window. `reserve` is how many slots the caller is
   * about to take (1 before creating a webview, 0 when trimming after a call).
   */
  private evictColdWebviews(reserve = 1): void {
    while (this.retained.size + reserve > MAX_RETAINED_BROWSER_WEBVIEWS) {
      const candidate = this.pickEvictionCandidate();
      if (!candidate) return;
      this.destroyRetained(candidate);
    }
  }

  private pickEvictionCandidate(): RetainedWebview | undefined {
    const parked = [...this.retained.values()].filter(
      (retained) => !retained.visible && retained.activeControls === 0,
    );
    if (parked.length === 0) return undefined;

    const evictionCutoff = Date.now() - RETAINED_IN_USE_GRACE_MS;
    const cold = parked.filter(
      (retained) => retained.lastControlAt === undefined || retained.lastControlAt < evictionCutoff,
    );
    const pool = cold.length > 0 ? cold : parked;
    return pool.sort((a, b) => a.lastUsedAt - b.lastUsedAt)[0];
  }
}

export const browserWebviewRegistry = new BrowserWebviewRegistry();
