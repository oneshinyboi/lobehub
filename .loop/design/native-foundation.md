# Design — native Go/MyGo LobeHub desktop: the foundation

Companion to decision 030. Numbers measured on this checkout, 2026-12-30.

## 1. What must exist

| Surface | Evidence |
| --- | --- |
| Server contract | 322 REST v1 paths (`packages/openapi/openapi.yml`, 103k lines) and 156 tRPC lambda router files; the SPA makes ~1,523 tRPC service calls; protocol: superjson + batch + SSE over `/trpc/{lambda,async,tools,mobile}` |
| UI | 8,603 non-test TS/TSX files (~897k lines), 216 feature dirs, ~200 route paths, 37 settings sections, 981 files under `src/routes` (411 page/index), 141 top-level service modules |
| Catalogs | 18 locale dirs, 47 `builtin-tool-*` packages (each with a React tool-result renderer), model-bank providers/models |
| Device (Electron main) | ~49.5k lines, 59 controller files, 306 `@IpcMethod` endpoints, 5 native Node modules (node-pty, node-screenshots, get-windows, font-list, node-datachannel) |
| Web-page leaf | in-app/agent browser (`<webview>` guests), HTML artifact/document preview (32 iframe uses), MCP-App UI (`InlineMcpAppView`), connector OAuth windows |

Daily driver: Niri 26.12 on Wayland, XWayland :0, AMD RX 9070 (RDNA4), xdg-desktop-portal (gnome/gtk backends), AT-SPI. Go, Rust, .NET, Java toolchains present; no Flutter, no kotlinc.

## 2. Stack and boundaries

- App: Go module `apps/desktop-mygo` (MyGo 1.0-beta pinned, `lobe-mygo` for Lobe UI components, tokens generated from `@lobehub/ui` 6.15.2).
- Native: everything that is not a web page. Chat, markdown streaming (ui/markdown: CommonMark + GFM + math + streaming reveal), rich text editor, code editor/diff, tables, trees, charts, command palette, shortcut recorder, token field (mentions), lists (virtualized), dialogs, tray, menus, notifications.
- Webview leaf (MyGo `ui.WebView`, WebKitGTK on Linux, WKWebView, WebView2): only (a) agent/in-app browser tabs, (b) HTML artifacts and HTML document preview, (c) MCP-App UI (untrusted), (d) connector/OAuth login pages. Rule: a webview is allowed only when the content is third-party or user-authored HTML/DOM; no app screen, no markdown, no code is ever a webview.
- Webviews are Go-controlled: navigation policy, permissions, downloads, per-tab cookie partitions; the browser tool drives the same panes through MyGo's `Page` API (Eval, CapturePage, input).

## 3. Repo layout and codegen

```
apps/desktop-mygo/           Go module (MyGo app)
  cmd/lobehub-desktop/       main: app lifecycle, windows, menus, tray, deep links
  internal/app/              boot, config, auth, server selection, theme, i18n
  internal/api/              generated REST (oapi-codegen) + tRPC client and types
  internal/routes/           route table mirroring src/spa/router
  internal/features/<domain>/  screens + state (signals) + services
  internal/ui/               Lobe composites over lobe-mygo + mygo ui (shell, message, tool cards)
  internal/device/           local capabilities (ex-Electron main), one package per domain
  internal/browser/          web-page leaves: tabs, Page API, overlay/picker scripts
  assets/                    go:embed catalogs (locales, model-bank, tool manifests, templates)
scripts/native/              TS codegen (runs in the monorepo, CI drift check)
  gen-openapi.ts             openapi.yml -> Go client (REST v1)
  gen-trpc.ts                router zod schemas -> JSON Schema -> Go types + procedure table
  gen-catalog.ts             locales, model-bank, tool manifests, templates -> assets
  gen-ledger.ts              routes/settings/ipc/tool packages -> parity ledger
```

Rules: REST is primary (versioned, 322 paths cover agents, topics, messages, files, knowledge, memory, MCP, models, providers, tasks, eval, documents, dashboards, goals, projects, notebooks, widgets, workspaces). tRPC covers what REST does not (app-internal calls, SSE streaming chat). A Go tRPC client implements superjson + batch + SSE; procedures the app calls get generated types from zod; whatever the generator cannot express is hand-written and listed. CI fails when generated output differs from committed output.

## 4. Data layer

- Auth: OIDC via system browser + poll, as AuthCtr does today (`/oidc/auth` -> `/oidc/callback/desktop`); tokens in the OS keychain. Connector OAuth opens a webview.
- Client: one HTTP layer: base URL (cloud or self-hosted), session, error envelope mapping (tRPC error -> typed), retries, offline queue (no).
- Streaming: SSE for chat (`httpSubscriptionLink`), reconnection, resumable message stream.
- Uploads: multipart to `/api/v1/files`, progress, image paste/drag-drop.
- Local data: SQLite (MyGo sqlite plugin) for local records + settings; file cache.

## 5. UI architecture

- Routes mirror `src/spa/router` 1:1 (same paths => the parity ledger maps by key). Left sidebar, top bar, tabs, popups as in the desktop layout.
- State: per-domain Go structs holding `ui.Signal`s; one store per SPA zustand slice family; services mirror `src/services`.
- Design system: lobe-mygo components where they exist; app composites (Message, ToolCard, ChatInput, ModelSelect, ...) in `internal/ui`; missing lobe-mygo wrappers (Table/ProTable, Tree, CodeEditor, CodeDiff, HtmlPreview) are built on the existing `mygo ui` components (table, tree, code editor, diff viewer).
- i18n: `locales/<locale>/*.json` (i18next) -> generated MyGo ARB catalogs (ICU) per locale, embedded; same keys as the web app.
- Accessibility: MyGo builds the a11y tree on demand (VoiceOver/Orca/NVDA); every custom widget gets Role/Label; `ui.Tester` asserts by role/name.
- Shortcuts: central hotkey registry mirroring `src/features/Hotkey`; recorder via ui shortcut-recorder. On Wayland, global shortcuts go through the GlobalShortcuts portal (MyGo implements it) — check Niri support in the spike.

## 6. Device layer (Electron -> Go)

| Electron | Go / MyGo |
| --- | --- |
| LocalFileCtr, ShellCommandCtr, GitCtr, WorkspaceCtr | os/fs, os/exec, git, fsnotify |
| LocalDatabaseCtr (SQLite local_records) | sqlite plugin |
| TerminalCtr | plugins/terminal (libghostty-vt) + pty |
| McpCtr, McpInstallCtr | MCP stdio client/manager in Go |
| HeterogeneousAgent* (Claude Code/Codex) | spawn external CLIs; Go ports of the protocol/session pieces |
| BrowserControlCtr, BrowserSidebarCtr, BrowserWindowsCtr | internal/browser + ui.WebView + Page API; overlay/picker JS ported |
| GatewayConnectionCtr + gateway* | Go WebSocket client (port of packages/device-gateway-client) |
| StreamingCtr (WebRTC) | pion/webrtc |
| ScreenCaptureCtr, AuvCtr (computer use) | plugins/screencapture (portal+PipeWire) + native overlay; input injection |
| NotificationCtr, MenuCtr, TrayMenuCtr, ShortcutCtr, TabPreviewCtr | MyGo app: notifications, menus, tray, global shortcuts, tab preview |
| UpdaterCtr, RendererOtaCtr | updater plugin; renderer OTA disappears |
| AuthCtr, ConnectorOAuthCtr | OIDC + webview |
| NetworkProxyCtr | Go transport proxy |
| ImessageBridgeCtr, CompletionSoundCtr, BinaryCtr, CliCtr, OpenInAppCtr, DevtoolsCtr, RemoteServer*, SystemCtr | Go ports; Devtools -> MyGo inspector/automation |

## 7. Parity ledger and oracle harness

- `scripts/native/gen-ledger.ts` derives items from the upstream tree: ~200 route paths, 37 settings sections, 306 IPC endpoints, 47 tool renderers, 13 desktop-only feature dirs. Ledger `apps/desktop-mygo/parity/ledger.json`: `{id, surface, status: todo|in-progress|verified|dropped, owner, evidence}`.
- CI regenerates and fails on new upstream items without ledger entries; parity = verified / total at a pinned upstream commit.
- Oracle: Electron desktop (Playwright/CDP) vs native app (MyGo automation socket `MYGO_AUTOMATION` + `mygo-automation` CLI; in-process `ui.Tester` for component tests). Compare visible text + a11y tree per route, screenshots as artifacts.
- Every `verified` item carries evidence (screenshot pair, test name).

## 8. Verification and delivery

- Unit: `ui.Tester` (headless, by role/name). E2E: `internal/e2e` style; automation plugin for cross-process agents; wasm build (`GOOS=js GOARCH=wasm`) lets CI screenshot native UI in a browser.
- CI: Linux GUI tests in container with WebKitGTK + Xvfb (MyGo's own harness), contract drift checks, ledger check.
- Packaging: `mygo build` (dmg/app, exe/installer, deb/rpm/PKGBUILD/AppImage), updater plugin with native update window, deep links (`lobehub://`).
- MyGo version pinned; upgrades are their own feature with a re-run of the parity smoke.

## 9. Phases

- P0 foundation: skeleton app, codegen (REST, tRPC, locales, catalogs, ledger), auth, shell, S1 walking skeleton (sign in -> workspace -> agent list -> chat -> streamed native markdown -> one `ui.WebView` browser tab), automation harness.
- P1 chat core: topics, message actions, model/provider switch, uploads, artifacts preview.
- P2 agents/workspace: agent CRUD, groups, labels, knowledge, docs/pages, memory, library, marketplace.
- P3 device: files/working dir, terminal, MCP stdio, CLI agents, browser control, gateway, capture, streaming.
- P4 long tail: tasks, automations, inbox, channels/bots, eval, stats, dashboards, goals, projects, notebooks, widgets, workspaces, 37 settings sections, hotkeys, trash, skills, webhooks.
- P5 close ledger.

## 10. Spikes (timeboxed; kill criteria)

1. **MyGo on this machine** (1 day): window on Niri/Wayland at RX 9070 (Vulkan), CJK IME, clipboard, drag-drop, tray, global shortcuts via portal, `mygo-automation` drive + a11y tree. Kill if input/IME or rendering is broken on this desktop.
2. **WebKitGTK Page API** (1 day): load a real site, Eval, CapturePage, key input; check what the Electron CDP-based browser tool does that the Page API cannot (device emulation, network interception, cookie import). Kill/reshape the browser-tool parity promise.
3. **Contract probe** (1 day): generate REST Go client from openapi.yml; call a tRPC procedure; extract zod schema for one router to JSON Schema; SSE stream. Kill if tRPC codegen is not automatable (fall back to REST-only + hand-written tRPC).
4. **lobe-mygo composition** (1 day): assemble a chat screen mock (sidebar, message list with streaming markdown, composer with token field) and list gaps.

## 11. Risks

1. MyGo maturity (1.0-beta, weeks old, API churn, small ecosystem) — pin, vendor, contribute, spikes.
2. Port volume (~200 routes, 897k lines of React behaviour; 47 tool renderers) — ledger-driven slices; generated contracts/catalogs.
3. WebKitGTK leaf vs Chromium CDP (agent browser) — spike 2.
4. Niri/Wayland specifics (global shortcuts portal, tray absent/present in shell, IME, screen capture portal) — spike 1.
5. tRPC/superjson extraction — spike 3.
6. Upstream drift — regenerated ledger + CI.

## 12. Open questions

- Niri's GlobalShortcuts portal support (affects global hotkeys; fall back to app-scoped shortcuts).
- Tray on Niri's shell (DMS/Hylki) — presence.
- Whether REST v1 covers enough to avoid most tRPC.
- The 47 tool renderers: which are HTML/MCP-app (webview-eligible) vs native (port).
