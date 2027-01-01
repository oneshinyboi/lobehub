# UI parity workflow — goal above contract, the reference mapped by the workers

Decision 034. Applies to every UI task in the native desktop loop.

## The rule

- **The goal is the specification.** The contract is a means to an end; the goal is strictly above
  it, everywhere — where they differ, the goal wins.
- **The reference is the requirement.** For UI, the goal names LobeHub: what LobeHub does is the
  specification, established by looking at it — its source and the running app — not from the
  contract's or the planner's description of it.
- **The workers map the reference themselves** before building (implementer) and before judging
  (evaluator). The planner does not assert what LobeHub does.

## The reference (LobeHub)

- **Source** (this repo, untouched): `src/features/…`, `src/routes/…`, `packages/…`,
  `apps/desktop/src/…`, `node_modules/@lobehub/ui`.
- **Running app** — either:
  - the LobeHub desktop built from this repo (`apps/desktop`; Electron; isolated
    `--user-data-dir`, own `--remote-debugging-port`, headless cage desk, drive over CDP), or
  - the LobeHub web app at the same viewport.
- Where a capture and the source disagree, the running app wins; use the source for states a
  screenshot cannot show (hover/focus/disabled, what a click does, ordering, persistence,
  loading/error paths).

## The map (implementer, before code)

Write what LobeHub does for this feature into **`.loop/maps/F-0xx.md`** — committed in the
candidate branch; the contract lists it in `paths`. It records what you observed, with its
evidence, not a plan:

- **Structure**: what sits where — window chrome (title bar / tab strip), nav panel(s) and what
  each holds, columns, headers, footers;
- **Elements**: the pieces, their words, icons, order;
- **States**: empty, loading, error, disabled, hover/focus, per role/sign-in;
- **Interactions**: what a click, key, hover does; where it leads;
- **Data sources**: for every list — the query/selector → procedure → server table — and the order.

Then implement from the map and the goal: the screen as LobeHub renders it, in the container
LobeHub puts it in. If the contract contradicts the reference, the goal wins — implement the goal
and report a contract defect (`agent-loop contract defect`).

## The contract (planner) is a brief

- the **goal** — outcome in the user's terms against the reference ("After this ships, <who> can
  <what>, and <what> is still true");
- `goalRef` — the reference / spec section it serves;
- `paths`, `invariants`, `outOfScope` — the bounds;
- `acceptance.commands`, `testPolicy` — the mechanical gate.

Not in the contract: a paraphrase of what LobeHub does, element names/keys, dimensions, internal
design or mechanisms. `provides` and `acceptance.manual` are optional — only where they say
something the goal does not; never a restatement of the reference.

## Evaluation (evaluator)

- Map the reference yourself (source + instrumented app) — independently of the implementer's map.
- Run the reference and the candidate **in the same desk** and compare the same state (same
  viewport, data, steps). Copies may run side by side (see below).
- Judge the candidate against the **goal and the reference**, not only the contract. Record what
  the reference does beside what the candidate does (structure, wording, icons, states, flow).
- Verdict: contract-conformant but reference-divergent → `fail`; contract contradicting the
  reference/goal → `contract_defect`; goal achieved (matches what the reference does) → `pass`.

## Copies

The one-copy-at-a-time limit is **lifted**: the LobeHub reference, the native app, base and
candidate may be alive together in the same desk for comparison. Every instance keeps its own
profile dir, its own CDP port / `MYGO_AUTOMATION` socket and a recorded PID; stop only the PIDs
you started; never touch the user's own LobeHub window (device gateway). Performance measurements
still run one copy at a time in a quiet desk.

## Known parity gaps (user screenshot review, 2027-01-01 — not fixed yet)

- **G1** — sidebar Recents lists recent agents; LobeHub's lists recent chats (topics) and pages
  (`src/features/Home/Recents` → recents types `'sidebar'`).
- **G2** — the topic header is drawn above the tab strip inside the content column; LobeHub puts
  the TabBar in the window `TitleBar` and the conversation header below it inside the
  conversation route.
- **G3** — two left columns (shell sidebar + 240 DIP conversations column); LobeHub has one nav
  panel whose content the route swaps (`/agent/:id` → `AgentSidebar`), no conversations column.

## Checklists

- **Planner**: goal in user terms; the reference named (not paraphrased); bounds; commands;
  nothing that says how.
- **Implementer**: mapped the reference first (source + running app) → wrote `.loop/maps/F-0xx.md`
  → implemented the goal (contract-defect if the contract contradicts the reference).
- **Evaluator**: mapped the reference → compared the same state → recorded reference vs candidate
  → verdict on the goal.
