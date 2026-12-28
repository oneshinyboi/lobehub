# Design — Docs HTML artifacts work like real documents (F-025, F-027)

Epic spec: `.loop/spec.md`. Decisions: `019-docs-html-kv-storage.md`
(`020-agent-docs-page-association.md` is superseded). Read those first; this file
is the code map and the order of work.

## What already works (do not re-specify)

- Docs listing, links, workspace sharing, General access and member permissions
  for HTML pages.
- The sidebar Works tab already lists the HTML documents (existing Works
  surface). F-026 (agent ↔ Docs binding / conversation Documents tab) was
  scrapped on 2026-12-28 in favour of it; decision `020` is superseded and the
  feature is blocked in the ledger — do not build it.
- The medium-choice rule from commit `6a83f99a4e`: artifacts skill + inline
  visuals + Canvas description route document-shaped results to a Docs HTML page
  (`lh doc create --file-type custom/html -F <file>`). Keep it.
- `agentDocument.associateDocument` procedure, `AgentDocumentsService.associateDocument`,
  `AgentDocumentModel.associate` (`policyLoad: progressive` by default) exist and
  are used by web browsing; no surface is added for them.

## F-025 — Docs HTML page layout (workspace + personal)

Reproduce first, as a **workspace member** (the screenshot shows a workspace
sidebar: Docs home → My docs → Cayze Cost Model — Required vs Budget). A tall
`custom/html` page opens in the PageEditor:

- `src/features/PageEditor/PageEditor.tsx`: `contentWrapper` (Flexbox horizontal,
  `flex: 1`, `minHeight: 0`, `overflowY: auto`, `height: 100%`) → HTML branch:
  `Flexbox flex={1} gap={24} style={styles.artifactContent}` (column, `minWidth: 0`,
  `paddingBlock: 24`, `paddingInline: 24`) → `<HtmlPageBody />` (wrapper div with
  `border-radius: 12`, `border: 1px`, **`overflow: hidden`**; wraps
  `HtmlDocumentFrame` → `@lobehub/ui` `HtmlPreviewIframe`, which sets its iframe
  height from `lobe-html-resize` messages, min `defaultHeight` 480) →
  `<WideScreenContainer>` with `<DocumentLikes />` + `<DocumentComments />`.
- `DocumentLikes` and `DocumentComments` only render in a workspace
  (`useActiveWorkspaceId`); personal mode renders neither.
- `WideScreenContainer` (`src/features/WideScreenContainer/index.tsx`) is a
  plain width wrapper whose inner flexbox has `flex-grow: 1`.

Suspected root cause (verify by reproducing and inspecting):

- `contentWrapper` is a row flex container (`align-items: stretch`), so the
  artifact column takes the **viewport height** instead of its content height.
  Inside a column flexbox, `HtmlPageBody`'s div has `overflow: hidden`, which
  turns its automatic minimum height to 0, so it **shrinks** to fit the viewport
  and clips the iframe mid-content, while the column never overflows — so
  `contentWrapper` has nothing to scroll. In the rich-text branch
  `WideScreenContainer` sits directly under `contentWrapper`, its content
  overflows visibly and the page scrolls.
- Check the iframe's measured height (does the frame grow to content height?),
  whether the comments panel (`DocumentCommentsPanel` → `RightPanel`) is open
  (does the panel change available width and re-measure?), and whether the frame
  should scroll in a pane of its own instead (it should not — the frame is
  auto-height and the page scrolls).
- The HTML branch and the rich-text branch must keep sharing the same
  `contentWrapper` scroll container, scroll memory (`editorScrollMemory`) and
  comment gutter geometry (`DocumentCommentsProvider` `paneRef` =
  `contentWrapperRef`).

Expected after the fix:

- `HtmlPageBody` renders at its measured full content height; `artifactContent`
  grows with its children; `contentWrapper` scrolls from the top to the comments
  composer.
- Likes + comments sit below the page at natural height (never stretched to
  fill the remaining viewport or shrinking the frame).
- Works as workspace member (likes + comments present) and in personal mode; with
  the comments panel closed and open; after opening/closing the page panel
  (`RightPanel` history/copilot), narrowing/widening the window (the widen
  remount still fires, `widenRemount.ts`).
- Rich-text pages, the portal document body, the goal report page and mobile
  `PageEditor` keep their current layout.

No new unit test is required for a pure style/CSS fix (AGENTS.md exception: do
not add a test that only matches stylesheet source strings). Existing
`src/features/PageEditor/**` and `src/components/HtmlPreview/**` suites must
pass unchanged.

## F-026 — Agent ↔ Docs page association — SCRAPPED (not to implement)

Decision 020 was superseded on 2026-12-28 and F-026 is blocked in the ledger: the
sidebar Works tab already shows the HTML documents, so the conversation Documents
tab binding, the auto-association on `document.createDocument` and the
`lobe-agent-documents.associateDocument` tool function are dropped. Do not add
them; do not touch `document.ts`, the `lobe-agent-documents` manifest/runtime/
executor, the result formatters or `packages/builtin-skills/src/artifacts`.
The existing `agentDocument.associateDocument` procedure/model stay as they are
(used by web browsing).

## F-027 — Docs HTML artifact persistent KV (`window.storage`)

Decision 019 is the spec. Code map:

- **Types** `packages/types/src/documentKv.ts` (exported from the types index):
  `DocumentKvScope = 'shared' | 'personal'`, error codes
  `'quota_exceeded' | 'too_large' | 'forbidden'`, limits:
  `DOCUMENT_KV_MAX_VALUE_BYTES = 65536`,
  `DOCUMENT_KV_SHARED_MAX_KEYS = 2000`, `DOCUMENT_KV_SHARED_MAX_BYTES = 5 * 1024 * 1024`,
  `DOCUMENT_KV_PERSONAL_MAX_KEYS = 500`, `DOCUMENT_KV_PERSONAL_MAX_BYTES = 1024 * 1024`,
  `DOCUMENT_KV_MAX_KEY_LENGTH = 256`, and the `window.storage` result shapes.
- **Schema** `packages/database/src/schemas/documentKv.ts` — `documentKv` table as
  in decision 019; export from `packages/database/src/schemas/index.ts`;
  migration via `bun run db:generate` (SQL + meta snapshot + journal + DBML).
- **Model** `packages/database/src/models/documentKv.ts` (`DocumentKvModel`):
  `get`, `list`, `set` (upsert + quota in one transaction), `delete`. Export
  from the models index if that file exists (`packages/database/src/models/...`
  — check how sibling models are exported before adding).
- **Router** `apps/server/src/routers/lambda/documentKv.ts` on
  `wsCompatProcedure.use(serverDatabase)`, registered in
  `apps/server/src/routers/lambda/index.ts`; access resolution as in decision
  019 (`getDocumentForViewer`/`assertCanPerformResourceAction` or
  `resolvePageAccess` + `assertContentsNotInRestrictedKnowledgeBase`; personal
  mode: `DocumentModel(ctx.serverDB, ctx.userId).findById(id)`); only
  `custom/html` documents. Also add the file to
  `selfhosted/__tests__/fixtures/workspaceScopedRouters.ts`
  (`routerPath: 'documentKv'`, `uses: ['wsCompatProcedure']`).
- **Client service** `src/services/documentKv.ts` wrapping
  `lambdaClient.documentKv.{get,list,set,delete}` (mirror
  `src/services/documentLike.ts`).
- **Bridge** in `src/components/HtmlPreview/`:
  - a helper module for the injection string and the message protocol (types,
    request/response validation, `injectDocumentKvBridge(content)` — insert the
    `<script>` ahead of the page's own scripts in the same way `buildStaticSrcDoc`
    does: after `<head …>`, else after `<html …>`, else before the content);
  - the frame-side script defines `window.storage` and uses `parent.postMessage`
    with request ids; replies arrive through `window.addEventListener('message')`
    checked against `event.source === window.parent`;
  - `HtmlDocumentFrame.tsx`: new `documentId?: string`; forward `ref` to
    `HtmlPreviewIframe`; on mount register the parent `message` listener that
    checks `event.source === iframe.contentWindow` (and the request shape),
    calls `documentKvService` (or `lambdaClient.documentKv`) with the prop
    documentId and the request's method/key/value/prefix/shared, posts the
    response to the iframe window; map TRPC errors to the codes; clean up on
    unmount; remounting the frame (`frameKey` bump) re-injects the script.
  - call sites to pass `documentId`: `src/features/PageEditor/HtmlPageBody.tsx`
    (page `documentId` from the store), `src/features/Portal/Document/Body.tsx`
    (the resolved document id), `src/features/AgentGoals/ProcessControl/GoalReportPage.tsx`
    (`documentId` prop). `GoalReportFullscreen.tsx`, `InlinePreview.tsx`,
    `PreviewDrawer.tsx`, the chat artifact renderer, the share app and Canvas
    are not touched.
- **Copy semantics**: no change to copy paths; `document_kv` rows reference
  `documents.id` with cascade and are never cloned. `updateDocument` and
  history restore do not touch the table.
- **Tests**: router/model tests against the PGlite test DB
  (`getTestDB()` + `@/database/core/getTestDB`, like
  `apps/server/src/routers/lambda/agentSkills.checkSyncNow.test.ts`) covering
  permissions, quotas, personal/shared separation, cascade on delete, copy
  starts empty, content update/history restore leaves KV; bridge tests for the
  injection/validation/error mapping (jsdom or pure-function tests); a
  `selfhosted/__tests__/crossWorkspaceMatrix.test.ts` run to prove the fixture
  update.

## Follow-up F-028 — HTML page scroll restore after an in-place switch

Follow-up bug found during F-025 evaluation: switching documents in place to an
HTML page restores its remembered scroll offset short (~419px instead of
1200px) because the iframe starts at `defaultHeight={480}` while the restore
runs, the pending flag gets cleared by the clamped scroll event, and the
`ResizeObserver` on `editorContentRef` can watch the stale DOM node after a
rich-text ↔ HTML branch switch. Fix design in
`.loop/decisions/021-html-page-scroll-restore.md` (gesture-based pending
restore + observer re-armed on the live content node). Paths:
`src/features/PageEditor` and optionally
`src/components/HtmlPreview/HtmlDocumentFrame.tsx` (readiness signal only).

## Follow-up F-029 — reading an HTML page through agent documents must not empty it

Follow-up bug found on fork.6 in the cayze workspace: a Docs HTML page bound as
an agent document (`agent_documents.document_id`) was wiped to empty by
`lobe-agent-documents.readDocument` → `AgentDocumentsService.getDocumentSnapshotById`
→ `attachLiteXML`. HTML docs store their body in `documents.content` with no
editorData; `attachLiteXML` parsed the HTML as Markdown, got an empty snapshot
(`recoveredFromMarkdown: true`) and persisted it via `updateEditorSnapshotIfUnchanged`
over the shared `documents` row. Fix design in
`.loop/decisions/022-agent-read-never-rewrites-docs-html.md`: return
`custom/html` documents unchanged from `attachLiteXML` (like `text/plain`
raw text), and never persist or expose a Markdown recovery whose content is
empty when the stored content is non-empty (the guard `projectDocumentContent`
already has). Paths: `apps/server/src/services/agentDocuments` (new test
`htmlDocumentSnapshot.test.ts` uses the real headless editor).

## Order and base hygiene

F-025 → F-027, one feature in flight (F-026 is scrapped/blocked). The plan (spec, decisions, design,
contracts) is committed to `main` before the first `task create`; the attempt
worktree takes current `main` as base. Every feature gives its attempt worktree
its dependencies with `.loop/link-deps.sh`, runs `bun run check <changed files> --lint`
there, reviews the rewrite and commits before submitting (see `.loop/repo-notes.md`).
