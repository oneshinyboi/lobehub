# Design — Docs HTML artifacts work like real documents (F-025–F-027)

Epic spec: `.loop/spec.md`. Decisions: `019-docs-html-kv-storage.md`,
`020-agent-docs-page-association.md`. Read those first; this file is the code
map and the order of work.

## What already works (do not re-specify)

- Docs listing, links, workspace sharing, General access and member permissions
  for HTML pages.
- The medium-choice rule from commit `6a83f99a4e`: artifacts skill + inline
  visuals + Canvas description route document-shaped results to a Docs HTML page
  (`lh doc create --file-type custom/html -F <file>`). Keep it.
- `agentDocument.associateDocument` procedure, `AgentDocumentsService.associateDocument`,
  `AgentDocumentModel.associate` (`policyLoad: progressive` by default).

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

## F-026 — Agent ↔ Docs page association

Decision 020. Two code paths:

1. **Auto-associate on create** — `apps/server/src/routers/lambda/document.ts`:
   `registerRunDocumentWork(ctx, { changeType: 'created', documentId, operationId, toolName })`
   already resolves the running, caller-owned operation and its root
   (`_helpers/runProvenance.ts` `resolveRootOperation`). In the same place (or a
   sibling helper called from `createDocument`), associate
   `AgentDocumentModel(ctx.serverDB, ctx.userId, ctx.workspaceId ?? undefined).associate({ agentId, documentId })`
   with the root operation's `agentId` (fallback: the operation's `agentId`),
   best effort (try/catch + console.error, never fails the request), only when
   creating (`createDocument`, not `updateDocument`/`createDocuments`).
   The default `associate()` policy is `PolicyLoad.PROGRESSIVE` — keep it.
2. **`associateDocument` tool function** — `packages/builtin-tool-agent-documents`:
   - `types.ts`: `AgentDocumentsApiName.associateDocument`, `AssociateDocumentArgs { documentId: string }`,
     `AssociateDocumentState { agentDocumentId?: string; agentId?: string; documentId: string }`.
   - `manifest.ts`: api entry `associateDocument`, required `documentId` (description:
     Docs document id `docs_…`; accept `id` as alias), `work` not required.
   - `ExecutionRuntime/index.ts`: add `associateDocument` to `AgentDocumentsRuntimeService`
     (`(params: { agentId: string; documentId: string }) => Promise<{ id: string }>` or
     the record) and implement `associateDocument(args, context)` — validate
     `documentId` (or `id`), call the service with the context agent, resolve an
     empty id into a failure message, format success, return
     `state: { agentDocumentId, agentId, documentId }`.
   - `executor/index.ts`: `associateDocument = async (params, ctx) => this.runtime.associateDocument(params, { agentId: ctx.agentId, ... })`;
     add to `LIST_MUTATING_APIS`; add to `fallbackRuntime`.
   - `apps/server/src/services/toolExecution/serverRuntimes/agentDocuments.ts`:
     `associateDocument: async ({ agentId, documentId }) => (await getService()).associateDocument(agentId, documentId)`
     (refuse share-visitor topics: share visitors must not bind).
   - `src/store/tool/slices/builtin/executors/lobe-agent-documents.ts`: client
     runtime `associateDocument` → `agentDocumentService.associateDocument({ agentId, documentId })`.
   - `systemRole.ts`: core capabilities list + tool_selection_guidelines entry
     for `associateDocument`; manifest description.
   - `packages/prompts/src/prompts/agentDocuments/formatResults.ts`: e.g.
     `formatAssociateDocumentResult({ id, title?, url? })` (same link/id policy
     as the other write results).
   - `packages/builtin-skills/src/artifacts/content.ts`: one sentence on the
     Docs bullet (created in a conversation → attached to the agent, appears in
     the conversation's Documents tab; existing page → `associateDocument`).
   - Do not add it to `AGENT_SHARE_DOCUMENT_API_NAMES`.
3. Binding policy: progressive (listed in `<agent_documents_index>` and in the
   Documents tab, not injected). The bound doc's `sourceType` (`api` from
   `DocumentModel.create`) keeps it in the `document` category
   (`deriveAgentDocumentFields`), not `web`/`skill`.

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

## Order and base hygiene

F-025 → F-026 → F-027, one feature in flight. The plan (spec, decisions, design,
contracts) is committed to `main` before the first `task create`; the attempt
worktree takes current `main` as base. Every feature gives its attempt worktree
its dependencies with `.loop/link-deps.sh`, runs `bun run check <changed files> --lint`
there, reviews the rewrite and commits before submitting (see `.loop/repo-notes.md`).
