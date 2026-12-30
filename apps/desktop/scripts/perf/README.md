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

## Evaluation environment: the 60 Hz headless cage desk

Every budget and base number in this README is calibrated in the **headless
cage desk**, never on the host display. The harness itself is unchanged (same
CLI, scenarios, metrics and `--check` semantics); only the environment it is
calibrated in and the committed ceilings moved to the desk.

A desk is a headless cage (`WLR_BACKENDS=headless`) with its own niri, D-Bus
session bus and at-spi bus, running on a dedicated runtime directory
(`/run/user/1000/ncu-d/<name>`). Facts about the desk used for this baseline:

- **Display**: 2560×1440 at **60 Hz** — the desk niri output reports one mode,
  60000 mHz (`is_custom_mode: true`); a 180 Hz mode is refused by the headless
  output. rAF runs at 59–61 frames/s and the `p95FrameGapMs` floor is the
  60 Hz frame interval, \~16.7 ms.
- **Window**: the app's content viewport is **1256×1408** (smaller and
  differently shaped than the 1266×1382 host-display window, so layout-bound
  numbers such as the `click` scenario are not interchangeable with the old
  display numbers).
- **GPU**: the hardware GPU is used through the render node — WebGL reports
  `ANGLE (AMD, AMD Radeon RX 9070 XT (radeonsi gfx1201 ACO), OpenGL ES 3.2)`,
  not a software rasteriser.
- **No host display or focus use**: the app copy, its window, focus and
  workspaces live entirely inside the desk. Nothing appears on the user's
  display, the user's own running LobeHub (the device gateway) and its window
  are never touched or signalled, and no host niri focus/workspace action is
  used.

### Start and stop a desk

```sh
# Start a fresh 2560x1440 desk (names are lower-case letters, digits and dashes)
niri-computer-use desk start --size 2560x1440 f045

# List desks and their records
niri-computer-use desk list

# Stop it when finished
niri-computer-use desk stop f045
```

`desk start` prints the desk record and writes it to
`/run/user/1000/ncu-d/<name>/desk.json`. Its `endpoints` carry the desk's
`niri_socket`, `wayland_display`, `session_bus` (D-Bus) and
`accessibility_bus` (at-spi); the desk directory also has a `tmp/` directory
for `TMPDIR`. Use `NIRI_SOCKET=<desk endpoints.niri_socket> niri msg …` only
for desk-side inspection; never run host niri focus/workspace actions.

### App copy built from the commit under test

The harness attaches to a working copy of the app built from the commit being
measured (the base commit for a baseline, the candidate for A/B). The
installed AppImage is never modified. A typical preparation:

1. Copy the extracted app
   (`/home/diamond/AppImages/lobehub-extracted/squashfs-root`) into an eval
   directory, for example `~/.lobe-eval/<feature>/base-app`.
2. Build the main and renderer bundles from the commit under test in
   `apps/desktop`:
   `bunx vite build --config vite.main.config.ts` (main) and
   `bun run build:renderer` (renderer + stream).
3. Repack `apps/desktop/dist/main` and `apps/desktop/dist/renderer` into the
   copy's `resources/core.asar`: replace those two `dist/` trees and recompute
   each new file's SHA-256 integrity, leaving the copy's `app.asar`, preload
   and other resources from the installed app in place.

The desktop package's build-time-only devDependencies
(`@vanilla-extract/vite-plugin`, `zod-compiler`, …) are not part of the root
workspace install; stub them under the (gitignored) `node_modules` for a local
build only. Build output is gitignored and never committed.

### Isolated profile copy

Never point the eval copy at `~/.config/LobeHub`. Snapshot an isolated copy:

- Copy the profile directory except `Singleton*`, `DevToolsActivePort`,
  caches and the live database files.

- Snapshot the SQLite database consistently:

  ```sh
  sqlite3 ~/.config/LobeHub/lobehub-storage/local-database.sqlite3 \
    ".backup '/path/to/profile/lobehub-storage/local-database.sqlite3'"
  ```

- In the copy's `lobehub-settings.json`, redirect `storagePath` to
  `<profile>/lobehub-storage` in the copy, set `gatewayEnabled: false` and
  `gatewayKeepAwake: false` (the copy must never connect as a device gateway),
  keep `desktopOnboardingCompleted: true`, the existing signed-in tokens and
  `dataSyncConfig.active: true` so the open conversation loads.

- Remove `Singleton*` and `DevToolsActivePort` from the copy before launching.

### Launch the app inside the desk

Launch the app copy detached with the desk environment, the isolated profile
and a CDP port of its own (e.g. 9451 — never the user's 9333/9222; 9222 is
bound by a podman conmon socket on this box):

```sh
D=/run/user/1000/ncu-d/<name>
setsid nohup env -u DISPLAY \
  XDG_RUNTIME_DIR="$D" \
  WAYLAND_DISPLAY=wayland-1 \
  NIRI_SOCKET="<desk endpoints.niri_socket>" \
  DBUS_SESSION_BUS_ADDRESS="<desk endpoints.session_bus>" \
  AT_SPI_BUS_ADDRESS="<desk endpoints.accessibility_bus>" \
  TMPDIR="$D/tmp" \
  LOBE_IPC_ID=eval-perf-<name> \
  ~/.lobe-eval/<feature>/base-app/lobehub-desktop \
  --no-sandbox --ozone-platform-hint=auto \
  --user-data-dir=<profile> --remote-debugging-port=9451 \
  > /tmp/perf-<name>.log 2>&1 < /dev/null &
echo "app=$!"
```

`XDG_RUNTIME_DIR` must be the desk directory so the app connects to the desk's
Wayland socket (not the host's); leave `DISPLAY` unset. `WAYLAND_DISPLAY` is
`wayland-1` inside the desk (also in the record).

Setup the measurement run needs:

- the **Loop Planner conversation** open
  (`app://renderer/agent/agt_K53pT283AoL6/tpc_bWQaVbsloqnM`) and **settled** —
  no running operation;
- the **working sidebar on the skills tab** and the conversation **scrolled to
  the bottom**;
- **confirmed desk state** via CDP: content viewport 1256×1408,
  `document.hasFocus()` true, the ANGLE AMD hardware renderer string above,
  and `requestAnimationFrame` at \~60/s.

Stop the copy through its own CDP browser socket (or kill only the PID you
recorded), then stop the desk:

```sh
# uid 1 of the copy's own browser socket; prints nothing on success
node -e 'fetch("http://127.0.0.1:9451/json/version").then(r=>r.json()).then(v=>{const ws=new WebSocket(v.webSocketDebuggerUrl);ws.onopen=()=>{ws.send(JSON.stringify({id:1,method:"Browser.close"}));setTimeout(()=>process.exit(0),1500)}})'
sleep 2
niri-computer-use desk stop <name>
```

**Process safety:** the user's running LobeHub is also the device gateway —
never signal, close or kill it, and never use `pkill`, `killall`,
`kill -<pgid>`, `kill 0` or a pattern kill (`pkill -f lobehub` / `electron` /
`LobeHub`); the pattern also matches the tool shell running the command.
Stop only your own PID or use CDP `Browser.close`, then `desk stop`.

For the `hidden` scenario, make the desk window stop painting first: minimize
it through the app's own IPC from the page
`window.electronAPI.invoke('windows.minimizeWindow')` — verify
`document.visibilityState === 'hidden'` and zero rAF frames in a 1 s probe —
or move the window to another workspace **of the desk**. Never switch the
host's workspace.

### Historical 180 Hz display measurements (not comparable)

Earlier versions of this README recorded numbers from the host display
(2560×1440 @ 179.877 Hz, window 1266×1382, pre-F-040 harness with the
in-window rAF collector): `idle 12.5 / 0 / 0 / 0 / 5.6` and
`scroll 179.4 / 5.8 / 13.6 / 0 / 11.1` (task ms/s, layouts/s, recalcs/s,
longest task ms, p95 frame gap ms), plus repeat ranges and initial ceilings
for the newer scenarios. Those were **180 Hz display measurements**, historical
and **not comparable** to the 60 Hz desk numbers or budgets; the ceilings
derived from them have been replaced. Do not copy them into `budget.json`.

## Commands and options

```text
node apps/desktop/scripts/perf/desktopPerf.mjs [--port N] [--target SUBSTR]
  [--scenario idle|scroll|streaming|click|working|hidden|all] [--seconds N]
  [--check] [--budget FILE]
```

| Option            | Meaning                                                                                             | Default                                            |
| ----------------- | --------------------------------------------------------------------------------------------------- | -------------------------------------------------- |
| `--port N`        | Remote debugging port (`http://127.0.0.1:<port>/json`); pass the desk copy's own port               | `$LOBE_PERF_PORT`, then `9222`                     |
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
  **Precondition:** an open conversation and a visible, painting desk window
  (for the painting preflight).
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
  visible, painting desk window (for the painting preflight). No Event Timing
  column is emitted (optional follow-up).
- **`working`** — seeds a running operation in the open conversation:
  `window.__LOBE_STORES.chat().startOperation({ operationId, type:
'execAgentRuntime', context: { agentId, topicId }, metadata: { startTime:
Date.now(), turnStartTime: Date.now() } })`, waits for the status tray
  (`OpStatusTray`'s orbit glyph) to render, measures the window, and calls
  `completeOperation(operationId)` in a `finally` (no leftover running
  operation). **Precondition:** an open conversation and a visible, painting
  desk window (for the painting preflight).
- **`hidden`** — measures the window using only CDP `Performance.getMetrics`
  and `SystemInfo.getProcessInfo`: no rAF preflight, no page probe, no
  `PerformanceObserver`. It works while the window is minimized (the app's
  `windows.minimizeWindow` IPC) or otherwise not painting in the desk, and
  also on a visible window. `longest task ms` and `p95 frame gap ms` report
  **`n/a`** because no page probe or frame sampling ran. **Precondition:** a
  connected app; no visible window needed.

The harness changes no app state permanently: the streaming message is
removed, the working operation is completed, and the clicked UI is restored.
Scenario setup/cleanup only uses the open conversation's store state and CDP
input; it does not touch other topics, account data or server records.

Before measuring a visible scenario, the harness probes
`requestAnimationFrame` for \~300 ms. If fewer than two frames arrive (the
window is minimized, occluded or on an inactive workspace — on the desk that
means minimized or on another desk workspace, where rAF stops), it refuses to
measure: it prints a clear error asking to bring the window to the front and
exits non-zero, without printing any metrics. The probe is deleted after the
check; visible scenarios otherwise keep this preflight.

## Probe-aware measurement

The old collector installed a `requestAnimationFrame` loop for frame
timestamps _inside the same window_ as the `Performance.getMetrics` snapshots.
On the earlier 180 Hz display setup that loop's own per-frame callback forced a
style recalculation every frame and added renderer main-thread time: measured
on this box it inflated `RecalcStyleCount` to \~180/s and `TaskDuration` by
\~15–25 ms/s whenever any animation ran (538 recalcs / 3 s with the collector
vs 54 without for a composited-only state; a genuinely repainting animation
such as the `background-position` shimmer still recalculates and is real app
cost). A composited-only state must therefore report the app's own
tens-of-recalcs per second, not e.g. \~60/s from the probe itself on the desk.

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
  idle taskMsPerSec: measured 4.2 > threshold 3
```

Exit status is `0` when all measured scenarios are within budget and non-zero
otherwise. A missing scenario entry, missing non-null threshold or missing
measurement is reported as a failure. Without `--check` the harness just
prints the table.

## Desk baseline runs and budget rationale (60 Hz)

Recorded on **2026-12-30 \~01:22–01:37 EST (-05:00)** in a fresh headless desk
`f045` (2560×1440 @ 60 Hz), against the base app built from the contract base
`9ee379a279ffa710e99d3d1371573b0ddbba6a55` (attempt base `98ce6f3f3a5c8d66f1e5adc923d7cee3b374df72`,
which only adds the F-045 contract files; app code is unchanged). The app copy
is the installed `2.3.11-fork.8` shell (Electron 44.5.1) with `dist/main` and
`dist/renderer` built from that base commit; Node v22.23.4; machine Ryzen 7
7700 / RX 9070 XT, Linux x64. Desk state: Loop Planner conversation
(`tpc_bWQaVbsloqnM`) settled with no running operation, working sidebar on the
skills tab, conversation scrolled to the bottom; content viewport 1256×1408;
`document.hasFocus()` true; WebGL renderer
`ANGLE (AMD, AMD Radeon RX 9070 XT (radeonsi gfx1201 ACO), OpenGL ES 3.2)`;
rAF 59–61 frames/s.

Commands (run from the repository root against the desk app's own CDP port;
the interactive pair is two fresh-launch runs with the standard state
re-applied between them, and `hidden` is two runs with the window minimized
through the app's own IPC):

```sh
# Two runs of the five interactive scenarios
node apps/desktop/scripts/perf/desktopPerf.mjs --port 9451 --scenario all --seconds 5
node apps/desktop/scripts/perf/desktopPerf.mjs --port 9451 --scenario all --seconds 5

# `hidden`, with the desk window minimized through windows.minimizeWindow
node apps/desktop/scripts/perf/desktopPerf.mjs --port 9451 --scenario hidden --seconds 5
node apps/desktop/scripts/perf/desktopPerf.mjs --port 9451 --scenario hidden --seconds 5
```

### Measured base rows (two runs per scenario)

```text
scenario   task ms/s  layouts/s  recalcs/s  longest task ms  p95 frame gap ms
idle (1)         1.3          0          0                0              16.8
idle (2)        26.3          0          0                0              16.7
scroll (1)      28.5          0          1                0              22.3
scroll (2)      35.9          0          1                0              35.4
streaming (1)  104.4          0          0                0              18.6
streaming (2)   96.4          0          0                0              17.4
click (1)      439.6       62.0      170.8            258.4              35.0
click (2)      430.4       51.9      163.8            216.0              36.0
working (1)     86.9        2.4       95.5                0              17.9
working (2)     68.2        2.8       93.7                0              18.1
hidden (1)       0.1          0          0              n/a               n/a
hidden (2)       0.5          0          0              n/a               n/a
```

The second `idle` run (26.3 ms/s) captures the app's own \~60 s post-launch
background check burst; a long-settled app idles at \~0.2–2 ms/s. It is part
of the measured base because a fresh-launch two-run sequence can hit it.

Medians of the two runs (the base table used for the ceilings below):

| Scenario    | `taskMsPerSec` | `layoutsPerSec` | `recalcsPerSec` | `longestTaskMs` | `p95FrameGapMs` |
| ----------- | -------------: | --------------: | --------------: | --------------: | --------------: |
| `idle`      |           13.8 |               0 |               0 |               0 |           16.75 |
| `scroll`    |           32.2 |               0 |               1 |               0 |           28.85 |
| `streaming` |          100.4 |               0 |               0 |               0 |            18.0 |
| `click`     |          435.0 |           56.95 |           167.3 |           237.2 |            35.5 |
| `working`   |          77.55 |             2.6 |            94.6 |               0 |            18.0 |
| `hidden`    |            0.3 |               0 |               0 |             n/a |             n/a |

### Derived ceilings

Calibration rule: each non-null rate ceiling (`taskMsPerSec`, `layoutsPerSec`,
`recalcsPerSec`) is derived from the measured base median with 1.25–3×
headroom; `longestTaskMs` / `p95FrameGapMs` ceilings stay at or above the
measured base with a margin of at most +40 ms (or `null` where the metric is
`n/a`, as for `hidden`); no ceiling is below the measured base median. The old
180 Hz numbers were not reused.

| Scenario    | Metric          | Base median | Ceiling | Headroom / rationale                                           |
| ----------- | --------------- | ----------: | ------: | -------------------------------------------------------------- |
| `idle`      | `taskMsPerSec`  |        13.8 |      40 | 2.90× base (includes the \~60 s post-launch burst)             |
| `idle`      | `layoutsPerSec` |           0 |       5 | zero-base floor (0 has no ratio)                               |
| `idle`      | `recalcsPerSec` |           0 |       5 | zero-base floor                                                |
| `idle`      | `longestTaskMs` |           0 |      40 | base 0 + 40 ms; LoAF entries start at 50 ms, so any LoAF fails |
| `idle`      | `p95FrameGapMs` |       16.75 |      40 | base + 23.25 ms (desk floor is the 16.7 ms frame interval)     |
| `scroll`    | `taskMsPerSec`  |        32.2 |      95 | 2.95× base                                                     |
| `scroll`    | `layoutsPerSec` |           0 |       5 | zero-base floor                                                |
| `scroll`    | `recalcsPerSec` |           1 |       3 | 3.00× base (the maximum allowed headroom)                      |
| `scroll`    | `longestTaskMs` |           0 |      40 | base 0 + 40 ms                                                 |
| `scroll`    | `p95FrameGapMs` |       28.85 |      65 | base + 36.15 ms                                                |
| `streaming` | `taskMsPerSec`  |       100.4 |     300 | 2.99× base                                                     |
| `streaming` | `layoutsPerSec` |           0 |       5 | zero-base floor                                                |
| `streaming` | `recalcsPerSec` |           0 |       5 | zero-base floor                                                |
| `streaming` | `longestTaskMs` |           0 |      40 | base 0 + 40 ms                                                 |
| `streaming` | `p95FrameGapMs` |        18.0 |      50 | base + 32 ms                                                   |
| `click`     | `taskMsPerSec`  |       435.0 |    1300 | 2.99× base                                                     |
| `click`     | `layoutsPerSec` |       56.95 |     170 | 2.99× base                                                     |
| `click`     | `recalcsPerSec` |       167.3 |     500 | 2.99× base                                                     |
| `click`     | `longestTaskMs` |       237.2 |     277 | base + 39.8 ms                                                 |
| `click`     | `p95FrameGapMs` |        35.5 |      70 | base + 34.5 ms                                                 |
| `working`   | `taskMsPerSec`  |       77.55 |     230 | 2.97× base                                                     |
| `working`   | `layoutsPerSec` |         2.6 |       7 | 2.69× base                                                     |
| `working`   | `recalcsPerSec` |        94.6 |     280 | 2.96× base                                                     |
| `working`   | `longestTaskMs` |           0 |      40 | base 0 + 40 ms                                                 |
| `working`   | `p95FrameGapMs` |        18.0 |      50 | base + 32 ms                                                   |
| `hidden`    | `taskMsPerSec`  |         0.3 |     0.9 | 3.00× base (the maximum allowed headroom)                      |
| `hidden`    | `layoutsPerSec` |           0 |       5 | zero-base floor                                                |
| `hidden`    | `recalcsPerSec` |           0 |       5 | zero-base floor                                                |
| `hidden`    | `longestTaskMs` |         n/a |    null | not budgeted — no LoAF observer in hidden mode                 |
| `hidden`    | `p95FrameGapMs` |         n/a |    null | not budgeted — no frame sampling in hidden mode                |

Where the measured median is exactly 0 the ratio is undefined; following the
previous budget's convention those cells get a small absolute floor (5/s for
`layoutsPerSec`/`recalcsPerSec`; 40 ms for `longestTaskMs`, the maximum allowed
+40 ms margin and just below the 50 ms LoAF threshold). On this desk state
`idle`, `streaming` and `hidden` measured 0 layouts and 0 recalcs; `scroll`
measured 0 layouts and 1 recalc/s.

These budgets are **60 Hz desk regression ceilings, not refresh targets**: the
desk is fixed at 60 Hz, so animation-bound numbers scale with that refresh
rate; the user's laptop is 120 Hz and other displays differ. General fixes are
judged by relative A/B (base vs candidate) measured in the same desk setup —
do not compare a desk number directly with a number from another refresh rate.

Verified on the desk app: `node apps/desktop/scripts/perf/desktopPerf.mjs --port <desk cdp> --check --scenario all --seconds 5` passes twice (exit 0)
and `--check --scenario hidden --seconds 5` passes with the window minimized
through `windows.minimizeWindow` (exit 0); `--scenario all --seconds 3` exits 0
and leaves no temporary perf message or running operation.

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
