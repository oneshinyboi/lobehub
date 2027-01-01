# 034 — UI parity gate: canonical oracle, structural baseline, parity debt

Status: accepted (user, 2027-01-01) — loop paused until in place
Date: 2027-01-01
Relates to: 028/029 (native parity), 030 (foundation), 032 (lobe-mygo fork), design/ui-parity-gate.md, audits/A-001.md

## Context

The user's screenshot review on 2027-01-01 found three UI divergences from canonical LobeHub
that had all landed with a PASS:

1. Sidebar **Recents** lists agents. LobeHub's `HomeSidebar` Recents group renders
   `src/features/Home/Recents`, whose query (`createRecentQueryKey`, types `'sidebar'` →
   `recent.getAll` with `types: 'sidebar'` → `requestedTypes = ['topic', 'document']`) lists
   recent **topics (chats) and pages**.
2. The **topic header** is drawn above the **tab strip**, and the strip sits inside the content
   column. LobeHub renders the tab bar inside `TitleBar` at the top of the window
   (`src/routes/(main)/_layout/index.desktop.tsx`: `<TitleBar />` then NavPanelShell + TabHost)
   and the conversation header inside the conversation route (`agent/(chat)/_layout` →
   `ConversationWorkspace header={<ChatHeader />}`), i.e. below the tabs.
3. There are **two left columns** (shell sidebar + 240 DIP conversations column). LobeHub has
   one left nav panel whose content is what the active route registers (`NavPanelPortal` +
   `resolveNavPanelKey`: `/agent/:id` → `agent` → `AgentSidebar`), replacing the Home sidebar;
   never two.

None of these is an implementation slip. Each was **specified in the contract** that introduced
it — F-087 "the workspace's agents grouped under those headings come from the loaded agents
list"; F-099 "the chat view's header"; F-104 "the conversations column's heading reads 'Topics'"
— implemented faithfully, verified against the contract, and passed.

## Gaps found in the procedures

1. **Contracts define UI from the native frame and from names, with no oracle evidence.** No rule
   required the LobeHub component, container tree and data source per list. `goalRef` citations
   were optional and could name the wrong layer (F-087 cited HomeSidebar/NavPanel, not
   `Home/Recents` + `recent.getAll`).
2. **The evaluator's specification is the contract** ("The goal and contract are the
   specification"). Nothing made a contract-conformant, oracle-divergent result a FAIL; no
   contract carried a parity check as a manual check (F-108: `manual: []`).
3. **`repo-notes` contradicted itself.** The parity rule said evaluators spawn the LobeHub
   reference in the same headless desk and compare side by side; the eval-runs rule said "one
   instrumented app copy at a time, total — never two copies alive at once (no base and
   candidate side by side, even for A/B or screenshots)". Evaluators followed the one-copy rule
   and skipped the reference (F-108 notes: "I did not launch the Electron reference window").
4. **The parity addendum never reached the live agent prompts.** The live Loop Evaluator prompt
   carries the Device safety and Eval runs addenda from repo-notes but not the UI parity
   section. Prompt sync broke.
5. **No canonical structural baseline, and no structural audit.** A-001 was a screen pass that
   noticed "tab strip is chat-only and sits inside the chat view — not LobeHub's window-level
   tab bar" (item 5) and "no agent sidebar" — recorded as coverage notes ("not named / not
   covered"). The second pass the plan doc called "sensible" never ran while F-098..F-108 landed.
6. **Parity debt had no ledger, ids, severity or priority.** Structural findings lived as prose
   ("follow-ups…", "chat view rest (agent sidebar…)"), sat through ten landings, and later
   features built inside the wrong containers (F-103's fit arithmetic takes the 240 DIP
   conversations column as given; F-104 put "Topics" and "Start new topic" into it) — making
   the divergence more expensive to undo.
7. **Planner acceptance did not check parity evidence.** PASS verdicts were landed without a
   parity statement, and no contract self-check asked whether a UI claim had been read from
   LobeHub.

## Decision

Adopt the **UI parity gate** (`design/ui-parity-gate.md`):

1. **Oracle and baseline.** Canonical oracle = the LobeHub app itself (reference capture from
   the LobeHub desktop build of this repo in an isolated profile / headless desk, or the
   LobeHub web app at the same viewport) plus LobeHub source at the same commit for what a
   capture cannot show. `.loop/design/ui-structure-map.md` holds the canonical shell tree
   (window chrome → nav panel per route key → content columns) with source paths; it is the
   baseline every UI contract cites and every structural audit diffs against. A structural
   parity audit (A-002) builds the map and the diff before further UI work.
2. **Contracts.** No UI contract without reading the canonical structure for the screen and the
   data source of every list (selector → procedure → server), quoted in `goalRef`. `provides`
   states the structure as LobeHub renders it (what sits where). Every UI contract carries the
   parity manual check: compare the candidate against the canonical capture at a named state
   and viewport. A feature whose target sits in a container the map marks divergent must fix
   the structure or be refused — no building inside a known-wrong container.
3. **Evaluation.** A UI evaluation ends with a parity statement: what was compared against the
   oracle, divergences listed. Contract-conformant but oracle-divergent → fail; contract wrong
   → contract defect. The evaluator prompt addendum includes the parity rule; the one-copy
   rule is resolved as: native copies one at a time; the reference is captured sequentially
   (reference first, closed, then the candidate).
4. **Parity debt and audits.** Findings are tracked items (PD-nn) with severity S1
   structure/layout · S2 data source/content · S3 visual detail, an oracle reference and a
   state; ledger in the app plan doc. S1 first: no new feature while an S1 is open unless it
   fixes it. Audits re-run after every 3 UI landings or on a shell change, against the
   structure map.
5. **Where the rules live.** Project rules: `.loop/repo-notes.md`, `.loop/design/ui-parity-gate.md`,
   `.loop/design/ui-structure-map.md`, this decision. The loop kit's agents and templates stay
   generic — no LobeHub or repo names in the kit.

## Consequences

- Loop paused: nothing dispatched until the gate is in place; F-109 (model picker favourites)
  blocked (contract written, not dispatched).
- PD-01..PD-03 (the three findings) are S1.
- Cost: every UI feature pays an oracle read and a parity capture; a wrong contract costs an
  attempt, not a landing.

## Alternatives

- Rely on the existing repo-notes parity sentence: it existed and failed — contradicted by the
  one-copy rule, absent from the live prompts, absent from contracts.
- Add a contract-review task: the kit forbids contract-review tasks; the gate puts the check
  into contracts and evaluation instead.

## Revisit-if

- The structure map or the live reference capture proves impractical in the desk (reference
  cannot run) — then source-only oracle with a recorded limitation per feature.
