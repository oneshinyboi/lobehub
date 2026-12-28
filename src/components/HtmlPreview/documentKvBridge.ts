import type {
  DocumentKvDeleteResult,
  DocumentKvErrorCode,
  DocumentKvGetResult,
  DocumentKvListResult,
  DocumentKvSetResult,
} from '@lobechat/types';

export const DOCUMENT_KV_REQUEST_TYPE = 'lobe-document-kv:request';
export const DOCUMENT_KV_RESPONSE_TYPE = 'lobe-document-kv:response';

export type DocumentKvBridgeErrorCode = DocumentKvErrorCode | 'error';

export type DocumentKvRequest =
  | { id: number | string; key: string; method: 'delete' | 'get'; shared: boolean }
  | { id: number | string; key: string; method: 'set'; shared: boolean; value: string }
  | { id: number | string; method: 'list'; prefix: string; shared: boolean };

export interface DocumentKvResponseError {
  code: DocumentKvBridgeErrorCode;
  message: string;
}

export type DocumentKvResponseMessage =
  | {
      id: number | string;
      ok: true;
      result: unknown;
      type: typeof DOCUMENT_KV_RESPONSE_TYPE;
    }
  | {
      error: DocumentKvResponseError;
      id: number | string;
      ok: false;
      type: typeof DOCUMENT_KV_RESPONSE_TYPE;
    };

export interface DocumentKvBridgeClient {
  delete: (params: {
    documentId: string;
    key: string;
    shared: boolean;
  }) => Promise<DocumentKvDeleteResult>;
  get: (params: {
    documentId: string;
    key: string;
    shared: boolean;
  }) => Promise<DocumentKvGetResult | null>;
  list: (params: {
    documentId: string;
    prefix: string;
    shared: boolean;
  }) => Promise<DocumentKvListResult>;
  set: (params: {
    documentId: string;
    key: string;
    shared: boolean;
    value: string;
  }) => Promise<DocumentKvSetResult>;
}

export interface DocumentKvBridgeEventLike {
  data?: unknown;
  source?: unknown;
}

export interface DocumentKvMessageHandlerOptions {
  client: DocumentKvBridgeClient;
  documentId?: string;
  getFrameWindow: () => Window | null;
  targetOrigin?: string;
}

/**
 * Runs inside the sandboxed frame, ahead of the page's own scripts. Defines
 * `window.storage` and forwards each call to the parent as a correlated
 * request; the parent answers with a response matched by request id.
 *
 * No document id is ever sent: the parent resolves it from its props.
 */
export const DOCUMENT_KV_FRAME_SCRIPT = `(function () {
  var REQUEST_TYPE = ${JSON.stringify(DOCUMENT_KV_REQUEST_TYPE)};
  var RESPONSE_TYPE = ${JSON.stringify(DOCUMENT_KV_RESPONSE_TYPE)};
  var ERROR_CODES = { error: true, forbidden: true, quota_exceeded: true, too_large: true };
  var pending = {};
  var nextRequestId = 1;

  function makeError(code) {
    var error = new Error(code);
    error.code = code;
    return error;
  }

  function send(method, payload) {
    return new Promise(function (resolve, reject) {
      var id = nextRequestId;
      nextRequestId += 1;
      pending[id] = { reject: reject, resolve: resolve };
      var message = { id: id, method: method, type: REQUEST_TYPE };
      for (var name in payload) {
        if (Object.prototype.hasOwnProperty.call(payload, name)) message[name] = payload[name];
      }
      try {
        window.parent.postMessage(message, '*');
      } catch (_) {
        delete pending[id];
        reject(makeError('error'));
      }
    });
  }

  window.addEventListener('message', function (event) {
    var data = event && event.data;
    if (!data || typeof data !== 'object' || data.type !== RESPONSE_TYPE) return;
    var entry = pending[data.id];
    if (!entry) return;
    delete pending[data.id];
    if (data.ok) {
      entry.resolve(data.result);
      return;
    }
    var code = data.error && data.error.code;
    if (typeof code !== 'string' || !Object.prototype.hasOwnProperty.call(ERROR_CODES, code)) {
      code = 'error';
    }
    entry.reject(makeError(code));
  });

  function invalid() {
    return Promise.reject(makeError('error'));
  }

  var storage = {
    delete: function (key, shared) {
      if (typeof key !== 'string') return invalid();
      return send('delete', { key: key, shared: !!shared });
    },
    get: function (key, shared) {
      if (typeof key !== 'string') return invalid();
      return send('get', { key: key, shared: !!shared });
    },
    list: function (prefix, shared) {
      if (prefix === undefined || prefix === null) prefix = '';
      if (typeof prefix !== 'string') return invalid();
      return send('list', { prefix: prefix, shared: !!shared });
    },
    set: function (key, value, shared) {
      if (typeof key !== 'string' || typeof value !== 'string') return invalid();
      return send('set', { key: key, shared: !!shared, value: value });
    },
  };

  try {
    Object.defineProperty(window, 'storage', {
      configurable: true,
      enumerable: true,
      value: storage,
      writable: true,
    });
  } catch (_) {
    window.storage = storage;
  }
})();
`;

const BRIDGE_SCRIPT_TAG = `<script>${DOCUMENT_KV_FRAME_SCRIPT}</script>`;

/**
 * Insert the bridge script into the HTML passed to `HtmlPreviewIframe`, using
 * the same head/body insertion rules as the preview wrapper so both full
 * documents and fragments work. Without a document id nothing changes.
 */
export const injectDocumentKvBridge = (content: string, documentId?: string): string => {
  if (!documentId) return content;

  const bridge = BRIDGE_SCRIPT_TAG;
  const lower = content.toLowerCase();

  if (!lower.includes('<html')) {
    return `<!DOCTYPE html><html><head><meta charset="utf-8">${bridge}</head><body>${content}</body></html>`;
  }

  const headOpenMatch = /<head\b[^>]*>/i.exec(content);
  if (headOpenMatch) {
    const insertAt = headOpenMatch.index + headOpenMatch[0].length;
    return `${content.slice(0, insertAt)}${bridge}${content.slice(insertAt)}`;
  }

  const headCloseIdx = lower.indexOf('</head>');
  if (headCloseIdx !== -1) {
    return `${content.slice(0, headCloseIdx)}${bridge}${content.slice(headCloseIdx)}`;
  }

  const htmlOpenMatch = /<html\b[^>]*>/i.exec(content);
  if (htmlOpenMatch) {
    const insertAt = htmlOpenMatch.index + htmlOpenMatch[0].length;
    return `${content.slice(0, insertAt)}<head>${bridge}</head>${content.slice(insertAt)}`;
  }

  return `<!DOCTYPE html><html><head>${bridge}</head><body>${content}</body></html>`;
};

export const parseDocumentKvRequest = (data: unknown): DocumentKvRequest | null => {
  if (!data || typeof data !== 'object') return null;

  const message = data as Record<string, unknown>;
  if (message.type !== DOCUMENT_KV_REQUEST_TYPE) return null;

  const { id, method } = message;
  if (typeof id !== 'number' && typeof id !== 'string') return null;
  if (typeof id === 'number' && !Number.isFinite(id)) return null;
  if (typeof id === 'string' && id.length === 0) return null;

  const shared = message.shared ?? false;
  if (typeof shared !== 'boolean') return null;

  if (method === 'get' || method === 'delete') {
    if (typeof message.key !== 'string') return null;
    return { id, key: message.key, method, shared };
  }

  if (method === 'set') {
    if (typeof message.key !== 'string' || typeof message.value !== 'string') return null;
    return { id, key: message.key, method, shared, value: message.value };
  }

  if (method === 'list') {
    const prefix = message.prefix ?? '';
    if (typeof prefix !== 'string') return null;
    return { id, method, prefix, shared };
  }

  return null;
};

const readErrorCode = (error: unknown): string | undefined => {
  if (!error || typeof error !== 'object') return undefined;

  const record = error as Record<string, unknown>;
  const directCode = record.code;
  if (typeof directCode === 'string') return directCode;

  const data = record.data;
  if (data && typeof data === 'object') {
    const code = (data as Record<string, unknown>).code;
    if (typeof code === 'string') return code;
  }

  const shape = record.shape;
  if (shape && typeof shape === 'object') {
    const shapeData = (shape as Record<string, unknown>).data;
    if (shapeData && typeof shapeData === 'object') {
      const code = (shapeData as Record<string, unknown>).code;
      if (typeof code === 'string') return code;
    }
  }

  const cause = record.cause;
  if (cause && typeof cause === 'object') {
    const causeCode = (cause as Record<string, unknown>).code;
    if (typeof causeCode === 'string') return causeCode;
  }

  return undefined;
};

const readErrorMessage = (error: unknown): string => {
  if (typeof error === 'string') return error;
  if (!error || typeof error !== 'object') return '';

  const record = error as Record<string, unknown>;
  if (typeof record.message === 'string') return record.message;

  const cause = record.cause;
  if (typeof cause === 'string') return cause;
  if (cause && typeof cause === 'object') {
    const causeMessage = (cause as Record<string, unknown>).message;
    if (typeof causeMessage === 'string') return causeMessage;
    const causeCode = (cause as Record<string, unknown>).code;
    if (typeof causeCode === 'string') return causeCode;
  }

  return '';
};

export const mapDocumentKvError = (error: unknown): DocumentKvResponseError => {
  const code = readErrorCode(error);
  const message = readErrorMessage(error);

  if (message.includes('quota_exceeded')) {
    return { code: 'quota_exceeded', message: 'quota_exceeded' };
  }
  if (code === 'PAYLOAD_TOO_LARGE' || message.includes('too_large')) {
    return { code: 'too_large', message: 'too_large' };
  }
  if (code === 'FORBIDDEN' || message.includes('forbidden')) {
    return { code: 'forbidden', message: 'forbidden' };
  }
  return { code: 'error', message: 'error' };
};

const dispatchRequest = async (
  client: DocumentKvBridgeClient,
  documentId: string,
  request: DocumentKvRequest,
): Promise<unknown> => {
  switch (request.method) {
    case 'delete': {
      return client.delete({ documentId, key: request.key, shared: request.shared });
    }
    case 'get': {
      return client.get({ documentId, key: request.key, shared: request.shared });
    }
    case 'list': {
      return client.list({ documentId, prefix: request.prefix, shared: request.shared });
    }
    case 'set': {
      return client.set({
        documentId,
        key: request.key,
        shared: request.shared,
        value: request.value,
      });
    }
  }
};

/**
 * Parent-side message handler for the frame bridge. Only messages whose
 * `event.source` is the live iframe window are handled, the document id comes
 * exclusively from the component props, and each response echoes the request
 * id so the frame can correlate concurrent calls.
 */
export const createDocumentKvMessageHandler = (options: DocumentKvMessageHandlerOptions) => {
  const { client, documentId, getFrameWindow } = options;
  const targetOrigin = options.targetOrigin ?? '*';

  return async (event: DocumentKvBridgeEventLike): Promise<void> => {
    const frameWindow = getFrameWindow();
    if (!frameWindow || event.source !== frameWindow) return;
    if (!documentId) return;

    const request = parseDocumentKvRequest(event.data);
    if (!request) return;

    let response: DocumentKvResponseMessage;
    try {
      const result = await dispatchRequest(client, documentId, request);
      response = { id: request.id, ok: true, result, type: DOCUMENT_KV_RESPONSE_TYPE };
    } catch (error) {
      response = {
        error: mapDocumentKvError(error),
        id: request.id,
        ok: false,
        type: DOCUMENT_KV_RESPONSE_TYPE,
      };
    }

    try {
      frameWindow.postMessage(response, targetOrigin);
    } catch {
      // The frame may have been removed while the request was in flight.
    }
  };
};
