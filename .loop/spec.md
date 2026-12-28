# lobehub-fork — spec: Docs HTML artifacts work like real documents (F-025, F-027)

Completed before this spec (on `main`, must keep working):
- Check synced repositories for changes now — F-024 (decision `018`, design
  `.loop/design/skill-sync-check-now.md`).
- Git sync follow-ups — F-021 delete sync tokens (decision `015`), F-023
  auto-install new skills on a push (decision `016`, design
  `.loop/design/skill-auto-install-on-push.md`).
- Workspace connector on the caller's own personal device — F-022 (decision `017`).
- Forgejo skill backend — F-015–F-019 (`.loop/design/forgejo-skill-sync.md`,
  decisions `011`, `013`).
- Workspace delete — F-020 (decision `014`).
- GitHub skill sync — F-001–F-006 (`.loop/design/skill-git-sync.md`, decisions
  `001`–`003`).
- Self-hosted workspace epic — F-007–F-014 (`.loop/design/selfhosted-workspace.md`).
- Docs listing, links and workspace sharing/permissions for HTML pages — already
  work; do not re-specify.
- The sidebar Works tab already lists the HTML documents (existing Works
  surface). F-026 (agent ↔ Docs binding in the conversation's Documents tab) was
  scrapped on 2026-12-28 in favour of it; decision `020` is superseded and
  F-026 is blocked in the ledger — do not build it.
- The medium-choice rule from commit `6a83f99a4e` (artifacts skill +
  `inline_visuals` + Canvas description route document-shaped results to a Docs
  HTML page) — keep it unchanged.

## Outcome

After this ships, a Docs HTML artifact (a `custom/html` document) works like a
real document in personal and workspace spaces: the page view scrolls properly
with comments in their place, and an app-style artifact can keep its data across
reloads through `window.storage` (per-document KV). Everything Docs pages
already do (listing, links, General access, member permissions, edit lock,
comments) and the existing Works tab listing keep working.

## Users

- Anyone reading or sharing a Docs HTML page, in personal space or as a
  workspace member.
- Anyone building an app-style Docs HTML artifact whose state must survive a
  reload.

## Constraints

- Workspace HTML page layout: the HTML frame gets its full content height, the
  page scrolls, and likes + comments sit below the page at natural height
  (personal and workspace, comments panel closed or open).
- Persistent storage (decision `019`, settled): per-document KV
  (`document_kv` table: `document_id` FK cascade, `scope shared|personal`,
  `user_id ''` for shared, `key`, `value` text, unique
  `(document_id, scope, user_id, key)`) + a `window.storage` API
  (`get`/`set`/`delete`/`list(key, shared?)`, `shared=false` default,
  Claude-compatible shape) served through a postMessage bridge in
  `HtmlDocumentFrame` (event.source check, documentId from props) + a new tRPC
  router `documentKv`. Read = view; shared write = edit; personal = own rows.
  Quotas 64 KB/value, 2,000 keys + 5 MB per doc shared, 500 keys + 1 MB per
  user personal; error codes `quota_exceeded` / `too_large` / `forbidden`. Doc
  copy starts empty; content edits and history restore leave KV alone. The
  bridge ships everywhere `HtmlDocumentFrame` renders (Docs page, document
  portal, goal report) but not the chat artifact renderer, share app or Canvas.
- v1 scope: Docs HTML artifacts (`custom/html`) only. The accepted defaults —
  shared write = editors only, the quota numbers, the `window.storage` name,
  HTML docs only — are settled, not reopened.
- One feature in flight; loop lands on `main`. No new locale keys are needed
  (no user-facing copy is added); any copy added must follow en-US + zh-CN.

## Non-goals

- Rebuilding docs listing, links, sharing, General access, member permissions,
  edit lock or comments.
- Agent ↔ Docs binding, auto-association on agent-created pages, the
  conversation Documents tab, or an `associateDocument` tool — F-026 was scrapped
  on 2026-12-28 (decision `020` superseded); the sidebar Works tab already shows
  the HTML documents. Do not add any of it.
- Persistent storage for chat artifacts, Canvas, the share app or non-HTML
  documents; binary/large values; cross-document storage.
- Changing the `lh doc` CLI, the `document.createDocument` API shape, or the
  artifacts medium-choice rule.

## Acceptance (epic)

- A tall Docs HTML page in a workspace (and personal space) shows its whole
  content in the frame and the page scrolls down to the likes and comments; the
  comments block no longer takes half the view; with the comments panel open or
  closed the layout still works; rich-text pages, listing, links, General
  access, member permissions, edit lock and comments keep working.
- A Docs HTML page's app data survives reload through `window.storage`: shared
  keys readable by viewers and writable only by editors, personal keys per
  user; value > 64 KB → `too_large`; key/size quotas → `quota_exceeded`;
  no access → `forbidden`; deleting the page removes its KV; copying the page
  starts empty; editing or restoring its content leaves KV intact; the chat
  artifact renderer, share app and Canvas do not get `window.storage`.
- Everything from earlier epics keeps working, including the sidebar Works tab
  listing HTML documents.

## Features

- F-025 Docs HTML page layout: full-height frame and a scrolling page (workspace
  + personal).
- F-026 ~~Agent ↔ Docs page association: auto-associate agent-created Docs pages
  and an `associateDocument` tool function with guidance.~~ **Scrapped (blocked in
  the ledger, decision `020` superseded)** — the sidebar Works tab already shows
  HTML documents.
- F-027 Docs HTML artifact persistent KV storage: `document_kv` table +
  `documentKv` router + `window.storage` bridge in `HtmlDocumentFrame`.

## Design and decisions

- `.loop/decisions/019-docs-html-kv-storage.md`
- `.loop/decisions/020-agent-docs-page-association.md` (superseded — not to implement)
- `.loop/design/docs-html-artifacts.md`

## Follow-up (after the epic)

- `.loop/decisions/021-html-page-scroll-restore.md` — F-028: a Docs HTML page's
  remembered scroll offset restores short after an in-place document switch
  (found by the F-025 evaluator; not part of F-025's contract). Small
  `src/features/PageEditor` bug fix; every epic invariant above still applies.
- `.loop/decisions/022-agent-read-never-rewrites-docs-html.md` — F-029: reading
  a Docs HTML page through the agent documents tool (`lobe-agent-documents`
  `readDocument` → `getDocumentSnapshotById` / `getDocumentSnapshotByFilename`)
  must not empty the page. An agent document binding can point at a
  `custom/html` document, whose `editorData` is null by design; `attachLiteXML`
  treated the HTML body as stale Markdown, parsed it to an empty snapshot and
  persisted that "repair" onto the shared `documents` row (observed in the cayze
  workspace on 2026-12-28). The read must return the page's HTML untouched, and
  a Markdown-derived snapshot that collapses non-empty content to empty must
  never be persisted.

### F-029

After this ships, an agent reading a Docs HTML page through its agent documents
sees the page's HTML and the page keeps its content, while Markdown documents
keep their existing snapshot repair and the page still renders and edits as
before.

- The system shall return a `custom/html` document unchanged from the agent
  document snapshot read (stored HTML content, no LiteXML, no `editorData`
  rewrite) whenever the agent-documents tool reads that binding.
- If a Markdown-derived recovery snapshot would be empty while the stored
  content is non-empty, then the system shall keep the stored content and
  persist nothing.
- While the document is Markdown, the system shall still repair missing/stale
  editorData from Markdown, persist it through the conditional update and return
  LiteXML.
