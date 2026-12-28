# 022 — Agent-document snapshot reads never rewrite Docs HTML pages

Status: accepted
Date: 2026-12-28

## Context

A Docs HTML page (`custom/html` document) stores its HTML in `documents.content`
and has no rich-text state: `resolveDocumentWrite` returns
`{ content, editorData: undefined }` for that file type
(`apps/server/src/services/document/editorData.ts:83`), `updateDocument` clears
its `editorData` (`document/index.ts:838`), and the file-type comment in
`packages/const/src/agentDocument.ts` says it never carries editorData.

An agent document binding can point at a Docs page (`document_id`). Reading that
binding through `lobe-agent-documents.readDocument` (server runtime →
`AgentDocumentsService.getDocumentSnapshotById` → `attachLiteXML`, also reached
by `getDocumentSnapshotByFilename`) runs the Markdown snapshot path for any
document that is not `text/plain` raw text and not an empty-parse shell:

- `attachLiteXML` calls
  `exportEditorDataSnapshot({ editorData: null, fallbackContent: <HTML>, litexml: true })`.
- `createEditorWithState` treats the missing editorData as a stale snapshot and
  hydrates `fallbackContent` as **Markdown**. HTML parses to an empty document;
  because `fallbackContent` is non-empty it returns `recoveredFromMarkdown: true`
  with `content: ''` and an empty root editorData.
- `attachLiteXML` persists that "repair" through
  `updateEditorSnapshotIfUnchanged`, which writes `content: ''` and the empty
  root onto the shared `documents` row (`documentId` is the same row the Docs
  page renders). A read empties the page.

Observed in the cayze workspace on 2026-12-28: the new topic
`tpc_bugjBunop6JS` read the agent document binding
`aed1fb5b-af60-4349-a1cc-decd670c4846` for `docs_6bmx3GhNBGPr2OI6` at
21:19:16–21:19:20 UTC; the `documents` row `updatedAt` became 21:19:20.688Z with
`content: ""`, `totalCharCount: 0`, `editorData` an empty root. No edit ran
after the old topic's `lh doc edit` at 21:04:31. A restore at 21:37:38 was
wiped again by the old topic's own `readDocument` at 21:37:50; a restore at
21:39:07 survived because no further `readDocument` ran. Reproduced directly:
`exportEditorDataSnapshot` with `editorData: null` (or an empty root) and an
HTML `fallbackContent` returns `recoveredFromMarkdown: true`, `content: ''`,
zero children and LiteXML `<root></root>`.

`projectDocumentContent` (list / context reads) already refuses to empty
non-empty content (`snapshot.content.trim().length === 0 && doc.content.trim().length > 0
? doc.content : snapshot.content` and it never persists), but `attachLiteXML`
does neither.

## Decision

1. In `AgentDocumentsService.attachLiteXML`, a document with
   `fileType === HTML_DOCUMENT_FILE_TYPE` (`custom/html`) is returned unchanged,
   like a raw-text document: no LiteXML, no Markdown snapshot, no persistence.
   `readDocument` then falls back to its stored HTML content (the formatter uses
   LiteXML only when one is present).
2. `attachLiteXML` must never persist or expose a Markdown-derived snapshot that
   collapses non-empty stored content to an empty body (the guard
   `projectDocumentContent` already has): when the recovered snapshot content is
   empty and `doc.content` is non-empty, return the document unchanged (original
   content, no `litexml`, no `updateEditorSnapshotIfUnchanged` call).
3. Everything else stays: a Markdown agent document with missing or stale
   editorData still repairs from its Markdown and persists through the
   conditional update (with the save-race retry); `text/plain` raw text returns
   unchanged; empty-parse shells keep their static LiteXML; `modifyNodes` /
   `replaceDocumentContent` write paths are unchanged.

## Consequences

- Reading a Docs HTML page through agent documents returns the page's HTML and
  leaves `documents.content` / `documents.editorData` untouched — no read can
  empty a page.
- Other non-Markdown content without editorData is protected by the
  empty-recovery guard instead of being overwritten with an empty snapshot.
- The agent-document binding for an HTML page stays readable (it used to return
  an empty document even before the wipe).

## Alternatives

- Only the empty-recovery guard, no HTML branch: stops the wipe but still runs
  46 KB of HTML through the Markdown editor on every read and returns an empty
  document instead of the page. Rejected.
- Extend `isRawTextAgentDocument` to `custom/html`: also changes
  `getAgentDocumentContentType` (the agent VFS would report HTML as
  `text/plain`) and related raw-text behaviour; too broad for a read-path fix.
  Rejected.
- Remove or skip the agent-document binding for HTML pages: hides the page from
  the agent's document tree and leaves other non-Markdown documents exposed.
  Rejected.

## Revisit if

- A page document type other than `custom/html` (Canvas, a future `custom/*`)
  carries no editorData and needs its own raw read handling; the empty-recovery
  guard still protects its content, but the content-type / VFS mapping may want
  a fuller answer.
