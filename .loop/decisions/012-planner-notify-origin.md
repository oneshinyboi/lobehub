# 012 — Notify the planner in the topic each feature was planned from

Status: accepted
Date: 2026-12-20
Accepted: 2026-12-20 — per-feature origin (option A) chosen over re-pointing
the config value per epic (option B) and leaving it as-is (option C).

## Context

`closeCaller` woke the planner with one fixed target: `lobe.originTopic` in
`.loop/config.json`. That value is one per repository, and it is rewritten per
epic (F-001…F-006 → the GitHub/Forgejo skills topic, F-007…F-015 → the
self-hosted workspace topic, commit `c1856afdb8`).

F-015 (Forgejo skill import) was asked for in the skills topic, but its verdict
was delivered to the workspace topic because that was the config value at the
time. The owner saw the verdict nowhere useful, pasted it into the right topic
by hand, and interrupted the planner run that had started in the wrong one.

The kit's routing was never wrong; the target it was given was.

## Decision

A feature records where it was asked for, and its verdict returns there.

- `loop feature add` records the conversation it runs in (`LOBEHUB_TOPIC_ID`)
  on the feature as `origin`.
- `lobe.originTopic` is only the fallback, for a feature with no recorded origin.
- `loop task create` back-fills a missing origin from its own conversation and
  never overwrites a recorded one, because a dispatch can run from anywhere.
- A feature already in flight is corrected by writing `origin` onto its ledger
  entry by hand.

Routing lives in `bin/plannerOrigin.mjs` (agent-loop-kit `3af0aaa`, `7f6b599`),
so `flow.mjs` stays under the 1200-line limit.

## Consequences

- Two epics planned from two topics no longer share one notification target.
- A verdict follows the conversation that asked for it, whatever the config says
  later.
- `.loop/config.json` keeps `originTopic` as a default, not a switch.
- F-016 carries a hand-stamped origin. Its a1 `contract_defect` (2026-12-20
  02:07Z) was delivered to the skills topic; the workspace topic received
  nothing — the first verdict not to go there.

## Incident during rollout (recorded so it is not repeated)

While landing this, `git reset --hard` was used to undo a commit on `main` made
while F-016-a2 was in flight. The reset also reverted the uncommitted ledger
(`features.json`, `tasks.json`), which held a2's record and the origin stamp,
leaving `loop status` reporting nothing in flight while T-93 was running.

The ledger was rebuilt from ground truth (the T-93 instruction for a2's base
and contract hash, the a1 receipt and evaluator report, task timestamps from
the server, git for the worktrees) and written atomically under the ledger lock.

Rules that follow:

- **Do not move `main` while an attempt is in flight.** `loop verdict` compares
  the base by equality, not ancestry; any commit on `main` turns the next
  verdict into "base moved".
- **Never `git reset --hard` in this repository while a loop is live.** The
  ledger is tracked, so a reset discards the in-flight state with the tree.
  Use `git reset --soft`, or `git restore` on named paths.
- **The vendored kit runs from the working tree, not from git.** A kit fix can
  be live without being committed; commit it in the kit's own land commit.
- `flock -c` runs its command through `$SHELL` (fish here); take the ledger
  lock from Node instead.

## Alternatives

- **Re-point `originTopic` per epic.** Rejected: the same single switch that
  caused this, and it still sends a feature's verdict wherever the config
  points at verdict time.
- **Leave it and read verdicts in the workspace topic.** Rejected: the verdict
  is separated from the conversation that can act on it.

## Revisit if

- A feature is ever planned in one topic and should report to another, or
- LobeHub makes a task's originating conversation available to the CLI directly,
  which would remove the `LOBEHUB_TOPIC_ID` read.
