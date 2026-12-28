// @vitest-environment node
import { HTML_DOCUMENT_FILE_TYPE } from '@lobechat/const';
import {
  DOCUMENT_KV_MAX_VALUE_BYTES,
  DOCUMENT_KV_PERSONAL_MAX_BYTES,
  DOCUMENT_KV_PERSONAL_MAX_KEYS,
  DOCUMENT_KV_SHARED_MAX_BYTES,
  DOCUMENT_KV_SHARED_MAX_KEYS,
} from '@lobechat/types';
import { eq } from 'drizzle-orm';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { getTestDB } from '@/database/core/getTestDB';
import { DocumentModel } from '@/database/models/document';
import { DocumentKvModel } from '@/database/models/documentKv';
import {
  documentHistories,
  documentKv,
  documents,
  users,
  workspaceMembers,
  workspaces,
} from '@/database/schemas';
import type { LobeChatDatabase } from '@/database/type';
import { DocumentService } from '@/server/services/document';

import { documentKvRouter } from './documentKv';

const testDB = vi.hoisted(() => ({ current: undefined as unknown }));

vi.mock('@/database/core/db-adaptor', () => ({
  getServerDB: vi.fn(async () => testDB.current),
}));

vi.mock('@/libs/trpc/lambda', async () => {
  const { trpc } = await import('@/libs/trpc/lambda/init');
  return { router: trpc.router };
});

vi.mock('@/libs/trpc/lambda/middleware', async () => {
  const { trpc } = await import('@/libs/trpc/lambda/init');
  const { getServerDB } = await import('@/database/core/db-adaptor');
  return {
    serverDatabase: trpc.middleware(async (opts) => {
      const serverDB = await getServerDB();
      return opts.next({ ctx: { serverDB } });
    }),
  };
});

vi.mock('@/business/server/trpc-middlewares/workspaceAuth', async () => {
  const { trpc } = await import('@/libs/trpc/lambda/init');
  return { wsCompatProcedure: trpc.procedure };
});

const serverDB: LobeChatDatabase = await getTestDB();
testDB.current = serverDB;

const ownerId = 'kv-test-owner';
const editorId = 'kv-test-editor';
const viewerId = 'kv-test-viewer';
const outsiderId = 'kv-test-outsider';
const workspaceId = 'kv-test-workspace';
const otherWorkspaceId = 'kv-test-other-workspace';

const clear = async () => {
  await serverDB.delete(documentKv);
  await serverDB.delete(documentHistories);
  await serverDB.delete(documents);
  await serverDB.delete(workspaceMembers);
  await serverDB.delete(workspaces);
  await serverDB.delete(users);
};

beforeEach(async () => {
  await clear();
  await serverDB
    .insert(users)
    .values([{ id: ownerId }, { id: editorId }, { id: viewerId }, { id: outsiderId }]);
  await serverDB.insert(workspaces).values([
    {
      id: workspaceId,
      name: 'KV Workspace',
      primaryOwnerId: ownerId,
      slug: 'kv-workspace',
    },
    {
      id: otherWorkspaceId,
      name: 'Other Workspace',
      primaryOwnerId: outsiderId,
      slug: 'kv-other-workspace',
    },
  ]);
  await serverDB.insert(workspaceMembers).values([
    { role: 'owner', userId: ownerId, workspaceId },
    { role: 'member', userId: editorId, workspaceId },
    { role: 'viewer', userId: viewerId, workspaceId },
    { role: 'owner', userId: outsiderId, workspaceId: otherWorkspaceId },
  ]);
});

afterEach(async () => {
  await clear();
});

const createDocument = async (
  params: {
    content?: string;
    fileType?: string;
    title?: string;
    userId?: string;
    visibility?: 'private' | 'public';
    workspaceId?: string;
  } = {},
) => {
  const content = params.content ?? '<!doctype html><html><body><h1>App</h1></body></html>';
  const model = new DocumentModel(serverDB, params.userId ?? ownerId, params.workspaceId);

  return model.create({
    content,
    fileType: params.fileType ?? HTML_DOCUMENT_FILE_TYPE,
    ...(params.visibility ? { visibility: params.visibility } : {}),
    source: 'api',
    sourceType: 'api',
    title: params.title ?? 'HTML App',
    totalCharCount: content.length,
    totalLineCount: content.split('\n').length,
  });
};

const caller = (options: { userId?: string; workspaceId?: string } = {}) =>
  documentKvRouter.createCaller({
    userId: options.userId ?? ownerId,
    workspaceId: options.workspaceId,
  } as Parameters<typeof documentKvRouter.createCaller>[0]);

const createValidEditorData = (text: string) => ({
  root: {
    children: [
      {
        children: [
          {
            detail: 0,
            format: 0,
            mode: 'normal',
            style: '',
            text,
            type: 'text',
            version: 1,
          },
        ],
        direction: 'ltr',
        format: '',
        indent: 0,
        type: 'paragraph',
        version: 1,
      },
    ],
    direction: 'ltr',
    format: '',
    indent: 0,
    type: 'root',
    version: 1,
  },
});

describe('documentKv router: buckets', () => {
  it('sets, gets, lists and deletes keys independently per bucket', async () => {
    const doc = await createDocument({});
    const api = caller();

    await expect(api.set({ documentId: doc.id, key: 'theme', value: 'dark' })).resolves.toEqual({
      key: 'theme',
      shared: false,
      value: 'dark',
    });
    await expect(
      api.set({ documentId: doc.id, key: 'theme', shared: true, value: 'light' }),
    ).resolves.toEqual({ key: 'theme', shared: true, value: 'light' });

    await expect(api.get({ documentId: doc.id, key: 'theme', shared: false })).resolves.toEqual({
      key: 'theme',
      shared: false,
      value: 'dark',
    });
    await expect(api.get({ documentId: doc.id, key: 'theme', shared: true })).resolves.toEqual({
      key: 'theme',
      shared: true,
      value: 'light',
    });

    await api.set({ documentId: doc.id, key: 'b', value: '2', shared: true });
    await api.set({ documentId: doc.id, key: 'a', value: '1', shared: true });
    await api.set({ documentId: doc.id, key: 'pre-2', value: '22', shared: true });
    await api.set({ documentId: doc.id, key: 'pre-1', value: '11', shared: true });
    await api.set({ documentId: doc.id, key: 'personal-b', value: '2' });
    await api.set({ documentId: doc.id, key: 'personal-a', value: '1' });

    await expect(api.list({ documentId: doc.id, shared: true })).resolves.toEqual({
      keys: ['a', 'b', 'pre-1', 'pre-2', 'theme'],
      prefix: '',
      shared: true,
    });
    await expect(api.list({ documentId: doc.id, prefix: 'pre-', shared: true })).resolves.toEqual({
      keys: ['pre-1', 'pre-2'],
      prefix: 'pre-',
      shared: true,
    });
    await expect(api.list({ documentId: doc.id })).resolves.toEqual({
      keys: ['personal-a', 'personal-b', 'theme'],
      prefix: '',
      shared: false,
    });

    await expect(api.delete({ documentId: doc.id, key: 'theme', shared: true })).resolves.toEqual({
      deleted: true,
      key: 'theme',
      shared: true,
    });
    await expect(api.delete({ documentId: doc.id, key: 'theme', shared: true })).resolves.toEqual({
      deleted: false,
      key: 'theme',
      shared: true,
    });
    await expect(api.get({ documentId: doc.id, key: 'theme', shared: true })).resolves.toBeNull();
    // The personal value of the same key stayed put.
    await expect(api.get({ documentId: doc.id, key: 'theme', shared: false })).resolves.toEqual({
      key: 'theme',
      shared: false,
      value: 'dark',
    });
  });

  it('isolates personal buckets per user and keeps shared visible to viewers', async () => {
    const doc = await createDocument({ userId: ownerId, workspaceId });
    const owner = caller({ userId: ownerId, workspaceId });
    const viewer = caller({ userId: viewerId, workspaceId });

    await owner.set({ documentId: doc.id, key: 'counter', shared: true, value: 'shared-value' });
    await owner.set({ documentId: doc.id, key: 'private-note', value: 'owner-personal' });
    await viewer.set({ documentId: doc.id, key: 'private-note', value: 'viewer-personal' });

    await expect(viewer.get({ documentId: doc.id, key: 'counter', shared: true })).resolves.toEqual(
      { key: 'counter', shared: true, value: 'shared-value' },
    );
    await expect(viewer.get({ documentId: doc.id, key: 'private-note' })).resolves.toEqual({
      key: 'private-note',
      shared: false,
      value: 'viewer-personal',
    });
    await expect(owner.get({ documentId: doc.id, key: 'private-note' })).resolves.toEqual({
      key: 'private-note',
      shared: false,
      value: 'owner-personal',
    });

    await expect(viewer.list({ documentId: doc.id })).resolves.toEqual({
      keys: ['private-note'],
      prefix: '',
      shared: false,
    });
    await expect(owner.list({ documentId: doc.id })).resolves.toEqual({
      keys: ['private-note'],
      prefix: '',
      shared: false,
    });
  });

  it('rejects invalid input without storing rows', async () => {
    const doc = await createDocument({});
    const api = caller();

    await expect(api.set({ documentId: doc.id, key: '', value: 'v' })).rejects.toMatchObject({
      code: 'BAD_REQUEST',
    });
    await expect(
      api.set({ documentId: doc.id, key: 'k'.repeat(257), value: 'v' }),
    ).rejects.toMatchObject({ code: 'BAD_REQUEST' });
    await expect(api.get({ documentId: doc.id, key: '' })).rejects.toMatchObject({
      code: 'BAD_REQUEST',
    });
    await expect(api.set({ documentId: '', key: 'k', value: 'v' })).rejects.toMatchObject({
      code: 'BAD_REQUEST',
    });

    const rows = await serverDB.select().from(documentKv);
    expect(rows).toHaveLength(0);
  });
});

describe('documentKv router: quotas', () => {
  it('rejects values over 64 KiB by UTF-8 byte length with too_large and stores nothing', async () => {
    const doc = await createDocument({});
    const api = caller();

    const exact = 'a'.repeat(DOCUMENT_KV_MAX_VALUE_BYTES);
    await expect(
      api.set({ documentId: doc.id, key: 'exact', value: exact }),
    ).resolves.toMatchObject({ key: 'exact', value: exact });

    const over = 'a'.repeat(DOCUMENT_KV_MAX_VALUE_BYTES + 1);
    await expect(api.set({ documentId: doc.id, key: 'over', value: over })).rejects.toMatchObject({
      code: 'PAYLOAD_TOO_LARGE',
      message: 'too_large',
    });

    // Multi-byte characters count by UTF-8 bytes, not string length.
    const multiByte = 'é'.repeat(DOCUMENT_KV_MAX_VALUE_BYTES / 2 + 1);
    expect(multiByte.length).toBeLessThan(DOCUMENT_KV_MAX_VALUE_BYTES);
    await expect(
      api.set({ documentId: doc.id, key: 'multi-byte', value: multiByte }),
    ).rejects.toMatchObject({ code: 'PAYLOAD_TOO_LARGE', message: 'too_large' });

    await expect(api.get({ documentId: doc.id, key: 'over' })).resolves.toBeNull();
    await expect(api.get({ documentId: doc.id, key: 'multi-byte' })).resolves.toBeNull();
    const rows = await serverDB.select().from(documentKv).where(eq(documentKv.documentId, doc.id));
    expect(rows.map((row) => row.key)).toEqual(['exact']);
  });

  it('enforces the shared per-document key quota and counts overwrites without growing keys', async () => {
    const doc = await createDocument({});
    const otherDoc = await createDocument({});

    await serverDB.insert(documentKv).values(
      Array.from({ length: DOCUMENT_KV_SHARED_MAX_KEYS }, (_, index) => ({
        documentId: doc.id,
        key: `k-${String(index).padStart(4, '0')}`,
        scope: 'shared' as const,
        userId: '',
        value: 'v',
      })),
    );

    const api = caller();
    await expect(
      api.set({ documentId: doc.id, key: 'k-new', shared: true, value: 'v' }),
    ).rejects.toMatchObject({ code: 'PRECONDITION_FAILED', message: 'quota_exceeded' });
    await expect(api.get({ documentId: doc.id, key: 'k-new', shared: true })).resolves.toBeNull();

    // Overwriting an existing key does not grow the key count and counts the new value.
    await expect(
      api.set({ documentId: doc.id, key: 'k-0000', shared: true, value: 'updated' }),
    ).resolves.toEqual({ key: 'k-0000', shared: true, value: 'updated' });

    // The shared quota is scoped to one document.
    await expect(
      api.set({ documentId: otherDoc.id, key: 'k-new', shared: true, value: 'v' }),
    ).resolves.toEqual({ key: 'k-new', shared: true, value: 'v' });
  });

  it('counts only the new value when overwriting at the shared byte quota', async () => {
    const doc = await createDocument({});
    await serverDB.insert(documentKv).values({
      documentId: doc.id,
      key: 'huge',
      scope: 'shared',
      userId: '',
      value: 'x'.repeat(DOCUMENT_KV_SHARED_MAX_BYTES),
    });

    const api = caller();
    await expect(
      api.set({ documentId: doc.id, key: 'extra', shared: true, value: '1' }),
    ).rejects.toMatchObject({ code: 'PRECONDITION_FAILED', message: 'quota_exceeded' });

    await expect(
      api.set({ documentId: doc.id, key: 'huge', shared: true, value: 'small' }),
    ).resolves.toEqual({ key: 'huge', shared: true, value: 'small' });
    await expect(
      api.set({ documentId: doc.id, key: 'extra', shared: true, value: '1' }),
    ).resolves.toEqual({ key: 'extra', shared: true, value: '1' });
  });

  it('enforces the personal per-user key quota across documents', async () => {
    const docA = await createDocument({ userId: ownerId });
    const docB = await createDocument({ userId: ownerId });
    const editorDoc = await createDocument({ userId: editorId });

    await serverDB.insert(documentKv).values(
      Array.from({ length: DOCUMENT_KV_PERSONAL_MAX_KEYS }, (_, index) => ({
        documentId: index % 2 === 0 ? docB.id : docA.id,
        key: `p-${String(index).padStart(4, '0')}`,
        scope: 'personal' as const,
        userId: ownerId,
        value: 'v',
      })),
    );

    const api = caller();
    await expect(api.set({ documentId: docA.id, key: 'p-new', value: 'v' })).rejects.toMatchObject({
      code: 'PRECONDITION_FAILED',
      message: 'quota_exceeded',
    });

    // Another user's personal bucket has its own quota.
    await expect(
      caller({ userId: editorId }).set({ documentId: editorDoc.id, key: 'p-new', value: 'v' }),
    ).resolves.toEqual({ key: 'p-new', shared: false, value: 'v' });

    // Overwriting an existing key still works; deleting frees room.
    await expect(
      api.set({ documentId: docB.id, key: 'p-0000', value: 'updated' }),
    ).resolves.toEqual({ key: 'p-0000', shared: false, value: 'updated' });
    await expect(api.delete({ documentId: docB.id, key: 'p-0000' })).resolves.toEqual({
      deleted: true,
      key: 'p-0000',
      shared: false,
    });
    await expect(api.set({ documentId: docA.id, key: 'p-new', value: 'v' })).resolves.toEqual({
      key: 'p-new',
      shared: false,
      value: 'v',
    });
  });

  it('enforces the personal per-user byte quota across documents', async () => {
    const docA = await createDocument({ userId: ownerId });
    const docB = await createDocument({ userId: ownerId });

    await serverDB.insert(documentKv).values({
      documentId: docA.id,
      key: 'huge',
      scope: 'personal',
      userId: ownerId,
      value: 'x'.repeat(DOCUMENT_KV_PERSONAL_MAX_BYTES),
    });

    const api = caller();
    await expect(api.set({ documentId: docB.id, key: 'extra', value: '1' })).rejects.toMatchObject({
      code: 'PRECONDITION_FAILED',
      message: 'quota_exceeded',
    });

    await expect(api.set({ documentId: docA.id, key: 'huge', value: 'small' })).resolves.toEqual({
      key: 'huge',
      shared: false,
      value: 'small',
    });
    await expect(api.set({ documentId: docB.id, key: 'extra', value: '1' })).resolves.toEqual({
      key: 'extra',
      shared: false,
      value: '1',
    });
  });
});

describe('documentKv router: permissions', () => {
  it('lets a viewer read shared values and write their own personal bucket, but not write shared', async () => {
    const doc = await createDocument({ userId: ownerId, workspaceId });
    const owner = caller({ userId: ownerId, workspaceId });
    const viewer = caller({ userId: viewerId, workspaceId });

    await owner.set({ documentId: doc.id, key: 'shared-k', shared: true, value: 'original' });

    await expect(
      viewer.get({ documentId: doc.id, key: 'shared-k', shared: true }),
    ).resolves.toEqual({ key: 'shared-k', shared: true, value: 'original' });
    await expect(viewer.list({ documentId: doc.id, shared: true })).resolves.toEqual({
      keys: ['shared-k'],
      prefix: '',
      shared: true,
    });

    await expect(
      viewer.set({ documentId: doc.id, key: 'mine', value: 'personal-value' }),
    ).resolves.toEqual({ key: 'mine', shared: false, value: 'personal-value' });
    await expect(viewer.get({ documentId: doc.id, key: 'mine' })).resolves.toEqual({
      key: 'mine',
      shared: false,
      value: 'personal-value',
    });

    await expect(
      viewer.set({ documentId: doc.id, key: 'shared-k', shared: true, value: 'hacked' }),
    ).rejects.toMatchObject({ code: 'FORBIDDEN', message: 'forbidden' });
    await expect(
      viewer.delete({ documentId: doc.id, key: 'shared-k', shared: true }),
    ).rejects.toMatchObject({ code: 'FORBIDDEN', message: 'forbidden' });

    await expect(owner.get({ documentId: doc.id, key: 'shared-k', shared: true })).resolves.toEqual(
      { key: 'shared-k', shared: true, value: 'original' },
    );
  });

  it('lets an editor write and delete shared values', async () => {
    const doc = await createDocument({ userId: ownerId, workspaceId });
    const owner = caller({ userId: ownerId, workspaceId });
    const editor = caller({ userId: editorId, workspaceId });

    await expect(
      editor.set({ documentId: doc.id, key: 'shared-k', shared: true, value: 'edited' }),
    ).resolves.toEqual({ key: 'shared-k', shared: true, value: 'edited' });
    await expect(owner.get({ documentId: doc.id, key: 'shared-k', shared: true })).resolves.toEqual(
      { key: 'shared-k', shared: true, value: 'edited' },
    );
    await expect(
      editor.delete({ documentId: doc.id, key: 'shared-k', shared: true }),
    ).resolves.toEqual({ deleted: true, key: 'shared-k', shared: true });
  });

  it('forbids non-members, other scopes and missing documents', async () => {
    const doc = await createDocument({ userId: ownerId, workspaceId });
    const personalDoc = await createDocument({ userId: ownerId });

    await expect(
      caller({ userId: outsiderId, workspaceId }).get({
        documentId: doc.id,
        key: 'k',
        shared: true,
      }),
    ).rejects.toMatchObject({ code: 'FORBIDDEN', message: 'forbidden' });
    await expect(
      caller({ userId: ownerId, workspaceId: otherWorkspaceId }).get({
        documentId: doc.id,
        key: 'k',
        shared: true,
      }),
    ).rejects.toMatchObject({ code: 'FORBIDDEN', message: 'forbidden' });
    await expect(
      caller({ userId: ownerId }).get({ documentId: doc.id, key: 'k', shared: true }),
    ).rejects.toMatchObject({ code: 'FORBIDDEN', message: 'forbidden' });
    await expect(
      caller({ userId: editorId }).set({ documentId: personalDoc.id, key: 'k', value: 'v' }),
    ).rejects.toMatchObject({ code: 'FORBIDDEN', message: 'forbidden' });
    await expect(caller().get({ documentId: 'missing-document', key: 'k' })).rejects.toMatchObject({
      code: 'FORBIDDEN',
      message: 'forbidden',
    });

    const rows = await serverDB.select().from(documentKv);
    expect(rows).toHaveLength(0);
  });

  it('forbids non-HTML documents in personal and workspace scopes', async () => {
    const personalDoc = await createDocument({ fileType: 'custom/document', userId: ownerId });
    const workspaceDoc = await createDocument({
      fileType: 'custom/document',
      userId: ownerId,
      workspaceId,
    });

    await expect(caller().get({ documentId: personalDoc.id, key: 'k' })).rejects.toMatchObject({
      code: 'FORBIDDEN',
      message: 'forbidden',
    });
    await expect(
      caller().set({ documentId: personalDoc.id, key: 'k', value: 'v' }),
    ).rejects.toMatchObject({ code: 'FORBIDDEN', message: 'forbidden' });
    await expect(
      caller({ userId: ownerId, workspaceId }).set({
        documentId: workspaceDoc.id,
        key: 'k',
        shared: true,
        value: 'v',
      }),
    ).rejects.toMatchObject({ code: 'FORBIDDEN', message: 'forbidden' });

    const rows = await serverDB.select().from(documentKv);
    expect(rows).toHaveLength(0);
  });
});

describe('documentKv lifecycle', () => {
  it('deletes KV rows when the document is deleted', async () => {
    const doc = await createDocument({});
    const api = caller();
    await api.set({ documentId: doc.id, key: 'shared-k', shared: true, value: 'v' });
    await api.set({ documentId: doc.id, key: 'personal-k', value: 'v' });

    await new DocumentModel(serverDB, ownerId).delete(doc.id);

    const rows = await serverDB.select().from(documentKv).where(eq(documentKv.documentId, doc.id));
    expect(rows).toHaveLength(0);
  });

  it('starts a copied document with no KV while the original keeps its rows', async () => {
    const doc = await createDocument({});
    const api = caller();
    await api.set({ documentId: doc.id, key: 'shared-k', shared: true, value: 'v' });
    await api.set({ documentId: doc.id, key: 'personal-k', value: 'v' });

    const { rootId } = await new DocumentModel(serverDB, ownerId).copyToWorkspace(
      doc.id,
      null,
      ownerId,
    );
    expect(rootId).not.toBe(doc.id);

    await expect(
      api.get({ documentId: rootId, key: 'shared-k', shared: true }),
    ).resolves.toBeNull();
    await expect(api.list({ documentId: rootId, shared: true })).resolves.toEqual({
      keys: [],
      prefix: '',
      shared: true,
    });
    await expect(api.get({ documentId: rootId, key: 'personal-k' })).resolves.toBeNull();
    await expect(api.list({ documentId: rootId })).resolves.toEqual({
      keys: [],
      prefix: '',
      shared: false,
    });

    const copiedRows = await serverDB
      .select()
      .from(documentKv)
      .where(eq(documentKv.documentId, rootId));
    expect(copiedRows).toHaveLength(0);

    await expect(api.get({ documentId: doc.id, key: 'shared-k', shared: true })).resolves.toEqual({
      key: 'shared-k',
      shared: true,
      value: 'v',
    });
    await expect(api.get({ documentId: doc.id, key: 'personal-k' })).resolves.toEqual({
      key: 'personal-k',
      shared: false,
      value: 'v',
    });
  });

  it('leaves KV intact across updateDocument and history snapshot/restore', async () => {
    const initial = '<!doctype html><html><body><p>v1</p></body></html>';
    const updated = '<!doctype html><html><body><p>v2</p></body></html>';
    const doc = await createDocument({ content: initial });
    const api = caller();

    await api.set({ documentId: doc.id, key: 'shared-k', shared: true, value: 'shared-v' });
    await api.set({ documentId: doc.id, key: 'personal-k', value: 'personal-v' });

    const service = new DocumentService(serverDB, ownerId);
    await service.updateDocument(doc.id, { content: updated });
    await service.saveDocumentHistory(doc.id, createValidEditorData('snapshot'), 'manual');
    await service.saveDocumentHistory(doc.id, createValidEditorData('restore'), 'restore');
    // Restoring content goes through the same document write path.
    await service.updateDocument(doc.id, { content: initial, restoreFromHistoryId: 'history-1' });

    const [current] = await serverDB
      .select({ content: documents.content })
      .from(documents)
      .where(eq(documents.id, doc.id));
    expect(current?.content).toBe(initial);

    const histories = await serverDB
      .select()
      .from(documentHistories)
      .where(eq(documentHistories.documentId, doc.id));
    expect(histories.length).toBeGreaterThanOrEqual(2);

    await expect(api.get({ documentId: doc.id, key: 'shared-k', shared: true })).resolves.toEqual({
      key: 'shared-k',
      shared: true,
      value: 'shared-v',
    });
    await expect(api.get({ documentId: doc.id, key: 'personal-k' })).resolves.toEqual({
      key: 'personal-k',
      shared: false,
      value: 'personal-v',
    });
    await expect(api.list({ documentId: doc.id, shared: true })).resolves.toEqual({
      keys: ['shared-k'],
      prefix: '',
      shared: true,
    });

    const kvRows = await serverDB
      .select()
      .from(documentKv)
      .where(eq(documentKv.documentId, doc.id));
    expect(kvRows).toHaveLength(2);
  });

  it('keeps the model quota logic in sync across scopes', async () => {
    const doc = await createDocument({});
    const model = new DocumentKvModel(serverDB, ownerId);

    await model.set(doc.id, 'shared-key', 'shared-value', 'shared');
    await model.set(doc.id, 'personal-key', 'personal-value', 'personal');

    await expect(model.get(doc.id, 'shared-key', 'shared')).resolves.toBe('shared-value');
    await expect(model.get(doc.id, 'personal-key', 'personal')).resolves.toBe('personal-value');
    await expect(model.list(doc.id, '', 'shared')).resolves.toEqual(['shared-key']);
    await expect(model.list(doc.id, '', 'personal')).resolves.toEqual(['personal-key']);
    await expect(model.delete(doc.id, 'shared-key', 'shared')).resolves.toBe(true);
    await expect(model.delete(doc.id, 'shared-key', 'shared')).resolves.toBe(false);
  });
});
