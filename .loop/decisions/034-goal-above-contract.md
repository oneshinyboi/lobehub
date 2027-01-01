# 034 — The goal is the specification; the workers map the reference

Status: accepted (user, 2027-01-01)
Date: 2027-01-01
Relates to: 028/029 (UI parity), design/ui-parity-workflow.md, repo-notes § "Feature, UX and UI
parity — all equally important"

## Context

A user screenshot review on 2027-01-01 found three UI divergences that had shipped PASS:

1. the sidebar Recents listed recent **agents**, where LobeHub's sidebar Recents
   (`src/features/Home/Recents` → recents types `'sidebar'`) lists recent **chats (topics) and
   pages**;
2. the topic header was drawn **above** the tab strip, inside the content column, where LobeHub
   renders the `TabBar` in the window `TitleBar` at the top of the window and the conversation
   header inside the conversation route below it;
3. **two left columns** (shell sidebar + 240 DIP conversations column), where LobeHub has one nav
   panel whose content the route registers (`NavPanelPortal`: `/agent/:id` → `AgentSidebar`).

None was an implementation slip. Each was specified in the contract that introduced it (F-087,
F-099, F-104), the evaluator judged the candidate against the contract — its prompt said "the goal
and contract are the specification" — and the audit findings that pointed at the structure
(A-001 item 5, "no agent sidebar") stayed coverage notes, never work.

A first remedy — making the planner the gate (mandatory oracle citations in every contract) —
put the burden on the planner and left the contract as the yardstick. The user rejected it.

## Decision

**The goal is the specification; the contract is a means to an end; the goal is strictly above
the contract, everywhere — where they differ the goal wins.** For UI work the goal names LobeHub
as the canonical reference; the reference itself — its source and the running app — is the
requirement, and the workers map it themselves before building and before judging.

1. **Workers map the reference.** Implementer: before writing code, map what LobeHub does for the
   feature — read its source and instrument the running reference (structure, elements, wording,
   states, interactions, data sources) — write the map to `.loop/maps/F-0xx.md` (committed in the
   candidate, listed in `paths`), then implement from the map and the goal. Evaluator: map the
   reference independently and judge the candidate against the goal and the reference; record
   what the reference does beside what the candidate does.
2. **The contract is a brief.** Goal first (the outcome against the reference — what should
   happen, not how); the bounds (`paths`, `invariants`, `outOfScope`); acceptance commands and
   test policy. `provides` and manual checks are optional — only where they say something the
   goal does not. A contract never restates what the reference does (the planner's reading would
   become a requirement): no element names, keys, dimensions or mechanisms.
3. **The kit's own prompts say the same, generically** — goal is the specification; a named
   reference is the requirement the agent inspects itself; the contract is a brief. The kit stays
   neutral (no product names); LobeHub lives only in this repo's addendum.
4. **Copies may run side by side.** The one-copy-at-a-time limit is lifted so the reference and
   the native app (and base/candidate) can be alive together for comparison; every instance keeps
   its own profile, CDP port / automation socket and recorded PID. Performance measurements still
   run one copy at a time in a quiet desk.
5. **Known parity gaps stay listed** (the three above) until fixed.

## Consequences

- The planner writes what should happen and the bounds; it does not assert what LobeHub does.
- A wrong contract is caught by the evaluator's reference check (`fail` / `contract_defect`)
  instead of landing; over-specified contracts stop being written.
- Every UI feature pays a reference map from the implementer and an independent one from the
  evaluator — cheap next to a wrongly-landed layout.
- Superseded: the "planner as oracle gate" decision and design doc written and withdrawn the same
  day (`design/ui-parity-gate.md`).

## Alternatives

- Planner as oracle gate: puts the burden on the planner and keeps the contract as the yardstick.
- Source-only parity reading: misses the live structure, states and wording.

## Revisit-if

The reference cannot be run in the desk for a real reason (record the limitation per feature); or
agents skip the map — then tighten the workflow, not the contract.
