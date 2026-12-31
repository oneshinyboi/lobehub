# 028 — A native LobeHub app: a MyGo shell over the existing SPA, not a lobe-mygo UI rewrite

Status: superseded by 029 (2026-12-30) — the direction below was rejected in the same session:
native UI is wanted for everything except surfaces that render a web page.
Date: 2026-12-30

## Context

The question: can LobeHub ship a **native** application (Go, MyGo, Lobe MyGo UI kit —
no Electron) with **100 % feature parity** against the Electron desktop app?

What "the desktop app" is, measured on this checkout (2026-12-30):

| Layer | Size |
| --- | --- |
| Renderer: the whole LobeHub React SPA, shared code with the web app, built with `__ELECTRON__: true` into `core.asar` | 8,603 non-test `.ts/.tsx` files, ~897k lines, 218 entries under `src/features`; `isDesktop` referenced 751 times (non-test) |
| Main process (Electron 44): controllers, modules, services, core, menus | 293 non-test files, ~49.5k lines; ~60 controllers; **306 `@IpcMethod` endpoints** |
| Native Node modules | `@lydell/node-pty`, `node-screenshots`, `get-windows`, `font-list`, `node-datachannel` |
| Electron-only primitives | in-app browser on `<webview>` guests (`BrowserSidebarCtr` 708 + `BrowserControlCtr` 718 lines; capturePage / sendInputEvent / partitions; 23 live guests at the 2026-12-29 snapshot), WebRTC device streaming (`modules/streaming`, 4,468 lines), screen capture/overlay (759), terminal (node-pty), MCP stdio servers, heterogeneous-agent CLIs (Claude Code / Codex), device gateway (`GatewayConnectionCtr` 1,193), iMessage bridge, updater, tray/menus/shortcuts, local SQLite, OAuth webview, renderer OTA, tab previews |

The renderer→main seam is small and typed: `window.electronAPI.invoke(channel, payload)`
(plus `getDesktopBootstrapIdentity`, `getRendererMemoryInfo`, `onScreenCaptureSession`,
`onStreamInvoke`), `window.electron` (broadcast `on/once`, `webUtils.getPathForFile`),
`window.lobeEnv`. The contract is `DesktopIpcServices` in
`@lobechat/electron-client-ipc` / `@lobehub/desktop-ipc-typings`.

What `lobehub/lobe-mygo` is: a Go component kit (70+ components, tokens generated from
`@lobehub/ui`, Lucide icons, markdown with streaming, theme, motion) for **MyGo**
native UI. Its own `TODO.md` lists what is still missing vs Lobe UI: Table/ProTable,
Tree, CodeEditor, CodeDiff, HtmlPreview, EditorSlashMenu not started; Mermaid/LaTeX
blocked on MyGo; plus component-level gaps across the kit. MyGo v0.10 itself has a
larger `ui` package (rich-text editor, code editor, diff viewer, markdown, chart, data)
and `ui.WebView` for embedded OS webviews.

Prior decision **023** (2026-12-29) rejected Tauri / in-tree Electron replacement and a
native UI rewrite, and set the revisit condition: upstream moves off Electron, or a
Fedora/WebKitGTK spike shows look/feel parity.

Constraints: Linux (Fedora — WebKitGTK is the weakest engine) is the daily driver;
macOS and Windows must build; upstream `lobehub/lobehub` canary is the moving parity
target; this is a fork that merges upstream.

## Decision

We will **not** rewrite the UI in lobe-mygo native UI: 100 % parity is only reachable by
**reusing the existing React SPA**.

If a native app is built, it is a MyGo app (fork-only, e.g. `apps/desktop-mygo`) that:

1. hosts the **same desktop SPA build** in its window (MyGo web frontend mode — the OS
   webview: WKWebView / WebKitGTK / WebView2);
2. ships a preload-style shim that maps `window.electronAPI.invoke(channel, payload)` and
   `window.electron` onto **MyGo-bound Go methods** (generated TypeScript client) — a
   channel → Go handler router implementing the 306-method `DesktopIpcServices` contract
   controller by controller;
3. replaces Electron main-process services with Go: local SQLite (`plugins/sqlite`),
   terminal (`plugins/terminal`), screen capture (`plugins/screencapture`), updater,
   tray/menus/shortcuts/deep links (MyGo native APIs), gateway client, MCP stdio, file
   system, shell commands, heterogeneous-agent spawns;
4. rebuilds the in-app browser surface as native-UI `ui.WebView` panes (renderer change)
   because the system webviews have no `<webview>` tag.

The first step is the one-day Fedora spike decision 023 asks for, in MyGo's terms: a MyGo
window serving the built SPA over WebKitGTK with **no IPC**, judged on look, motion and
startup; then one controller ported end-to-end (e.g. `SystemCtr` or `MenuCtr`) through a
MyGo-bound Go method before any broad port starts.

## Consequences

Easier: UI parity is by construction — same React bundles, routes, i18n; every upstream
UI commit comes free. The contract is typed and portable one controller at a time. One
Go binary, no Electron, no Node runtime, no bundled Chromium; the same Go backend can
serve MyGo's iOS/Android targets later.

Harder / we give up:

- **Chromium** → WKWebView / WebKitGTK / WebView2. Linux is WebKitGTK: rendering,
  animation, WebGL and font metrics differ from Chromium; the SPA uses backdrop-filter
  (21 files) and view transitions; look/feel must be verified on Fedora.
- **In-app browser / agent browser tool** has no system-webview equivalent: renderer
  change to `ui.WebView` native panes and a rewrite of the 1,426-line browser controllers.
- **~49.5k lines of main process** must be re-implemented in Go — terminal (pty), WebRTC
  streaming, screen capture, MCP stdio, heterogeneous-agent CLIs, gateway, iMessage
  bridge, updater — and the parity target moves with upstream.
- **CDP is gone** for the app's own page (Chrome DevTools Protocol): the DevDock/perf
  harness built on it must be ported or dropped.
- **Native feel is shell-deep only**: the UI is still HTML in a webview, not drawn by
  lobe-mygo.
- Two desktop shells to maintain (Electron upstream + MyGo fork) until/unless upstream
  adopts it.

## Alternatives

- **lobe-mygo native-UI rewrite (no webview)** — rejected: an 897k-line React product
  (218 features, Lexical composer, artifacts/canvas/artboard, HTML/MCP-app sandboxes,
  Mermaid/LaTeX markdown) against a component kit whose own TODO omits Table, Tree,
  CodeEditor, CodeDiff, HtmlPreview, Mermaid, LaTeX. Not 100 % parity; a multi-year
  rewrite against a daily-moving target.
- **Hybrid: lobe-mygo native chrome (titlebar/sidebar) + SPA webview content** — rejected
  for now: more work than the MyGo shell, needs splitting the SPA layout, and parity is
  still a renderer question. Possible later as a visual upgrade on the shell.
- **Keep Electron (do nothing)** — 100 % parity today, zero work; right answer if the goal
  is only resource footprint. Measured 3.9 GB across 30 processes is dominated by the
  in-app browser guests (1.87 GB) and the renderer (1.3 GB), neither of which a shell
  swap removes (decision 023).
- **Tauri / PWA** — rejected in decision 023 (WebKitGTK on Linux too, Node sidecar for the
  main process; PWA loses desktop-only features and the gateway).

## Revisit if

- the MyGo/WebKitGTK spike on Fedora shows the SPA's look and motion hold, and one
  controller ports cleanly through a MyGo-bound Go method within the timebox;
- or upstream moves `apps/desktop` off Electron / splits the IPC contract free of
  Electron primitives;
- or the goal changes from parity to footprint — then the answer lives inside Electron
  (decision 023).
