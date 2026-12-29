# LobeHub Desktop performance — spec (F-030 … F-037)

Previous epic (delivered): Docs HTML artifacts, F-025 … F-029.

## Outcome

After this programme the LobeHub desktop app spends materially less CPU and power in every
flow — idle while a turn runs, scrolling and clicking, hidden or minimized, and with the
in-app browser open — and stays smooth on high-refresh displays, with **no change to how
any screen looks, how any animation moves, or what any feature does**.

## Constraints

- Same visuals, same motion timing, same features. The programme removes work, not
  behaviour.
- Fork-local is fine; upstream mergeability is welcome but not a requirement.
- Every change names the cost it removes, from a measurement (CDP trace/metrics) or the
  project's render-budget E2E — never from an adjective.

## Non-goals

- Replacing the desktop shell (Tauri / MyGo / anything other than Electron 44).
- Redesigning screens or motion.
- Cutting features to save resources.

## Assumptions

- A1: Measurements use Chromium DevTools over the app's remote debugging port.
- A2: A feature that changes a CSS/animation mechanism must keep the look pixel-identical
  wherever a manual check can see it (spinners, sweeps, borders).

## Features

- **F-030** Spinner icons: composited CSS rotation instead of SVG SMIL.
- **F-031** Desktop window: throttling returns when the window is not being looked at.
- **F-032** Parked in-app browser pages stop costing CPU and memory.
- **F-033** Conversation scroll: cut the React work and style recalc per scroll.
- **F-034** Remove the conversation ResizeObserver feedback loop.
- **F-035** Main process: load controllers and services lazily.
- **F-036** GeneratingBorder: composited sweep instead of per-frame conic repaint.
- **F-037** Working-indicator animations: no per-frame layout, no wasted frames.

## Measured baseline (2026-12-29, app 2.3.11-fork.8)

- Idle with a topic running: renderer main thread 36–38 % of a core, 180 layouts/s
  (= one per display frame), GPU process 21 % — all from one SVG SMIL spinner plus CSS
  animation. Pausing SMIL: renderer 4 %, GPU 10 %. Pausing SMIL and CSS animations:
  0.7 %, 3 layouts/s. (decision 025)
- Scroll over an open conversation (40 wheel events / 3.5 s): main thread ~60 % busy,
  1.2 s JS (React work loop, message rows up to 73 ms), style recalc 771 ms, max task
  218 ms, p95 frame gap 47 ms.
- `backgroundThrottling: false` on the main window keeps the whole window and its
  webContents rendering when hidden.
- In-app browser: up to 10 retained `<webview>` guests parked at opacity 0 inside the
  viewport, ~80 MB each and still composited; 23 guest renderers / 1.87 GB observed.
- Renderer log: 1,200–2,400 `ResizeObserver loop completed…` errors per day.

## Open questions

- Which module owns the ResizeObserver feedback loop (F-034 needs attribution first).
- Whether the residual ~10 % GPU process cost after F-030 is the CSS "working"
  indicators or compositor idle cost (F-037).
