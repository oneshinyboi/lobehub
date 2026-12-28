import { describe, expect, it, vi } from 'vitest';

import type { DocumentKvBridgeClient } from './documentKvBridge';
import {
  createDocumentKvMessageHandler,
  DOCUMENT_KV_FRAME_SCRIPT,
  DOCUMENT_KV_REQUEST_TYPE,
  DOCUMENT_KV_RESPONSE_TYPE,
  injectDocumentKvBridge,
  mapDocumentKvError,
  parseDocumentKvRequest,
} from './documentKvBridge';

interface FrameStorage {
  delete: (key: unknown, shared?: unknown) => Promise<unknown>;
  get: (key: unknown, shared?: unknown) => Promise<unknown>;
  list: (prefix?: unknown, shared?: unknown) => Promise<unknown>;
  set: (key: unknown, value: unknown, shared?: unknown) => Promise<unknown>;
}

interface FrameHarness {
  listeners: Array<(event: { data: unknown }) => void>;
  posted: Array<Record<string, unknown>>;
  storage: FrameStorage;
}

const createFrame = (): FrameHarness => {
  const listeners: Array<(event: { data: unknown }) => void> = [];
  const posted: Array<Record<string, unknown>> = [];
  const frameWindow: {
    addEventListener: (type: string, listener: (event: { data: unknown }) => void) => void;
    parent: { postMessage: (message: Record<string, unknown>) => void };
    storage?: FrameStorage;
  } = {
    addEventListener: (type, listener) => {
      if (type === 'message') listeners.push(listener);
    },
    parent: {
      postMessage: (message) => {
        posted.push(message);
      },
    },
  };

  new Function('window', DOCUMENT_KV_FRAME_SCRIPT)(frameWindow);

  if (!frameWindow.storage) throw new Error('window.storage was not defined');

  return { listeners, posted, storage: frameWindow.storage };
};

const respond = (harness: FrameHarness, data: Record<string, unknown>): void => {
  for (const listener of harness.listeners) listener({ data });
};

describe('DOCUMENT_KV_FRAME_SCRIPT', () => {
  it('defines window.storage with the four API methods', () => {
    const { storage } = createFrame();

    expect(typeof storage.get).toBe('function');
    expect(typeof storage.set).toBe('function');
    expect(typeof storage.delete).toBe('function');
    expect(typeof storage.list).toBe('function');
  });

  it('forwards get/set/delete/list as request messages and resolves correlated results', async () => {
    const harness = createFrame();
    const { posted, storage } = harness;

    const setPromise = storage.set('k', 'v');
    expect(posted[0]).toEqual({
      id: 1,
      key: 'k',
      method: 'set',
      shared: false,
      type: DOCUMENT_KV_REQUEST_TYPE,
      value: 'v',
    });
    respond(harness, {
      id: 1,
      ok: true,
      result: { key: 'k', shared: false, value: 'v' },
      type: DOCUMENT_KV_RESPONSE_TYPE,
    });
    await expect(setPromise).resolves.toEqual({ key: 'k', shared: false, value: 'v' });

    const getPromise = storage.get('k', true);
    expect(posted[1]).toEqual({
      id: 2,
      key: 'k',
      method: 'get',
      shared: true,
      type: DOCUMENT_KV_REQUEST_TYPE,
    });
    respond(harness, {
      id: 2,
      ok: true,
      result: { key: 'k', shared: true, value: 'v' },
      type: DOCUMENT_KV_RESPONSE_TYPE,
    });
    await expect(getPromise).resolves.toEqual({ key: 'k', shared: true, value: 'v' });

    const deletePromise = storage.delete('k');
    expect(posted[2]).toEqual({
      id: 3,
      key: 'k',
      method: 'delete',
      shared: false,
      type: DOCUMENT_KV_REQUEST_TYPE,
    });
    respond(harness, {
      id: 3,
      ok: true,
      result: { deleted: true, key: 'k', shared: false },
      type: DOCUMENT_KV_RESPONSE_TYPE,
    });
    await expect(deletePromise).resolves.toEqual({ deleted: true, key: 'k', shared: false });

    const listPromise = storage.list('pre', true);
    expect(posted[3]).toEqual({
      id: 4,
      method: 'list',
      prefix: 'pre',
      shared: true,
      type: DOCUMENT_KV_REQUEST_TYPE,
    });
    respond(harness, {
      id: 4,
      ok: true,
      result: { keys: ['pre-a', 'pre-b'], prefix: 'pre', shared: true },
      type: DOCUMENT_KV_RESPONSE_TYPE,
    });
    await expect(listPromise).resolves.toEqual({
      keys: ['pre-a', 'pre-b'],
      prefix: 'pre',
      shared: true,
    });

    const defaultListPromise = storage.list();
    expect(posted[4]).toEqual({
      id: 5,
      method: 'list',
      prefix: '',
      shared: false,
      type: DOCUMENT_KV_REQUEST_TYPE,
    });
    respond(harness, {
      id: 5,
      ok: true,
      result: { keys: [], prefix: '', shared: false },
      type: DOCUMENT_KV_RESPONSE_TYPE,
    });
    await expect(defaultListPromise).resolves.toEqual({ keys: [], prefix: '', shared: false });
  });

  it('resolves concurrent calls by request id regardless of response order', async () => {
    const harness = createFrame();
    const { posted, storage } = harness;

    const first = storage.get('first');
    const second = storage.get('second');
    expect(posted.map((message) => message.id)).toEqual([1, 2]);

    respond(harness, {
      id: 2,
      ok: true,
      result: { key: 'second', shared: false, value: 'B' },
      type: DOCUMENT_KV_RESPONSE_TYPE,
    });
    respond(harness, {
      id: 1,
      ok: true,
      result: { key: 'first', shared: false, value: 'A' },
      type: DOCUMENT_KV_RESPONSE_TYPE,
    });

    await expect(first).resolves.toEqual({ key: 'first', shared: false, value: 'A' });
    await expect(second).resolves.toEqual({ key: 'second', shared: false, value: 'B' });
  });

  it('rejects with an Error whose code and message are the mapped failure code', async () => {
    for (const code of ['quota_exceeded', 'too_large', 'forbidden', 'error']) {
      const harness = createFrame();
      const promise = harness.storage.get('k');
      const request = harness.posted[0];

      respond(harness, {
        error: { code, message: code },
        id: request.id,
        ok: false,
        type: DOCUMENT_KV_RESPONSE_TYPE,
      });

      const error = await promise.then(
        () => undefined,
        (err: Error & { code?: string }) => err,
      );
      expect(error).toBeInstanceOf(Error);
      expect(error?.code).toBe(code);
      expect(error?.message).toBe(code);
    }
  });

  it('falls back to error for unknown response codes', async () => {
    const harness = createFrame();
    const promise = harness.storage.get('k');
    respond(harness, {
      error: { code: 'something_else', message: 'something_else' },
      id: harness.posted[0].id,
      ok: false,
      type: DOCUMENT_KV_RESPONSE_TYPE,
    });

    const error = await promise.then(
      () => undefined,
      (err: Error & { code?: string }) => err,
    );
    expect(error?.code).toBe('error');
    expect(error?.message).toBe('error');
  });

  it('rejects non-string values before sending any message', async () => {
    const harness = createFrame();
    const { posted, storage } = harness;

    for (const value of [42, null, undefined, { a: 1 }]) {
      const error = await storage.set('k', value).then(
        () => undefined,
        (err: Error & { code?: string }) => err,
      );
      expect(error?.code).toBe('error');
    }

    expect(posted).toHaveLength(0);
  });
});

describe('injectDocumentKvBridge', () => {
  it('leaves the content untouched without a documentId', () => {
    const content = '<!doctype html><html><head><script>page()</script></head></html>';

    expect(injectDocumentKvBridge(content, undefined)).toBe(content);
    expect(injectDocumentKvBridge(content, '')).toBe(content);
  });

  it('injects the script after the opening head tag, before page scripts', () => {
    const content =
      '<!doctype html><html><head><meta charset="utf-8"><script>page()</script></head><body></body></html>';

    const result = injectDocumentKvBridge(content, 'doc-1');

    const headAt = result.indexOf('<head>') + '<head>'.length;
    const bridgeAt = result.indexOf(DOCUMENT_KV_FRAME_SCRIPT.trim());
    const pageScriptAt = result.indexOf('<script>page()</script>');
    expect(bridgeAt).toBeGreaterThanOrEqual(headAt);
    expect(bridgeAt).toBeLessThan(pageScriptAt);
    expect(result).not.toContain('doc-1');
  });

  it('wraps fragments and still runs the bridge before the page scripts', () => {
    const content = '<div id="app"></div><script>page()</script>';

    const result = injectDocumentKvBridge(content, 'doc-1');

    expect(result.startsWith('<!DOCTYPE html><html><head><meta charset="utf-8"><script>')).toBe(
      true,
    );
    expect(result).toContain(`</head><body>${content}</body></html>`);
    expect(result.indexOf(DOCUMENT_KV_FRAME_SCRIPT.trim())).toBeLessThan(
      result.indexOf('<script>page()</script>'),
    );
  });

  it('creates a head for a document that has html but no head', () => {
    const content = '<html><body><script>page()</script></body></html>';

    const result = injectDocumentKvBridge(content, 'doc-1');

    expect(result.startsWith('<html><head><script>')).toBe(true);
    expect(result.indexOf(DOCUMENT_KV_FRAME_SCRIPT.trim())).toBeLessThan(
      result.indexOf('<script>page()</script>'),
    );
  });

  it('inserts before a closing head tag when there is no opening head', () => {
    const content = '<html></head><body><script>page()</script></body></html>';

    const result = injectDocumentKvBridge(content, 'doc-1');

    expect(result).toContain(`</head>`);
    expect(result.indexOf(DOCUMENT_KV_FRAME_SCRIPT.trim())).toBeLessThan(
      result.indexOf('<script>page()</script>'),
    );
  });
});

const createMockClient = () => ({
  delete: vi.fn(),
  get: vi.fn(),
  list: vi.fn(),
  set: vi.fn(),
});

describe('parent message handler', () => {
  it('ignores messages whose source is not the iframe window', async () => {
    const client = createMockClient();
    const frameWindow = { postMessage: vi.fn() };
    const handler = createDocumentKvMessageHandler({
      client: client as unknown as DocumentKvBridgeClient,
      documentId: 'doc-1',
      getFrameWindow: () => frameWindow as unknown as Window,
    });

    await handler({
      data: {
        id: 1,
        key: 'k',
        method: 'get',
        shared: false,
        type: DOCUMENT_KV_REQUEST_TYPE,
      },
      source: { postMessage: vi.fn() },
    });

    expect(client.get).not.toHaveBeenCalled();
    expect(frameWindow.postMessage).not.toHaveBeenCalled();
  });

  it('ignores malformed requests and requests when no documentId prop exists', async () => {
    const client = createMockClient();
    const frameWindow = { postMessage: vi.fn() };
    const handler = createDocumentKvMessageHandler({
      client: client as unknown as DocumentKvBridgeClient,
      documentId: 'doc-1',
      getFrameWindow: () => frameWindow as unknown as Window,
    });

    for (const data of [
      null,
      'not-an-object',
      { type: DOCUMENT_KV_REQUEST_TYPE, id: 1, method: 'unknown' },
      { type: DOCUMENT_KV_REQUEST_TYPE, id: 1, method: 'get', key: 42 },
      { type: DOCUMENT_KV_REQUEST_TYPE, id: 1, method: 'set', key: 'k', value: 42 },
      { type: DOCUMENT_KV_REQUEST_TYPE, id: 1, method: 'get', key: 'k', shared: 'yes' },
    ]) {
      await handler({ data, source: frameWindow });
    }

    expect(client.get).not.toHaveBeenCalled();
    expect(client.set).not.toHaveBeenCalled();
    expect(frameWindow.postMessage).not.toHaveBeenCalled();

    const noDocumentHandler = createDocumentKvMessageHandler({
      client: client as unknown as DocumentKvBridgeClient,
      documentId: undefined,
      getFrameWindow: () => frameWindow as unknown as Window,
    });
    await noDocumentHandler({
      data: {
        id: 1,
        key: 'k',
        method: 'get',
        shared: false,
        type: DOCUMENT_KV_REQUEST_TYPE,
      },
      source: frameWindow,
    });
    expect(client.get).not.toHaveBeenCalled();
  });

  it('always uses the documentId from props, never one carried by the message', async () => {
    const client = createMockClient();
    client.get.mockResolvedValue({ key: 'k', shared: false, value: 'v' });
    const frameWindow = { postMessage: vi.fn() };
    const handler = createDocumentKvMessageHandler({
      client: client as unknown as DocumentKvBridgeClient,
      documentId: 'props-doc',
      getFrameWindow: () => frameWindow as unknown as Window,
    });

    await handler({
      data: {
        documentId: 'evil-doc',
        id: 7,
        key: 'k',
        method: 'get',
        shared: false,
        type: DOCUMENT_KV_REQUEST_TYPE,
      },
      source: frameWindow,
    });

    expect(client.get).toHaveBeenCalledWith({
      documentId: 'props-doc',
      key: 'k',
      shared: false,
    });
    expect(frameWindow.postMessage).toHaveBeenCalledWith(
      {
        id: 7,
        ok: true,
        result: { key: 'k', shared: false, value: 'v' },
        type: DOCUMENT_KV_RESPONSE_TYPE,
      },
      '*',
    );
  });

  it('dispatches all four methods with the shared flag', async () => {
    const client = createMockClient();
    client.get.mockResolvedValue(null);
    client.set.mockResolvedValue({ key: 'k', shared: true, value: 'v' });
    client.delete.mockResolvedValue({ deleted: false, key: 'k', shared: true });
    client.list.mockResolvedValue({ keys: ['a'], prefix: 'a', shared: true });
    const frameWindow = { postMessage: vi.fn() };
    const handler = createDocumentKvMessageHandler({
      client: client as unknown as DocumentKvBridgeClient,
      documentId: 'doc-1',
      getFrameWindow: () => frameWindow as unknown as Window,
    });

    await handler({
      data: { id: 1, key: 'k', method: 'get', shared: true, type: DOCUMENT_KV_REQUEST_TYPE },
      source: frameWindow,
    });
    await handler({
      data: {
        id: 2,
        key: 'k',
        method: 'set',
        shared: true,
        type: DOCUMENT_KV_REQUEST_TYPE,
        value: 'v',
      },
      source: frameWindow,
    });
    await handler({
      data: { id: 3, key: 'k', method: 'delete', shared: true, type: DOCUMENT_KV_REQUEST_TYPE },
      source: frameWindow,
    });
    await handler({
      data: {
        id: 4,
        method: 'list',
        prefix: 'a',
        shared: true,
        type: DOCUMENT_KV_REQUEST_TYPE,
      },
      source: frameWindow,
    });

    expect(client.get).toHaveBeenCalledWith({ documentId: 'doc-1', key: 'k', shared: true });
    expect(client.set).toHaveBeenCalledWith({
      documentId: 'doc-1',
      key: 'k',
      shared: true,
      value: 'v',
    });
    expect(client.delete).toHaveBeenCalledWith({ documentId: 'doc-1', key: 'k', shared: true });
    expect(client.list).toHaveBeenCalledWith({
      documentId: 'doc-1',
      prefix: 'a',
      shared: true,
    });
    expect(frameWindow.postMessage).toHaveBeenCalledTimes(4);
  });

  it('correlates concurrent responses by request id', async () => {
    const client = createMockClient();
    let resolveFirst!: (value: unknown) => void;
    let resolveSecond!: (value: unknown) => void;
    client.get
      .mockImplementationOnce(
        () =>
          new Promise((resolve) => {
            resolveFirst = resolve;
          }),
      )
      .mockImplementationOnce(
        () =>
          new Promise((resolve) => {
            resolveSecond = resolve;
          }),
      );
    const frameWindow = { postMessage: vi.fn() };
    const handler = createDocumentKvMessageHandler({
      client: client as unknown as DocumentKvBridgeClient,
      documentId: 'doc-1',
      getFrameWindow: () => frameWindow as unknown as Window,
    });

    const first = handler({
      data: { id: 'first', key: 'a', method: 'get', shared: false, type: DOCUMENT_KV_REQUEST_TYPE },
      source: frameWindow,
    });
    const second = handler({
      data: {
        id: 'second',
        key: 'b',
        method: 'get',
        shared: false,
        type: DOCUMENT_KV_REQUEST_TYPE,
      },
      source: frameWindow,
    });

    resolveSecond({ key: 'b', shared: false, value: 'B' });
    resolveFirst({ key: 'a', shared: false, value: 'A' });
    await Promise.all([first, second]);

    const responses = frameWindow.postMessage.mock.calls.map(([message]) => message);
    expect(responses).toEqual(
      expect.arrayContaining([
        expect.objectContaining({ id: 'first', ok: true }),
        expect.objectContaining({ id: 'second', ok: true }),
      ]),
    );
  });

  it('maps tRPC errors to bridge error codes', async () => {
    expect(mapDocumentKvError({ data: { code: 'FORBIDDEN' }, message: 'forbidden' })).toEqual({
      code: 'forbidden',
      message: 'forbidden',
    });
    expect(
      mapDocumentKvError({ data: { code: 'PAYLOAD_TOO_LARGE' }, message: 'too_large' }),
    ).toEqual({
      code: 'too_large',
      message: 'too_large',
    });
    expect(
      mapDocumentKvError({ data: { code: 'PRECONDITION_FAILED' }, message: 'quota_exceeded' }),
    ).toEqual({
      code: 'quota_exceeded',
      message: 'quota_exceeded',
    });
    expect(mapDocumentKvError(new Error('network down'))).toEqual({
      code: 'error',
      message: 'error',
    });
  });

  it('replies with the mapped error code when the client rejects', async () => {
    const client = createMockClient();
    client.set.mockRejectedValue({ data: { code: 'PAYLOAD_TOO_LARGE' }, message: 'too_large' });
    const frameWindow = { postMessage: vi.fn() };
    const handler = createDocumentKvMessageHandler({
      client: client as unknown as DocumentKvBridgeClient,
      documentId: 'doc-1',
      getFrameWindow: () => frameWindow as unknown as Window,
    });

    await handler({
      data: {
        id: 9,
        key: 'k',
        method: 'set',
        shared: false,
        type: DOCUMENT_KV_REQUEST_TYPE,
        value: 'v',
      },
      source: frameWindow,
    });

    expect(frameWindow.postMessage).toHaveBeenCalledWith(
      {
        error: { code: 'too_large', message: 'too_large' },
        id: 9,
        ok: false,
        type: DOCUMENT_KV_RESPONSE_TYPE,
      },
      '*',
    );
  });
});

describe('parseDocumentKvRequest', () => {
  it('normalizes defaults and rejects malformed shapes', () => {
    expect(
      parseDocumentKvRequest({
        id: 1,
        key: 'k',
        method: 'get',
        type: DOCUMENT_KV_REQUEST_TYPE,
      }),
    ).toEqual({ id: 1, key: 'k', method: 'get', shared: false });

    expect(
      parseDocumentKvRequest({
        id: 2,
        method: 'list',
        type: DOCUMENT_KV_REQUEST_TYPE,
      }),
    ).toEqual({ id: 2, method: 'list', prefix: '', shared: false });

    expect(parseDocumentKvRequest({ id: 1, method: 'get', type: 'other' })).toBeNull();
  });
});
