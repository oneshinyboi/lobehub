# 023 — Desktop resource footprint: trim Electron's own offenders now; a system-webview shell only beside it

Status: proposed
Date: 2026-12-29

## Context

What prompted this: the desktop app is resource-hungry (the machine had 7.7 GB of 8 GB
swap in use, 30 GB RAM, 13 GB used), and the question "can we drop Electron for a
native renderer or the system web view?" is on the table — but this fork must keep
merging upstream `lobehub/lobehub`, whose desktop app is Electron.

Measured on the running app (2.3.11-fork.8 AppImage, Electron 44.5.1, Linux/Wayland,
app uptime ~3.5 h), 2026-12-29 04:56–05:00 EST:

| process class                                  | count | RSS           |
| ---------------------------------------------- | ----- | ------------- |
| Electron main (browser)                        | 1     | 399 MB        |
| app-window renderer (`app://renderer`)         | 1     | 1.32 GB, 34 % CPU |
| GPU process                                    | 1     | 139 MB, 22 % CPU |
| sandboxed guest renderers (in-app browser)     | 23    | 1.87 GB (~81 MB each) |
| utility                                        | 2     | 114 MB        |
| zygote                                         | 2     | 46 MB         |
| **total**                                      | **30**| **~3.9 GB**   |

The sandboxed guests are the in-app browser's `<webview>` elements: `Browser.ts` is the
only place that sets `sandbox: true` on a `<webview>` guest (besides the one Connector
OAuth popup), and every one of those processes carries
`--enable-sandbox --enable-blink-features`.

Where the retention comes from: `src/services/electron/browserWebviewRegistry.ts`
keeps a `<webview>` per browser session alive after its pane unmounts, parked in a
hidden host inside the viewport at `opacity: 0` (so `capturePage` still works on a
background page, per the comment at line 10). `MAX_RETAINED_BROWSER_WEBVIEWS = 10`
and `evictColdWebviews()` removes at most one entrance when `size >= 10` and a
`!visible && lastUsedAt < now - 60 s` candidate exists — 23 live guests were observed,
so the cap does not bite. Each agent browser tool call for a new topic session calls
`ensure(sessionId)` from `electronBrowserSidebarService.navigate` (minified bundle in
`core.asar` confirms this), so background agent runs mint new guests hour by hour.

Second offender: `apps/desktop/src/main/core/browser/Browser.ts:250` sets
`backgroundThrottling: false` on the main window. Per Electron's docs, when any
webContents in a window disables background throttling, frames are drawn and swapped
for the whole window and every webContents it displays — so the window's 23 guests are
not throttled either. The preload compensates for the worst of it
(`preload/backgroundAnimations.ts` pauses infinite CSS animations on blur) but
`requestAnimationFrame`, timers and the parked guests stay at full rate while the
window is hidden. At snapshot: renderer 34 % CPU, GPU 22 % CPU.

Third, smaller: `apps/desktop/src/main/core/App.ts:153,163` loads all 60 controllers
and all services with `import.meta.glob(..., { eager: true })` — hence the 399 MB main
process.

Electron coupling, for the "move off Electron" question: 60 controllers,
305 `@IpcMethod` endpoints, 5 native modules (`@lydell/node-pty`, `node-screenshots`,
`get-windows`, `font-list`, `node-datachannel`), plus the in-app browser built on the
Electron-only `<webview>` primitive (capturePage, sendInputEvent, device emulation),
plus screen capture, streaming sessions and the gateway connection cloud agents use
to reach this device. The shell (`app.asar`, 12.5 MB) is already split from the core
(`core.asar`, 126 MB, the renderer + shared code) and the IPC contract is typed in
`@lobechat/electron-client-ipc` / `@lobechat/desktop-bridge`.

System webviews, for the same question: Tauri 2 uses WebView2 (Chromium) on Windows,
WKWebView on macOS, and WebKitGTK on Linux (`v2.tauri.app/reference/webview-versions`).
The Linux one is the weakest engine (animation/WebGL/canvas slow paths, CSS gaps,
different font rendering) and this user's daily driver is Fedora — so "system web
view" puts looks/animations at risk on exactly the platform in use, and a Node sidecar
is still needed for the 60 controllers (so the Node memory comes back). Benchmark
write-ups put Tauri-vs-Electron idle memory anywhere from ~5 % to ~58 % lower
depending on workload, which is workload-dependent, not a guaranteed win.

## Decision (proposed)

1. Do not move off Electron now. The highest-ROI change is inside Electron:
   **bound the in-app browser's retained `<webview>` guests** — hard-cap the registry
   (target 2: the one visible page plus at most one recently driven agent page),
   make eviction loop until under the cap, and destroy idle agent-only guests
   instead of parking them forever. Same file (`browserWebviewRegistry.ts`), no UI
   change. Measured target: 23 guests / 1.87 GB → ~2 guests / ~160 MB.
2. Companion, same-size patch: **stop disabling background throttling for the whole
   window** (`Browser.ts`). Default throttling, and disable it only per-WebContents
   while an agent is actually capturing/driving (or keep the preload blur-pause as the
   only exemption). Removes the hidden-window frame work and the GPU CPU it costs.
   Optional third: lazy-load controllers/services in `App.ts` (399 MB main process).
3. If a non-Electron shell is ever built, it is a **separate, fork-only shell**
   (`apps/desktop-lite` or its own repo) that loads the same renderer bundle and
   implements the typed IPC bridge — never an in-place rewrite of `apps/desktop`.
   Upstream merges stay clean by construction; the shell lags the contract instead.
   First step is a 1-day spike: Tauri window loading the built renderer on
   Fedora/WebKitGTK, no IPC, to test looks/animations before any real work.

## Consequences

Easier: memory and idle CPU drop without touching a visual; the changes are one-file
diffs that can be offered upstream as PRs, so the fork's merge surface stays tiny.

Harder: an evicted guest reloads from scratch the next time the user or an agent
opens that topic's browser (cache is cold; the page's scroll/state is gone) — the
default page load cost shows up as a beat on re-open.

We give up: keeping up to 10 hot browser pages alive for free; the "agent's page is
still where it left it" guarantee for an agent that comes back after a long idle.
(Pages requested by an in-flight agent run are `touch()`ed and stay hot.)

## Alternatives

- **Tauri 2 shell in place of Electron** — rejected: upstream owns `apps/desktop`
  and the renderer; replacing the shell in-tree turns every upstream desktop change
  into a port. 305 IPC methods / 60 controllers / 5 native modules must be
  reimplemented; the in-app browser has no system-webview equivalent; Linux =
  WebKitGTK, the weakest engine, on the platform in use.
- **Native UI rewrite** — rejected: design parity, markdown/artifacts, and every
  upstream UI change would be lost.
- **Do nothing / run the web app in a browser or PWA** — rejected: loses the
  desktop-only features and, more importantly, the gateway connection that lets
  cloud agents reach this device.
- **Chromium flags like `--single-process`** — rejected: unstable and unsafe.

## Revisit if

- after the webview/throttling fix the remaining footprint is still unacceptable and
  is measured to be in the renderer itself (the 1.3 GB app-window renderer) —
  then the next question is renderer memory, not the shell;
- upstream moves `apps/desktop` itself off Electron, or splits the IPC contract away
  from Electron primitives;
- the Tauri/WebKitGTK spike shows look/feel parity on Fedora.
