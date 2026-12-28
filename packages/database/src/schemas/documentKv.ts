import type { DocumentKvScope } from '@lobechat/types';
import { index, pgTable, text, uniqueIndex, uuid, varchar } from 'drizzle-orm/pg-core';

import { createdAt, updatedAt } from './_helpers';
import { documents } from './file';

/**
 * Per-document key-value storage behind `window.storage` in Docs HTML
 * artifacts. `shared` rows use `user_id = ''` and are scoped to the document;
 * `personal` rows carry the owner's user id and are private to that user.
 * Never read into document metadata, search or agent context.
 */
export const documentKv = pgTable(
  'document_kv',
  {
    id: uuid('id').defaultRandom().notNull().primaryKey(),
    documentId: varchar('document_id', { length: 255 })
      .references(() => documents.id, { onDelete: 'cascade' })
      .notNull(),
    scope: text('scope').$type<DocumentKvScope>().notNull(),
    userId: text('user_id').default('').notNull(),
    key: text('key').notNull(),
    value: text('value').notNull(),
    createdAt: createdAt(),
    updatedAt: updatedAt(),
  },
  (table) => [
    uniqueIndex('document_kv_document_id_scope_user_id_key_unique').on(
      table.documentId,
      table.scope,
      table.userId,
      table.key,
    ),
    index('document_kv_document_id_idx').on(table.documentId),
    index('document_kv_user_id_scope_idx').on(table.userId, table.scope),
  ],
);

export type NewDocumentKv = typeof documentKv.$inferInsert;
export type DocumentKvItem = typeof documentKv.$inferSelect;
