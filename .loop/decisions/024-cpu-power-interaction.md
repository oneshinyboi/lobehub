# 024 — CPU and power while interacting: fix the renderer's own work; MyGo is a destination, not a patch

Status: superseded (2026-12-29) — the traced dominant cost is SVG SMIL spinners, not the ResizeObserver loop; see 025.
Date: 2026-12-29

## Context

The user is not concerned about RAM (023); the complaint is CPU and power — `180 %`
CPU and about `7 W` above baseline on a laptop while clicking and scrolling, and
choppy interaction on a Ryzen 7 7700 + RX 9070 XT desktop at 2560x1440 / 179.9 Hz.
The question is whether moving off Electron (e.g. to Lobe MyGo) is the answer.

Measurements, 2026-12-29 05:15–05:20 EST, AppImage 2.3.11-fork.8 (Electron 44.5.1,
@lobehub/ui 6.29.2), Wayland/niri, `--ozone-platform=wayland`, amdgpu via Mesa:

- While an agent reply streams in the open chat: renderer 40–100 % of one core,
  GPU process 10–26 %, main ~3 %. Lifetime average since launch (~3.5 h): renderer
  ~26 %, GPU ~13 % of a core.
- Display mode 2560x1440 @ 179.877 Hz, scale 1, VRR on. Every animation frame runs at
  up to 180 fps, 3x the 60 Hz assumption the same CSS/animation cost was sized for.
- Renderer log: 1176 `ResizeObserver loop completed with undelivered notifications`
  in about two hours today (2377 for 2026-12-29, 953 for 2026-12-28; bursts up to
  143 a minute). Each one is a frame where a ResizeObserver callback changed sizes
  again, so the browser needed another layout pass.
- Render-budget E2E baseline (`e2e/src/performance/chatRenderBudgets.ts`): opening a
  chat renders the conversation 59–69 times (106–130 ms of React time, longest frame
  gap 133–150 ms) on an M5 Max headless Chromium; `switchUncached` 43 renders
  (56–97 ms). The CI ceilings allow 2–2.5x those. Opening/switching a chat is
  janky even on fast hardware by construction.
- Upstream issue #21542 (a hidden BaseButton spinner animating forever, 40–55 % of
  a core idle) is fixed in the @lobehub/ui 6.29.2 this app bundles: the spinner span
  renders only while `loading` (Button.mjs).
- From 023: `backgroundThrottling: false` on the main window (Browser.ts:250) keeps
  frames swapping for the whole window when it is in the background; the preload
  pauses infinite CSS animations on blur (`preload/backgroundAnimations.ts`) but
  rAF loops and timers keep running.

Lobe MyGo (`lobehub/lobe-mygo`, Nov–Dec 2026) is a 70+ component Go UI kit in the
Lobe UI design language on top of egoist/mygo: windows either draw native UI on the
GPU in pure Go (no webview) or host a system webview with typed Go IPC. LobeHub also
opened `lobehub/lobehub-go` (2026-12-13; branches `codex/loop-ng-stage-1..3`): the Go
agent backend (worker, gateway, watchdog) — not a desktop UI. Nothing in this fork
or upstream `lobehub/lobehub` references MyGo yet.

## Decision (proposed)

1. Treat CPU/power as a renderer problem; fix it there before touching the shell:
   - attribute and remove the ResizeObserver feedback loops (the dominant smoking
     gun — thousands of unsettled layout passes a day);
   - put continuous animation on a budget: infinite animations only while visible and
     meaningful, composited properties only, paused when the window is in the
     background (pair with restoring `backgroundThrottling`'s default, 023);
   - reduce the React burst on open/switch against the existing render budgets.
2. Measure before choosing the first fix: capture a Chrome trace via CDP by
   relaunching with `--remote-debugging-port=9333` (the in-app toggle targets 9222,
   which a podman conmon owns on this box, so it binds nothing today), or read the
   in-app DevDock (FPS, CPU, GPU widgets, React Scan).
3. MyGo is not a patch for this. Its native UI would be a rewrite of the whole LobeHub
   UI in Go (no merge path); its system-webview window is the same fork-only shell
   shape as Tauri (WebKitGTK on Linux, React app CPU unchanged). Follow upstream: if
   upstream ships a MyGo desktop app, the fork inherits it through merges.

## Consequences

Easier: fixes stay in upstream-owned files, small diffs, PR-able; the render-budget
suite already exists to hold the gains.

Harder: the layout-loop attribution needs one profiling build/instrumented session;
animation and render budgets need to be enforced in review.

We give up: keeping the 180 Hz frame budget unexamined; no shell rewrite now.

## Alternatives

- Replace the shell with MyGo/Tauri now — rejected: merge-ability gone, Linux is
  WebKitGTK (looks/animations at risk), and the React app's own CPU cost stays.
- Native Go rewrite of the UI (Lobe MyGo) — rejected: whole product rewrite; only
  upstream can do it.
- Cap frame rate / Chromium switches — rejected: does not remove the work, only
  hides it; some switches are unsafe.

## Revisit if

- upstream starts a MyGo desktop shell (then follow it via merges);
- after the layout-loop and animation fixes the profile is still CPU-heavy in the
  renderer itself (then it is a render-architecture question);
- a WebKitGTK (or MyGo native) spike shows look parity on Fedora.
