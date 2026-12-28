export type DocumentKvScope = 'shared' | 'personal';

export type DocumentKvErrorCode = 'quota_exceeded' | 'too_large' | 'forbidden';

/** One stored value: 64 KiB of UTF-8 text. */
export const DOCUMENT_KV_MAX_VALUE_BYTES = 65_536;
/** Shared bucket limits, per document. */
export const DOCUMENT_KV_SHARED_MAX_KEYS = 2000;
export const DOCUMENT_KV_SHARED_MAX_BYTES = 5 * 1024 * 1024;
/** Personal bucket limits, per user across all of the user's personal rows. */
export const DOCUMENT_KV_PERSONAL_MAX_KEYS = 500;
export const DOCUMENT_KV_PERSONAL_MAX_BYTES = 1024 * 1024;
export const DOCUMENT_KV_MAX_KEY_LENGTH = 256;

/** `window.storage.get(key, shared?)` result. */
export interface DocumentKvGetResult {
  key: string;
  shared: boolean;
  value: string;
}

/** `window.storage.set(key, value, shared?)` result. */
export interface DocumentKvSetResult {
  key: string;
  shared: boolean;
  value: string;
}

/** `window.storage.delete(key, shared?)` result. */
export interface DocumentKvDeleteResult {
  deleted: boolean;
  key: string;
  shared: boolean;
}

/** `window.storage.list(prefix?, shared?)` result. */
export interface DocumentKvListResult {
  keys: string[];
  prefix: string;
  shared: boolean;
}
