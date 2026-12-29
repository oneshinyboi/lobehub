# Desktop performance harness

`desktopPerf.mjs` is a CDP-driven measuring instrument for the running LobeHub
Desktop app (Electron 44). It attaches to the app's remote debugging port,
runs one or two scripted usage scenarios, prints one table of CPU, layout and
frame-gap costs, and — with `--check` — fails with a non-zero exit status when
any measured scenario is over its committed budget.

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

- a conversation open with enough messages to scroll;
- the app window **visible and focused** (not minimized, not covered by another
  window, not on a hidden workspace).

Before measuring, the harness probes `requestAnimationFrame` for \~300 ms. If
fewer than two frames arrive (the window is minimized, occluded or otherwise
not painting — `document.visibilityState` alone still reports `visible` for an
occluded window on this desktop), it refuses to measure: it prints a clear
error asking to bring the window to the front and exits non-zero, without
printing any metrics. Bring the window to the front and rerun.

## Commands and options

```text
node apps/desktop/scripts/perf/desktopPerf.mjs [--port N] [--target SUBSTR]
  [--scenario idle|scroll|all] [--seconds N] [--check] [--budget FILE]
```

| Option                         | Meaning                                                        | Default                                            |
| ------------------------------ | -------------------------------------------------------------- | -------------------------------------------------- |
| `--port N`                     | Remote debugging port (`http://127.0.0.1:<port>/json`)         | `$LOBE_PERF_PORT`, then `9222`                     |
| `--target SUBSTR`              | Attach to the page target whose URL or title contains `SUBSTR` | page target whose URL starts with `app://renderer` |
| `--scenario idle\|scroll\|all` | Scenario(s) to measure; `all` runs `idle` then `scroll`        | `all`                                              |
| `--seconds N`                  | Measurement window per scenario, seconds                       | `5`                                                |
| `--check`                      | Compare every measured scenario against the budget file        | off                                                |
| `--budget FILE`                | Budget file used by `--check`                                  | `apps/desktop/scripts/perf/budget.json`            |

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

The harness is read-only towards the app: it uses CDP inspection
(`Performance`, `Runtime`, `SystemInfo`) plus the wheel input above, and
removes its temporary page globals when finished.

## Metrics

Per scenario, measured over the `--seconds` window:

| Metric           | Table column       | Definition                                                                                                                                                                                       |
| ---------------- | ------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `taskMsPerSec`   | `task ms/s`        | Renderer main-thread busy time: `(ΔTaskDuration × 1000) / elapsed`, ms per second. `Performance.getMetrics` snapshots before and after the window.                                               |
| `layoutsPerSec`  | `layouts/s`        | `ΔLayoutCount / elapsed` per second from `Performance.getMetrics`.                                                                                                                               |
| `recalcsPerSec`  | `recalcs/s`        | `ΔRecalcStyleCount / elapsed` per second from `Performance.getMetrics`.                                                                                                                          |
| `longestTaskMs`  | `longest task ms`  | Longest `long-animation-frame` entry observed by a `PerformanceObserver` during the window; `0` if none (LoAF entries only exist for tasks ≥ 50 ms).                                             |
| `p95FrameGapMs`  | `p95 frame gap ms` | Nearest-rank 95th percentile (`rank = ceil(0.95 × N)`) of gaps between consecutive `requestAnimationFrame` timestamps collected in the page during the window; `0` if fewer than two timestamps. |
| `rendererCpuPct` | `renderer CPU %`   | `ΔcpuTime / elapsed × 100` from `SystemInfo.getProcessInfo` on the browser socket, summed over entries of type `renderer`.                                                                       |
| `gpuCpuPct`      | `GPU CPU %`        | Same, summed over entries of type `GPU`.                                                                                                                                                         |
| `mainCpuPct`     | `main CPU %`       | Same, summed over entries of type `browser` (the Electron main process).                                                                                                                         |

`SystemInfo.getProcessInfo` is requested on the browser-level CDP socket
(`/json/version` → `webSocketDebuggerUrl`). If that domain is unavailable all
three CPU columns print `n/a`; the CPU columns are informational and are not
budgeted. `Performance.enable` is called before the first snapshot so
`Performance.getMetrics` returns counters.

The table has a header naming every column with its unit, one row per measured
scenario, values rounded to at most one decimal, and no ANSI colour codes.

## Budget check

With `--check`, every measured scenario is compared with
`apps/desktop/scripts/perf/budget.json` (or `--budget FILE`) on the five
budgeted metrics: `taskMsPerSec`, `layoutsPerSec`, `recalcsPerSec`,
`longestTaskMs` and `p95FrameGapMs`. For each scenario the harness prints
`PASS <scenario>` or `FAIL <scenario>`; for each breach it prints a line
naming the scenario, metric, measured value and threshold:

```text
FAIL idle
  idle p95FrameGapMs: measured 5.6 > threshold 0.001
```

Exit status is `0` when all measured scenarios are within budget and non-zero
otherwise. A missing scenario entry, threshold or measurement is reported as a
failure. Without `--check` the harness just prints the table.

## Measured base-commit run and budget rationale

Recorded on **2026-12-29 07:29 EST (-05:00)** against the installed base app
**2.3.11-fork.8** (Electron 44.5.1, Chrome 152.0.7977.130), source commit
`1bd2928e8d5bbc38d71aa3f420d3369329b1a260` (contains F-030), launched from
`/home/diamond/AppImages/lobehub-extracted/squashfs-root/lobehub-desktop` with
`--remote-debugging-port=9333`. Machine: Ryzen 7 7700 / RX 9070 XT, Linux x64,
Wayland/niri, display 2560×1440 @ 179.877 Hz, Node v22.23.4. Conversation open:
the Loop Planner topic, scrolled to the bottom (scroll range \~8.3k px), window
visible and focused, content viewport 2542×1382.

Command:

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
budgeted.

### Committed budgets

`budget.json` holds the maximum allowed value per scenario and metric:

| Scenario | Metric          |         Base measured | Budget | Rationale                                                                 |
| -------- | --------------- | --------------------: | -----: | ------------------------------------------------------------------------- |
| `idle`   | `taskMsPerSec`  |                  12.5 |     24 | 1.92× base (≤ 100); a per-frame main-thread animation (\~360 ms/s) fails  |
| `idle`   | `layoutsPerSec` |                     0 |      5 | zero baseline floor (≤ 30); a per-frame animation (\~180 layouts/s) fails |
| `idle`   | `recalcsPerSec` |                     0 |      5 | zero baseline floor; per-frame style work is \~180/s                      |
| `idle`   | `longestTaskMs` |                     0 |     60 | zero baseline floor just above the 50 ms LoAF threshold                   |
| `idle`   | `p95FrameGapMs` |                   5.6 |     10 | 1.79× base (≤ 25 ms)                                                      |
| `scroll` | `taskMsPerSec`  |                 179.4 |    280 | 1.56× base; covers the 140–215 repeat range                               |
| `scroll` | `layoutsPerSec` |                   5.8 |     10 | 1.72× base; covers the 4.2–7.4 repeat range                               |
| `scroll` | `recalcsPerSec` |                  13.6 |     26 | 1.91× base; covers the 10.6–26.0 repeat range                             |
| `scroll` | `longestTaskMs` | 0 (repeat runs 51–57) |     75 | 1.3–1.5× the upper-message LoAF; catches >200 ms scroll tasks             |
| `scroll` | `p95FrameGapMs` |                  11.1 |     18 | 1.62× base                                                                |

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
`SystemInfo.getProcessInfo` entries, budget pass and fail (naming the offending
scenario and metric), and the formatted table contents.
