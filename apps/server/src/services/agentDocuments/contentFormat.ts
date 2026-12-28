import { HTML_DOCUMENT_FILE_TYPE } from '@lobechat/const';

export const RAW_TEXT_DOCUMENT_FILE_TYPE = 'text/plain';

interface AgentDocumentContentFormatFields {
  fileType?: string | null;
}

export const isRawTextAgentDocument = ({ fileType }: AgentDocumentContentFormatFields): boolean =>
  fileType === RAW_TEXT_DOCUMENT_FILE_TYPE;

/**
 * A Docs HTML page stores self-contained HTML in `content` and never carries
 * editorData. Parsing it as Markdown yields an empty snapshot whose "repair"
 * would overwrite the shared documents row with an empty body, so snapshot
 * reads return the page as stored: no LiteXML, no editor round-trip, no write.
 */
export const isHtmlAgentDocument = ({ fileType }: AgentDocumentContentFormatFields): boolean =>
  fileType === HTML_DOCUMENT_FILE_TYPE;

/**
 * Whether a Markdown-derived snapshot would collapse non-empty stored content
 * to an empty body. Reads must keep such a document as stored and persist
 * nothing (the guard `projectDocumentContent` applies).
 */
export const collapsesContent = (snapshotContent: string, storedContent: string): boolean =>
  snapshotContent.trim().length === 0 && storedContent.trim().length > 0;

export const getAgentDocumentContentType = (fields: AgentDocumentContentFormatFields): string =>
  isRawTextAgentDocument(fields) ? RAW_TEXT_DOCUMENT_FILE_TYPE : 'text/markdown';
