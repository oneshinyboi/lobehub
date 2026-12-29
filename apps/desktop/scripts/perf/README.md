# Desktop performance harness

`desktopPerf.mjs` is a CDP-driven measuring instrument for the running LobeHub
Desktop app (Electron 44). It attaches to the app's remote debugging port,
runs one or more scripted usage scenarios, prints one table of CPU, layout,
style-recalc and frame-gap costs, and — with `--check` — fails with a
non-zero exit status when any measured scenario is over its committed budget.

Its main-thread metrics are **probe-aware**: the metric window runs without the
requestAnimationFrame collector so the harness's own per-frame callback is not
counted as the app's work (see [Probe-aware measurement](#probe-aware-measurement)).

It uses only Node built-ins (Node 22: global `fetch` and `WebSocket`) and adds
no dependency. The pure delta, percentile, aggregation, budget-check and
table-formatting functions are exported from `desktopPerf.mjs` and can be
imported without a running app; the socket is only opened by the CLI entry
point.

## Launch the app with remote debugging

The harness attaches to an **already-running** app. Start the desktop app with
a remote debugging port:

```sh
# Packaged app (this machine's extracted AppImage)
/home/diamond/AppImages/lobehub-extracted/squashfs-root/lobehub-desktop \
  --no-sandbox --ozone-platform-hint=auto --remote-debugging-port=9333

# Or a dev build
cd apps/desktop && bun run dev -- --remote-debugging-port=9333
```

On this box port `9222` is already bound by a podman `conmon` socket, so the
harness defaults to `9222` but the working port here is **9333**:

```sh
node apps/desktop/scripts/perf/desktopPerf.mjs --port 9333
# or
LOBE_PERF_PORT=9333 node apps/desktop/scripts/perf/desktopPerf.mjs
```

Setup the run needs:

- an **open conversation** (an active agent and topic) in the app window for
  `streaming`, `click`, `working` and `scroll` (and enough messages to scroll);
- the app window **visible and focused** (not minimized, not covered by another
  window, not on an inactive workspace) for every scenario except `hidden`.

Before measuring a visible scenario, the harness probes `requestAnimationFrame`
for \~300 ms. If fewer than two frames arrive (the window is minimized, occluded
or on an inactive workspace — `document.visibilityState` alone still reports
`visible` for an occluded window on this desktop), it refuses to measure: it
prints a clear error asking to bring the window to the front and exits
non-zero, without printing any metrics. The probe is deleted after the check;
visible scenarios otherwise keep this preflight.

`hidden` is the exception: it does **not** run the painting preflight and
installs no page-side rAF probe or collector at all, so it measures a window on
an inactive workspace (where rAF stops) as well as a visible one.

## Commands and options

```text
node apps/desktop/scripts/perf/desktopPerf.mjs [--port N] [--target SUBSTR]
  [--scenario idle|scroll|streaming|click|working|hidden|all] [--seconds N]
  [--check] [--budget FILE]
```

| Option            | Meaning                                                                                             | Default                                            |
| ----------------- | --------------------------------------------------------------------------------------------------- | -------------------------------------------------- |
| `--port N`        | Remote debugging port (`http://127.0.0.1:<port>/json`)                                              | `$LOBE_PERF_PORT`, then `9222`                     |
| `--target SUBSTR` | Attach to the page target whose URL or title contains `SUBSTR`                                      | page target whose URL starts with `app://renderer` |
| `--scenario NAME` | `idle`, `scroll`, `streaming`, `click`, `working`, `hidden`, or `all`; comma-separated lists are ok | `all`                                              |
| `--seconds N`     | Clean measurement window per scenario, seconds (each visible scenario also runs a short frame pass) | `5`                                                |
| `--check`         | Compare every measured scenario against the budget file                                             | off                                                |
| `--budget FILE`   | Budget file used by `--check`                                                                       | `apps/desktop/scripts/perf/budget.json`            |

`--scenario all` runs the interactive scenarios in this fixed order: `idle`,
`scroll`, `streaming`, `click`, `working`. `hidden` is never part of `all` — it
must be requested explicitly (`--scenario hidden`, or e.g.
`--scenario idle,scroll` / `--scenario all,hidden`).

The script works from any working directory: the default budget path is
resolved relative to the script. Exit codes: `0` success (and within budget
when `--check` is given), `1` connection / visibility / measurement failure or
a budget breach, `2` bad CLI usage.

If the port does not answer, or no page target matches, the harness prints a
clear error and exits non-zero.

## Scenarios

- **`idle`** — sends no input; measures whatever the app is showing for the
  window.
- **`scroll`** — drives the conversation with CDP
  `Input.dispatchMouseEvent` `mouseWheel` events at the viewport centre
  (`innerWidth / 2`, `innerHeight / 2`): one every 100 ms (about ten per
  second), `|deltaY| = 150`, direction reversing every second, for the window.
  No clicks, no navigation and no store writes; the only app interaction is
  the wheel input.
- **`streaming`** — streams a temporary assistant answer into the open
  conversation through the app's own store (`window.__LOBE_STORES.chat()`):
  it creates a client-only assistant message with the store's
  `internal_dispatchMessage({ id, type: 'createMessage' })` in the active
  conversation context and appends chunks with `type: 'updateMessage'` at
  about **25 chunks per second** (40 ms timer; each chunk ≈ 45 chars of
  Markdown, so a 5 s window writes roughly 5 KB). The temporary message is
  deleted with `type: 'deleteMessage'` in a `finally` (and any stale controller
  from an interrupted previous run is cleaned up first), leaving the
  conversation as it was found. It only updates the open conversation's local
  transcript through the store — no chat request or server write is sent.
  **Precondition:** an open conversation and a visible, focused window (for the
  painting preflight).
- **`click`** — dispatches real CDP mouse input (`Input.dispatchMouseEvent`
  `mouseMoved` / `mousePressed` / `mouseReleased`) over a fixed repeating
  sequence of UI interactions in the open conversation: (1) a **message row
  action** — hover a visible message row, click its action bar's menu trigger
  to open the actions menu, then click it again to close it; (2) a **tool or
  workflow row expand·collapse** — click a visible conversation
  `lobe-accordion__trigger` twice so it expands/collapses back to its original
  state; (3) a **working-sidebar tab switch** — click an inactive sidebar tab
  (`button[data-tab-key]`) and then the originally active tab again. Targets
  that are not present (closed/empty sidebar, no tool row, view-only message
  bar) are skipped without failing. Overlays are closed (Escape fallback) and
  the pointer is moved to the viewport corner at the end of each pass so the
  UI is left in its initial state. **Precondition:** an open conversation and a
  visible, focused window (for the painting preflight). No Event Timing column
  is emitted (optional follow-up).
- **`working`** — seeds a running operation in the open conversation:
  `window.__LOBE_STORES.chat().startOperation({ operationId, type:
'execAgentRuntime', context: { agentId, topicId }, metadata: { startTime:
Date.now(), turnStartTime: Date.now() } })`, waits for the status tray
  (`OpStatusTray`'s orbit glyph) to render, measures the window, and calls
  `completeOperation(operationId)` in a `finally` (no leftover running
  operation). **Precondition:** an open conversation and a visible, focused
  window (for the painting preflight).
- **`hidden`** — measures the window using only CDP `Performance.getMetrics`
  and `SystemInfo.getProcessInfo`: no rAF preflight, no page probe, no
  `PerformanceObserver`. It works while the window sits on an inactive
  workspace or is otherwise not painting, and also on a visible window.
  `longest task ms` and `p95 frame gap ms` report **`n/a`** because no page
  probe or frame sampling ran. **Precondition:** a connected app; no visible
  window needed.

The harness changes no app state permanently: the streaming message is
removed, the working operation is completed, and the clicked UI is restored.
Scenario setup/cleanup only uses the open conversation's store state and CDP
input; it does not touch other topics, account data or server records.

## Probe-aware measurement

The old collector installed a `requestAnimationFrame` loop for frame
timestamps _inside the same window_ as the `Performance.getMetrics` snapshots.
On a 180 Hz display that loop's own per-frame callback forces a style
recalculation every frame and adds renderer main-thread time: measured on this
box it inflated `RecalcStyleCount` to \~180/s and `TaskDuration` by \~15–25 ms/s
whenever any animation ran (538 recalcs / 3 s with the collector vs 54 without
for a composited-only state; a genuinely repainting animation such as the
`background-position` shimmer still recalculates and is real app cost). A
composited-only state must therefore report the app's own tens-of-recalcs per
second, not \~180/s.

The harness separates the probe from the measurement:

1. **Separate frame sampling pass.** For each visible scenario a small
   rAF-only collector (no LoAF observer) is installed for
   `min(seconds, 2)` seconds while the scenario activity runs; it keeps only
   the `requestAnimationFrame` timestamps. Its `Performance.getMetrics`
   counters are never snapshotted or used. `p95FrameGapMs` comes from these
   timestamps.
2. **Clean metric window.** The rAF collector is stopped and deleted _before_
   the metric window starts. Over the `--seconds` window the harness reads
   only CDP `Performance.getMetrics` deltas, `SystemInfo.getProcessInfo` CPU
   deltas, and a `long-animation-frame` `PerformanceObserver` (which has no
   per-frame callback — it only delivers entries for tasks ≥ 50 ms) for
   `longestTaskMs`. Reported `taskMsPerSec`, `layoutsPerSec`, `recalcsPerSec`,
   `longestTaskMs` and the CPU percentages therefore exclude the rAF probe's
   own cost.
3. **Hidden uses no page probe at all**: no rAF loop, no
   `PerformanceObserver`; its frame-dependent cells are `n/a`.

The pure function `aggregateProbeAwareScenario({ scenario, clean, frames })`
performs the merge: it reads main-thread and CPU metrics only from `clean`,
reads `p95FrameGapMs` only from the separate `frames` sample (or `n/a` when
`frames` is `null`), and ignores any metrics a frame pass carries.
`desktopPerf.test.mjs` pins this by feeding inflated metrics inside the frame
sample and asserting the reported rates come from the clean window.

## Metrics

Per scenario, measured over the clean `--seconds` window (except where noted):

| Metric           | Table column       | Definition                                                                                                                                                                                                       |
| ---------------- | ------------------ | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `taskMsPerSec`   | `task ms/s`        | Renderer main-thread busy time: `(ΔTaskDuration × 1000) / elapsed`, ms per second. `Performance.getMetrics` snapshots before and after the clean window (no rAF collector installed).                            |
| `layoutsPerSec`  | `layouts/s`        | `ΔLayoutCount / elapsed` per second from `Performance.getMetrics` in the clean window.                                                                                                                           |
| `recalcsPerSec`  | `recalcs/s`        | `ΔRecalcStyleCount / elapsed` per second from `Performance.getMetrics` in the clean window; excludes the probe's per-frame style recalcs.                                                                        |
| `longestTaskMs`  | `longest task ms`  | Longest `long-animation-frame` entry observed by a `PerformanceObserver` during the clean window; `0` if none (LoAF entries only exist for tasks ≥ 50 ms); `n/a` for `hidden` (no observer).                     |
| `p95FrameGapMs`  | `p95 frame gap ms` | Nearest-rank 95th percentile (`rank = ceil(0.95 × N)`) of gaps between consecutive `requestAnimationFrame` timestamps from the separate rAF sampling pass; `0` if fewer than two timestamps; `n/a` for `hidden`. |
| `rendererCpuPct` | `renderer CPU %`   | `ΔcpuTime / elapsed × 100` from `SystemInfo.getProcessInfo` on the browser socket, summed over entries of type `renderer`.                                                                                       |
| `gpuCpuPct`      | `GPU CPU %`        | Same, summed over entries of type `GPU`.                                                                                                                                                                         |
| `mainCpuPct`     | `main CPU %`       | Same, summed over entries of type `browser` (the Electron main process).                                                                                                                                         |

`SystemInfo.getProcessInfo` is requested on the browser-level CDP socket
(`/json/version` → `webSocketDebuggerUrl`). If that domain is unavailable all
three CPU columns print `n/a`; the CPU columns are informational and are not
budgeted. `Performance.enable` is called before the first snapshot so
`Performance.getMetrics` returns counters.

The table has a header naming every column with its unit, one row per measured
scenario, values rounded to at most one decimal, `n/a` where a cell was not
measured, and no ANSI colour codes.

## Budget check

With `--check`, every measured scenario is compared with
`apps/desktop/scripts/perf/budget.json` (or `--budget FILE`) on the five
budgeted metrics: `taskMsPerSec`, `layoutsPerSec`, `recalcsPerSec`,
`longestTaskMs` and `p95FrameGapMs`. A `null` threshold means **not budgeted**
for that scenario: it is skipped (so `hidden`, which measures frame-dependent
metrics as `n/a`, omits `longestTaskMs` and `p95FrameGapMs` with `null`). A
non-null threshold that is missing, or a non-numeric/n/a measurement for it,
still fails. For each scenario the harness prints `PASS <scenario>` or
`FAIL <scenario>`; for each breach it prints a line naming the scenario,
metric, measured value and threshold:

```text
FAIL idle
  idle p95FrameGapMs: measured 5.6 > threshold 0.001
```

Exit status is `0` when all measured scenarios are within budget and non-zero
otherwise. A missing scenario entry, missing non-null threshold or missing
measurement is reported as a failure. Without `--check` the harness just
prints the table.

## Measured base-commit run and budget rationale

Recorded on **2026-12-29 07:29 EST (-05:00)** against the installed base app
**2.3.11-fork.8** (Electron 44.5.1, Chrome 152.0.7977.130), source commit
`1bd2928e8d5bbc38d71aa3f420d3369329b1a260` (contains F-030), launched from
`/home/diamond/AppImages/lobehub-extracted/squashfs-root/lobehub-desktop` with
`--remote-debugging-port=9333`. Machine: Ryzen 7 7700 / RX 9070 XT, Linux x64,
Wayland/niri, display 2560×1440 @ 179.877 Hz, Node v22.23.4. Conversation open:
the Loop Planner topic, scrolled to the bottom (scroll range \~8.3k px), window
visible and focused, content viewport 2542×1382.

Command (pre-F-040 harness, single window with the rAF collector):

```sh
node apps/desktop/scripts/perf/desktopPerf.mjs --port 9333 --scenario all --seconds 5
```

```text
scenario  task ms/s  layouts/s  recalcs/s  longest task ms  p95 frame gap ms  renderer CPU %  GPU CPU %  main CPU %
idle           12.5          0          0                0               5.6               2        0.8         0.4
scroll        179.4        5.8       13.6                0              11.1            27.8        8.4           2
```

Repeat runs on the same base build (5 s windows, conversation scrolled to
different positions) showed: idle `taskMsPerSec` 12.5–22.3 (typical 13–14;
one noisy run 22.3), idle layouts/recalcs/longest all 0 and p95 5.6 ms;
scroll `taskMsPerSec` 140–215, `layoutsPerSec` 4.2–7.4, `recalcsPerSec`
10.6–26.0 (upper-message positions \~23–26/s, most positions 12–14),
`longestTaskMs` 0–57.0 (a single \~51–57 ms `long-animation-frame` entry on
upper messages; 0 in the recorded run) and p95 11.1–11.2 ms. CPU % is not
budgeted. New scenarios carry initial ceilings rather than a fresh base run:
`hidden` reuses the idle floor; `streaming`, `click` and `working` start with
headroom over the known F-037 working-state baseline (\~100–125 ms/s and
real \~180 recalc/s from the status-phrase shimmer) so the first recorded runs
can tighten them without false failures.

### Committed budgets

`budget.json` holds the maximum allowed value per scenario and metric:

| Scenario    | Metric          |         Base measured | Budget | Rationale                                                                 |
| ----------- | --------------- | --------------------: | -----: | ------------------------------------------------------------------------- |
| `idle`      | `taskMsPerSec`  |                  12.5 |     24 | 1.92× base (≤ 100); a per-frame main-thread animation (\~360 ms/s) fails  |
| `idle`      | `layoutsPerSec` |                     0 |      5 | zero baseline floor (≤ 30); a per-frame animation (\~180 layouts/s) fails |
| `idle`      | `recalcsPerSec` |                     0 |      5 | zero baseline floor; per-frame style work is \~180/s                      |
| `idle`      | `longestTaskMs` |                     0 |     60 | zero baseline floor just above the 50 ms LoAF threshold                   |
| `idle`      | `p95FrameGapMs` |                   5.6 |     10 | 1.79× base (≤ 25 ms)                                                      |
| `scroll`    | `taskMsPerSec`  |                 179.4 |    280 | 1.56× base; covers the 140–215 repeat range                               |
| `scroll`    | `layoutsPerSec` |                   5.8 |     10 | 1.72× base; covers the 4.2–7.4 repeat range                               |
| `scroll`    | `recalcsPerSec` |                  13.6 |     26 | 1.91× base; covers the 10.6–26.0 repeat range                             |
| `scroll`    | `longestTaskMs` | 0 (repeat runs 51–57) |     75 | 1.3–1.5× the upper-message LoAF; catches >200 ms scroll tasks             |
| `scroll`    | `p95FrameGapMs` |                  11.1 |     18 | 1.62× base                                                                |
| `streaming` | `taskMsPerSec`  |                 (new) |    400 | initial ceiling; 25 chunks/s of growing Markdown                          |
| `streaming` | `layoutsPerSec` |                 (new) |     60 | initial ceiling; row growth/layout per chunk                              |
| `streaming` | `recalcsPerSec` |                 (new) |    120 | initial ceiling; clean-window recalcs only                                |
| `streaming` | `longestTaskMs` |                 (new) |    150 | initial ceiling; catches multi-frame chunk stalls                         |
| `streaming` | `p95FrameGapMs` |                 (new) |     50 | initial ceiling; frame pass                                               |
| `click`     | `taskMsPerSec`  |                 (new) |    400 | initial ceiling; scripted message/accordion/tab clicks                    |
| `click`     | `layoutsPerSec` |                 (new) |     80 | initial ceiling; menu, accordion and tab layout                           |
| `click`     | `recalcsPerSec` |                 (new) |    150 | initial ceiling; hover/menu/accordion style work                          |
| `click`     | `longestTaskMs` |                 (new) |    150 | initial ceiling; catches >150 ms interaction tasks                        |
| `click`     | `p95FrameGapMs` |                 (new) |     50 | initial ceiling; frame pass                                               |
| `working`   | `taskMsPerSec`  |                 (new) |    300 | initial ceiling; F-037 baseline \~100–125 ms/s + tray animation           |
| `working`   | `layoutsPerSec` |                 (new) |     40 | initial ceiling; composited indicators should stay near 0                 |
| `working`   | `recalcsPerSec` |                 (new) |    360 | initial ceiling; status-phrase repaint is real \~180 recalc/s             |
| `working`   | `longestTaskMs` |                 (new) |    150 | initial ceiling                                                           |
| `working`   | `p95FrameGapMs` |                 (new) |     40 | initial ceiling; frame pass                                               |
| `hidden`    | `taskMsPerSec`  |                 (new) |     24 | same floor as idle; background window has no painting work                |
| `hidden`    | `layoutsPerSec` |                 (new) |      5 | same floor as idle                                                        |
| `hidden`    | `recalcsPerSec` |                 (new) |      5 | same floor as idle; no rAF probe inflating recalcs                        |
| `hidden`    | `longestTaskMs` |                   n/a |   null | not budgeted — no LoAF observer in hidden mode                            |
| `hidden`    | `p95FrameGapMs` |                   n/a |   null | not budgeted — no frame sampling in hidden mode                           |

Every non-zero base measurement gets a threshold below 2× its value, so
doubling the base run fails `--check`; zero measurements (`layoutsPerSec`,
`recalcsPerSec`, `longestTaskMs`) get a small absolute floor because 0 has no
ratio. The budgets are calibrated for this machine and its 179.877 Hz display;
other machines or display refresh rates are out of scope.

## Tests

The pure functions are unit-tested without connecting to CDP:

```sh
cd apps/desktop && bunx vitest run scripts/__tests__/desktopPerf.test.mjs
```

The tests cover nearest-rank p95 on known samples, aggregation from synthetic
`Performance.getMetrics` snapshots / rAF timestamps / LoAF entries /
`SystemInfo.getProcessInfo` entries, probe-aware aggregation (clean window
rates, separate frame sample, ignored probe metrics, hidden `n/a`), budget pass
and fail (naming the offending scenario and metric), `null` = not-budgeted
thresholds, scenario parsing (new scenarios, comma lists, `all` excludes
`hidden`), and the formatted table contents including `n/a` cells.
