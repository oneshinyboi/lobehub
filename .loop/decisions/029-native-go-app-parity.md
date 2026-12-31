# 029 — Native LobeHub desktop in Go/MyGo: native UI everywhere, the system webview only for web pages

Status: superseded by 030 (2026-12-30) — direction kept; framework chosen after the full survey
Date: 2026-12-30
Supersedes: 028

## Context

Definition settled with the user (2026-12-30): *"native means WebKitGTK for the agent
browser and anything that needs to render a webpage, native for everything else."*
So: a Go desktop app drawn with MyGo native UI and lobe-mygo components, where a system
web view (`ui.WebView`: WebKitGTK on Linux, WKWebView on macOS, WebView2 on Windows) is
a **leaf** used only when the content is a web page.

What has to be reproduced, measured on this checkout (2026-12-30):

| Surface | Count |
| --- | --- |
| Distinct route paths in `src/spa/router/*` | ≈ 200 |
| Files under `src/routes` | 981 (411 `page.tsx` / `index.tsx`) |
| Feature directories under `src/features` | 216 |
| Settings sections (`src/features/Settings/*`) | 37 |
| Client service modules (`src/services/*.ts`) | 141 |
| Server routers (`apps/server/src/routers/lambda`) | 156 files; tRPC + superjson at `/trpc/lambda`, `/trpc/async`, `/trpc/tools`, `/trpc/mobile`; public REST in `packages/openapi/openapi.yml`, 322 paths |
| Desktop main process to rebuild locally in Go | ~49.5k lines, ~60 controllers, **306 `@IpcMethod`** endpoints, 5 native Node modules (`node-pty`, `node-screenshots`, `get-windows`, `font-list`, `node-datachannel`) |
| Web-page surfaces (the webview budget) | in-app/agent browser (`BrowserSidebarCtr` 708 + `BrowserControlCtr` 718 + `BrowserWindowsCtr`, renderer `browserWebviewRegistry.ts` — Electron `<webview>` guests with partition, `capturePage`, `sendInputEvent`), HTML artifact/document preview (`src/components/HtmlPreview` → `HtmlDocumentFrame`, 32 `iframe` uses), MCP-App UI (`InlineMcpAppView`), OAuth/connector login window (`ConnectorOAuthCtr`) |

MyGo v0.10 gives the substrate: native `ui` components (rich-text editor, code editor, diff
viewer, streaming markdown, charts, data tables), plugins (sqlite, terminal, screencapture,
automation, updater, permissionflow, lottie), `ui.WebView` embedded web views inside native
windows, typed Go↔TS binding for web content, an automation socket + `mygo-automation`
CLI for agents, and phone targets. lobe-mygo gives the Lobe UI design language (70+
components; its own TODO still lacks Table/ProTable, Tree, CodeEditor, CodeDiff,
HtmlPreview, Mermaid/LaTeX — fill gaps in lobe-mygo, not with webviews).

### Framework choice (2026-12-30 — field opened to any native framework; Qt ruled out by the user)

Criterion: balance of **most complete experience · easiest to port · best performance**.
Surveyed state as of 2026-12: Flutter 3.47 (Dart), Compose Multiplatform 1.13 (Kotlin/JVM),
Avalonia 12 (.NET), MyGo 1.0-beta (Go), Rust (gpui 0.3 + gpui-kit 1.2, iced 0.14, Slint).

| Stack | Complete experience | Easiest to port | Performance |
| --- | --- | --- | --- |
| **MyGo + lobe-mygo (Go)** | 95 `ui` component docs — rich-text editor, code editor, diff viewer, streaming markdown, table, tree, chart, command palette, drag-drop…; plugins: sqlite, terminal (libghostty), screencapture (portal/PipeWire), automation, updater, preferences, websocket, fetch; tray/menus/shortcuts/notifications/deep links/IME/accessibility; `ui.WebView` with `Page` API (Eval, CapturePage) | **lobe-mygo is the Lobe UI design language already** (tokens from `@lobehub/ui`, 70+ components, Lucide icons) — the largest single multiplier across ~200 screens; the plugin set mirrors the Electron main process one-to-one; 95 component docs + agent skills + `mygo-automation` harness | 34.1 MB at rest (GPUI 33.7), ~9–10 MB example binary, 0.02 % CPU idle, Vulkan/Metal/D3D11 |
| Flutter 3.47 (Dart) | largest ecosystem; Impeller default on desktop since 3.47; **no Lobe kit**; Linux webview fragmented across community WPE/WebKitGTK packages (no first-party); Oct 2026 Linux Impeller jank issue on AMD/Mesa Wayland | widgets ≈ components, but `lobe_flutter` (70+ components, tokens) must be built first; tray/notification/sqlite/terminal from community plugins | ~80–130 MB; Impeller |
| Compose Multiplatform 1.13 (Kotlin/JVM) | stable desktop; Window/Tray/Notification built in; KCEF (Chromium) for webview | closest model to React (composable ≈ component, `remember` ≈ hook); still no Lobe kit; smaller desktop ecosystem | JVM; AppCDS/AOT startup; ~90–130 MB |
| Avalonia 12 (.NET) | mature XAML toolkit; WebView open-sourced in 12 (WPE on Linux) | XAML/MVVM is not React-like; no Lobe kit | good; .NET runtime |
| Rust (gpui + gpui-kit 1.2) | **not thin** (corrected 2026-12-30): gpui core still has no text input of its own, but gpui-kit 1.2 is 75+ components built on gpui-base — Input/Textarea/Editor (rope, tree-sitter, LSP), TextView (Markdown/HTML), DataTable, Tree, Chart, Dock, GridLayout, chat components (Bubble, Message, MessageScroller), Command palette, AccessKit a11y, headless UI integration tests, wasm, JS extension shell; **no built-in** tray/updater/terminal/screencapture/sqlite/webview Page API (Rust crates per feature) | no Lobe design system (build on gpui-base); Rust entity/context model + lifetimes make a 200-screen agent port much harder than Go; webview automation not built in | best raw: GPUI 33.7 MB idle vs MyGo 34.1; GPUI lower input latency (MyGo's own benchmark) |

**Pick: MyGo + lobe-mygo (Go).** It is the only stack where the Lobe design system already
exists, the plugin set covers the Electron main process's hard parts, `ui.WebView` + `Page`
API fits the web-page leaf boundary, and the measured footprint is best-in-class. What we
accept: the framework is weeks old (1.0-beta; lobe-mygo pins v0.10.0) → **pin the version**;
lobe-mygo's TODO gaps (Table/ProTable, Tree, CodeEditor, CodeDiff, HtmlPreview) are wrappers
over `ui` components that already exist (table, tree, code-editor, diff-viewer) — a styling
job on our critical path, not a from-scratch build.

Runner-up: **Rust + gpui-kit 1.2** (correction, 2026-12-30 — gpui-kit's Input and 75+
components invalidate the earlier "gpui has no text input, thin ecosystem" line). It beats
Flutter for this app (chat components, DataTable, LSP editor, Markdown/HTML TextView,
AccessKit a11y, headless input tests, 24.1k stars, proven at Longbridge). It loses to MyGo on
the two things that dominate a 200-screen agent-driven port: no Lobe design system, and no
built-in desktop suite (tray/updater/terminal/screencapture/sqlite/automation/webview Page
API); plus Rust's borrow/entity model makes each screen's port slower. **If maturity is
weighted above port ease, gpui-kit is the pick.**

## Decision

Build a **new Go/MyGo native desktop app** in this repo (`apps/desktop-mygo`, its own Go
module; `apps/desktop` Electron stays the reference until parity closes), on five rules:

1. **Native UI first.** Every app screen is Go + lobe-mygo. The screen tree mirrors
   `src/spa/router`, so the parity ledger maps 1:1. The webview is never used to "get a
   screen working".
2. **Webview is a leaf.** `ui.WebView` is used only for web-page content: agent-browser
   tabs, HTML artifacts and document previews, MCP-App UI, OAuth/connector login pages —
   third-party pages loaded `Untrusted`. Each is a native pane with a native toolbar.
3. **Same server, same data.** The app is a client of the existing LobeHub server (cloud
   or self-hosted), same auth, same API. The data layer is **generated, not copied**:
   - REST → Go from `packages/openapi/openapi.yml` (oapi-codegen);
   - app-internal calls → a Go tRPC client (superjson) whose procedure contracts are
     generated from `apps/server/src/routers` (zod → JSON Schema → Go structs);
   - catalogs → `go:embed` assets generated from the TS sources of truth: `locales/*`
     JSON, model-bank, builtin-tool manifests, agent templates, emoji/icons. CI fails on
     drift.
4. **Local capabilities in Go.** Re-express the 306 IPC endpoints' behaviour in Go
   services + MyGo plugins: local files and working directories, SQLite
   (`plugins/sqlite`), terminal (`plugins/terminal`), MCP stdio servers, CLI agents
   (Claude Code / Codex), browser control driving the webview panes, gateway client,
   device streaming (Go WebRTC), screen capture (`plugins/screencapture`), updater,
   tray/menus/shortcuts, notifications, deep links, OAuth callback.
5. **Parity is a generated ledger, checked against the Electron oracle.** Ledger items
   come from the app's own sources: ≈200 routes, 37 settings sections, 13
   `src/features/Electron/*` dirs, 306 IPC endpoints — each `todo | in-progress |
   verified | dropped(agreed)`. The Electron app runs the same account; a harness walks
   the ledger routes in both apps (Playwright/CDP for Electron, `MYGO_AUTOMATION` socket +
   `mygo-automation` CLI for the native app) and compares screenshots and visible text /
   accessibility tree. Parity at a pinned upstream commit = every item verified.

Sequence: a **walking skeleton first** — S1: sign in → workspace → agent list → open a
chat → send a message → streamed reply in native markdown → one browser tab in
`ui.WebView`. Then vertical slices per domain until the ledger closes.

## Consequences

Easier: a native, single Go binary; no Electron, Node or Chromium; UI and local services in
one language; catalogs and API types come from the repo's own sources; the same Go code can
later target MyGo's iOS/Android hosts; parity has a number that can be driven to zero
remaining items.

Harder — and the honest scale:

- This is a **rewrite of a ~897k-line React product's behaviour** (216 feature dirs), not
  a shell: every screen, state, chart, editor, markdown feature (Mermaid/LaTeX), canvas
  and artboard has to be authored in Go; client state/logic (the 141 service modules and
  the Zustand stores) moves to Go; a tRPC + superjson client is written from scratch; the
  ~49.5k-line main process is rebuilt too. It is a multi-quarter programme run slice by
  slice against the ledger, not a big-bang port.
- **Web-page surfaces run in WebKitGTK on Linux**, not Chromium: HTML artifacts and the
  agent browser will look and behave differently from the Electron app, and the agent
  browser automation surface is MyGo's Page API (`Eval`, `CapturePage`, input) — not CDP:
  device emulation, network interception, Chrome cookie import and guest-viewport tricks
  must be re-created against the webview.
- The parity target **moves upstream** (canary ships daily); parity is only meaningful as
  "against a pinned commit".
- Two desktop apps to maintain while the port is in flight (Electron upstream + the native
  fork app); Electron stays the reference oracle.
- lobe-mygo's own TODO gaps (Table/ProTable, Tree, CodeEditor, CodeDiff, Mermaid/LaTeX)
  are on this programme's critical path for the first data-heavy slices.

## Alternatives

- **028 — MyGo shell over the existing SPA** — rejected by the user the same day (native
  UI wanted for everything except web pages).
- **lobe-mygo-only rewrite without generated contracts/catalogs or a parity oracle** —
  rejected: hand-copied catalogs and an undefined "100 %" means parity can never be
  checked and drifts silently from upstream.
- **Keep Electron (do nothing)** — the only zero-work 100 %-parity option; rejected because
  native is the goal.
- **Hybrid chrome (native sidebar/titlebar + SPA content webview)** — rejected by the same
  definition.

## Revisit if

- the S1 walking skeleton shows lobe-mygo / MyGo native UI cannot render the core chat
  surfaces (streaming markdown, code, tool cards, composer) at acceptable quality on
  Fedora, or
- the webview-backed agent browser cannot reproduce the Electron browser tool's required
  operations through MyGo's Page API, or
- upstream splits a cross-platform core out of the React app (making the port smaller).
