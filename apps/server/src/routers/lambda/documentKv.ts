import { HTML_DOCUMENT_FILE_TYPE } from '@lobechat/const';
import { DOCUMENT_KV_MAX_KEY_LENGTH } from '@lobechat/types';
import { TRPCError } from '@trpc/server';
import { and, eq } from 'drizzle-orm';
import { z } from 'zod';

import { wsCompatProcedure } from '@/business/server/trpc-middlewares/workspaceAuth';
import { DocumentKvError, DocumentKvModel, isDocumentKvError } from '@/database/models/documentKv';
import { documents } from '@/database/schemas';
import type { LobeChatDatabase } from '@/database/type';
import { notTrashed } from '@/database/utils/softDelete';
import { router } from '@/libs/trpc/lambda';
import { serverDatabase } from '@/libs/trpc/lambda/middleware';
import { assertContentsNotInRestrictedKnowledgeBase } from '@/server/services/knowledgeBaseAccess';
import { canPerformResourceAction } from '@/server/services/resourcePermission';

const forbidden = () => new TRPCError({ code: 'FORBIDDEN', message: 'forbidden' });

const documentIdSchema = z.string().trim().min(1).max(255);
const keySchema = z.string().min(1).max(DOCUMENT_KV_MAX_KEY_LENGTH);
const sharedSchema = z.boolean().optional();

interface DocumentKvAccessContext {
  serverDB: LobeChatDatabase;
  userId: string;
  workspaceId?: string | null;
}

/**
 * Resolve the document in the caller's current scope and prove the requested
 * access before touching its KV rows. Missing, out-of-scope, non-HTML and
 * unviewable documents all answer `forbidden`.
 */
const assertDocumentAccess = async (
  ctx: DocumentKvAccessContext,
  documentId: string,
  action: 'edit' | 'view',
): Promise<void> => {
  const [document] = await ctx.serverDB
    .select({
      fileType: documents.fileType,
      id: documents.id,
      userId: documents.userId,
      visibility: documents.visibility,
      workspaceId: documents.workspaceId,
    })
    .from(documents)
    .where(and(eq(documents.id, documentId), notTrashed(documents.isDeleted)))
    .limit(1);

  if (!document) throw forbidden();

  const workspaceId = ctx.workspaceId ?? undefined;
  if (!workspaceId) {
    if (document.workspaceId !== null || document.userId !== ctx.userId) throw forbidden();
  } else {
    if (document.workspaceId !== workspaceId) throw forbidden();

    try {
      await assertContentsNotInRestrictedKnowledgeBase(
        { serverDB: ctx.serverDB, userId: ctx.userId, workspaceId },
        [documentId],
      );
    } catch (error) {
      if (error instanceof TRPCError && error.code === 'FORBIDDEN') throw forbidden();
      throw error;
    }

    const allowed = await canPerformResourceAction({
      action,
      db: ctx.serverDB,
      meta: {
        userId: document.userId,
        visibility: document.visibility,
        workspaceId: document.workspaceId,
      },
      resourceId: documentId,
      resourceType: 'document',
      userId: ctx.userId,
      workspaceId,
    });
    if (!allowed) throw forbidden();
  }

  if (document.fileType !== HTML_DOCUMENT_FILE_TYPE) throw forbidden();
};

const mapDocumentKvError = (error: unknown): never => {
  if (error instanceof TRPCError) throw error;
  if (error instanceof DocumentKvError || isDocumentKvError(error)) {
    switch (error.code) {
      case 'forbidden': {
        throw forbidden();
      }
      case 'quota_exceeded': {
        throw new TRPCError({ code: 'PRECONDITION_FAILED', message: 'quota_exceeded' });
      }
      case 'too_large': {
        throw new TRPCError({ code: 'PAYLOAD_TOO_LARGE', message: 'too_large' });
      }
    }
  }
  throw error;
};

const withDocumentKvErrors = async <T>(run: () => Promise<T>): Promise<T> => {
  try {
    return await run();
  } catch (error) {
    return mapDocumentKvError(error);
  }
};

const documentKvProcedure = wsCompatProcedure.use(serverDatabase);

export const documentKvRouter = router({
  delete: documentKvProcedure
    .input(z.object({ documentId: documentIdSchema, key: keySchema, shared: sharedSchema }))
    .mutation(async ({ ctx, input }) => {
      const shared = input.shared ?? false;
      await assertDocumentAccess(ctx, input.documentId, shared ? 'edit' : 'view');
      const model = new DocumentKvModel(ctx.serverDB, ctx.userId);
      const deleted = await withDocumentKvErrors(() =>
        model.delete(input.documentId, input.key, shared ? 'shared' : 'personal'),
      );
      return { deleted, key: input.key, shared };
    }),

  get: documentKvProcedure
    .input(z.object({ documentId: documentIdSchema, key: keySchema, shared: sharedSchema }))
    .query(async ({ ctx, input }) => {
      const shared = input.shared ?? false;
      await assertDocumentAccess(ctx, input.documentId, 'view');
      const model = new DocumentKvModel(ctx.serverDB, ctx.userId);
      const value = await withDocumentKvErrors(() =>
        model.get(input.documentId, input.key, shared ? 'shared' : 'personal'),
      );
      return value === null ? null : { key: input.key, shared, value };
    }),

  list: documentKvProcedure
    .input(
      z.object({
        documentId: documentIdSchema,
        prefix: z.string().optional(),
        shared: sharedSchema,
      }),
    )
    .query(async ({ ctx, input }) => {
      const shared = input.shared ?? false;
      const prefix = input.prefix ?? '';
      await assertDocumentAccess(ctx, input.documentId, 'view');
      const model = new DocumentKvModel(ctx.serverDB, ctx.userId);
      const keys = await withDocumentKvErrors(() =>
        model.list(input.documentId, prefix, shared ? 'shared' : 'personal'),
      );
      return { keys, prefix, shared };
    }),

  set: documentKvProcedure
    .input(
      z.object({
        documentId: documentIdSchema,
        key: keySchema,
        shared: sharedSchema,
        value: z.string(),
      }),
    )
    .mutation(async ({ ctx, input }) => {
      const shared = input.shared ?? false;
      await assertDocumentAccess(ctx, input.documentId, shared ? 'edit' : 'view');
      const model = new DocumentKvModel(ctx.serverDB, ctx.userId);
      return withDocumentKvErrors(() =>
        model.set(input.documentId, input.key, input.value, shared ? 'shared' : 'personal'),
      );
    }),
});
