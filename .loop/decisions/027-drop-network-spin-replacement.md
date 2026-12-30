# 027 — Drop the network-spin replacement from F-042; keep the shimmer fix

Status: accepted
Date: 2026-12-30

## Context

F-042 set out to cut the working-state residual: the status-phrase shimmer (`shinyTextStyles.shinyText`,
background-clip text swept by `background-position`, main-thread repaint per frame) and the
`@lobehub/ui` `Spin variant="network"` glyph (14 animated HTML elements: 9 node dots with per-node
0.2 s start delays, 3 particles, core, ring).

Four evaluation rounds on the shimmer converged and passed every target — working task 49.55 →
9.65 ms/s (−80 %), recalcs 92.75 → 16.8 (−82 %), trace UpdateLayoutTree −86 % / Paint −96 %,
shimmer ink parity 0.999–1.0007 normal and reduced motion, layouts/p95/`--check`/`--scenario all`
pass, TodoProgress banner converted.

The network-spin replacement did not converge:

- round 1: lost the nodes' per-node 0.2 s start delays (glyph differed up to 79 levels for the first 1.6 s);
- round 2: prestart overlay double-painted the node edges (ink +37 %);
- round 3: prestart ink ratio 1.36 vs required 0.99–1.01;
- round 4: a registered-custom-property animation (`--lobe-netspin-pre-even/odd` in `background-image`)
  could hold the prestart boundary, but it is main-thread style/paint for the first 2 s of every spindle
  mount: live tool-row task median 100.2 vs base 63.4 ms/s (+58 %, allowed +15 %), prestart ink 1.31× base,
  and the prestart states still exceed base ink through 1.6 s.

Baseline spin costs are composited opacity animations and showed no measurable gain from the
replacement (round-2 tool-row base 77.1 vs candidate 84.2 ms/s; round-4 GPU +11.5 % within limit).
Reproducing the base's per-node start delays, its ink, and staying compositor-only within ≤ 8
animated elements is not achievable with the approaches tried; keeping the stock `Spin` is base.

## Decision

1. Drop the network-spin replacement from F-042 (contract v4): the conversation working rows keep
   the stock `@lobehub/ui` `Spin variant="network"`; the local `NetworkSpin` work is reverted.
2. Keep F-042's shimmer result (status phrase + TodoProgress banner) — all measured targets met.
3. Keep a guardrail that the live tool-row state stays no worse than base (task ms/s, GPU % within +15 %).

## Consequences

- F-042 lands the −80 % working-state task / −82 % recalcs shimmer win without a spinner regression.
- The network spin glyph stays as shipped by `@lobehub/ui`; a cheaper equivalent would need
  per-node delays reproduced without main-thread animation (not found).

## Alternatives

- A third prestart scheme (e.g. per-node opacity layers, 9–14 animated elements) — that is exactly
  the base implementation; no gain.
- Relax per-node start delay parity — rejected: visible motion change.

## Revisit if

- A compositor-only way to reproduce per-node start delays within ≤ 8 animated elements is found
  (e.g. a stepped opacity keyframe on a single masked layer with no custom-property animation).
