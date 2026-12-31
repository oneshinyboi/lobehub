# LobeHub native desktop (MyGo) — programme spec

Sequel to the completed Desktop performance epic (archived at
`.loop/archive/spec-desktop-performance.md`).

Decisions: 029 (direction), 030 (foundation; spike gate passed 2026-12-31), 032 (lobe-mygo
fork), 033 (webview harness + input gaps).
Designs: `.loop/design/native-foundation.md`, `native-go-app.md`, `ui-parity-mygo.md`,
`spikes-native-foundation.md`.

## Outcome

A native LobeHub desktop app (`apps/desktop-mygo`, Go + MyGo) reaches feature parity with the
Electron desktop app (`apps/desktop`) — the same server (cloud or self-hosted), the same
accounts, workspaces, agents, chats, pages, knowledge and device features — with native UI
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

## After P0

P1 chat core · P2 agents / knowledge / docs / memory · P3 device layer (the 306 IPC endpoints
in Go, browser tool, terminal, MCP, gateway, capture) · P4 long tail (tasks, automations,
eval, stats, dashboards, goals, 37 settings sections, hotkeys) · P5 parity ledger closes.

## Open questions

None blocking. Decided 2026-12-31: forks under `oneshinyboi`; separate loops per fork repo;
app identity reuses `com.lobehub.lobehub-desktop` (dev builds use a separate dev data dir);
Linux-only verification; test sign-in credentials in the credential store.
