# 025 — Replace SMIL spinner animations with a composited CSS spin

Status: proposed
Date: 2026-12-29

## Context

Measured over CDP on the running app (relaunched with `--remote-debugging-port=9333`;
Electron 44.5.1 / Chrome 152; display 2560x1440 @ 179.877 Hz).

Idle with an agent turn open, three-second windows:

- renderer `TaskDuration` 1.09 s / 3 s (36 % of a core), `LayoutCount` 544 / 3 s
  (~180/s = one layout per display frame), `ScriptDuration` 0.01 s (no JS);
- GPU process 21-22 % of a core;
- no DOM mutations, no `requestAnimationFrame` calls, no long-animation-frame entries.

Tracing attributed the frame loop to `smil_time_container.cc :: ServiceOnNextFrame`
(478x / 3 s): one SVG SMIL `<animateTransform repeatCount="indefinite">` in the
sidebar's running-topic spinner (`src/components/RingLoading.tsx`, 14 px `anticon`).

A/B on the same page (SMIL paused via `svg.pauseAnimations()`, CSS spin injected):

| variant                                         | TaskDuration / 3 s | LayoutCount / 3 s | GPU  |
| ----------------------------------------------- | ------------------ | ----------------- | ---- |
| SMIL running                                    | 1.09 s (36 %)      | 544               | 22 % |
| SMIL paused                                    | 0.13 s (4 %)       | 188               | 10 % |
| SMIL paused + CSS `transform: rotate` on `<svg>`| 0.18 s (6 %)       | 215               | -    |
| CSS `transform: rotate` on inner `<path>`      | 1.05 s (35 %)      | 543               | -    |

SMIL cannot be composited: every frame recalculates style (19 elements), lays out
(58 dirty objects), paints and re-layerizes (~0.9 ms) on the main thread at display
rate. A CSS transform animation on the `<svg>` root (an HTML-level box) composites;
CSS transforms on SVG children (`path`, `g`) still do not in Chromium 152.

SMIL is used in exactly three components:

- `src/components/RingLoading.tsx` — 27 uses: the sidebar topic row while a topic runs
  (i.e. the whole time an agent runs), StatusDot, Overview, BackgroundTasks, Home
  RunningGlyph, Acceptance CheckerDock, GitStatus, topic lists;
- `src/features/AgentTasks/AgentTaskDetail/TopicStatusIcon.tsx` — `RunningIcon`;
- `src/components/StopLoading.tsx` — TaskDetailRunPauseAction.

RingLoadingIcon and TopicStatusIcon's RunningIcon are rotationally symmetric apart
from the arc (full ring plus a centre dot), so rotating the whole `<svg>` looks
identical. StopLoadingIcon's centre square must not rotate.

Scroll path, for reference (40 wheel events over ~3.5 s in the open conversation):
main thread ~60 % busy; `UpdateStyleAndLayout` 896 ms and `UpdateLayoutTree` 776 ms;
JS `FunctionCall` 1.20 s — React work loop `ae` 758 ms / 112 calls, message row `p`
94 ms / 40, assistant group `e` 218 ms / 3 (73 ms each); max task 218 ms, several
40-57 ms; BeginMainFrame gap p50 5.8 ms, p95 47 ms, max 221 ms.

## Decision (proposed)

1. First feature: drop SMIL from the three spinner components and spin the `<svg>`
   root with a CSS `transform: rotate` animation (RingLoadingIcon, TopicStatusIcon
   RunningIcon). For StopLoadingIcon split the static centre square from the rotating
   arc, or rotate only a wrapper that holds nothing asymmetric. Keep the
   `prefers-reduced-motion` behaviour the rest of the app uses.
2. Verify with the same CDP measurement: renderer `TaskDuration` and `LayoutCount`
   per 3 s with a topic running, and the GPU process CPU; no visual change.
3. Later, separate: the scroll-path re-render cost (message row React work + the
   scroll-time style recalc), using the existing render-budget E2E.

## Alternatives

- Keep SMIL — rejected: 8x the main-thread cost of the composited animation at every
  usage site and every display refresh.
- CSS transform on the SVG child (`path`/`g`) — rejected: measured still main-thread
  in Chromium 152 (1.05 s / 3 s).
- Lower the refresh rate — hides the multiplier, does not fix the work.
- Change the shell (MyGo/Tauri) — does not touch this cost and is not merge-safe.

## Revisit if

- Chromium starts compositing SVG child transforms (then the path-level fix suffices);
- the spinner becomes a CSS conic-gradient (measure paint the same way).
