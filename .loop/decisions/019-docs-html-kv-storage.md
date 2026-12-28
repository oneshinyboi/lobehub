# 019 — Docs HTML artifacts get per-document KV through window.storage

Status: accepted (settled by the user — do not re-open)
Date: 2026-12-28

## Context

A Docs HTML artifact (a `custom/html` document) renders inside a sandboxed
`HtmlDocumentFrame` (`html-preview-iframe`, `sandbox="allow-scripts allow-forms
allow-modals"`, no `allow-same-origin`). The preview's storage shim only gives
the frame in-memory `localStorage`/`sessionStorage` objects, so an app-style
artifact (a budget model, a tracker, a calculator that remembers inputs) loses
its data on every reload. `window.storage` is the Claude-compatible name pages
already expect for persistent storage.

The existing surfaces: `HtmlDocumentFrame` is rendered in exactly three places
on `main` — the Docs page (`PageEditor/HtmlPageBody.tsx`), the document portal
(`Portal/Document/Body.tsx`, `renderMode.mode === 'html'`) and the goal report
(`AgentGoals/ProcessControl/GoalReportPage.tsx`). The chat artifact renderer
(`Portal/Artifacts/Body/Renderer/HTML.tsx` → `InlineHtmlPreview`), the share
app and Canvas use other components.

## Decision

### Storage model — `document_kv`

One row per (document, bucket, key):

- `id` uuid primary key (default random).
- `document_id` varchar(255) NOT NULL, FK → `documents.id` `ON DELETE CASCADE`.
- `scope` text NOT NULL `'shared' | 'personal'` (plain text column typed via
  `.$type<DocumentKvScope>()`; value lives in `@lobechat/types`).
- `user_id` text NOT NULL default `''` — `''` for `shared` rows, the caller's
  user id for `personal` rows (no FK, because of the `''`).
- `key` text NOT NULL, `value` text NOT NULL.
- timestamps (`createdAt`, `updatedAt`).
- unique index on `(document_id, scope, user_id, key)`; index on `document_id`;
  index on `(user_id, scope)` for the personal quota query.

New schema file `packages/database/src/schemas/documentKv.ts`, exported from the
schemas index; new model `packages/database/src/models/documentKv.ts`
(`DocumentKvModel`) owning read/write/quota; Drizzle migration generated with
`bun run db:generate` (also updates `meta/` and `docs/development/database-schema.dbml`).

Shared constants in `@lobechat/types` (`packages/types/src/documentKv.ts`):
scope union, error codes, limits, and the `window.storage` result shapes.

### Permissions

- Reading (`get`, `list`) any bucket: the caller can **view** the document
  (workspace: resource `view` permission for `document` in the active workspace,
  plus the restricted-knowledge-base guard; personal: the document is the
  caller's own).
- Writing/deleting the `shared` bucket: the caller can **edit** the document
  (workspace resource `edit` permission; personal owner).
- `personal` rows: always keyed by the caller's own user id — a caller can only
  read/write/delete their own rows (a workspace viewer may keep personal data on
  a page they can view).
- v1 serves only `custom/html` documents; another `fileType` answers
  `forbidden`.
- Missing document / no access → error code `forbidden`.
- Requests resolve the document in the caller's current scope (`ctx.workspaceId`):
  personal mode requires the caller's own personal document, workspace mode
  requires the document to belong to that workspace.

### Quotas (UTF-8 bytes; checked inside the write transaction, nothing stored on refusal)

- One value: **64 KB** (65 536 bytes) → `too_large`.
- `shared` bucket, per document: **2 000 keys** and **5 MB** total value bytes →
  `quota_exceeded`.
- `personal` bucket, per user (all of that user's personal rows across
  documents): **500 keys** and **1 MB** total value bytes → `quota_exceeded`.
- Overwriting an existing key counts its new value instead of the old one (the
  key count does not grow).

### tRPC router `documentKv`

New `apps/server/src/routers/lambda/documentKv.ts`, registered in
`apps/server/src/routers/lambda/index.ts`, on `wsCompatProcedure` +
`serverDatabase` (works in personal mode and inside a workspace; the route
resolves the scope from the document). Procedures: `get`, `set`, `delete`,
`list` (prefix filter, keys ascending). Server failures carry the error code in
the message (TRPC `FORBIDDEN` → `forbidden`, `PAYLOAD_TOO_LARGE` → `too_large`,
`PRECONDITION_FAILED` with `quota_exceeded` → `quota_exceeded`).

Because the router composes a workspace-scoped procedure, add
`apps/server/src/routers/lambda/documentKv.ts` to
`selfhosted/__tests__/fixtures/workspaceScopedRouters.ts` (routerPath
`documentKv`, uses `['wsCompatProcedure']`) — the cross-workspace matrix rescans
the tree and fails on drift.

### `window.storage` API (Claude-compatible shape)

Methods (all return promises, `shared` defaults to `false`; values are strings):

- `get(key, shared?)` → `{ key, value, shared } | null`
- `set(key, value, shared?)` → `{ key, value, shared }`
- `delete(key, shared?)` → `{ key, deleted, shared }` (`deleted: false` when the
  key was absent)
- `list(prefix?, shared?)` → `{ keys: string[], prefix, shared }` (keys starting
  with `prefix`, ascending; `prefix` defaults to `''`)

Errors reject with an `Error` carrying `code` (also in the message): one of
`quota_exceeded`, `too_large`, `forbidden`, or `error` for anything else.
Non-string values are rejected before sending.

### Agent guidance

The page contract reaches the model through the artifacts skill
(`packages/builtin-skills/src/artifacts/content.ts` — §4 Docs HTML Pages plus the manifest
description), the inline-visuals prompt, the activator system role, the `lobehub` skill's
`references/doc.ts` and the `lh doc --file-type` help text. Change these together with the
API, limits or lifecycle.

### Bridge — postMessage between the frame and `HtmlDocumentFrame`

- `HtmlDocumentFrame` gains a `documentId?: string` prop; all three render sites
  pass it (`HtmlPageBody` from the page store, the portal's resolved document
  id, the goal report's `documentId`). Without a `documentId` no bridge is
  installed and the frame gets no `window.storage`.
- The frame document gets a small bridge script injected ahead of the page's own
  scripts (same `srcDoc` handed to `HtmlPreviewIframe`, inserted following the
  same head/body rules the preview wrapper uses so fragments and full documents
  both work). It defines `window.storage` and forwards each call to the parent
  as a request message; the parent answers with a response message matched by
  request id.
- The parent (`HtmlDocumentFrame`) owns the mapping to the tRPC client
  (`lambdaClient.documentKv`, so the active workspace header is used) and
  validates every message: `event.source === iframe.contentWindow` and a
  well-formed request; the document id comes only from the props, never from
  the message. Replies are posted to the frame's content window.
- `HtmlDocumentFrame` reaches the iframe window through `HtmlPreviewIframe`'s
  existing `ref` prop.
- The bridge ships wherever `HtmlDocumentFrame` renders (Docs page, document
  portal, goal report). It does **not** ship in the chat artifact renderer, the
  share app, Canvas, or the goal report fullscreen drawer (`GoalReportFullscreen`
  uses `HtmlPreview`, not `HtmlDocumentFrame`).

### Lifecycle

- Deleting a document cascades its rows (FK).
- Copying a document (`copyToWorkspace`, any duplicate) creates a new document
  id and therefore starts with no KV; copying never copies KV.
- Content edits and document-history restore only touch `documents` /
  `document_histories`; `document_kv` rows are left alone.
- Transferring a document keeps its id and therefore its KV.

## Consequences

- An app-style Docs HTML artifact keeps its data across reloads and sessions,
  in the Docs page, the portal and the goal report.
- Shared values are visible to everyone who can view the page and changeable
  only by editors; each signed-in user also gets a private bucket.
- Bounded storage per value, per document and per user; the limits reject with
  a code the page can branch on.
- Every `window.storage` call is a network round trip through the parent's tRPC
  client (pages await the returned promises, like Claude's API).

## Alternatives

- **localStorage / IndexedDB in the frame** — rejected: opaque sandboxed origin
  (no `allow-same-origin`), tied to one browser profile, no sharing, no quota
  control.
- **JSON blob on `documents.metadata`** — rejected: every KV write would contend
  with document updates/history, be visible in document metadata and agent
  context, and give no per-key listing or quotas.
- **One JSON blob row per (document, scope, user)** — rejected: no per-key
  semantics, every write rewrites the whole map, key/size quotas and `list`
  become approximations.
- **Bridge in `InlineHtmlPreview` so chat artifacts get it too** — rejected:
  chat artifacts have no persisted document identity or permissions; v1 is Docs
  HTML documents only.

## Revisit if

- Personal quota should be per document rather than per user, or the numbers
  need to change.
- Chat artifacts or Canvas need persistence of their own.
- Pages need values larger than 64 KB or non-string values.
- Other document types (not `custom/html`) need `window.storage`.
