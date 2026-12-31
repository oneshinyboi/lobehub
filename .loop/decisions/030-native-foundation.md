# 030 — Native LobeHub desktop foundation: MyGo + lobe-mygo (Go), generated contracts, parity ledger

Status: proposed — spike gate passed 2026-12-31 (design/spikes-native-foundation.md)
Date: 2026-12-30
Supersedes: 029 (framework section; direction unchanged: native UI everywhere, system webview only for web pages)

## Context

Decision 029 fixed the shape: a Go/MyGo native app whose only webviews are the web-page
surfaces (agent browser, HTML artifacts, MCP-App UI, OAuth pages). The user then opened the
field to any modern native toolkit (Qt excluded) and asked for the deepest analysis: the
foundation must balance **most complete experience, easiest port, best performance**.

Measured on this checkout (2026-12-30): server contract 322 REST v1 paths
(`packages/openapi/openapi.yml`, 103k lines) + 156 tRPC lambda router files (superjson,
batch, SSE; ~1,523 service calls in the SPA); renderer 8,603 non-test TS/TSX files (~897k
lines), 216 feature dirs, ~200 routes, 37 settings sections; catalogs: 18 locale dirs, 47
`builtin-tool-*` packages with React renderers, model-bank; Electron main ~49.5k lines, 59
controller files, 306 `@IpcMethod` endpoints, 5 native Node modules.

Daily driver: Niri 26.12 Wayland, XWayland :0, AMD RX 9070 (RDNA4), portals: gnome + gtk,
AT-SPI; Go, Rust, .NET, Java installed; no Flutter/Dart, no kotlinc.

## Survey (state 2026-12)

| | MyGo 1.0-beta + lobe-mygo (Go) | gpui 0.3 + gpui-kit 1.2 (Rust) | Flutter 3.47 (Dart) | Compose MP 1.13 (Kotlin/JVM) | Avalonia 12 (.NET) |
| --- | --- | --- | --- | --- | --- |
| UI kit | 95 ui components: markdown (GFM+math+streaming), rich-text editor, code editor, diff, table, tree, charts, web-view, video, shortcut-recorder, token-field, command-palette, find-bar, inspector, list virtualization; lobe-mygo 70+ Lobe components, tokens generated from @lobehub/ui 6.15.2 | 75+ (chat Bubble/Message/MessageScroller, DataTable, Tree, Chart, Editor w/ LSP, TextView md/HTML, Dock, Command, Settings); AccessKit a11y; headless input tests | big ecosystem, but fragmented: flutter_markdown discontinued -> flutter_markdown_plus; editors: flutter_quill/super_editor; no first-party Linux webview | compose-rich-editor; KCEF (Chromium) webview; koalaplot/vico charts | DataGrid, TreeDataGrid, AvaloniaEdit, LiveCharts2, Markdown.Avalonia, WebView (12, WPE on Linux) |
| desktop services | plugins: sqlite, terminal (libghostty), screencapture (portal+PipeWire), automation socket (MYGO_AUTOMATION), updater, preferences, fetch, websocket, permissionflow, audio/video | crates per feature: tray-icon, global-hotkey, notify-rust, self_update, rusqlite, xcap, alacritty_terminal; not one kit | community plugins (tray_manager, hotkey_manager, local_notifier, auto_updater, screen_retriever) | Compose Desktop built-ins (Window/Tray/Notification) + KCEF; rest community/none | TrayIcon built-in; others community |
| webview leaf | ui.WebView + Page API (Eval, CapturePage, input), Untrusted pages, WebKitGTK/WKWebView/WebView2, Go-controlled | gpui-webview (wry) experimental, Linux X11/XWayland only | community WPE/WebKitGTK packages | KCEF/JCEF (Chromium) | NativeWebView (WPE) or CEF |
| a11y Linux | built-in tree to Orca/NVDA/VoiceOver; ui.Tester asserts role/name/state; automation by Element.Key | AccessKit incl. accesskit_unix (X11 + Wayland) | AT-SPI added 2026, open bugs (values/hints dropped #194638, disabled state #196368) | none (maintainer decision 2026-12-16) | AT-SPI2 in 12, absent on Wayland (#22696), works via XWayland |
| perf | 34.1 MB idle (GPUI 33.7), ~10 MB binaries, 0.02% idle CPU, Vulkan/Metal/D3D11 | 33.7 MB idle, best input latency | ~80-130 MB; Impeller default desktop 3.47; Oct 2026 AMD/Mesa Wayland jank bug | JVM ~90-150 MB; AppCDS/AOT in 1.13 | ~.NET footprint, AOT possible |
| port fit | lobe-mygo = the Lobe design system; Go; 95 component docs, mygo skills, automation for agents | Rust entity/context + no Lobe kit + build desktop suite | Dart; build lobe_flutter + plugin assembly | React-isomorphic model; build lobe_compose | XAML/MVVM; build lobe_xaml |
| maturity | 1.0-beta Dec 2026, 7.2k stars, daily commits; API churn | 24.1k stars, Longbridge production, Zed | very high | high (desktop stable) | high (12, Apr 2026) |

Scores (1-5, equal weights; reasoning above): MyGo 5/5/5 = 5.0; gpui-kit 4/2.5/5 = 3.8;
Flutter 4/3/4 = 3.7; Compose 3.5/3.5/3 = 3.3; Avalonia 4/2.5/4 = 3.5.

## Decision

Adopt **MyGo (Go) + lobe-mygo** as the foundation for `apps/desktop-mygo`, gated by four
timeboxed spikes (design/native-foundation.md §10): MyGo on Niri/Wayland at RX 9070 (IME,
clipboard, tray, shortcuts, a11y, automation); WebKitGTK Page API vs the Electron browser
tool's CDP features; REST OpenAPI -> Go client + tRPC zod -> Go types + SSE; lobe-mygo chat
composition. If spike 1 or 2 fails on this machine, the runner-up is **gpui + gpui-kit**.

The architecture (details in `.loop/design/native-foundation.md`):
1. New Go module `apps/desktop-mygo` in this repo; `apps/desktop` (Electron) stays as the
   reference and parity oracle.
2. Generated, never hand-copied: REST client from `openapi.yml` (oapi-codegen); tRPC client
   (superjson + batch + SSE) with procedure types from the routers' zod schemas; catalogs
   (18 locales -> MyGo ARB, model-bank, 47 tool manifests, templates) embedded via go:embed;
   CI fails on drift.
3. Boundaries: native UI for everything; `ui.WebView` only for agent browser tabs, HTML
   artifacts/document preview, MCP-App UI, connector OAuth — Go-controlled, `Untrusted`
   where third-party.
4. Device layer: the 306 IPC endpoints become Go packages; MyGo plugins cover sqlite,
   terminal, screen capture, updater, preferences; gateway client and WebRTC streaming are
   Go ports.
5. Parity as a generated ledger: items from route paths (~200), settings sections (37),
   IPC endpoints (306), tool renderers (47); statuses todo/in-progress/verified/dropped;
   CI fails on new upstream items; Electron (Playwright/CDP) is the oracle, MyGo automation
   socket + ui.Tester drive the native app; every verified item carries evidence.

## Consequences

Easier: the Lobe design language is already implemented for the target (lobe-mygo); the
plugin set maps to the main process; automation + a11y + i18n + wasm preview built in; best
measured footprint; single small binary; phones and wasm stay possible; generated contracts
keep the port honest as upstream moves.
Harder / give up: a ~200-screen rewrite, 47 tool renderers, 306 device endpoints; MyGo is
weeks old (pin, vendor, API churn); WebKitGTK for web pages only (agent browser lacks CDP);
Linux screen capture and global shortcuts depend on xdg portals (Niri specifics); Rust
(gpui-kit) would have given the stronger production track record but costs the design
system, desktop suite and Rust port pace.

## Alternatives

- **gpui-kit 1.2** — best raw performance and a strong 75+ component kit (chat components,
  DataTable, LSP Editor, Markdown/HTML TextView, AccessKit, headless tests, 24.1k stars);
  rejected because there is no Lobe design system, no desktop suite (tray, updater,
  terminal, capture, automation), its webview is experimental and X11/XWayland-only, and
  Rust slows a 200-screen agent port.
- **Flutter 3.47** — the largest ecosystem; rejected: flutter_markdown discontinued, Linux
  webview community-only, AT-SPI bugs open, Impeller Wayland jank on AMD/Mesa, heavier
  memory, no Lobe kit.
- **Compose MP 1.13** — the most React-like model; rejected: no Linux screen-reader
  support, JVM footprint/startup, no Lobe kit.
- **Avalonia 12** — mature XAML + AT-SPI2; rejected: XAML/MVVM port friction, AT-SPI
  missing on Wayland, no Lobe kit.
- **Qt 6** — excluded by the user.

## Revisit if

- Spike 1 or 2 fails on Niri/Wayland or RX 9070 (then gpui-kit, then Flutter);
- MyGo 1.0 does not stabilise or loses its maintainers;
- upstream moves the desktop off Electron or ships a shared cross-platform core.
