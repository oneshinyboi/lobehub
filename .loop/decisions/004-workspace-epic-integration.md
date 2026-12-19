# 004 — The workspace epic runs through the loop, merged onto current main

Status: accepted
Date: 2026-12-18

## Context

"Finish the self-hosted workspace epic" was implemented as a 35-commit overlay branch
(`feat/workspace-phase-0` @ `f2bb3d9ccc`) on `main@2.3.6`, reviewed by RV-0 and left
unmerged: never reproduced in a fresh checkout, never deployed. The incident review of
2026-12-06 (Iris) traced the stall to an ad-hoc multi-agent workflow with no single
planner, missing evaluation of the exact SHA and an unended sequence of review rounds.

The loop kit (planner → implementer → evaluator, one feature in flight, verify a frozen
contract at an immutable SHA) now exists and has landed the GitHub skill sync (F-001–F-006)
on `main`. Meanwhile `main` moved 762 commits to 2.3.9, including that skill-sync work.

## Decision

1. The epic runs through the loop on `main`, one feature at a time.
2. The first feature (F-007) **merges `feat/workspace-phase-0` into `main`** as a merge
   commit (history preserved, one conflict in `agentQuota.ts`, WS-6 router inventory
   refreshed for `agentInbox`, `agentSkillRegistry` and the removal of `agentShare`).
   Follow-up features land on `main`.
3. "Works well with Git skill sync" means full workspace-scoped sync: workspace admin
   mints a workspace-scoped token, pushes update the workspace's skills, deliveries are
   scoped to the workspace, non-admins are refused, another workspace sees nothing;
   personal mode is unchanged. F-007 proves the merged tree; a contract (F-008) only if a
   real gap surfaces.
4. WS-16 (`/{slug}` hard reload → `/` in dev) is in scope and must be fixed, not just
   documented: Diamond needs workspace deep link shares to work (2026-12-18). Fixed in
   the overlay on the merged `main` with a regression test that fails before; a dev-only
   root cause must be shown not to affect the shipped build.
5. The loop stops at verified `main` + two-account product checklist + release/rollout
   notes. Cutting the release and deploying stays a human action; the pass runs on the
   deployed build.

## Consequences

Easier: the overlay is no longer a side branch drifting away from `main`; every change is
verified at an exact SHA; the skill sync and workspace features meet on a tested tree
instead of by assumption.

Harder: F-007's candidate is the whole overlay (121 files) — one big, pre-reviewed merge
rather than a small diff. The evaluator's gate must still prove it on the merged tree.

We give up: nothing on the recorded non-goals (contacts, Channels, DMs, billing, credits,
subscriptions, workspace API keys, `feat/workspace-phase-1`); no schema work, no new
dependencies.

## Alternatives

- **Rebase the 35 commits onto `main`** — linear history but rewrites and re-resolves
  conflicts in dozens of commits; the overlay was built against 2.3.6. Not chosen.
- **Keep a separate integration branch** — avoids touching `main` but this fork deploys
  from `main`; every step would be a long-lived branch. Not chosen.
- **Keep running the epic by ad-hoc agent tasks** — the approach the incident review
  showed did not finish. Not chosen.

## Revisit if

- The merge produces a type-check or test failure whose fix reaches outside the overlay's
  scope (paths in F-007) — re-scope before dispatching another attempt.
- A workspace-scoped Git sync gap needs schema work — that contradicts I1 and becomes a
  new decision before a contract.
