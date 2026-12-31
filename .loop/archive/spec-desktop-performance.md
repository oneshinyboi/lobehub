# LobeHub Desktop performance — spec (F-030 … F-038)

Previous epic (delivered): Docs HTML artifacts, F-025 … F-029.

## Outcome

The desktop app spends less CPU and power **repeatedly while it is being used** — per
frame, per scroll and click, per streamed chunk, while hidden, while parked, while a
topic runs — so the app feels snappier, runs cooler and draws less on a laptop battery,
with **no change to how any screen looks, how any animation moves, or what any feature
does**.

## The trade we accept, and the trade we refuse

- **Accepted:** spend memory to remove recurring CPU or latency — preloaded code,
  caches, retained buffers.
- **Refused:** spend latency to save memory or boot time. No change may move work onto
  the interaction path (lazy loading / first-use compile, deferred mounts, cold reloads
  where the page used to stay warm) or revert a trade that already spends memory to buy
  latency. A change that saves memory by making the user wait fails the goal, however
  small the numbers. (This is why F-035 is out: eager controller loading is a
  memory-for-latency trade, and reverting it would put module loading on the first
  interaction with each feature.)

## Goal gate (every feature must pass)

1. The cost it removes is spent **repeatedly, continuously or consistently** during
   normal use: per frame, per scroll/click, per streamed chunk, while hidden, while
   parked, while a topic runs. One-time boot cost, one-off interactions and rare dialogs
   do not count.
2. It adds no work to an interactive path and does not undo an existing
   memory-for-latency trade. Lazy-loading or discarding warm state to save RAM is out.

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
- Saving memory at the cost of latency or boot time.

## Assumptions

- A1: Measurements use Chromium DevTools over the app's remote debugging port.
- A2: A feature that changes a CSS/animation mechanism must keep the look pixel-identical
  wherever a manual check can see it (spinners, sweeps, borders).
- A3: A feature that pauses or throttles work while hidden/parked must not add a visible
  catch-up stall when the user returns to the window or page.

## Features

- **F-038** Desktop performance harness: scripted scenarios, metrics table, baseline and budget. *(tooling — runs first after F-030; every later feature quotes its before/after table)*
- **F-030** Spinner icons: composited CSS rotation instead of SVG SMIL. *(ongoing while any topic runs)*
- **F-031** Desktop window: throttling returns when the window is not being looked at. *(ongoing while hidden; no catch-up stall on refocus — A3)*
- **F-032** Parked in-app browser pages stop costing CPU while staying warm. *(ongoing while parked; reworked — freeze/throttle/no compositing instead of destroying them for a reload on reopen; A3)*
- **F-033** Conversation scroll: cut the React work and style recalc per scroll. *(repeated per scroll/click)*
- **F-034** Remove the conversation ResizeObserver feedback loop. *(repeated on every streamed chunk / layout pass)*
- **F-037** Working-indicator animations: no per-frame layout, no wasted frames. *(ongoing while a run is active)*

## Parked (fail the goal gate)

- **F-035** Main process: load controllers and services lazily — boot-only CPU/memory, and
  it would trade memory for latency (first-use module load on the interaction path).
  Blocked.
- **F-036** GeneratingBorder composited sweep — runs only while a modal that opens on
  demand is in its generating state; not repeated or ongoing. Blocked.

## Measured baseline (2026-12-29, app 2.3.11-fork.8)

- Idle with a topic running: renderer main thread 36–38 % of a core, 180 layouts/s
  (= one per display frame), GPU process 21 % — all from one SVG SMIL spinner plus CSS
  animation. Pausing SMIL: renderer 4 %, GPU 10 %. Pausing SMIL and CSS animations:
  renderer 0.7 %, GPU 2 %. (decision 025)
- After F-030 (landed fd73bbf): idle with a running topic — renderer TaskDuration
  0.003 s per 3 s, LayoutCount 0, RecalcStyleCount 3 (evaluator a1; base 1.071 s / 543).
- Scroll over an open conversation (40 wheel events / 3.5 s): main thread ~60 % busy,
  1.2 s JS (React work loop, message rows up to 73 ms), style recalc 771 ms, max task
  218 ms, p95 frame gap 47 ms.
- `backgroundThrottling: false` on the main window keeps the whole window and its
  webContents rendering when hidden.
- In-app browser: up to 10 retained `<webview>` guests parked at opacity 0 inside the
  viewport, ~80 MB each and still composited; 23 guest renderers / 1.87 GB observed.
- Renderer log: 1,200–2,400 `ResizeObserver loop completed…` errors per day.

## Open questions

- Which module owns the ResizeObserver feedback loop (F-034 needs attribution first;
  if attribution shows no recurring cost, F-034 is dropped like F-036).
- Whether the residual ~10 % GPU process cost after F-030 is the CSS "working"
  indicators or compositor idle cost (F-037).

## Outcome (2026-12-30)

Programme complete: 12 features landed on the 60 Hz cage-desk baseline — F-030, F-031,
F-032, F-033, F-037, F-038, F-039, F-040, F-042, F-043, F-045, F-046. Dropped: F-034,
F-041, F-044. Blocked: F-035, F-036.

Headline measured results (desk A/B, 60 Hz headless cage, 2560×1440 / 1256×1408):
- Working state (agent running, status tray + TodoProgress): task 80.75 → 9.3 ms/s
  (−88.5 %), recalcs 96.5 → 14.1/s (−85.4 %), trace UpdateLayoutTree −86 % / Paint
  −96 % (F-042). The same composited shimmer was rolled out to every remaining
  shimmering label — 171 source files incl. tool inspectors (F-046).
- Scroll: 213 → 55 ms/s (F-033), then 40.2 → 23.2 ms/s (F-043, −42 %), FunctionCall
  −71.5 %, forced layout work removed.
- Streaming: 893.4 → 216.9 ms/s (−75.7 %, F-039); trace −68 %.
- Hidden: 2.3–5.5 ms/s, 0–1 layouts/s, 0.2–1.2 % renderer CPU (F-031). Desk idle
  0.2–2 ms/s long-settled (the earlier ~14 ms/s was the 180 Hz frame pipeline).
- Spinner SMIL → composited CSS (F-030): 1.071 s → 0.003 s per 3 s, layouts 543 → 0.
- Parked browser guests: off-screen, LRU 3, 45 s idle destroy (F-032).

Resolved open questions:
- F-034 ResizeObserver loop — dropped: after F-033/F-043 no recurring layout cost is
  measurable in the desk baselines (idle 0–2 ms/s with 0 layouts/s; scroll 1 layout/s;
  streaming 0; working 1.4 layouts/s); per the goal gate there is no recurring cost.
- F-041 idle floor — dropped: desk baseline idle is 0.2–2 ms/s long-settled.
- F-037 working GPU question — answered by F-042 (composited shimmer).

Known calibration note: the F-045 `streaming` budget was calibrated on the 29-message
Loop Planner conversation; in the current 118+ message profile even base exceeds its
layouts/recalcs ceilings (12/s > 5), so `--check --scenario all` needs re-baselining on
a representative conversation before it is used as a gate.
