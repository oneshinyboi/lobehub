import type { DocumentKvErrorCode, DocumentKvScope } from '@lobechat/types';
import {
  DOCUMENT_KV_MAX_KEY_LENGTH,
  DOCUMENT_KV_MAX_VALUE_BYTES,
  DOCUMENT_KV_PERSONAL_MAX_BYTES,
  DOCUMENT_KV_PERSONAL_MAX_KEYS,
  DOCUMENT_KV_SHARED_MAX_BYTES,
  DOCUMENT_KV_SHARED_MAX_KEYS,
} from '@lobechat/types';
import { and, eq } from 'drizzle-orm';

import { documentKv } from '../schemas/documentKv';
import type { LobeChatDatabase } from '../type';

export class DocumentKvError extends Error {
  readonly code: DocumentKvErrorCode;

  constructor(code: DocumentKvErrorCode, message: string = code) {
    super(message);
    this.name = 'DocumentKvError';
    this.code = code;
  }
}

export const isDocumentKvError = (error: unknown): error is DocumentKvError =>
  error instanceof DocumentKvError;

const assertKey = (key: string) => {
  if (typeof key !== 'string' || key.length === 0 || key.length > DOCUMENT_KV_MAX_KEY_LENGTH) {
    throw new Error(`Document KV key must be 1-${DOCUMENT_KV_MAX_KEY_LENGTH} characters`);
  }
};

/**
 * Per-document storage behind `window.storage` in Docs HTML artifacts.
 *
 * `shared` rows live under `user_id = ''` and are scoped to a document;
 * `personal` rows live under the caller's user id and are counted across every
 * document the user has personal values on. Quotas are enforced inside the
 * write transaction so a rejected write leaves the bucket untouched.
 */
export class DocumentKvModel {
  private readonly db: LobeChatDatabase;
  private readonly userId: string;

  constructor(db: LobeChatDatabase, userId: string) {
    this.db = db;
    this.userId = userId;
  }

  private bucketUserId = (scope: DocumentKvScope) => (scope === 'shared' ? '' : this.userId);

  private rowWhere = (documentId: string, key: string, scope: DocumentKvScope) =>
    and(
      eq(documentKv.documentId, documentId),
      eq(documentKv.scope, scope),
      eq(documentKv.userId, this.bucketUserId(scope)),
      eq(documentKv.key, key),
    );

  async get(
    documentId: string,
    key: string,
    scope: DocumentKvScope = 'personal',
  ): Promise<string | null> {
    const [row] = await this.db
      .select({ value: documentKv.value })
      .from(documentKv)
      .where(this.rowWhere(documentId, key, scope))
      .limit(1);

    return row?.value ?? null;
  }

  async list(
    documentId: string,
    prefix: string = '',
    scope: DocumentKvScope = 'personal',
  ): Promise<string[]> {
    const rows = await this.db
      .select({ key: documentKv.key })
      .from(documentKv)
      .where(
        and(
          eq(documentKv.documentId, documentId),
          eq(documentKv.scope, scope),
          eq(documentKv.userId, this.bucketUserId(scope)),
        ),
      );

    return rows
      .map((row) => row.key)
      .filter((key) => key.startsWith(prefix))
      .sort();
  }

  async set(
    documentId: string,
    key: string,
    value: string,
    scope: DocumentKvScope = 'personal',
  ): Promise<{ key: string; shared: boolean; value: string }> {
    assertKey(key);
    if (typeof value !== 'string') {
      throw new Error('Document KV value must be a string');
    }

    const valueBytes = Buffer.byteLength(value, 'utf8');
    const bucketUserId = this.bucketUserId(scope);

    return this.db.transaction(async (tx) => {
      if (valueBytes > DOCUMENT_KV_MAX_VALUE_BYTES) {
        throw new DocumentKvError('too_large');
      }

      const [existing] = await tx
        .select({ id: documentKv.id })
        .from(documentKv)
        .where(this.rowWhere(documentId, key, scope))
        .limit(1);

      // Shared quotas are per document; personal quotas are per user across
      // every document they have personal rows on.
      const bucketRows = await tx
        .select({ id: documentKv.id, value: documentKv.value })
        .from(documentKv)
        .where(
          scope === 'shared'
            ? and(
                eq(documentKv.documentId, documentId),
                eq(documentKv.scope, 'shared'),
                eq(documentKv.userId, ''),
              )
            : and(eq(documentKv.scope, 'personal'), eq(documentKv.userId, this.userId)),
        );

      let keyCount = 1;
      let totalBytes = valueBytes;
      for (const row of bucketRows) {
        if (existing && row.id === existing.id) continue;
        keyCount += 1;
        totalBytes += Buffer.byteLength(row.value, 'utf8');
      }

      const maxKeys =
        scope === 'shared' ? DOCUMENT_KV_SHARED_MAX_KEYS : DOCUMENT_KV_PERSONAL_MAX_KEYS;
      const maxBytes =
        scope === 'shared' ? DOCUMENT_KV_SHARED_MAX_BYTES : DOCUMENT_KV_PERSONAL_MAX_BYTES;
      if (keyCount > maxKeys || totalBytes > maxBytes) {
        throw new DocumentKvError('quota_exceeded');
      }

      await tx
        .insert(documentKv)
        .values({
          documentId,
          key,
          scope,
          userId: bucketUserId,
          value,
        })
        .onConflictDoUpdate({
          set: { updatedAt: new Date(), value },
          target: [documentKv.documentId, documentKv.scope, documentKv.userId, documentKv.key],
        });

      return { key, shared: scope === 'shared', value };
    });
  }

  async delete(
    documentId: string,
    key: string,
    scope: DocumentKvScope = 'personal',
  ): Promise<boolean> {
    const deleted = await this.db
      .delete(documentKv)
      .where(this.rowWhere(documentId, key, scope))
      .returning({ id: documentKv.id });

    return deleted.length > 0;
  }
}
