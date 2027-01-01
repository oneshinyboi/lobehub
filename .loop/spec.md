# LobeHub native desktop (MyGo) — programme spec

Sequel to the completed Desktop performance epic (archived at
`.loop/archive/spec-desktop-performance.md`).

Decisions: 029 (direction), 030 (foundation; spike gate passed 2026-12-31), 032 (lobe-mygo
fork), 033 (webview harness + input gaps).
Designs: `.loop/design/native-foundation.md`, `native-go-app.md`, `ui-parity-mygo.md`,
`spikes-native-foundation.md`.

## Origin (user story)

Late 2026-12-30, after the Desktop performance epic (decisions 023–027), the user asked:
"look at the codebase and determine the best way to achieve a native lobehub application
with 100% feature parity compared to the desktop one" — pointing at lobehub/lobe-mygo.
What prompted it: the Electron desktop app is resource-hungry (30 processes, ~3.9 GB RSS,
7.7 GB of 8 GB swap in use — decision 023) and "can we drop Electron for a native renderer
or the system web view?" was on the table.

The user's ground rules, set while it was scoped:
- "native means WebKitGTK for the agent browser and anything that needs to render a
  webpage, native for everything else" (029);
- any native framework, any language — the one offering "the most complete experience, the
  easiest to port, and the best performance", balanced; Qt excluded (029, 030);
- a fork of lobe-mygo (not MyGo) if the UI kit has gaps against the Electron app (032);
- trusted pointer input in the agent browser is an accepted gap (033).

Parity is three things, **all equally important** (user, 2027-01-01): **feature parity, UX
parity and UI parity** — the same capabilities, the same flows and the same look; UX and UI
parity are a big part of this programme, not an afterthought to feature parity.

UI parity is judged against LobeHub itself — its source and the running app: the goal is the
specification and the contract is a brief (the goal outranks the contract); the workers map
what LobeHub does for the feature themselves before building and before judging (decision 034,
`.loop/design/ui-parity-workflow.md`).

## Outcome

A native LobeHub desktop app (`apps/desktop-mygo`, Go + MyGo) reaches **feature, UX and UI
parity** — all equally important — with the Electron desktop app (`apps/desktop`): the same
server (cloud or self-hosted), the same accounts, workspaces, agents, chats, pages,
knowledge and device features, the same flows and the same look — with native UI
everywhere except the web-page leaves (agent browser tabs, HTML preview, MCP-App UI,
connector OAuth), which use the system webview (`ui.WebView`).

## Users

LobeHub desktop users on Linux (verified here), macOS and Windows: people who chat with
agents, manage agents/knowledge/docs, use device features (local files, terminal, MCP,
browser tool) and sync with a LobeHub server.

## Constraints

- Electron (`apps/desktop`) stays in the tree as the parity oracle and keeps working; the
  web app and its tests are untouched unless a feature says otherwise.
- Parity target: the Electron desktop feature set in this checkout; the parity ledger lives
  under `apps/desktop-mygo/parity/` (decision 030).
- MyGo pinned by tag (`v1.0.0-beta.19` at programme start); MyGo core changes go upstream
  first, carried through the thin fork via `replace` only while a PR is open (031). The UI
  layer is our lobe-mygo fork on MyGo 1.0 (032).
- Harness: all GUI checks run in a private headless niri desk (`niri-computer-use desk start
  agent`), never on the operator's desktop. Native UI is driven by `mygo-automation`; a
  `ui.WebView` leaf is reached through the MyGo-fork patch P1 (033).
- No OS-level input injection; trusted pointer input in the agent browser is a known gap;
  `setViewport` is approximated by zoom (033).
- Verified in the parity ledger means verified on this Linux desktop; macOS/Windows code is
  written per-platform and CI-compiled only.
- Test server: `https://chat.veryshiny.net`; any server URL stays configurable. Test sign-in
  uses the stored `chat.veryshiny.net test credentials` (credential store; never in files or
  chat).
- No server changes; no changes to existing TS/JS features outside what a feature touches.
- Source and test files stay at or below 1200 lines; Go code passes gofmt, go vet, go test.
- Prefer existing, well-maintained Go libraries over hand-written code when they satisfy the
  outcome; make implementation life easy, but never at the cost of the outcome (user rule,
  2026-12-31).

## Non-goals

- Replacing `apps/desktop` in this programme (cutover is a separate decision).
- Changing server APIs, the web SPA, or the Electron app.
- OS-level input injection or WebDriver automation mode.
- Packaging, installers and code signing (a later feature; dev builds run from source).

## Assumptions

- A1 The operator's GitHub account owns the forks `oneshinyboi/mygo` and
  `oneshinyboi/lobe-mygo`; fork work runs in those repos' own loops (decisions 031/032).
- A2 The first app feature opens a window and renders the shell without server or auth.
- A3 Go 1.27 and the MyGo v1.0.0-beta.19 module cache are present on this machine.
- A4 Same loop agents (Loop Planner/Implementer/Evaluator); worktrees under `.loop/worktrees`.
- A5 The native app is its own Go module under `apps/desktop-mygo`; the web repo's bun/vitest
  gates are not involved.

## P0 — foundation (F-047 …)

1. F-047 desktop shell: `apps/desktop-mygo` opens the LobeHub window.
2. Contracts: generated Go REST v1 client + tRPC types/superjson client; catalogs; parity
   ledger generator; drift gates.
3. Sign-in: OIDC via system browser + poll, token in the OS keychain, server selection.
4. S1 walking skeleton: sign in → workspace → agent list → chat → streamed native markdown
   → one `ui.WebView` browser tab.

## P1 — chat core

Topics and history (sidebar conversation list per agent; new / rename / delete / pin; history
load and pagination; working indicators) · streaming engine (SSE from /webapi/chat, stop,
resume, errors) · full composer (attachments, slash commands, @ mentions, model switch,
reasoning effort) · message rendering (markdown, reasoning block, citations, generic
tool-call cards, error bubbles) · message actions (copy, edit & resend, delete, regenerate,
branch, translate, TTS) · conversation branching · per-agent model select and workspace
model settings. Defaults: model switch in P1, provider/API-key management in P2; one generic
tool-call card in P1, bespoke tool renderers later; math/Mermaid rendering when the markdown
slice needs it.

## P2 — agents, knowledge, docs, memory

Agents (list/home; create/edit: system prompt, opening message, model params, tags, avatar;
duplicate/delete; visibility; agent settings page) · agent skills and knowledge bindings ·
knowledge bases (create/list, document upload, chunking/embedding status, RAG settings,
retrieval) · files and resource library (upload, list, preview, parse status) · pages and
documents (tree/explorer, page editor, agent document pages) · memory (settings, entities and
rules, auto-memory). Connectors / MCP / plugin settings screens are P2; their device
execution is P3. Agent groups, channels/bots, eval, automations, share, marketplace are P4.

## P3–P5

P3 device layer (the 306 IPC endpoints in Go, browser tool, terminal, MCP, gateway, capture)
· P4 long tail (tasks, automations, eval, stats, dashboards, goals, 37 settings sections,
hotkeys, share, marketplace) · P5 parity ledger closes.

## Open questions

None blocking. Decided 2026-12-31: forks under `oneshinyboi`; separate loops per fork repo;
app identity reuses `com.lobehub.lobehub-desktop` (dev builds use a separate dev data dir);
Linux-only verification; test sign-in credentials in the credential store.
