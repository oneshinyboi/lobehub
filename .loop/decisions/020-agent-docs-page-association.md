# 020 — Agent-created Docs pages attach to the agent (auto-associate + associateDocument tool)

Status: superseded (2026-12-28) — scrapped before implementation; F-026 is blocked in the ledger.
The sidebar Works tab already shows the HTML documents (existing Works surface), so no
agent↔Docs binding, auto-association or `associateDocument` tool is added. The record below is
kept for history only and is not a decision to implement.

## Context

A Docs HTML page created from a conversation (e.g. the agent runs
`lh doc create --file-type custom/html -F <file>` in its shell, per the guidance
shipped in commit `6a83f99a4e`) is a `documents` row in Docs — it is listed in
Library → My docs and can be opened/shared — but it has no `agent_documents`
binding, so the conversation's Documents tab
(`WorkingSidebar/ResourcesSection/AgentDocumentsGroup` → `agentDocument.listDocuments`)
stays empty. The agent also cannot find the page with `listDocuments` /
`readDocument` in later turns.

The binding path already exists and is used by web browsing:
`agentDocument.associateDocument({ agentId, documentId })`
(`apps/server/src/routers/lambda/agentDocument/toolDocuments.ts`, guarded by
`assertCanBindAgentDocument`) → `AgentDocumentsService.associateDocument` →
`AgentDocumentModel.associate` (`packages/database/src/models/agentDocuments/agentDocument/creation.ts`)
inserts an `agent_documents` row with `policyLoad: PolicyLoad.PROGRESSIVE` by
default. No builtin tool function, CLI command or OpenAPI route exposes it.

Manually confirmed target state: binding `docs_6bmx3GhNBGPr2OI6` to agent
`agt_iNWjZN33ZZCj` (Konata) makes the page list in the conversation's Documents
tab; the document stays in Docs.

## Decision

Do both — automatic attachment for pages the agent creates in a run, and an
explicit tool function for existing pages.

### 1. Auto-associate a Docs document created in an agent run

In the `document.createDocument` procedure path (`apps/server/src/routers/lambda/document.ts`,
next to `registerRunDocumentWork`): when the input carries an `operationId` that
resolves to a **running, caller-owned** operation, bind the created document to
the run's agent after the document exists:

- agent = the root operation's `agentId` (walk `parentOperationId` with the same
  root walk `registerRunDocumentWork` uses; fall back to the writing
  operation's `agentId`); skip when neither is set;
- `AgentDocumentModel(db, userId, workspaceId).associate({ agentId, documentId })`
  in the caller's scope, i.e. the default **progressive** policy — the page is
  listed (`<agent_documents_index>` row and the Documents tab) and is **not**
  injected into the model context until `readDocument` is called;
- best effort: an association failure is logged and never fails the document
  creation (same posture as the Work attribution beside it);
- only on creation, not on `updateDocument` (editing an existing page must not
  silently bind it).

`lh doc create` already passes `operationId` from `LOBEHUB_OPERATION_ID`, so a
Docs HTML page created by an agent in a conversation is attached without any
extra call. `document.createDocuments` (batch) is not changed.

### 2. `associateDocument` in the `lobe-agent-documents` builtin tool

Add a new agent tool function `associateDocument` (`AgentDocumentsApiName.associateDocument`):

- argument `documentId` (the `docs_…` id of the Docs page; accept `id` as an
  alias), required. `documentId` is what `lh doc create` prints, what a Docs URL
  carries and what `listDocuments` returns in `documentId`.
- server runtime and client executor both call the existing
  `associateDocument(agentId, documentId)` on `AgentDocumentsService` /
  `agentDocumentService` with the calling agent's id; the tool returns success
  with `{ agentDocumentId, agentId, documentId }` (and a formatted message that
  the page is now attached, still lives in Docs, is listed in the documents index
  and can be read with `readDocument`);
- an unknown or inaccessible document id (empty binding id) is a tool failure
  ("No document found for that documentId in this scope. Nothing was bound.");
  binding an already-bound document is idempotent (returns the existing binding);
- `associateDocument` joins the executor's list-mutating APIs so the client
  documents list refreshes after the call;
- share visitors do not get the function (`AGENT_SHARE_DOCUMENT_API_NAMES` stays
  without it);
- manifest description + `systemRole.ts` guidance + core capability list explain
  when to use it: page created through another path in this conversation, or the
  user asks to attach an existing Docs page; it binds in place and does not move
  or copy the document. Keep the existing medium-choice rule from commit
  `6a83f99a4e` unchanged, and add one sentence to the artifacts skill's Docs
  bullet that a Docs page created in a conversation is attached to the agent
  and auto-appears in the conversation's Documents tab.

### 3. Load policy stays progressive

Both paths use `associate()`'s default `policyLoad: 'progressive'`. The binding
is listed (documents index + Documents tab), never auto-injected — a large HTML
page must not enter the context on its own. No `always` binding is created by
this feature.

### 4. Out of scope for v1

- No CLI command (`lh doc associate`) and no OpenAPI route for associating a
  document; revisit if an agent or external client without this tool needs it.
- No change to the existing `agentDocument.associateDocument` procedure's access
  rules, to web browsing's existing associate call, or to the agent-share
  document permissions.
- No auto-association on `updateDocument`, notebook documents, or document
  creation that carries no operation id.

## Consequences

- Any Docs HTML page an agent creates in a conversation appears in the
  conversation's Documents tab and the agent's own document tools, while staying
  in Docs (Library → My docs unchanged, no copy).
- An agent asked to attach an existing Docs page can do so in one tool call.
- Context cost is one index row per attached page, not its HTML body.
- A page created outside a run (user-authored, another agent) stays unbound
  until someone asks the agent to attach it.

## Alternatives

- **Only the tool function** — rejected: the common path (`lh doc create` from
  the agent's shell) would produce an unattached page unless the model remembers
  a second call; that is the bug being fixed.
- **Only auto-association** — rejected: existing pages (created before this
  feature or by the user) could never be attached by the agent.
- **Change the `document.createDocument` API to always bind to some agent** —
  rejected: a document may be created by a user or outside any agent run.
- **Bind with `policyLoad: 'always'`** — rejected: a large HTML page would be
  injected into context on every step.

## Revisit if

- An external/CLI surface needs to associate documents.
- Group/member runs need per-member bindings rather than the root run agent.
- Pages created by other paths (notebook, imported files) should auto-attach too.
