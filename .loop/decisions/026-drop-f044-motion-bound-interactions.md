# 026 — Drop F-044: the click interaction cost is motion-bound

Status: accepted
Date: 2026-12-30

## Context

F-044 ("Interaction cost: cut click, popover and tab-switch work") targeted the F-040 harness
`click` scenario: 5 s of real CDP clicks — message action-bar menu open/close, accordion toggle
when one is in view, working-sidebar tab switches. Those interactions are motion-heavy by design.

Two rounds of evidence:

- **Round 1** (candidate `cfdd978335`, base `b07543216f`): FAIL. It reached the numbers (task
  −56 %, trace total −43 %, ULT events −57 %, no task ≥ 50 ms) only by removing/shortening motion:
  menu popup fade/scale, menu-item/trigger transitions, focus-ring animation, workspace-tab fadeIn
  + hover transitions and ProcessFold/WorkflowCollapse panel/chevron transitions were stripped
  (injected `transition:none !important` sheet and edits). That violates "looks and behaves
  exactly as before".
- **Contract revised** (`782cae8f35`): motion audit as hard gate (every transition/animation keeps
  base property/duration/delay/easing/appearance); targets changed to relative, motion-preserving
  ones — hover-in recalcs ≥ 40 % below base, click A/B median task and recalcs ≥ 10 % below base,
  layouts/longest/p95 within +5 %; trace FunctionCall ≥ 25 % below base, FC+ULT+Layout ≥ 15 %
  below, ULT count ≥ 10 % below, Layout time not worse; `--check --scenario click` dropped.
- **Round 2** (candidate `37a7d6edf5`, base `7acf0b4697`): FAIL. Motion and behaviour were preserved
  and the diff was clean (9 files, all in the allowed Conversation paths), but:
  - click A/B same-state pair: candidate 579.25 task / 231.3 recalcs / 66.75 layouts vs base 504.45
    / 203.35 / 29.95 → task **+14.8 %**, recalcs **+13.7 %**, layouts **+123 %**. 4-run medians:
    candidate 551.35 / 222.8 / 53.8 vs base 534.45 / 213.45 / 42.35 (+3.2 % / +4.4 % / +27 %).
    Targets were −10 % task/recalcs.
  - trace (5 s fixed sequence): FunctionCall 1044.1 vs 1037.9 ms (**+0.6 %**, needed −25 %);
    FunctionCall+ULT+Layout −4.1 % (needed −15 %); only ULT count (−15.1 %) and Layout time
    (−19.3 %) improved — style-side work only, script work unchanged.
  - hover baseline drift: the revised contract's "base ~62 recalcs hover-in → ≤ 37" came from an
    earlier conversation state/row. In today's settled state base hover-in is 12–13 recalcs and
    the candidate 12–15 — no measurable win.
  - the fold keep-mount increased mounted DOM (783 elements on a 21-step fold after close) and
    coincided with the higher layout counts.

Attribution (implementer + evaluator): with motion intact, ~90–95 % of the click scenario's
RecalcStyleCount and most task time are the animations themselves — the Base UI accordion 200 ms
height animation over the fold's ~2–4.8k elements (74–86 recalcs + 46–55 layouts + 270–340 ms task
per toggle), workspace-tab colour/background/fadeIn transitions, menu popup/item/trigger
transitions, and the hover opacity transition. Restoring motion adds ~+90–100 recalcs/s over the
motion-stripped build. The remaining avoidable work (menu-open restyle of 2.6–4.8k elements +
31–40 ms script; tab-switch ~56–59 ms script + pane commits) did not shrink in round 2.

## Decision

1. **Drop F-044** and block it in the ledger; no interaction-cost change lands.
2. Do not attempt further micro-optimizations of these click interactions under the "same look,
   same motion" invariant.
3. Recalibrate the click ceilings in `budget.json` as part of F-045 (desk baseline): the F-040
   initial values (task 400 / recalcs 150 / longest 150 / p95 50) cannot be met with motion
   preserved (base ~500–535 / ~203–220 / ~214 / ~11–17).
4. Continue with F-045 (60 Hz cage desk baseline) → F-041 idle floor → F-042 working residual →
   F-043 scroll second pass.

## Consequences

- The approved programme cost of the interaction set stays: the motion is intentional.
- F-044 worktrees, branches and eval copies are removed; evidence stays in
  `.loop/evaluations/F-044-a1-cfdd978335b2.json` and `F-044-a2-37a7d6edf501.json`.

## Alternatives

- **Motion-equivalent compositing** (colour → opacity crossfade, composited accordion height):
  rejected for now — pixel/motion equivalence under the A2 "identical" rule is not demonstrable
  for these transitions, and the tab/menu styles live in `@lobehub/ui` / Base UI outside the
  allowed app paths.
- **A third attempt on the remaining script work** (menu-open React render, tab-switch pane
  commit): rejected — round 2 measured script work unchanged, and the remaining upside
  (~15–20 % of recalcs, ~30–70 ms task per cycle) is small next to the drift from the live
  conversation state.
- **Changing the click budget without F-045**: folded into F-045's desk re-baseline.

## Revisit if

- the programme allows near-invisible motion-equivalent compositing (tab/menu transitions, the
  accordion height animation become the targets);
- a future profile shows interaction script work dominating somewhere other than these
  animations (e.g. a new heavy menu or sidebar).
