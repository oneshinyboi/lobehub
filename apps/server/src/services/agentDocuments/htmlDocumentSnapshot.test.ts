// @vitest-environment node
import { HTML_DOCUMENT_FILE_TYPE } from '@lobechat/const';
import type { LobeChatDatabase } from '@lobechat/database';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { AgentDocumentModel } from '@/database/models/agentDocuments';

import { AgentDocumentsService } from './index';

vi.mock('@/database/models/agentDocuments', async (importOriginal) => ({
  // Spread the real module so pure helpers (isEmptyParseShell) keep their
  // production behavior while the model classes stay mocked.
  ...(await importOriginal<any>()),
  AgentDocumentModel: vi.fn(),
  DocumentLoadPosition: {
    BEFORE_FIRST_USER: 'before_first_user',
  },
  buildDocumentFilename: vi.fn(),
  deriveAgentDocumentFields: vi.fn(() => ({})),
}));

vi.mock('@/database/models/agent', () => ({ AgentModel: vi.fn() }));
vi.mock('@/database/models/agentSkill', () => ({ AgentSkillModel: vi.fn() }));
vi.mock('@/database/models/topicDocument', () => ({ TopicDocumentModel: vi.fn() }));
vi.mock('@/database/models/file', () => ({ FileModel: vi.fn() }));
vi.mock('../document', () => ({ DocumentService: vi.fn() }));
vi.mock('../file', () => ({ FileService: vi.fn() }));
vi.mock('../skill/resource', () => ({ SkillResourceService: vi.fn() }));
vi.mock('../agentDocumentVfs', () => ({ AgentDocumentVfsService: vi.fn() }));

const DOC_ROW_ID = '11111111-1111-4111-8111-111111111111';

const HTML_PAGE = `<!DOCTYPE html>
<html lang="en">
<head><meta charset="utf-8"><title>Quarterly report</title></head>
<body><h1>Quarterly report</h1><p>Revenue grew 12%.</p></body>
</html>`;

const pageDocument = (overrides: Record<string, any> = {}) => ({
  agentId: 'agent-1',
  content: HTML_PAGE,
  documentId: 'docs_quarterly-report',
  editorData: null,
  fileType: HTML_DOCUMENT_FILE_TYPE,
  filename: 'quarterly-report.html',
  id: DOC_ROW_ID,
  title: 'Quarterly report',
  ...overrides,
});

const markdownDocument = (content: string) => ({
  agentId: 'agent-1',
  content,
  documentId: 'docs_notes',
  editorData: null,
  fileType: 'agent/document',
  filename: 'notes.md',
  id: DOC_ROW_ID,
  title: 'Notes',
});

const buildModelStub = () => {
  const stub: Record<string, any> = {
    countChildrenByParentIds: vi.fn().mockResolvedValue(new Map()),
    delete: vi.fn(),
    deleteSubtreeByDocumentId: vi.fn(),
    findById: vi.fn(),
    findByDocumentId: vi.fn(),
    findByFilename: vi.fn(),
    updateEditorSnapshotIfUnchanged: vi.fn().mockResolvedValue(true),
  };
  (AgentDocumentModel as any).mockImplementation(function (this: any) {
    Object.assign(this, stub);
  });
  return stub;
};

describe('AgentDocumentsService HTML document snapshot reads', () => {
  const db = {} as LobeChatDatabase;
  let mockModel: Record<string, any>;

  beforeEach(() => {
    vi.clearAllMocks();
    mockModel = buildModelStub();
  });

  /**
   * Contents the read path tried to persist. The base bug parses the stored
   * HTML as Markdown and writes the empty result (`''`); a read of a non-empty
   * page must observe no snapshot write at all.
   */
  const writtenSnapshotContents = () =>
    mockModel.updateEditorSnapshotIfUnchanged.mock.calls.map(
      ([, , next]: [string, string, { content: string }]) => next.content,
    );

  it('returns a custom/html page with editorData: null unchanged and writes nothing', async () => {
    mockModel.findById.mockResolvedValue(pageDocument());

    const service = new AgentDocumentsService(db, 'user-1');
    const result = await service.getDocumentSnapshotById(DOC_ROW_ID, 'agent-1');

    expect(writtenSnapshotContents()).toEqual([]);
    expect(mockModel.updateEditorSnapshotIfUnchanged).not.toHaveBeenCalled();
    expect(result?.content).toBe(HTML_PAGE);
    expect(result).not.toHaveProperty('litexml');
    expect(result?.editorData).toBeNull();
  });

  it('returns a custom/html page with an empty-root editorData unchanged and writes nothing', async () => {
    const editorData = { root: { children: [], type: 'root' } };
    mockModel.findById.mockResolvedValue(pageDocument({ editorData }));

    const service = new AgentDocumentsService(db, 'user-1');
    const result = await service.getDocumentSnapshotById(DOC_ROW_ID, 'agent-1');

    expect(writtenSnapshotContents()).toEqual([]);
    expect(mockModel.updateEditorSnapshotIfUnchanged).not.toHaveBeenCalled();
    expect(result?.content).toBe(HTML_PAGE);
    expect(result).not.toHaveProperty('litexml');
    expect(result?.editorData).toEqual(editorData);
  });

  it('returns a custom/html page unchanged through getDocumentSnapshotByFilename', async () => {
    mockModel.findByFilename.mockResolvedValue(pageDocument());

    const service = new AgentDocumentsService(db, 'user-1');
    const result = await service.getDocumentSnapshotByFilename('agent-1', 'quarterly-report.html');

    expect(writtenSnapshotContents()).toEqual([]);
    expect(mockModel.updateEditorSnapshotIfUnchanged).not.toHaveBeenCalled();
    expect(result?.content).toBe(HTML_PAGE);
    expect(result).not.toHaveProperty('litexml');
  });

  it('keeps stored non-Markdown content when Markdown recovery would be empty, and writes nothing', async () => {
    mockModel.findById.mockResolvedValue(markdownDocument(HTML_PAGE));

    const service = new AgentDocumentsService(db, 'user-1');
    const result = await service.getDocumentSnapshotById(DOC_ROW_ID, 'agent-1');

    expect(writtenSnapshotContents()).toEqual([]);
    expect(mockModel.updateEditorSnapshotIfUnchanged).not.toHaveBeenCalled();
    expect(result?.content).toBe(HTML_PAGE);
    expect(result).not.toHaveProperty('litexml');
  });

  it('still repairs a Markdown document with missing editorData and persists the snapshot', async () => {
    const markdown = '# Notes\n\nQuarterly revenue grew.\n';
    mockModel.findById.mockResolvedValue(markdownDocument(markdown));

    const service = new AgentDocumentsService(db, 'user-1');
    const result = await service.getDocumentSnapshotById(DOC_ROW_ID, 'agent-1');

    expect(mockModel.updateEditorSnapshotIfUnchanged).toHaveBeenCalledTimes(1);
    const [id, expected, next] = mockModel.updateEditorSnapshotIfUnchanged.mock.calls[0];
    expect(id).toBe(DOC_ROW_ID);
    expect(expected).toEqual({ content: markdown, editorData: null });
    expect(next.content).toContain('Quarterly revenue grew.');
    expect(result?.content).toBe(next.content);
    expect(result?.editorData).toEqual(next.editorData);
    expect(result?.litexml).toContain('Quarterly revenue grew.');
  });
});
