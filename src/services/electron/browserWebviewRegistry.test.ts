import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

const registerWebview = vi.fn().mockResolvedValue({ success: true });
const reportPanelSize = vi.fn().mockResolvedValue(undefined);
const screenshot = vi.fn();

vi.mock('@/utils/electron/ipc', () => ({
  ensureElectronIpc: () => ({
    browserControl: { reportPanelSize, screenshot },
    browserSidebar: { registerWebview },
  }),
}));

class ResizeObserverMock {
  static instances: ResizeObserverMock[] = [];
  observed: Element[] = [];
  private callback: ResizeObserverCallback;

  constructor(callback: ResizeObserverCallback) {
    this.callback = callback;
    ResizeObserverMock.instances.push(this);
  }

  disconnect = vi.fn();
  observe = vi.fn((target: Element) => {
    this.observed.push(target);
  });
  trigger = () => {
    this.callback([], this as unknown as ResizeObserver);
  };
}

describe('browserWebviewRegistry', () => {
  const originalCreateElement = document.createElement.bind(document);

  const resolveWebview = async (sessionId: string) => {
    const { browserWebviewRegistry } = await import('./browserWebviewRegistry');
    const ready = browserWebviewRegistry.ensure(sessionId);
    const webview = document.querySelector<HTMLElement>(
      `webview[data-browser-session-id="${sessionId}"]`,
    );
    webview?.dispatchEvent(new Event('dom-ready'));
    await new Promise((resolve) => setTimeout(resolve, 0));
    await ready;
    return webview;
  };

  beforeEach(() => {
    vi.resetModules();
    registerWebview.mockReset().mockResolvedValue({ success: true });
    reportPanelSize.mockReset().mockResolvedValue(undefined);
    screenshot.mockReset().mockResolvedValue({
      dataUrl: 'data:image/jpeg;base64,AA==',
      height: 1,
      success: true,
      width: 1,
    });
    document.body.replaceChildren();
    ResizeObserverMock.instances = [];
    vi.stubGlobal('ResizeObserver', ResizeObserverMock);
    vi.spyOn(document, 'createElement').mockImplementation((tagName: string) => {
      const element = originalCreateElement(tagName);
      if (tagName === 'webview') {
        Object.assign(element, { getWebContentsId: () => 42 });
      }
      return element as never;
    });
  });

  afterEach(() => {
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
  });

  it('keeps the retained webview in its stable host while projecting visible bounds', async () => {
    const { browserWebviewRegistry } = await import('./browserWebviewRegistry');
    const portalRoot = document.createElement('div');
    portalRoot.id = 'lobe-ui-theme-app';
    const appSurface = document.createElement('div');
    portalRoot.append(appSurface);
    document.body.append(portalRoot);
    const viewport = document.createElement('div');
    viewport.getBoundingClientRect = () =>
      ({
        bottom: 640,
        height: 600,
        left: 320,
        right: 680,
        top: 40,
        width: 360,
        x: 320,
        y: 40,
      }) as DOMRect;
    document.body.append(viewport);

    const attaching = browserWebviewRegistry.attach('topic-1', viewport);
    const retainedHost = document.querySelector('#lobe-browser-retained-webviews');
    const webview = retainedHost?.querySelector<HTMLElement>('webview');
    webview?.dispatchEvent(new Event('dom-ready'));
    await attaching;

    expect(webview?.parentElement).toBe(retainedHost);
    expect(retainedHost?.parentElement).toBe(portalRoot);
    expect(portalRoot.firstElementChild).toBe(appSurface);
    const resizeBridge = portalRoot.querySelector('[data-browser-resize-bridge="true"]');
    expect(retainedHost?.nextElementSibling).toBe(resizeBridge);

    const overlayPortal = document.createElement('div');
    portalRoot.append(overlayPortal);
    expect(resizeBridge?.nextElementSibling).toBe(overlayPortal);
    expect(webview?.style.left).toBe('320px');
    expect(webview?.style.top).toBe('40px');
    expect(webview?.style.width).toBe('360px');
    expect(webview?.style.height).toBe('600px');
    expect(retainedHost).toHaveStyle({ overflow: 'visible', zIndex: '' });
    expect(webview).toHaveStyle({ zIndex: '' });
    expect(registerWebview).toHaveBeenCalledOnce();

    await browserWebviewRegistry.detach('topic-1', viewport);

    expect(webview?.parentElement).toBe(retainedHost);
    // Parked: hidden and moved outside the viewport, not a 1200x800 box in view.
    expect(webview).toHaveStyle({
      left: '-10000px',
      pointerEvents: 'none',
      position: 'fixed',
      top: '-10000px',
      visibility: 'hidden',
    });
    expect(webview?.style.left).not.toBe('0px');
  });

  it('parks a background guest hidden out of the compositor', async () => {
    // A parked guest no longer sits inside the viewport at opacity 0: it is
    // hidden and moved off-screen, so Chromium stops drawing and compositing it
    // and throttles it. A capture presents it again for the duration of the call.
    const webview = await resolveWebview('background-topic');

    expect(webview).toHaveStyle({
      left: '-10000px',
      pointerEvents: 'none',
      position: 'fixed',
      top: '-10000px',
      visibility: 'hidden',
    });
    expect(webview?.style.left).not.toBe('0px');
    expect(webview?.style.top).not.toBe('0px');
  });

  it('resyncs fixed bounds when the host moves without resizing', async () => {
    vi.useFakeTimers();

    const { browserWebviewRegistry } = await import('./browserWebviewRegistry');
    let left = 320;
    const viewport = document.createElement('div');
    viewport.getBoundingClientRect = () => ({ height: 600, left, top: 40, width: 360 }) as DOMRect;
    document.body.append(viewport);

    const attaching = browserWebviewRegistry.attach('moving-topic', viewport);
    const webview = document.querySelector<HTMLElement>('webview');
    webview?.dispatchEvent(new Event('dom-ready'));
    await vi.advanceTimersByTimeAsync(0);
    await attaching;
    expect(webview?.style.left).toBe('320px');

    left = 240;
    await vi.advanceTimersByTimeAsync(120);

    expect(webview?.style.left).toBe('240px');
    await browserWebviewRegistry.detach('moving-topic', viewport);
    vi.useRealTimers();
  });

  // A fixed agent viewport is scaled to fit the panel; without the new size the
  // main process kept the old fit, clipping the page and misplacing clicks.
  it('reports the panel size to the main process when it changes', async () => {
    vi.useFakeTimers();

    const { browserWebviewRegistry } = await import('./browserWebviewRegistry');
    let width = 360;
    const viewport = document.createElement('div');
    viewport.getBoundingClientRect = () => ({ height: 600, left: 320, top: 40, width }) as DOMRect;
    document.body.append(viewport);

    const attaching = browserWebviewRegistry.attach('resizing-topic', viewport);
    document.querySelector<HTMLElement>('webview')?.dispatchEvent(new Event('dom-ready'));
    await vi.advanceTimersByTimeAsync(0);
    await attaching;
    expect(reportPanelSize).toHaveBeenLastCalledWith({
      height: 600,
      sessionId: 'resizing-topic',
      width: 360,
    });

    await vi.advanceTimersByTimeAsync(120);
    expect(reportPanelSize).toHaveBeenCalledOnce();

    width = 280;
    await vi.advanceTimersByTimeAsync(120);
    expect(reportPanelSize).toHaveBeenLastCalledWith({
      height: 600,
      sessionId: 'resizing-topic',
      width: 280,
    });
    expect(reportPanelSize).toHaveBeenCalledTimes(2);

    await browserWebviewRegistry.detach('resizing-topic', viewport);
    vi.useRealTimers();
  });

  it('hides a zero-sized guest so its last compositor frame cannot remain visible', async () => {
    vi.useFakeTimers();

    const { browserWebviewRegistry } = await import('./browserWebviewRegistry');
    let width = 360;
    const viewport = document.createElement('div');
    viewport.getBoundingClientRect = () =>
      ({ height: 600, left: 320, right: 320 + width, top: 40, width }) as DOMRect;
    document.body.append(viewport);

    const attaching = browserWebviewRegistry.attach('collapsing-topic', viewport);
    const webview = document.querySelector<HTMLElement>('webview');
    webview?.dispatchEvent(new Event('dom-ready'));
    await vi.advanceTimersByTimeAsync(0);
    await attaching;
    expect(webview).toHaveStyle({
      left: '320px',
      opacity: '1',
      visibility: 'visible',
      width: '360px',
    });

    width = 0;
    await vi.advanceTimersByTimeAsync(120);

    const bridge = document.querySelector<HTMLElement>('[data-browser-resize-bridge="true"]');
    expect(webview).toHaveStyle({
      left: '-10000px',
      pointerEvents: 'none',
      top: '-10000px',
      visibility: 'hidden',
    });
    expect(bridge).toHaveStyle({ pointerEvents: 'none', visibility: 'hidden' });

    width = 360;
    await vi.advanceTimersByTimeAsync(120);

    expect(webview).toHaveStyle({
      left: '320px',
      opacity: '1',
      visibility: 'visible',
      width: '360px',
    });
    expect(bridge).toHaveStyle({ pointerEvents: 'auto', visibility: 'visible' });

    await browserWebviewRegistry.detach('collapsing-topic', viewport);
    vi.useRealTimers();
  });

  it('hides the guest when a collapsed ancestor clips a fixed-width host', async () => {
    vi.useFakeTimers();

    const { browserWebviewRegistry } = await import('./browserWebviewRegistry');
    let panelWidth = 360;
    const panel = document.createElement('aside');
    panel.style.overflow = 'hidden';
    panel.getBoundingClientRect = () =>
      ({ height: 600, left: 320, top: 40, width: panelWidth }) as DOMRect;
    const viewport = document.createElement('div');
    viewport.getBoundingClientRect = () =>
      ({ height: 600, left: 320, right: 680, top: 40, width: 360 }) as DOMRect;
    panel.append(viewport);
    document.body.append(panel);

    const attaching = browserWebviewRegistry.attach('clipped-topic', viewport);
    const webview = document.querySelector<HTMLElement>('webview');
    webview?.dispatchEvent(new Event('dom-ready'));
    await vi.advanceTimersByTimeAsync(0);
    await attaching;
    expect(webview).toHaveStyle({ left: '320px', opacity: '1', width: '360px' });

    panelWidth = 0;
    await vi.advanceTimersByTimeAsync(120);

    expect(webview).toHaveStyle({
      left: '-10000px',
      pointerEvents: 'none',
      top: '-10000px',
      visibility: 'hidden',
    });

    panelWidth = 360;
    await vi.advanceTimersByTimeAsync(120);

    expect(webview).toHaveStyle({
      left: '320px',
      opacity: '1',
      visibility: 'visible',
      width: '360px',
    });

    await browserWebviewRegistry.detach('clipped-topic', viewport);
    vi.useRealTimers();
  });

  it('forwards edge drags to the panel resize handle without shrinking the webview', async () => {
    const { browserWebviewRegistry } = await import('./browserWebviewRegistry');
    const portalRoot = document.createElement('div');
    portalRoot.id = 'lobe-ui-theme-app';
    document.body.append(portalRoot);
    const draggablePanel = document.createElement('aside');
    draggablePanel.className = 'lobe-draggable-panel';
    draggablePanel.getBoundingClientRect = () =>
      ({ height: 600, left: 320, right: 680, top: 40, width: 360 }) as DOMRect;
    document.body.append(draggablePanel);
    const viewport = document.createElement('div');
    viewport.getBoundingClientRect = () =>
      ({ height: 600, left: 320, right: 680, top: 40, width: 360 }) as DOMRect;
    draggablePanel.append(viewport);

    const resizeHandle = document.createElement('div');
    resizeHandle.className = 'lobe-draggable-panel__handle';
    draggablePanel.append(resizeHandle);
    const PointerEventCtor = (
      typeof PointerEvent === 'undefined' ? MouseEvent : PointerEvent
    ) as typeof MouseEvent;
    const forwardedPointerDown = vi.fn();
    const forwardedPointerMove = vi.fn();
    resizeHandle.addEventListener('pointerdown', forwardedPointerDown);
    resizeHandle.addEventListener('pointermove', forwardedPointerMove);

    const attaching = browserWebviewRegistry.attach('resizable-topic', viewport);
    const webview = document.querySelector<HTMLElement>('webview');
    webview?.dispatchEvent(new Event('dom-ready'));
    await attaching;

    const bridge = document.querySelector<HTMLElement>('[data-browser-resize-bridge="true"]');
    expect(bridge).not.toBeNull();
    expect(webview?.style.left).toBe('320px');
    expect(webview?.style.width).toBe('360px');

    bridge?.dispatchEvent(
      new PointerEventCtor('pointerdown', {
        bubbles: true,
        button: 0,
        buttons: 1,
        clientX: 320,
        clientY: 200,
      }),
    );

    expect(forwardedPointerDown).toHaveBeenCalledOnce();
    expect(webview?.style.pointerEvents).toBe('none');

    window.dispatchEvent(
      new PointerEventCtor('pointermove', {
        bubbles: true,
        clientX: 260,
        clientY: 200,
      }),
    );
    // The replayed event bubbles back into the same capture listener on `window`.
    // Getting a second call here means the forwarder re-entered itself instead of
    // moving the panel.
    expect(forwardedPointerMove).toHaveBeenCalledTimes(1);

    window.dispatchEvent(
      new PointerEventCtor('pointermove', {
        bubbles: true,
        clientX: 240,
        clientY: 200,
      }),
    );
    expect(forwardedPointerMove).toHaveBeenCalledTimes(2);

    window.dispatchEvent(new PointerEventCtor('pointerup', { bubbles: true }));
    expect(webview?.style.pointerEvents).toBe('auto');

    await browserWebviewRegistry.detach('resizable-topic', viewport);
    expect(document.querySelector('[data-browser-resize-bridge="true"]')).toBeNull();
  });

  it('does not evict a recently touched hidden webview', async () => {
    let now = 0;
    vi.spyOn(Date, 'now').mockImplementation(() => now);
    const { browserWebviewRegistry, MAX_RETAINED_BROWSER_WEBVIEWS } =
      await import('./browserWebviewRegistry');

    for (let index = 0; index < MAX_RETAINED_BROWSER_WEBVIEWS; index++) {
      now = index;
      await resolveWebview(`topic-${index}`);
    }

    now = 120_000;
    browserWebviewRegistry.touch('topic-0');
    await resolveWebview('topic-new');

    expect(document.querySelector('webview[data-browser-session-id="topic-0"]')).not.toBeNull();
    expect(document.querySelector('webview[data-browser-session-id="topic-1"]')).toBeNull();
    expect(document.querySelector('webview[data-browser-session-id="topic-new"]')).not.toBeNull();
  });

  it('bounds the retained set to the cap and evicts the least recently used parked guest', async () => {
    const { MAX_RETAINED_BROWSER_WEBVIEWS } = await import('./browserWebviewRegistry');
    expect(MAX_RETAINED_BROWSER_WEBVIEWS).toBeLessThanOrEqual(3);

    for (let index = 0; index < MAX_RETAINED_BROWSER_WEBVIEWS; index++) {
      await resolveWebview(`cap-${index}`);
    }
    expect(document.querySelectorAll('webview')).toHaveLength(MAX_RETAINED_BROWSER_WEBVIEWS);

    // Every guest was just created: the cap still evicts immediately instead of
    // waiting for a 60 s grace window to pass.
    await resolveWebview('cap-new');

    expect(document.querySelectorAll('webview')).toHaveLength(MAX_RETAINED_BROWSER_WEBVIEWS);
    expect(document.querySelector('webview[data-browser-session-id="cap-0"]')).toBeNull();
    expect(document.querySelector('webview[data-browser-session-id="cap-new"]')).not.toBeNull();
  });

  it('never evicts the visible pane when the cap is full', async () => {
    const { browserWebviewRegistry, MAX_RETAINED_BROWSER_WEBVIEWS } =
      await import('./browserWebviewRegistry');
    const viewport = document.createElement('div');
    viewport.getBoundingClientRect = () =>
      ({ height: 600, left: 320, top: 40, width: 360 }) as DOMRect;
    document.body.append(viewport);

    const attaching = browserWebviewRegistry.attach('visible-topic', viewport);
    document.querySelector<HTMLElement>('webview')?.dispatchEvent(new Event('dom-ready'));
    await attaching;

    for (let index = 0; index < MAX_RETAINED_BROWSER_WEBVIEWS - 1; index++) {
      await resolveWebview(`parked-${index}`);
    }
    await resolveWebview('parked-new');

    expect(document.querySelectorAll('webview')).toHaveLength(MAX_RETAINED_BROWSER_WEBVIEWS);
    expect(
      document.querySelector('webview[data-browser-session-id="visible-topic"]'),
    ).not.toBeNull();
    expect(document.querySelector('webview[data-browser-session-id="parked-0"]')).toBeNull();
    expect(document.querySelector('webview[data-browser-session-id="parked-new"]')).not.toBeNull();
  });

  it('destroys an idle parked guest and recreates it on reopen', async () => {
    vi.useFakeTimers();
    const { browserWebviewRegistry, PARKED_IDLE_TIMEOUT_MS } =
      await import('./browserWebviewRegistry');
    expect(PARKED_IDLE_TIMEOUT_MS).toBeLessThanOrEqual(60_000);

    const ready = browserWebviewRegistry.ensure('idle-topic');
    const first = document.querySelector<HTMLElement>(
      'webview[data-browser-session-id="idle-topic"]',
    );
    first?.dispatchEvent(new Event('dom-ready'));
    await vi.advanceTimersByTimeAsync(0);
    await ready;
    expect(first?.isConnected).toBe(true);

    await vi.advanceTimersByTimeAsync(PARKED_IDLE_TIMEOUT_MS);

    expect(first?.isConnected).toBe(false);
    expect(document.querySelector('webview[data-browser-session-id="idle-topic"]')).toBeNull();

    // Reopening the session creates a fresh webview and registers a new page.
    const reopening = browserWebviewRegistry.ensure('idle-topic');
    const second = document.querySelector<HTMLElement>(
      'webview[data-browser-session-id="idle-topic"]',
    );
    expect(second).not.toBeNull();
    expect(second).not.toBe(first);
    second?.dispatchEvent(new Event('dom-ready'));
    await vi.advanceTimersByTimeAsync(0);
    await reopening;

    expect(registerWebview).toHaveBeenCalledTimes(2);
    expect(document.querySelectorAll('webview[data-browser-session-id="idle-topic"]')).toHaveLength(
      1,
    );
    vi.useRealTimers();
  });

  it('keeps a guest alive and presented while a browser-control call is in flight', async () => {
    vi.useFakeTimers();
    const { browserWebviewRegistry, PARKED_IDLE_TIMEOUT_MS } =
      await import('./browserWebviewRegistry');
    const ready = browserWebviewRegistry.ensure('busy-topic');
    document.querySelector('webview')?.dispatchEvent(new Event('dom-ready'));
    await vi.advanceTimersByTimeAsync(0);
    await ready;

    const release = browserWebviewRegistry.touch('busy-topic');
    expect(release).toBeTypeOf('function');
    expect(document.querySelector<HTMLElement>('webview')).toHaveStyle({
      height: '800px',
      left: '0px',
      opacity: '0',
      pointerEvents: 'none',
      position: 'fixed',
      top: '0px',
      visibility: 'visible',
      width: '1200px',
    });

    await vi.advanceTimersByTimeAsync(PARKED_IDLE_TIMEOUT_MS * 2);
    expect(document.querySelector('webview[data-browser-session-id="busy-topic"]')).not.toBeNull();

    release?.();
    expect(document.querySelector<HTMLElement>('webview')).toHaveStyle({
      left: '-10000px',
      pointerEvents: 'none',
      visibility: 'hidden',
    });
    await vi.advanceTimersByTimeAsync(PARKED_IDLE_TIMEOUT_MS);
    expect(document.querySelector('webview[data-browser-session-id="busy-topic"]')).toBeNull();
    vi.useRealTimers();
  });

  it('presents a parked guest for a screenshot and parks it again afterwards', async () => {
    const webview = await resolveWebview('capture-topic');
    expect(webview).toHaveStyle({ left: '-10000px', visibility: 'hidden' });

    let duringCapture: Record<string, string> = {};
    screenshot.mockImplementation(async () => {
      duringCapture = {
        height: webview?.style.height ?? '',
        left: webview?.style.left ?? '',
        opacity: webview?.style.opacity ?? '',
        pointerEvents: webview?.style.pointerEvents ?? '',
        position: webview?.style.position ?? '',
        top: webview?.style.top ?? '',
        visibility: webview?.style.visibility ?? '',
        width: webview?.style.width ?? '',
      };
      return { dataUrl: 'data:image/jpeg;base64,AA==', height: 1, success: true, width: 1 };
    });

    const { electronBrowserControlService } = await import('./browserControl');
    const result = await electronBrowserControlService.screenshot({ sessionId: 'capture-topic' });

    expect(result).toEqual({
      dataUrl: 'data:image/jpeg;base64,AA==',
      height: 1,
      success: true,
      width: 1,
    });
    expect(screenshot).toHaveBeenCalledWith({ sessionId: 'capture-topic' });
    // Presented inside the viewport (invisible, inert) so Chromium composites it.
    expect(duringCapture).toEqual({
      height: '800px',
      left: '0px',
      opacity: '0',
      pointerEvents: 'none',
      position: 'fixed',
      top: '0px',
      visibility: 'visible',
      width: '1200px',
    });
    // Parked again once the capture settled.
    expect(webview).toHaveStyle({
      left: '-10000px',
      pointerEvents: 'none',
      top: '-10000px',
      visibility: 'hidden',
    });
  });

  it('parks, destroys and reopens a guest whose pane is hidden while still mounted', async () => {
    vi.useFakeTimers();
    const { browserWebviewRegistry, PARKED_IDLE_TIMEOUT_MS } =
      await import('./browserWebviewRegistry');
    let onScreen = true;
    const viewport = document.createElement('div');
    viewport.getBoundingClientRect = () =>
      (onScreen
        ? { height: 600, left: 320, top: 40, width: 360 }
        : { height: 0, left: 0, top: 0, width: 0 }) as DOMRect;
    document.body.append(viewport);

    const attaching = browserWebviewRegistry.attach('hidden-tab-topic', viewport);
    const first = document.querySelector<HTMLElement>('webview');
    first?.dispatchEvent(new Event('dom-ready'));
    await vi.advanceTimersByTimeAsync(0);
    await attaching;
    expect(first).toHaveStyle({ opacity: '1', visibility: 'visible', width: '360px' });

    onScreen = false;
    await vi.advanceTimersByTimeAsync(120);
    expect(first).toHaveStyle({
      left: '-10000px',
      pointerEvents: 'none',
      visibility: 'hidden',
    });

    await vi.advanceTimersByTimeAsync(PARKED_IDLE_TIMEOUT_MS);
    expect(
      document.querySelector('webview[data-browser-session-id="hidden-tab-topic"]'),
    ).toBeNull();

    // Showing the pane again revives a fresh webview and page.
    onScreen = true;
    let hostObserver: ResizeObserverMock | undefined;
    for (const observer of ResizeObserverMock.instances) {
      if (observer.observed.includes(viewport)) hostObserver = observer;
    }
    hostObserver?.trigger();
    await vi.advanceTimersByTimeAsync(0);
    const second = document.querySelector<HTMLElement>(
      'webview[data-browser-session-id="hidden-tab-topic"]',
    );
    expect(second).not.toBeNull();
    expect(second).not.toBe(first);
    second?.dispatchEvent(new Event('dom-ready'));
    await vi.advanceTimersByTimeAsync(0);
    await vi.advanceTimersByTimeAsync(0);

    expect(second).toHaveStyle({ opacity: '1', visibility: 'visible', width: '360px' });
    vi.useRealTimers();
  });
});
