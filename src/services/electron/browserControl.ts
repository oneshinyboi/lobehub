import type {
  BrowserControlClickParams,
  BrowserControlClickResult,
  BrowserControlFillParams,
  BrowserControlParams,
  BrowserControlPressParams,
  BrowserControlReadPageResult,
  BrowserControlResult,
  BrowserControlScreenshotResult,
  BrowserControlScrollParams,
  BrowserControlSetViewportParams,
  BrowserControlSetViewportResult,
  BrowserControlSnapshotResult,
  BrowserControlWaitForParams,
  BrowserGatewayToolResultParams,
} from '@lobechat/electron-client-ipc';

import { ensureElectronIpc } from '@/utils/electron/ipc';

import { browserWebviewRegistry } from './browserWebviewRegistry';

class ElectronBrowserControlService {
  private get ipc() {
    return ensureElectronIpc();
  }

  reportGatewayToolResult(params: BrowserGatewayToolResultParams): Promise<void> {
    return this.ipc.browserControl.reportGatewayToolResult(params);
  }

  click(params: BrowserControlClickParams): Promise<BrowserControlClickResult> {
    return this.withControl(params.sessionId, () => this.ipc.browserControl.click(params));
  }

  fill(params: BrowserControlFillParams): Promise<BrowserControlResult> {
    return this.withControl(params.sessionId, () => this.ipc.browserControl.fill(params));
  }

  press(params: BrowserControlPressParams): Promise<BrowserControlResult> {
    return this.withControl(params.sessionId, () => this.ipc.browserControl.press(params));
  }

  readPage(params: BrowserControlParams): Promise<BrowserControlReadPageResult> {
    return this.withControl(params.sessionId, () => this.ipc.browserControl.readPage(params));
  }

  /**
   * A parked guest is out of the compositor: `capturePage` rejects or hangs
   * until the guest is presented again. The registry exposes it for the whole
   * capture and parks it again afterwards.
   */
  screenshot(params: BrowserControlParams): Promise<BrowserControlScreenshotResult> {
    return this.withPresentationForCapture(params.sessionId, () =>
      this.ipc.browserControl.screenshot(params),
    );
  }

  scroll(params: BrowserControlScrollParams): Promise<BrowserControlResult> {
    return this.withControl(params.sessionId, () => this.ipc.browserControl.scroll(params));
  }

  setViewport(params: BrowserControlSetViewportParams): Promise<BrowserControlSetViewportResult> {
    return this.withControl(params.sessionId, () => this.ipc.browserControl.setViewport(params));
  }

  snapshot(params: BrowserControlParams): Promise<BrowserControlSnapshotResult> {
    return this.withControl(params.sessionId, () => this.ipc.browserControl.snapshot(params));
  }

  waitFor(params: BrowserControlWaitForParams): Promise<BrowserControlResult> {
    return this.withControl(params.sessionId, () => this.ipc.browserControl.waitFor(params));
  }

  /**
   * Marks the guest as in use for the call (so idle destruction and LRU
   * eviction skip it) and lets the registry expose a parked guest to the
   * compositor until the call settles.
   */
  private async withControl<T>(sessionId: string, call: () => Promise<T>): Promise<T> {
    const release = browserWebviewRegistry.touch(sessionId);
    try {
      return await call();
    } finally {
      release?.();
    }
  }

  private async withPresentationForCapture<T>(
    sessionId: string,
    call: () => Promise<T>,
  ): Promise<T> {
    const release = await browserWebviewRegistry.presentForCapture(sessionId);
    try {
      return await call();
    } finally {
      release?.();
    }
  }
}

export const electronBrowserControlService = new ElectronBrowserControlService();
